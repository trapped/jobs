package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/find"
)

// Serve only CDP frames. There are no live employer or Chromium dependencies.
func TestPublicBoardIsolation(t *testing.T) {
	for _, board := range []core.Board{{Provider: "feishu", Slug: "01ai"}, {Provider: "hibob", Slug: "xanadu"}} {
		t.Run(board.Provider, func(t *testing.T) { checkBoardVisit(t, board) })
	}
}
func checkBoardVisit(t *testing.T, board core.Board) {
	origin, assets, scripts, employer := "https://01ai.jobs.feishu.cn", feishuAssets, feishuScripts, "01.AI"
	if board.Provider == "hibob" {
		origin, assets, scripts, employer = "https://xanadu.careers.hibob.com", hiBobAssets, hiBobLocales, "Xanadu"
	}
	home := find.BoardURL(board)
	const native = "15a707bc-12dc-49ef-a15a-6566f55d7184"

	const docID = "document"
	const listID = "inventory"
	const session = "cdp"
	link := home + "/7000000000000000001/detail"
	if board.Provider == "hibob" {
		link = home + "/" + native
	}
	const title = "Research Engineer"
	type params struct {
		isolationOptions
		Behavior   string `json:"behavior"`
		URL        string `json:"url"`
		Bypass     bool   `json:"bypass"`
		ID         string `json:"requestId"`
		Intercept  bool   `json:"interceptResponse"`
		Expression string `json:"expression"`
	}
	var upgrade websocket.Upgrader
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != "test-key" || r.URL.Query().Get("timeout") != "150000" {
			t.Error("wrong renderer authentication or timeout")
			return
		}
		c, e := upgrade.Upgrade(w, r, nil)
		if e != nil {
			t.Error("upgrade")
			return
		}
		defer c.Close()
		var m frame[params]
		read := func(method string) bool {
			m = frame[params]{}
			if c.ReadJSON(&m) != nil || m.Method != method {
				t.Errorf("want %s, got %s", method, m.Method)
				return false
			}
			return true
		}
		write := func(result string) bool {
			return c.WriteJSON(struct {
				ID      int             `json:"id"`
				Session string          `json:"sessionId"`
				Result  json.RawMessage `json:"result"`
			}{m.ID, m.Session, json.RawMessage(result)}) == nil
		}
		pause := func(id, kind, method, url string, status int) bool {
			var event frame[pauseEvent]
			event.Method, event.Session = "Fetch.requestPaused", session
			p := &event.Params
			p.ID, p.Frame, p.Type, p.Status = id, "root", kind, status
			p.Request.URL, p.Request.Method = url, method
			return c.WriteJSON(event) == nil
		}
		for _, step := range []struct{ name, result string }{
			{"Target.createBrowserContext", `{"browserContextId":"isolated"}`},
			{"Target.createTarget", `{"targetId":"target"}`},
			{"Target.attachToTarget", `{"sessionId":"cdp"}`},
			{"Network.setBypassServiceWorker", "{}"},
			{"Page.setDownloadBehavior", "{}"},
			{"Page.getFrameTree", `{"frameTree":{"frame":{"id":"root"}}}`},
			{"Fetch.enable", "{}"},
			{"Page.navigate", "{}"},
		} {
			if !read(step.name) {
				return
			}
			switch step.name {
			case "Target.createBrowserContext":
				if m.Params.isolationOptions != boardIsolation(origin, assets, scripts) || !strings.HasPrefix(m.Params.Direct, "<-loopback>;") || !m.Params.Dispose || m.Params.Proxy == "" {
					t.Error("unrestricted context")
				}
			case "Target.createTarget":
				if m.Params.URL != "about:blank" {
					t.Error("premature navigation")
				}
			case "Network.setBypassServiceWorker":
				if !m.Params.Bypass {
					t.Error("service worker allowed")
				}
			case "Page.setDownloadBehavior":
				if m.Params.Behavior != "deny" {
					t.Error("download allowed")
				}
			case "Page.navigate":
				if m.Session != session || m.Params.URL != home {
					t.Error("unapproved site")
				}
			}
			if !write(step.result) {
				return
			}
		}
		for _, blocked := range []struct{ kind, verb, url string }{
			{"Document", "GET", "http://127.0.0.1/"},
			{"Document", "GET", "https://jobs.example.test/"},
			{"Document", "GET", home + "?redirect=1"},
			{"Script", "GET", feishuAssets + ".example.com/obj/atsx-throne/hire-fe-prod/a.js"},
			{"Script", "GET", feishuScripts + "/obj/ttfe/atsx/%2e%2e/a.js"},
			{"XHR", "GET", origin + "/api/v1/user"},
			{"XHR", "POST", origin + "/api/v1/apply"},
			{"XHR", "POST", "https://other.jobs.feishu.cn" + feishuSearch},
		} {
			if !pause("deny", blocked.kind, blocked.verb, blocked.url, 0) || !read("Fetch.failRequest") || m.Params.ID != "deny" || !write("{}") {
				return
			}
		}
		if !pause(docID, "Document", "GET", home, 0) || !read("Fetch.continueRequest") || !m.Params.Intercept || !write("{}") {
			return
		}
		if !pause(docID, "Document", "GET", home, 200) || !read("Fetch.continueRequest") || !write("{}") {
			return
		}
		if board.Provider == "hibob" {
			// The responses can arrive in either order. The reader must
			// match request IDs rather than relying on arrival order.
			for _, suffix := range []string{"career-site", "job-ad"} {
				if !pause(suffix, "XHR", "GET", origin+"/api/"+suffix, 0) || !read("Fetch.continueRequest") || !m.Params.Intercept || !write("{}") {
					return
				}
			}
			for _, suffix := range []string{"job-ad", "career-site"} {
				payload := `{"companyName":"Xanadu","isPublished":true}`
				if suffix == "job-ad" {
					payload = `{"jobAdDetails":[{"id":"` + native + `","title":"` + title + `","description":"Build and test distributed inference services with our research team.","publishedAt":"2025-03-01T10:00:00Z"}]}`
				}
				if !pause(suffix, "XHR", "GET", origin+"/api/"+suffix, 200) || !read("Fetch.getResponseBody") || m.Params.ID != suffix ||
					!write(`{"base64Encoded":true,"body":"`+base64.StdEncoding.EncodeToString([]byte(payload))+`"}`) ||
					!read("Fetch.continueRequest") || m.Params.ID != suffix || !write("{}") {
					return
				}
			}
			if !read("Runtime.evaluate") || m.Params.Expression != hiBobVisible || !write(`{"result":{"value":{"titles":[]}}}`) ||
				!read("Runtime.evaluate") || m.Params.Expression != hiBobVisible {
				t.Error("wrong public view")
				return
			}
			write(`{"result":{"value":{"titles":["` + title + `"],"total":["Total: 1"],"heading":"` + title + `","apply":true,"share":true}}}`)
			return
		}
		const source = feishuAssets + "/obj/atsx-throne/hire-fe-prod/public.js"
		if !pause("script", "Script", "GET", source, 0) || !read("Fetch.continueRequest") || m.Params.Intercept || !write("{}") {
			return
		}
		if !pause(listID, "XHR", "POST", origin+feishuSearch, 0) || !read("Fetch.continueRequest") || !m.Params.Intercept || !write("{}") {
			return
		}
		if !pause(listID, "XHR", "POST", origin+feishuSearch, 200) || !read("Fetch.getResponseBody") || m.Params.ID != listID {
			return
		}
		payload := `{"code":0,"data":{"count":1,"job_post_list":[{"id":"7000000000000000001","publish_time":1735689600000,"title":"` + title + `","description":"Build and test distributed inference services with our research team.","city_list":[{"en_name":"Beijing"}]}]}}`
		if !write(`{"base64Encoded":true,"body":"`+base64.StdEncoding.EncodeToString([]byte(payload))+`"}`) || !read("Fetch.continueRequest") || !write("{}") || !read("Runtime.evaluate") {
			return
		}
		if m.Params.Expression != visiblePositions {
			t.Error("unapproved expression")
		}
		write(`{"result":{"value":{"tenant":"零一万物","website":"7256966681745017145","path":"index","links":[{"url":"` + link + `","title":"` + title + `"}],"more":false}}}`)
	}))
	defer server.Close()
	b, e := NewBrowser("ws"+strings.TrimPrefix(server.URL, "http"), "test-key")
	require(t, e)
	ctx := t.Context()
	client := find.New("")
	client.Feishu = b.Feishu
	client.HiBob = b.HiBob
	batch, e := client.Board(ctx, board)
	require(t, e)
	if !batch.Complete || len(batch.Ads) != 1 || batch.Ads[0].Job.URL != link || batch.Ads[0].Job.Company != employer {
		t.Fatal(batch)
	}
	if _, e = client.Board(ctx, core.Board{Provider: board.Provider, Slug: "internal.example"}); e == nil {
		t.Fatal("unapproved tenant")
	}
	b.boards <- struct{}{}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = client.Board(stopped, board); e == nil {
		t.Fatal("ignored cancellation")
	}
	<-b.boards
}

func TestPublicBoardCooldown(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `INSERT INTO crawl_boards(source,provider,slug,origin)
  SELECT provider||':'||slug,provider,slug,'directory' FROM (VALUES
   ('feishu','minimax'),('feishu','01ai'),('tech','cider'),('tech','apple')
  ) AS s(provider,slug) ON CONFLICT DO NOTHING`)
	require(t, err)
	for _, source := range []string{"tech:cider", "feishu:minimax"} {
		_, err = tx.Exec(ctx, `UPDATE crawl_boards SET retry_after=CASE WHEN source=$1 THEN now()+interval '1 hour' END`, source)
		require(t, err)
		var n int
		require(t, tx.QueryRow(ctx, `SELECT count(*) FROM board_cooldowns WHERE source IN ('feishu:minimax','feishu:01ai','tech:cider')`).Scan(&n))
		if n != 3 {
			t.Fatal(source, n)
		}
		require(t, tx.QueryRow(ctx, `SELECT count(*) FROM board_cooldowns WHERE source='tech:apple'`).Scan(&n))
		if n != 0 {
			t.Fatal("unrelated employer paused")
		}
	}
}
