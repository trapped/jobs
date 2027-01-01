package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// Simulate a sleeping renderer. Only the opt-in test incurs the real wall time.
func fakeRenderer(t *testing.T, pdf string) *Browser {
	t.Helper()
	var upgrade websocket.Upgrader
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != "test-key" {
			t.Error("renderer authentication missing")
			return
		}
		if os.Getenv("JOBS_SLOW_RENDER") == "synthetic" {
			select {
			case <-time.After(61 * time.Second):
			case <-r.Context().Done():
				return
			}
		}
		c, e := upgrade.Upgrade(w, r, nil)
		if e != nil {
			t.Error("could not upgrade")
			return
		}
		defer c.Close()
		sequence := []struct{ method, result string }{
			{"Target.createBrowserContext", `{"browserContextId":"isolated"}`},
			{"Target.createTarget", `{"targetId":"page"}`},
			{"Target.attachToTarget", `{"sessionId":"cdp"}`},
			{"Emulation.setScriptExecutionDisabled", `{}`},
			{"Page.getFrameTree", `{"frameTree":{"frame":{"id":"root"}}}`},
			{"Page.setDocumentContent", `{}`},
			{"Page.printToPDF", `{"data":"` + base64.StdEncoding.EncodeToString([]byte(pdf)) + `"}`},
		}
		for _, step := range sequence {
			var msg frame[struct {
				URL      string `json:"url"`
				Isolated string `json:"browserContextId"`
				HTML     string `json:"html"`
				Disabled bool   `json:"value"`
			}]
			if e := c.ReadJSON(&msg); e != nil || msg.Method != step.method {
				t.Error("unexpected render operation", step.method)
				return
			}
			switch msg.Method {
			case "Target.createTarget":
				if msg.Params.URL != "about:blank" || msg.Params.Isolated != "isolated" {
					t.Error("renderer left isolated context")
				}
			case "Emulation.setScriptExecutionDisabled":
				if msg.Session != "cdp" || !msg.Params.Disabled {
					t.Error("scripts enabled")
				}
			case "Page.setDocumentContent":
				if strings.Contains(msg.Params.HTML, "<script") || strings.Contains(msg.Params.HTML, "<img") || !strings.Contains(msg.Params.HTML, "&lt;script&gt;") {
					t.Error("unsafe document")
				}
			}
			if e := c.WriteJSON(struct {
				ID     int             `json:"id"`
				Result json.RawMessage `json:"result"`
			}{msg.ID, json.RawMessage(step.result)}); e != nil {
				t.Error("CDP reply failed")
				return
			}
		}
	}))
	t.Cleanup(server.Close)
	b, e := NewBrowser("ws"+strings.TrimPrefix(server.URL, "http"), "test-key")
	require(t, e)
	return b
}

func TestRenderer(t *testing.T) {
	b := fakeRenderer(t, "%PDF-test")
	doc := Letter{Name: "<img>", Letter: "<script>alert(1)</script>"}
	b.slot <- struct{}{}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	_, e := b.PDF(ctx, doc)
	cancel()
	<-b.slot
	if !errors.Is(e, errRenderBusy) {
		t.Fatal("already rendering", e)
	}
	start := time.Now()
	data, e := b.PDF(t.Context(), doc)
	require(t, e)
	if string(data) != "%PDF-test" {
		t.Fatal("missing PDF")
	}
	t.Log("rendered after", time.Since(start))
}
