package app

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/trapped/jobs/internal/find"
)

var testGateway = Config{Base: "https://jobs.example.test", Dist: ".", MCPHost: "jobs-mcp:8000", MCPKey: strings.Repeat("x", 48)}

func TestMCPBoundary(t *testing.T) {
	a := &App{}
	cfg := testGateway
	for _, bad := range []Config{
		{Base: cfg.Base, MCPHost: cfg.MCPHost}, {Base: cfg.Base, MCPKey: cfg.MCPKey},
		{Base: cfg.Base, MCPHost: "Jobs.Example.test", MCPKey: cfg.MCPKey},
		{Base: cfg.Base, MCPHost: cfg.MCPHost, MCPKey: "weak"},
		{Base: cfg.Base, MCPHost: cfg.MCPHost, MCPKey: cfg.MCPKey + "\n"},
		{Base: cfg.Base, MCPHost: "http://jobs-mcp:8000", MCPKey: cfg.MCPKey},
	} {
		if _, e := a.Handler(bad); e == nil {
			t.Fatal("accepted invalid bridge configuration")
		}
	}
	handler, e := a.Handler(cfg)
	require(t, e)
	off, e := a.Handler(Config{Base: cfg.Base})
	require(t, e)
	auth := "Bearer " + cfg.MCPKey
	for _, tc := range []struct {
		host, path, method, credential, origin string
		want                                   int
	}{
		{cfg.MCPHost, "/mcp", "POST", "", "", 401},
		{cfg.MCPHost, "/mcp", "POST", cfg.MCPKey, "", 401},
		{cfg.MCPHost, "/mcp", "POST", auth + "x", "", 401},
		{cfg.MCPHost, "/mcp", "POST", "two", "", 401},
		{cfg.MCPHost, "/mcp", "POST", auth, cfg.Base, 403},
		{cfg.MCPHost, "/mcp", "POST", auth, "https://other.invalid", 403},
		{cfg.MCPHost, "/mcp", "POST", auth, "null", 403},
		{cfg.MCPHost, "/mcp", "GET", auth, "", 405},
		{cfg.MCPHost, "/mcp", "DELETE", auth, "", 405},
		{cfg.MCPHost, "/mcp/", "POST", auth, "", 404},
		{cfg.MCPHost, "/m%63p", "POST", auth, "", 404},
		{cfg.MCPHost, "/mcp?key=secret", "POST", auth, "", 404},
		{cfg.MCPHost, "/api/v1/profile", "POST", auth, cfg.Base, 404},
		{cfg.MCPHost, "/healthz", "GET", auth, "", 404},
		{"jobs.example.test", "/mcp", "POST", auth, cfg.Base, 404},
		{"jobs.example.test", "/api/v1/profile", "POST", auth, "", 403},
		{"other.invalid", "/mcp", "POST", auth, "", 404},
		{cfg.MCPHost, "/mcp", "POST", auth, "", 200},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
		req.Host = tc.host
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("MCP-Protocol-Version", "2025-11-25")
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		if tc.credential == "two" {
			req.Header.Add("Authorization", auth)
			req.Header.Add("Authorization", auth)
		} else if tc.credential != "" {
			req.Header.Set("Authorization", tc.credential)
		}
		w := httptest.NewRecorder()
		if tc.want == 200 {
			disabled := httptest.NewRecorder()
			off.ServeHTTP(disabled, req.Clone(t.Context()))
			if disabled.Code != 404 {
				t.Error("bridge available without config")
			}
		}
		handler.ServeHTTP(w, req)
		if w.Code != tc.want || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") || strings.Contains(w.Body.String(), cfg.MCPKey) {
			t.Errorf("%s %s %s got %d want %d", tc.host, tc.method, tc.path, w.Code, tc.want)
		}
		if tc.want == 200 && !strings.Contains(w.Body.String(), `"list_jobs"`) {
			t.Fatal("missing MCP catalog")
		}
	}
	secret := "synthetic database detail"
	if strings.Contains(toolFailure(errors.New(secret)).Content[0].(*mcp.TextContent).Text, secret) {
		t.Fatal("raw storage error leaked")
	}
}

type agentClient struct {
	session *mcp.ClientSession
	in, out map[string]*jsonschema.Resolved
	called  map[string]bool
}

func schemaForTest(t *testing.T, data any) *jsonschema.Resolved {
	t.Helper()
	var schema jsonschema.Schema
	raw, err := json.Marshal(data)
	require(t, err)
	require(t, json.Unmarshal(raw, &schema))
	if schema.Type != "object" || schema.AdditionalProperties == nil {
		t.Fatal("tool schema is not a closed object")
	}
	rs, err := schema.Resolve(nil)
	require(t, err)
	return rs
}

func newAgentClient(t *testing.T, a *App) *agentClient {
	t.Helper()
	cfg := testGateway
	cfg.MCPHost = "localhost:8000"
	h, e := a.Handler(cfg)
	require(t, e)
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "jobs-test", Version: "1.0"}, nil)
	transport := &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp", DisableStandaloneSSE: true, MaxRetries: -1, HTTPClient: &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		copy := r.Clone(r.Context())
		copy.Host = cfg.MCPHost
		copy.Header.Set("Authorization", "Bearer "+testGateway.MCPKey)
		return server.Client().Transport.RoundTrip(copy)
	})}}
	cs, e := client.Connect(t.Context(), transport, nil)
	require(t, e)
	t.Cleanup(func() { _ = cs.Close() })
	if cs.InitializeResult().Instructions != agentGuide {
		t.Fatal("missing operator guidance")
	}
	c := &agentClient{cs, map[string]*jsonschema.Resolved{}, map[string]*jsonschema.Resolved{}, map[string]bool{}}
	writes := strings.Fields("save_profile run_search refresh_search pin_search archive register_boards prioritize_board retry_board track_eures request_description import_listing update_application record_review upload_document save_letter_pdf save_career save_cv_pdf save_training save_leetcode_log")
	reads := strings.Fields("status list_profiles get_profile list_searches get_search search_status list_jobs list_providers list_boards suggest_boards list_portfolios list_companies list_eures get_job preview_listing get_application prepare_application read_document get_career assist_career get_training get_lesson coach_code coach_interview")
	for item, err := range cs.Tools(t.Context(), nil) {
		require(t, err)
		name := item.Name
		a := item.Annotations
		if item.Description == "" || a == nil || a.ReadOnlyHint != slices.Contains(reads, name) || a.ReadOnlyHint == slices.Contains(writes, name) || a.OpenWorldHint == nil || a.DestructiveHint == nil || c.in[name] != nil {
			t.Fatalf("unexpected tool or effects for %s", name)
		}
		if (name == "archive" || name == "update_application") && !*a.DestructiveHint || (name == "preview_listing" || name == "track_eures") && !*a.OpenWorldHint {
			t.Errorf("missing effect for %s", name)
		}
		c.in[name] = schemaForTest(t, item.InputSchema)
		c.out[name] = schemaForTest(t, item.OutputSchema)
	}
	if len(c.in) != len(reads)+len(writes) {
		t.Fatalf("only %d tools published", len(c.in))
	}
	return c
}

func (c *agentClient) call(t *testing.T, name string, in any, problem string) []byte {
	t.Helper()
	data, err := jsonv2.Marshal(in, json.OmitEmptyWithLegacySemantics(true))
	require(t, err)
	var args any
	require(t, json.Unmarshal(data, &args))
	if problem == "" {
		require(t, c.in[name].Validate(args))
	}
	res, e := c.session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: json.RawMessage(data)})
	require(t, e)
	if len(res.Content) != 1 {
		t.Fatalf("%s returned %d content items", name, len(res.Content))
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if res.IsError || problem != "" {
		if !res.IsError || problem == "" || !strings.HasPrefix(text, problem) || res.StructuredContent != nil {
			t.Fatalf("%s wanted error %q, got %.180s", name, problem, text)
		}
		return nil
	}
	var fromText, structured any
	require(t, json.Unmarshal([]byte(text), &fromText))
	raw, err := json.Marshal(res.StructuredContent)
	require(t, err)
	require(t, json.Unmarshal(raw, &structured))
	if !reflect.DeepEqual(fromText, structured) {
		t.Fatalf("%s text and structured data differ", name)
	}
	if e := c.out[name].Validate(structured); e != nil {
		t.Fatalf("%s output contract: %v", name, e)
	}
	c.called[name] = true
	return raw
}
func agentCall[T any](t *testing.T, c *agentClient, name string, in any) T {
	t.Helper()
	var result T
	require(t, jsonv2.Unmarshal(c.call(t, name, in, ""), &result, jsonv2.RejectUnknownMembers(true)))
	return result
}
func TestMCPDiscovery(t *testing.T) {
	c := newAgentClient(t, &App{Find: find.New("")})
	res := agentCall[find.Directory](t, c, "suggest_boards", find.DirectoryQuery{Term: "https://jobs.lever.co/mistral"})
	if len(res.Employers) == 0 {
		t.Fatal("missing suggestions")
	}
	for _, bad := range []struct{ name, body string }{
		{"get_profile", `{"profile":"x"}`},
		{"list_jobs", `{"limit":41}`},
		{"list_jobs", `{"offset":-1}`},
		{"list_jobs", `{"view":"pipeline"}`},
		{"list_jobs", `{"view":"discover","dueOnly":true}`},
		{"list_jobs", `{"bucket":"match"}`},
		{"list_jobs", `{"random":"key"}`},
		{"update_application", `{"version":{},"approve":true}`},
		{"archive", `{"kind":"database","rev":1,"id":"x"}`},
		{"save_profile", `{"id":"","rev":0,"candidate":{"name":"x"}}`},
		{"register_boards", `{"boards":[{"provider":"shell","slug":"abc"}]}`},
		{"save_letter_pdf", `{"name":"n","fileName":"bad.jpg","contact":"","letter":"draft","profile":"123e4567-e89b-12d3-a456-426614174000"}`},
	} {
		c.call(t, bad.name, json.RawMessage(bad.body), "422 ")
	}
}
