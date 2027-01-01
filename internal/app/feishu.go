package app

import (
	"context"
	"encoding/json/v2"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/find"
)

// These are the only scripts needed to display the public positions.
// Block downloads, other tenants, analytics, login, referral, and application
// requests. The browser issues its own normal list request. Cookies and
// request parameters are never stored, replayed or logged.
const (
	feishuAssets  = "https://lf-package-cn.feishucdn.com"
	feishuScripts = "https://lf3-cdn-tos.bytescm.com"
	feishuSearch  = "/api/v1/search/job/posts"
)

type feishuTab struct {
	*publicTab
	document, inventory string
	body, screen        int
	payload             []byte
	previous            string
	screens, attempts   int
}

func feishuAsset(raw string) bool {
	path, _, _ := strings.Cut(raw, "?")
	return (strings.HasPrefix(path, feishuAssets+"/obj/atsx-throne/hire-fe-prod/") || strings.HasPrefix(path, feishuScripts+"/obj/ttfe/atsx/")) &&
		!strings.ContainsAny(path, "#%\\") && !strings.Contains(path, "..") && (strings.HasSuffix(path, ".js") || strings.HasSuffix(path, ".css"))
}

func (t *feishuTab) request(p pauseEvent) error {
	if p.ID == "" || p.Failed != "" {
		return find.ErrFeed
	}
	path, _, _ := strings.Cut(p.Request.URL, "?")
	doc := p.Request.Method == "GET" && p.Type == "Document" && p.Request.URL == t.home
	list := p.Request.Method == "POST" && (p.Type == "XHR" || p.Type == "Fetch") && path == t.origin+feishuSearch
	asset := p.Request.Method == "GET" && (p.Type == "Script" || p.Type == "Stylesheet") && feishuAsset(p.Request.URL)
	if p.Frame != t.rootFrame || !(doc || asset || list) {
		return t.block(p.ID)
	}
	if p.Status == 0 {
		switch {
		case doc:
			if t.document != "" {
				return find.ErrFeed
			}
			t.document = p.ID
		case list:
			if t.document == "" || t.inventory != "" || t.screens >= 40 {
				return find.ErrFeed
			}
			t.inventory = p.ID
		}
		return issue(t.cdp, "Fetch.continueRequest", allowRequest{p.ID, doc || list})
	}
	if p.Status != 200 {
		return p.statusError()
	}
	if doc && p.ID == t.document {
		return issue(t.cdp, "Fetch.continueRequest", allowRequest{ID: p.ID})
	}
	if !list || p.ID != t.inventory || t.body != 0 || t.screen != 0 {
		return find.ErrFeed
	}
	if err := issue(t.cdp, "Fetch.getResponseBody", map[string]string{"requestId": p.ID}); err != nil {
		return err
	}
	t.body = t.id
	return nil
}

// Fixed expressions inspect visible text and the public site identity.
// No applicant information, selectors or query fragments enter the page.
const visiblePositions = `(()=>{
 const tag=document.getElementById("js-websiteInfo");
 if(!tag) return null;
 const data=JSON.parse(tag.textContent), next=document.querySelector("li.atsx-pagination-next");
 const links=[...document.querySelectorAll('a[href*="/position/"][href*="/detail"]')].filter(a=>a.getClientRects().length).map(a=>({
   url:a.href.split("?")[0],title:a.innerText.split("\n")[0]
 }));
 return {tenant:data.tenant_info.tenant_name,website:data.website_info.id,path:data.website_info.path,links,
   more:!!next && !next.classList.contains("atsx-pagination-disabled") && next.getAttribute("aria-disabled")!=="true"};
})()`

const nextPositions = `(()=>{
 const n=document.querySelector("li.atsx-pagination-next");
 if(!n||!n.getClientRects().length||n.closest("form")||n.classList.contains("atsx-pagination-disabled")||n.getAttribute("aria-disabled")==="true")return false;
 n.click();
 return true;
})()`

func (t *feishuTab) follow(ctx context.Context, accept func(find.FeishuPage) error) error {
	var next int
	for range 1200 {
		r, e := t.receive()
		if e != nil {
			return e
		}
		if r.Session != t.session {
			continue
		}
		switch {
		case r.Method == "Fetch.requestPaused":
			if err := t.request(r.Params); err != nil {
				return err
			}
		case r.ID == 0:
			continue
		case r.ID == next:
			if string(r.Result.Value.Data) != "true" {
				return find.ErrFeed
			}
			next = 0
		case r.ID == t.body:
			t.body = 0
			data, e := r.payload(2 << 20)
			if e != nil {
				return e
			}
			t.payload = data
			if issue(t.cdp, "Fetch.continueRequest", allowRequest{ID: t.inventory}) != nil || t.evaluate(visiblePositions) != nil {
				return find.ErrFeed
			}
			t.screen = t.id
		case r.ID == t.screen:
			var page find.FeishuPage
			if json.Unmarshal(r.Result.Value.Data, &page) != nil {
				return find.ErrFeed
			}
			if len(page.Links) == 0 || page.Links[0].URL == t.previous {
				if t.attempts >= 40 {
					return find.ErrFeed
				}
				t.attempts++
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(150 * time.Millisecond):
				}
				if t.evaluate(visiblePositions) != nil {
					return find.ErrFeed
				}
				t.screen = t.id
				continue
			}
			page.Feed = t.payload
			if err := accept(page); err != nil {
				return err
			}
			if !page.More {
				return nil
			}
			t.screens++
			if t.screens >= 40 {
				return find.ErrFeed
			}
			t.previous = page.Links[0].URL
			t.payload, t.screen, t.inventory, t.attempts = nil, 0, "", 0
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(3 * time.Second):
			}
			if t.evaluate(nextPositions) != nil {
				return find.ErrFeed
			}
			next = t.id
		}
	}
	return find.ErrFeed
}

func (b *Browser) Feishu(ctx context.Context, board core.Board, accept func(find.FeishuPage) error) error {
	if accept == nil {
		return find.ErrFeed
	}
	return b.publicBoard(ctx, find.FeishuHome(board), feishuAssets, feishuScripts, func(tab *publicTab) error {
		t := feishuTab{publicTab: tab}
		return t.follow(ctx, accept)
	})
}
