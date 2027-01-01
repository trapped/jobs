package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

func TestOracleSiteInventory(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	q := db.New(a.Pool)
	tenant := uuid.NewString() + ".fa.us2."
	b := core.Board{Provider: "oracle", Slug: tenant + "IndiaCareers", Name: "My board"}
	target := core.Board{Provider: "oracle", Slug: tenant + "CX_5001"}
	src, dest := "oracle:"+b.Slug, "oracle:"+target.Slug
	exec := func(sql string, args ...any) { t.Helper(); _, e := a.Pool.Exec(ctx, sql, args...); require(t, e) }
	_, err := addBoards(ctx, q, []core.Board{b}, "discovery")
	require(t, err)
	site := uuid.NewString() + ".org"
	exec("INSERT INTO portfolio_companies(company,domain,name,funds) VALUES($1,$1,'Example',ARRAY['yc'])", site)
	t.Cleanup(func() {
		_, err := a.Pool.Exec(context.WithoutCancel(ctx), "DELETE FROM portfolio_companies WHERE company=$1", site)
		if err != nil {
			t.Error(err)
		}
	})
	exec("INSERT INTO portfolio_boards(company,source,via) VALUES($1,$2,'website')", site, src)
	// Legacy public paths can include real jobs outside this site's scope.
	// Keep old history, and revive only a confirmed ID in the corrected feed.
	previous := func(id string) db.Opening {
		o, e := saveAd(ctx, q, find.Ad{Job: core.Listing{Title: "Process Engineer", Company: "Old label", URL: strings.TrimSuffix(find.BoardURL(b), "jobs") + "job/" + id}, Quality: 3, Native: id, Source: src})
		require(t, e)
		return o
	}
	existing, wrong := previous("71"), previous("82")
	check := func(s string, n int64) {
		t.Helper()
		w, e := a.Workspace(ctx, Selection{View: "discover", Source: s})
		require(t, e)
		if w.Total != n || n == 1 && (w.Jobs[0].ID != existing.ID || w.Jobs[0].Rev <= existing.Rev || w.Jobs[0].Source != dest) {
			t.Fatalf("scope %s: %d %v", s, w.Total, w.Jobs)
		}
	}
	check(src, 0)
	var reads atomic.Int32
	a.Find.Public.Transport = feed(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.String() {
		case find.BoardURL(b), find.BoardURL(target):
			body = fmt.Sprintf(`<head><base data-sitenumber="CX_5001" data-apibaseurl="https://%s:443" href="%s"></head>`, r.URL.Host, strings.TrimSuffix(r.URL.Path, "/jobs"))
		default:
			if !strings.HasSuffix(r.URL.RawQuery, "siteNumber=CX_5001,limit=100,offset=0") {
				t.Errorf("unscoped read %s", r.URL)
				return nil, find.ErrFeed
			}
			reads.Add(1)
			body = `{"items":[{"TotalJobsCount":1,"Offset":0,"SiteNumber":"CX_5001","requisitionList":[{"Id":"71","Title":"Process Engineer","LegalEmployer":"Test India","PrimaryLocation":"Mumbai"}]}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	f := core.Filter{Boards: []core.Board{b}, OnlyBoards: true, Role: `title:"Process Engineer"`, Cadence: "manual", Work: "any", Contract: "any", Currency: "EUR"}
	r, err := a.Search(ctx, SearchInput{Request: uuid.NewString(), Criteria: f})
	require(t, err)
	if run := waitFor(t, a, r.Run); run.Status != "done" || run.Found != 1 {
		t.Fatal(run)
	}
	require(t, a.fetch(ctx, r.Run, 0))
	if reads.Load() != 1 {
		t.Fatal("duplicate site read", reads.Load())
	}
	w, err := a.Workspace(ctx, Selection{View: "discover", Search: r.ID})
	require(t, err)
	if w.Total != 1 || len(w.Boards) != 1 || w.Boards[0].Board.Slug != target.Slug || !w.Boards[0].Complete || !w.Boards[0].Current || w.Boards[0].Verified == "" {
		t.Fatal(w.Boards, w.Total)
	}
	check(src, 1)
	check(dest, 1)
	d, err := a.Details(ctx, Open{ID: wrong.ID})
	require(t, err)
	if d.Closed || !d.Unlisted {
		t.Fatal("unconfirmed site presented as live or withdrawn")
	}
	var via string
	require(t, a.Pool.QueryRow(ctx, "SELECT via FROM portfolio_boards WHERE company=$1 AND source=$2", site, dest).Scan(&via))
	active, err := q.BoardRecord(ctx, dest)
	require(t, err)
	if via != "website" || active.Name != b.Name || active.Origin != "selected" || !active.Discovered.Valid || !active.Verified.Valid {
		t.Fatal(via, active)
	}
	alias, err := q.BoardRecord(ctx, src)
	require(t, err)
	if alias.AliasOf.String != dest || alias.Lease != "" || alias.Verified.Valid {
		t.Fatal(alias)
	}
	if _, err = q.ClaimBoard(ctx, db.ClaimBoardParams{Target: src, Lease: "another"}); err == nil {
		t.Fatal("alias scheduled")
	}
}

func TestOracleSiteLeaseAndPause(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	q := db.New(a.Pool)
	tenant := uuid.NewString() + ".fa.us2."
	b := core.Board{Provider: "oracle", Slug: tenant + "world"}
	target := core.Board{Provider: "oracle", Slug: tenant + "CX", Name: "Original"}
	src, dest := "oracle:"+b.Slug, "oracle:"+target.Slug
	_, err := addBoards(ctx, q, []core.Board{b, target}, "selected")
	require(t, err)
	_, err = a.Pool.Exec(ctx, `UPDATE crawl_boards SET next_offset=100,checked=now(),verified=now(),retry_after=now()+interval '1 hour',failures=1 WHERE source=$1`, dest)
	require(t, err)
	row, err := q.ClaimBoard(ctx, db.ClaimBoardParams{Target: src, Lease: "current"})
	require(t, err)
	stale := row
	stale.Lease = "stale"
	if !errors.Is(a.adoptOracleSite(ctx, stale, target.Slug, ""), conflict) {
		t.Fatal("stale lease linked a board")
	}
	if !errors.Is(a.adoptOracleSite(ctx, row, "other.fa.us2.CX", ""), find.ErrFeed) {
		t.Fatal("cross-tenant change")
	}
	require(t, a.adoptOracleSite(ctx, row, target.Slug, ""))
	got, err := q.BoardRecord(ctx, dest)
	require(t, err)
	if !got.RetryAfter.Valid || got.NextOffset != 100 || got.Name != "Original" || got.Failures != 1 || got.Lease != "" {
		t.Fatal(got)
	}
	again, n, err := registerBoards(ctx, q, []core.Board{b, target}, "discovery")
	require(t, err)
	if n != 0 || len(again) != 2 || again[0].Slug != target.Slug || again[1].Slug != target.Slug {
		t.Fatal(again, n)
	}
}
