package ai

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const valid = `{"answers":[{"type":"choice","name":"role0","choice":"match","confidence":0.92,"probabilities":[{"value":"none","probability":0.03},{"value":"different","probability":0.02},{"value":"match","probability":0.95}]},{"type":"predicate","name":"clear0","probability":0.96}],"usage":{"prompt_tokens":131,"prompt_tokens_details":{"cached_tokens":30}}}`
const fallback = `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"values\":[\"different\"]}"}]}]}`

func TestGate(t *testing.T) {
	cases := []struct{ from, to string }{
		{"0.96", "null"}, {"0.96", "0.89"}, {"0.92", "0.74"}, {"0.95", "0.4"}, {"0.95", "false"}, {"0.03", "-0.1"}, {"0.95", "1.2"}, {"clear0", "role0"}, {"different", "none"}, {`"choice":"match"`, `"choice":"none"`}, {`"choice":"match"`, `"choice":"match","choice":"different"`}, {"predicate", "choice"}, {"0.96", "1e500"},
	}
	for _, tc := range cases {
		var response envelope
		data := strings.Replace(valid, tc.from, tc.to, 1)
		if json.Unmarshal([]byte(data), &response) != nil {
			continue
		}
		v, e := decode(response, []question{{Type: "predicate", Name: "clear0"}, {Type: "choice", Name: "role0"}})
		if e == nil || v != nil {
			t.Error("invalid batch accepted", tc)
		}
	}
}
func TestFallbackAndCancellation(t *testing.T) {
	for _, test := range []struct {
		kind, route string
		n           int32
	}{{"fast", "decisions", 1}, {"missing", "responses", 2}, {"outage", "review", 2}, {"off", "responses", 1}, {"cancel", "review", 0}} {
		t.Run(test.kind, func(t *testing.T) {
			var n atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n.Add(1)
				b, _ := io.ReadAll(r.Body)
				if !strings.Contains(string(b), `"model":"fixture-model"`) || !strings.Contains(string(b), "Journalist") || r.Header.Get("Authorization") != "Bearer key" {
					t.Error("missing original evidence or auth")
				}
				if test.kind == "outage" {
					w.WriteHeader(503)
					return
				}
				switch r.URL.Path {
				case "/decisions":
					if test.kind == "missing" {
						fmt.Fprint(w, `{"answers":[]}`)
						return
					}
					fmt.Fprint(w, valid)
				case "/responses":
					fmt.Fprint(w, fallback)
				default:
					t.Error(r.URL.Path)
				}
			}))
			defer server.Close()
			c := &Client{model: "fixture-model", endpoint: server.URL, key: "key", Decisions: test.kind != "off", client: server.Client(), slot: make(chan struct{}, 1)}
			var calls []Trace
			c.Record = func(_ context.Context, v Trace) { calls = append(calls, v) }
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if test.kind == "cancel" {
				cancel()
			}
			v, route := c.Rank(ctx, Evidence{Role: "Journalist", Titles: []string{"Reporter"}})
			if route != test.route || n.Load() != test.n {
				t.Fatal(route, n.Load(), v)
			}
			if route == "decisions" && (v[0] != "match" || calls[0].Usage.Input != 131 || calls[0].Usage.Details.Cached != 30) {
				t.Fatal(v, calls)
			}
			if route == "responses" && v[0] != "different" {
				t.Fatal(v)
			}
		})
	}
}
