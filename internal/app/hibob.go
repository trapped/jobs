package app

import (
	"context"
	"encoding/json/v2"
	"regexp"
	"time"

	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/find"
)

// Only the registered board's own public listing page and its two
// read-only responses are observed. Nothing is replayed outside the page.
const (
	hiBobAssets  = "https://front.hibob.com"
	hiBobLocales = "https://i18n.hibob.com"
)

var (
	hiBobBundle = regexp.MustCompile(`^https://front\.hibob\.com/master-[\da-f]{40}/(deployment-info\.js|careers/[a-z\d.-]+\.(js|css))$`)
	hiBobLocale = regexp.MustCompile(`^https://i18n\.hibob\.com/bob(-shared|2-recruitment)_pluralized/[a-z-]+\.json$`)
)

type hiBobResponse struct {
	id   string
	body int
}

type hiBobTab struct {
	*publicTab
	document, site, inventory hiBobResponse
	ready                     bool
}

// A nil response with ok=true is a static asset. Match the complete URL,
// resource type, root frame and method, including for redirected requests.
func (t *hiBobTab) allow(p pauseEvent) (*hiBobResponse, bool) {
	if p.Frame != t.rootFrame {
		return nil, false
	}
	raw := p.Request.URL
	if p.Request.Method != "GET" {
		// Chromium preflights cross-origin translation files.
		return nil, t.ready && p.Request.Method == "OPTIONS" && (p.Type == "XHR" || p.Type == "Fetch") && hiBobLocale.MatchString(raw)
	}
	if p.Type == "Document" && raw == t.home {
		return &t.document, true
	}
	if !t.ready {
		return nil, false
	}
	switch p.Type {
	case "Script", "Stylesheet":
		return nil, hiBobBundle.MatchString(raw)
	case "Fetch", "XHR":
		switch raw {
		case t.origin + "/api/career-site":
			return &t.site, true
		case t.origin + "/api/job-ad":
			return &t.inventory, true
		case t.origin + "/api/toggles", t.origin + "/api/career-site-branding":
			return nil, true
		}
		return nil, hiBobLocale.MatchString(raw)
	}
	return nil, false
}

func (t *hiBobTab) request(p pauseEvent) error {
	if p.ID == "" || p.Failed != "" {
		return find.ErrFeed
	}
	item, ok := t.allow(p)
	if !ok {
		return t.block(p.ID)
	}
	if p.Status == 0 {
		if item != nil {
			if item.id != "" {
				return find.ErrFeed
			}
			item.id = p.ID
		}
		return issue(t.cdp, "Fetch.continueRequest", allowRequest{p.ID, item != nil})
	}
	if item == nil || p.ID != item.id || item.body != 0 {
		return find.ErrFeed
	}
	if p.Status != 200 {
		return p.statusError()
	}
	if item == &t.document {
		if t.ready {
			return find.ErrFeed
		}
		t.ready = true
		return issue(t.cdp, "Fetch.continueRequest", allowRequest{ID: p.ID})
	}
	if err := issue(t.cdp, "Fetch.getResponseBody", map[string]string{"requestId": p.ID}); err != nil {
		return err
	}
	item.body = t.id
	return nil
}

const hiBobVisible = `(()=>{
  const visible=e=>e&&e.getClientRects().length>0
  const titles=[...document.querySelectorAll('careers-ui-job-listing-list-item .b-heading')].filter(visible).map(e=>e.innerText.trim())
  const total=[...document.querySelectorAll('main span,[role="main"] span')].filter(e=>e.childElementCount===0&&visible(e)&&/^\D+\d+$/.test(e.innerText.trim())).map(e=>e.innerText.trim()).slice(0,4)
  const detail=document.querySelector('[data-testid="job-ad-title"]')
  const apply=document.querySelector('[data-testid="apply-button"]')
  const share=document.querySelector('[data-testid="share-job-button"]')
  return {titles,total,heading:visible(detail)?detail.innerText.trim():"",apply:visible(apply)&&!apply.hasAttribute('disabled')&&apply.getAttribute('aria-disabled')!=='true',share:visible(share)}
 })()`

func (t *hiBobTab) follow(ctx context.Context, page *find.HiBobPage) error {
	var screen, attempts int
	for range 1200 {
		r, err := t.receive()
		if err != nil {
			return err
		}
		if r.Session != t.session {
			continue
		}
		switch {
		case r.Method == "Fetch.requestPaused":
			if err := t.request(r.Params); err != nil {
				return err
			}
			continue
		case r.ID == 0:
			continue
		case r.ID == t.site.body || r.ID == t.inventory.body:
			id, limit, dst := t.inventory.id, 5<<20, &page.Inventory
			if r.ID == t.site.body {
				id, limit, dst = t.site.id, 256<<10, &page.Site
			}
			if *dst != nil {
				return find.ErrFeed
			}
			*dst, err = r.payload(limit)
			if err != nil || issue(t.cdp, "Fetch.continueRequest", allowRequest{ID: id}) != nil {
				return find.ErrFeed
			}
			if page.Inventory == nil || page.Site == nil {
				continue
			}
		case r.ID == screen:
			var visible find.HiBobPage
			if json.Unmarshal(r.Result.Value.Data, &visible) != nil {
				return find.ErrFeed
			}
			if len(visible.Titles) > 0 && len(visible.Total) > 0 && visible.Heading != "" && visible.Apply && visible.Share {
				visible.Site, visible.Inventory = page.Site, page.Inventory
				*page = visible
				return nil
			}
			attempts++
			if attempts >= 40 {
				return find.ErrFeed
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(150 * time.Millisecond):
			}
		default:
			continue
		}
		if err := t.evaluate(hiBobVisible); err != nil {
			return err
		}
		screen = t.id
	}
	return find.ErrFeed
}

func (b *Browser) HiBob(ctx context.Context, board core.Board) (find.HiBobPage, error) {
	var page find.HiBobPage
	err := b.publicBoard(ctx, find.HiBobHome(board), hiBobAssets, hiBobLocales, func(tab *publicTab) error {
		t := hiBobTab{publicTab: tab}
		return t.follow(ctx, &page)
	})
	if err != nil {
		return find.HiBobPage{}, err
	}
	return page, nil
}
