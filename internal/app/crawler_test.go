package app

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

// Exercise both hops independently. Search results can at most register
// a provider and tenant. Only a provider response has listing authority.
func TestDiscoveryToCatalog(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	token := uuid.NewString()
	source := "greenhouse:" + token
	q := db.New(a.Pool)
	phase, queries, feeds := 0, 0, 0
	a.Find.Searx = "https://search.example.org/search"
	client := &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		var raw string
		status := 200
		switch r.URL.Host {
		case "search.example.org":
			queries++
			raw = fmt.Sprintf(`{"results":[
  {"title":"Quotation Engineer","url":"https://grokipedia.com/page/Quotation"},
  {"title":"Open positions","url":"https://careers.example.org/jobs"},
  {"title":"A bogus job","url":"https://job-boards.greenhouse.io/%[1]s/jobs/1","content":"Bogus search result"},
  {"title":"FAQ","url":"https://boards.greenhouse.io/%[1]s"}]}`, token)
		case "boards-api.greenhouse.io":
			if r.URL.Path != "/v1/boards/"+token+"/jobs" {
				t.Errorf("unexpected board access %s", r.URL)
				return nil, find.ErrURL
			}
			feeds++
			raw = fmt.Sprintf(`{"meta":{"total":3},"jobs":[
   {"id":22,"absolute_url":"https://example.org/%[1]s/first","company_name":"Testing %[1]s","title":"Lead Quotation Engineer","location":{"name":"Visp, CH"}},
   {"id":23,"absolute_url":"https://example.org/%[1]s/second","company_name":"Testing %[1]s","title":"Quotation Engineer","location":{"name":"Prague, CZ"},"content":"Clients in Switzerland"},
   {"id":24,"absolute_url":"https://example.org/%[1]s/third","company_name":"Testing %[1]s","title":"Quotation Sales Engineer","location":{"name":"Suisse"}}]}`, token)
			switch phase {
			case 1:
				raw = strings.Replace(raw, "Lead Quotation Engineer", "Quotation Engineer II", 1)
			case 2:
				status = 503
				raw = "not a listing"
			case 3:
				raw = `{"meta":{"total":0},"jobs":[]}`
			}
		default:
			t.Errorf("unexpected origin %s", r.URL)
			return nil, find.ErrURL
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})}
	a.Find.Search = client
	a.Find.Public = client
	exec := func(sql string, args ...any) { t.Helper(); _, err := a.Pool.Exec(ctx, sql, args...); require(t, err) }
	// This test uses the real shared scheduler with a one-tenant stub.
	// Other tests may already have registered tenants in the disposable DB.
	exec("UPDATE crawl_boards SET due='infinity' WHERE due <= now()+interval '2 minutes'")
	exec("UPDATE crawl_control SET next_discovery=now()")
	require(t, a.discoverBoards(ctx, q))
	cat := func(state string) Catalog {
		t.Helper()
		c, e := a.Catalog(ctx, CatalogQuery{Provider: "greenhouse", Term: token, State: state})
		require(t, e)
		return c
	}
	if c := cat("pending"); c.Total != 1 || c.LastAdded != 1 || c.LastHits != 1 || c.Boards[0].Verified != "" || c.Boards[0].Origin != "discovery" || feeds != 0 {
		t.Fatal(c, feeds)
	}
	if c := cat("active"); c.Total != 0 {
		t.Fatal("unverified board was active", c.Total)
	}
	if n, e := a.syncCatalog(ctx, db.CrawlKindCatalog); e != nil || n != 1 || queries != 1 || feeds != 1 {
		t.Fatal(n, e, queries, feeds)
	}
	if c := cat("active"); c.Total != 1 || !c.Boards[0].Complete || c.Boards[0].Name != "Testing "+token || c.Boards[0].Cached != 3 || c.Boards[0].Observed != 3 || c.Boards[0].Added != 3 || c.Boards[0].Verified == "" {
		t.Fatal(c)
	}
	if n, e := a.syncCatalog(ctx, db.CrawlKindCatalog); e != nil || n != 0 || queries != 1 || feeds != 1 {
		t.Fatal("premature second read", n, e)
	}
	exec("UPDATE crawl_control SET next_discovery=now()")
	require(t, a.discoverBoards(ctx, q))
	if c := cat("discovered"); c.Total != 1 || c.LastAdded != 0 || c.LastHits != 1 {
		t.Fatal("rediscovery was not idempotent", c)
	}
	d, e := a.Suggest(ctx, find.DirectoryQuery{Term: token})
	require(t, e)
	if len(d.Employers) != 1 || d.Employers[0].Board.Slug != token {
		t.Fatal(d)
	}
	f := core.Filter{Role: `“Quotation engineer” company:"` + token + `"`, TitleOnly: true, StrictLocation: true, Location: "Switzerland", Work: "any", Contract: "any", Cadence: "manual", Currency: "CHF"}
	r, e := a.Search(ctx, SearchInput{Request: uuid.NewString(), Criteria: f})
	require(t, e)
	if run := waitFor(t, a, r.Run); run.Status != "done" || run.Found != 1 || queries != 2 || feeds != 1 {
		t.Fatal(run, queries, feeds)
	}
	sel := Selection{Search: r.ID, View: "discover"}
	w, e := a.Workspace(ctx, sel)
	require(t, e)
	if w.Total != 1 || w.Jobs[0].Source != source || w.Jobs[0].Job.Title != "Lead Quotation Engineer" || w.Jobs[0].Job.Description != "" {
		t.Fatal(w.Jobs)
	}
	id := w.Jobs[0].ID
	// A native alias can disappear while the primary record is still live.
	exec(`INSERT INTO postings(source,native_id,opening,url,last_seen)
            SELECT source,'retired-native-id',opening,url,last_seen FROM postings
            WHERE source=$1 AND opening=$2`, source, id)
	advance := func(next int) db.Opening {
		t.Helper()
		phase = next
		exec("UPDATE crawl_boards SET due=now() WHERE source=$1", source)
		rec, e := q.ClaimBoard(ctx, db.ClaimBoardParams{Target: source, Lease: uuid.NewString()})
		require(t, e)
		if _, e = q.ClaimBoard(ctx, db.ClaimBoardParams{Target: source, Lease: uuid.NewString()}); !errors.Is(e, pgx.ErrNoRows) {
			t.Fatal("concurrent claim", e)
		}
		require(t, a.readBoard(ctx, rec, ""))
		o, e := q.Opening(ctx, id)
		require(t, e)
		return o
	}
	if o := advance(1); o.Rev != 2 || o.Listing.Title != "Quotation Engineer II" || o.Closed || o.Unlisted {
		t.Fatal(o)
	}
	if o := advance(2); o.Closed || o.Unlisted || cat("failing").Total != 1 {
		t.Fatal(o)
	}
	w, e = a.Workspace(ctx, sel)
	require(t, e)
	if w.Total != 1 || !w.Jobs[0].Unconfirmed {
		t.Fatal("outage lost availability warning", w.Total)
	}
	if o := advance(3); o.Closed || !o.Unlisted {
		t.Fatal("first complete omission should only hide the role", o)
	}
	w, e = a.Workspace(ctx, sel)
	require(t, e)
	if w.Total != 0 || cat("active").Boards[0].Cached != 0 {
		t.Fatal("missing listing remained in discovery")
	}
	if o := advance(2); o.Closed || !o.Unlisted {
		t.Fatal("outage changed a pending omission", o)
	}
	if o := advance(1); o.Closed || o.Unlisted || o.ID != id || o.Rev != 2 {
		t.Fatal("returning after one omission lost listing or changed revision", o)
	}
	if o := advance(3); o.Closed || !o.Unlisted {
		t.Fatal("reappearance did not reset the omission count", o)
	}
	if o := advance(3); !o.Closed {
		t.Fatal("missing job still active")
	}
	if c := cat("active"); c.Total != 1 || c.Boards[0].Cached != 0 {
		t.Fatal("closed listings in catalog", c)
	}
	if o := advance(0); o.Closed || o.Unlisted || o.ID != id || o.Rev != 4 {
		t.Fatal("returning posting lost identity", o)
	}
	exec("UPDATE openings SET last_seen=now()-interval '15 days' WHERE id=$1", id)
	w, e = a.Workspace(ctx, sel)
	require(t, e)
	if w.Total != 0 {
		t.Fatal("stale posting in saved results")
	}
	if _, e = q.Opening(ctx, id); e != nil {
		t.Fatal("lost history", e)
	}
}

func TestReviewCachedTitles(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	exec := func(s string, args ...any) { t.Helper(); _, err := tx.Exec(ctx, s, args...); require(t, err) }
	exec(`UPDATE crawl_control SET title_rules='old rules',title_cursor=null;
     UPDATE openings SET closed=true WHERE quality=3 AND NOT closed;
     INSERT INTO openings(id,source,quality,title_terms,listing) VALUES
      ('r1','greenhouse:example',3,'resume bank','{"title":"Résumé bank"}'),
      ('r2','workday:example.wd1.Jobs',3,'process engineer','{"title":"Process Engineer"}'),
      ('r3','greenhouse:example',3,'future open positions','{"title":"Future open positions"}'),
      ('r4','manual',2,'resume bank','{"title":"Résumé bank"}'),
      ('r5','greenhouse:example',3,'analyst evergreen','{"title":"Analyst (Evergreen)"}'),
      ('r6','greenhouse:example',3,'pipeline engineer','{"title":"Pipeline Engineer"}');
     INSERT INTO revisions(opening,rev,listing) SELECT id,rev,listing FROM openings WHERE id IN ('r1','r2','r3','r4','r5','r6')`)
	// An incomplete projection must never mark a title sweep finished.
	exec("UPDATE catalog_build SET ready=false")
	require(t, reviewTitles(ctx, q, 2))
	var waiting bool
	require(t, tx.QueryRow(ctx, "SELECT title_rules='old rules' AND title_cursor IS NULL FROM crawl_control").Scan(&waiting))
	if !waiting {
		t.Fatal("advanced the checkpoint over an incomplete card index")
	}
	// Model a corrected provider title between the card and full document
	// reads. The stale candidate must not close the new Process Engineer.
	exec("UPDATE catalog_build SET ready=true; UPDATE catalog_cards SET title='Opportunities',title_terms='opportunities' WHERE id='r2'")
	for i, after := range []string{"r2", "r5", "", ""} {
		require(t, reviewTitles(ctx, q, 2))
		var cursor, rules string
		var count int
		require(t, tx.QueryRow(ctx, `SELECT coalesce(title_cursor,''),title_rules,
          (SELECT count(*) FROM revisions WHERE opening IN ('r1','r3','r5') AND rev=2)
          FROM crawl_control`).Scan(&cursor, &rules, &count))
		if cursor != after || count != []int{1, 3, 3, 3}[i] || rules != find.TitleRules() {
			t.Fatal(i, cursor, rules, count)
		}
	}
	for id, closed := range map[string]bool{"r1": true, "r2": false, "r3": true, "r4": false, "r5": true, "r6": false} {
		row, e := q.Opening(ctx, id)
		require(t, e)
		if row.Closed != closed || row.Listing.Title == "" {
			t.Fatal(id, row)
		}
	}
	// A provider updated this listing between the review read and write.
	exec("UPDATE openings SET rev=2 WHERE id='r2'")
	n, e := q.RetireForms(ctx, db.RetireFormsParams{Ids: []string{"r2"}, Revs: []int32{1}})
	require(t, e)
	if n != 0 {
		t.Fatal("closed a newer revision")
	}
}

func TestCatalogProgressUnderLoad(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, e := a.Pool.Begin(ctx)
	require(t, e)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	exec := func(sql string, args ...any) { t.Helper(); _, err := tx.Exec(ctx, sql, args...); require(t, err) }
	// Preserve the provider rotation through one transient outage. The
	// third slot advances if the retry failed too.
	exec(`UPDATE crawl_control SET sequence_no=0,last_report=''`)
	for i, seq := range []int64{1, 1, 2, 3} {
		exec(`UPDATE crawl_control SET next_discovery=now()`)
		next, err := q.DiscoverySlot(ctx)
		require(t, err)
		if next != seq {
			t.Fatal(i, next)
		}
		var update db.RecordDiscoveryParams
		if i < 2 {
			update.LastReport = "Temporary outage"
		}
		require(t, q.RecordDiscovery(ctx, update))
		if _, err = q.DiscoverySlot(ctx); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal("unpaced query", err)
		}
	}
	exec(`UPDATE crawl_boards SET due='infinity',retry_after=null`)
	token := uuid.NewString()
	board := func(site string) core.Board { return core.Board{Provider: "workday", Slug: token + ".wd9." + site} }
	key := func(site string) string { return "workday:" + board(site).Slug }
	_, e = addBoards(ctx, q, []core.Board{board("catalog"), board("resume")}, "directory")
	require(t, e)
	_, e = addBoards(ctx, q, []core.Board{board("pages"), board("new")}, "discovery")
	require(t, e)
	exec(`UPDATE crawl_boards SET checked=now()-interval '2 hours',failures=1,retry_after=now()-interval '1 minute' WHERE source=$1`, key("catalog"))
	exec(`UPDATE crawl_boards SET verified=now(),checked=now(),next_offset=80, due=now()-interval '1 minute' WHERE source=$1`, key("pages"))
	exec(`UPDATE crawl_boards SET due=now()-interval '2 minutes' WHERE source=$1`, key("new"))
	// A paused employer in the directory gets its unread page when the
	// shard reopens, before a long queue of newly discovered tenants.
	exec(`UPDATE crawl_boards SET verified=now(),checked=now(),next_offset=20,retry_after=now()-interval '1 second',due=now()-interval '1 second' WHERE source=$1`, key("resume"))
	for _, want := range []string{"resume", "catalog", "new", "pages"} {
		b, e := q.ClaimBoard(ctx, db.ClaimBoardParams{Lane: db.NullCrawlKind{CrawlKind: db.CrawlKindWorkday, Valid: true}, Lease: uuid.NewString()})
		require(t, e)
		if b.Source != key(want) {
			t.Fatalf("expected %s, got %s", want, b.Source)
		}
	}
}

func TestBoardTokenAliases(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, e := a.Pool.Begin(ctx)
	require(t, e)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	company := "Museum" + uuid.NewString()
	board := core.Board{Provider: "ashby", Slug: company, Name: "Art Museum"}
	lower := core.Board{Provider: "ashby", Slug: strings.ToLower(company)}
	_, n, e := registerBoards(ctx, q, []core.Board{board}, "selected")
	require(t, e)
	if n != 1 {
		t.Fatal(n)
	}
	again, n, e := registerBoards(ctx, q, []core.Board{lower, board}, "discovery")
	require(t, e)
	if n != 0 || len(again) != 2 || again[0].Slug != company {
		t.Fatal("duplicate case alias", n, again)
	}
	rec, e := q.BoardRecord(ctx, "ashby:"+company)
	require(t, e)
	if rec.Origin != "selected" || rec.Name != "Art Museum" || !rec.Discovered.Valid {
		t.Fatal(rec)
	}
	if _, e = q.BoardRecord(ctx, "ashby:"+lower.Slug); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal("second crawl registered", e)
	}
	// Path-based tenant IDs can be case-sensitive.
	site := strings.ToLower(company) + ".wd4."
	_, n, e = registerBoards(ctx, q, []core.Board{
		{Provider: "workday", Slug: site + "Museum"},
		{Provider: "workday", Slug: site + "museum"},
	}, "discovery")
	require(t, e)
	if n != 2 {
		t.Fatal("merged distinct site paths")
	}
}

func TestWorkdaySharedCooldown(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, e := a.Pool.Begin(ctx)
	require(t, e)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	boards := []core.Board{
		{Provider: "workday", Slug: uuid.NewString() + ".wd3.Site"},
		{Provider: "workday", Slug: uuid.NewString() + ".wd3.Other"},
		{Provider: "workday", Slug: uuid.NewString() + ".wd2.Site"},
	}
	_, e = addBoards(ctx, q, boards, "discovery")
	require(t, e)
	claim := func(i int) (db.CrawlBoard, error) {
		return q.ClaimBoard(ctx, db.ClaimBoardParams{Target: "workday:" + boards[i].Slug, Lease: uuid.NewString()})
	}
	row, e := claim(0)
	require(t, e)
	retry := time.Now().UTC().Add(90 * time.Minute).Truncate(time.Second)
	_, e = q.FinishBoard(ctx, db.FinishBoardParams{Source: row.Source, Lease: row.Lease, RetryAfter: timestamp(retry)})
	require(t, e)
	row, e = q.BoardRecord(ctx, row.Source)
	require(t, e)
	if !row.Due.Time.Equal(retry) {
		t.Fatalf("first page retry due %s, expected %s", row.Due.Time, retry)
	}
	if _, e = claim(1); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal("same shard should wait", e)
	}
	waiting, e := q.BoardWait(ctx, "workday:"+boards[1].Slug)
	require(t, e)
	rows, e := q.BrowseBoards(ctx, db.BrowseBoardsParams{Term: boards[1].Slug})
	require(t, e)
	if waiting.Busy || !waiting.RetryAfter.Time.Equal(retry) || len(rows) != 1 || !rows[0].RetryAfter.Time.Equal(retry) {
		t.Fatal("shared cooldown missing from manual or catalog status", waiting, rows)
	}
	other, e := claim(2)
	require(t, e)
	_, e = q.FinishBoard(ctx, db.FinishBoardParams{Source: other.Source, Lease: other.Lease, Success: true, NextOffset: 80})
	require(t, e)
	row, e = q.BoardRecord(ctx, other.Source)
	require(t, e)
	if row.Due.Time.Sub(row.Checked.Time) != 15*time.Minute {
		t.Fatal("wrong continuation delay", row.Due)
	}
}

func TestSharedIndexOutage(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	q := db.New(a.Pool)
	token := uuid.NewString()
	one := core.Board{Provider: "gem", Slug: token}
	two := core.Board{Provider: "gem", Slug: token + "other"}
	_, e := addBoards(ctx, q, []core.Board{one, two}, "discovery")
	require(t, e)
	source := "gem:" + token
	defer func() { _, _ = a.Pool.Exec(ctx, "UPDATE crawl_boards SET retry_after=null WHERE source=$1", source) }()
	a.Find.Public = &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("unavailable"))}, nil
	})}
	claim := func(target string) (db.CrawlBoard, error) {
		return q.ClaimBoard(ctx, db.ClaimBoardParams{Target: target, Lease: uuid.NewString()})
	}
	row, e := claim(source)
	require(t, e)
	require(t, a.readBoard(ctx, row, ""))
	if _, e = claim("gem:" + two.Slug); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal("tried next tenant during outage", e)
	}
	paused, e := a.Catalog(ctx, CatalogQuery{Term: two.Slug})
	require(t, e)
	if len(paused.Boards) != 1 || paused.Boards[0].Checked != "" || paused.Boards[0].RetryAfter == "" || strings.Contains(paused.Boards[0].Report, pausePrefix) {
		t.Fatal("missing pause", paused.Boards)
	}
	wait, e := q.BoardWait(ctx, "gem:"+two.Slug)
	require(t, e)
	if wait.RetryAfter.Time.Before(time.Now().Add(14*time.Minute)) || paused.Boards[0].Due != instant(wait.RetryAfter) {
		t.Fatal("wrong pause", wait)
	}
	_, e = a.Pool.Exec(ctx, "UPDATE crawl_boards SET retry_after=now()-interval '1 second' WHERE source=$1", source)
	require(t, e)
	next, e := claim("gem:" + two.Slug)
	require(t, e)
	_, e = q.FinishBoard(ctx, db.FinishBoardParams{Source: next.Source, Lease: next.Lease, Complete: true, Success: true})
	require(t, e)
}

func TestRegistryLeaseAndCooldown(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	q := db.New(a.Pool)
	b := core.Board{Provider: "lever", Slug: uuid.NewString()}
	source := b.Provider + ":" + b.Slug
	_, e := addBoards(ctx, q, []core.Board{b, b}, "directory")
	require(t, e)
	claim := func() (db.CrawlBoard, error) {
		return q.ClaimBoard(ctx, db.ClaimBoardParams{Target: source, Lease: uuid.NewString()})
	}
	rec, e := claim()
	require(t, e)
	// Abandon an old lease and reacquire. The old read must roll back even
	// when it finishes with a valid posting and the same provider ID.
	_, e = a.Pool.Exec(ctx, "UPDATE crawl_boards SET lease_until=now() WHERE source=$1", source)
	require(t, e)
	newer, e := claim()
	require(t, e)
	a.Find.Public = &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		body := fmt.Sprintf(`[{"text":"Applicant","id":"a","hostedUrl":"https://jobs.lever.co/%s/a"}]`, b.Slug)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	if e = a.readBoard(ctx, rec, ""); !errors.Is(e, conflict) {
		t.Fatal("expired lease wrote data", e)
	}
	var n int
	require(t, a.Pool.QueryRow(ctx, "SELECT count(*) FROM openings WHERE source=$1", source).Scan(&n))
	if n != 0 {
		t.Fatal("batch survived lost lease")
	}
	_, e = q.FinishBoard(ctx, db.FinishBoardParams{Source: source, Lease: newer.Lease, RetryAfter: timestamp(time.Now().Add(time.Hour))})
	require(t, e)
	defer func() { _, _ = a.Pool.Exec(ctx, "UPDATE crawl_boards SET retry_after=null WHERE source=$1", source) }()
	if _, e = addBoards(ctx, q, []core.Board{b}, "discovery"); e != nil {
		t.Fatal(e)
	}
	if _, e = claim(); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal("discovery bypassed cooldown", e)
	}
}

func TestPlatsbankenToATS(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	token := uuid.NewString()
	q := db.New(a.Pool)
	exec := func(sql string, args ...any) { t.Helper(); _, err := a.Pool.Exec(ctx, sql, args...); require(t, err) }
	b := core.Board{Provider: "greenhouse", Slug: token, Name: "Workshop"}
	_, _, err := registerBoards(ctx, q, []core.Board{b}, "selected")
	require(t, err)
	exec(`UPDATE crawl_control SET platsbanken_due=now(),platsbanken_offset=100,platsbanken_before='2026-03-26T14:15:16'`)
	calls := 0
	a.Find.Public.Transport = feed(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "jobsearch.api.jobtechdev.se" || r.URL.Query().Get("offset") != "100" || r.URL.Query().Get("published-before") != "2026-03-26T14:15:16" {
			t.Fatalf("unexpected read or cursor lost %s", r.URL)
		}
		if calls == 1 {
			return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"7200"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		raw := fmt.Sprintf(`{"hits":[
  {"publication_date":"2026-03-26T14:15:16","application_details":{"url":"https://job-boards.greenhouse.io/%[1]s/jobs/1"},"headline":"Never a job"},
  {"publication_date":"2026-03-26T14:15:15","application_details":{"url":"https://jobs.lever.co/%[2]s/123/apply"}}
  ]}`, strings.ToUpper(token), token)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})
	require(t, a.discoverPlatsbanken(ctx, q))
	require(t, a.discoverPlatsbanken(ctx, q))
	var paused bool
	require(t, a.Pool.QueryRow(ctx, `SELECT platsbanken_failed AND platsbanken_due>now()+interval '119 minutes' FROM crawl_control`).Scan(&paused))
	if !paused || calls != 1 {
		t.Fatal("cooldown lost", calls)
	}
	exec("UPDATE crawl_control SET platsbanken_due=now()")
	require(t, a.discoverPlatsbanken(ctx, q))
	got, err := a.Catalog(ctx, CatalogQuery{State: "platsbanken", Term: token})
	require(t, err)
	if got.Total != 2 || got.PlatsbankenFailed || got.PlatsbankenChecked == "" || calls != 2 {
		t.Fatal(got)
	}
	for _, item := range got.Boards {
		if item.Verified != "" || item.Platsbanken == "" || item.Cached != 0 || item.Board.Slug != token || item.Board.Provider == "greenhouse" && (item.Origin != "selected" || item.Board.Name != "Workshop") {
			t.Fatal(item)
		}
	}
	var reset bool
	require(t, a.Pool.QueryRow(ctx, `SELECT platsbanken_offset=0 AND platsbanken_before='' AND platsbanken_due>now()+interval '5 hours' FROM crawl_control`).Scan(&reset))
	if !reset {
		t.Fatal("end of feed did not reset the cursor")
	}
	exec("UPDATE crawl_boards SET due=now()+interval '1 day' WHERE slug=$1", token)
	for _, link := range []string{"https://europa.eu/eures/portal/jv-se/search", "https://europa.eu/other/../eures/api/", "https://eures.europa.eu/"} {
		if _, err = a.Preview(ctx, Link{URL: link}); err == nil || !strings.Contains(err.Error(), "EURES") {
			t.Fatal(err)
		}
		if _, err = a.Import(ctx, ImportInput{Job: core.Listing{URL: link, Title: "A", Company: "B"}}); err == nil || !strings.Contains(err.Error(), "EURES") {
			t.Fatal(err)
		}
	}
}

func TestRetryFailedBoard(t *testing.T) {
	a := testApp(t)
	// Reuse the database without enabling scheduled crawls in this test.
	operator := &App{Pool: a.Pool, Crawl: true}
	ctx := t.Context()
	q := db.New(a.Pool)
	exec := func(sql string, args ...any) { t.Helper(); _, err := a.Pool.Exec(ctx, sql, args...); require(t, err) }
	token := uuid.NewString()
	board := core.Board{Provider: "workday", Slug: token + ".wd9.Careers"}
	sibling := core.Board{Provider: "workday", Slug: uuid.NewString() + ".wd9.Site"}
	source, other := "workday:"+board.Slug, "workday:"+sibling.Slug
	_, err := addBoards(ctx, q, []core.Board{board, sibling}, "discovery")
	require(t, err)
	defer func() { _, _ = a.Pool.Exec(ctx, "DELETE FROM crawl_boards WHERE source IN ($1,$2)", source, other) }()
	status := func() CatalogBoard {
		t.Helper()
		c, err := operator.Catalog(ctx, CatalogQuery{State: "failing", Term: token})
		require(t, err)
		if c.Total != 1 || len(c.Boards) != 1 {
			t.Fatal("missing failed board", c.Total)
		}
		return c.Boards[0]
	}
	refused := func(app *App, req BoardRetry) {
		t.Helper()
		if _, e := app.RetryBoard(ctx, req); e == nil {
			t.Fatal("unexpected retry", req)
		}
	}
	exec(`UPDATE crawl_boards SET checked=now()-interval '2 minutes',verified=now()-interval '3 days',failures=1,
      due=now()+interval '1 day',next_offset=2,scan_ids=ARRAY['a','b'],scan_total=42,report='Provider unavailable.' WHERE source=$1`, source)
	record, err := q.BoardRecord(ctx, source)
	require(t, err)
	first := status()
	if first.Retry == nil || first.Retry.Source != source || first.Inspected != 2 || first.Inventory != 42 || first.RetryQueued || first.Continuing {
		t.Fatal(first)
	}
	request := *first.Retry
	refused(a, request)
	refused(operator, BoardRetry{Source: "https://private.example", Checked: request.Checked})
	refused(operator, BoardRetry{Source: source, Checked: "tomorrow"})
	refused(operator, BoardRetry{Source: source, Checked: record.Checked.Time.Add(-time.Microsecond).UTC().Format(time.RFC3339Nano)})
	exec("UPDATE crawl_boards SET lease_until=now()+interval '1 minute' WHERE source=$1", source)
	refused(operator, request)
	if r := status(); r.Retry != nil || !r.Reading {
		t.Fatal(r)
	}
	exec("UPDATE crawl_boards SET lease_until='-infinity' WHERE source=$1", source)
	pause := func() { exec("UPDATE crawl_boards SET retry_after=now()+interval '1 hour' WHERE source=$1", other) }
	release := func() { exec("UPDATE crawl_boards SET retry_after=null WHERE source=$1", other) }
	pause()
	refused(operator, request)
	if r := status(); r.Retry != nil || r.RetryAfter == "" {
		t.Fatal(r)
	}
	release()
	// Two browser tabs must not produce two jobs or reset the delay.
	type answer struct {
		result QueuedCheck
		err    error
	}
	attempts := make(chan answer, 2)
	for range 2 {
		go func() { v, e := operator.RetryBoard(ctx, request); attempts <- answer{v, e} }()
	}
	var queued int
	for range 2 {
		reply := <-attempts
		if reply.err == nil {
			queued++
			if reply.result.Due != instant(timestamp(record.Checked.Time.Add(15*time.Minute))) {
				t.Fatal(reply)
			}
		} else if p, ok := reply.err.(*Problem); !ok || p.Status != 409 {
			t.Fatal(reply.err)
		}
	}
	if r := status(); queued != 1 || !r.RetryQueued || r.Retry != nil || r.Reading {
		t.Fatal(queued, r)
	}
	// A later provider pause blocks even an already queued request. After
	// reopening it wins over a long backlog, through the ordinary lease.
	exec("UPDATE crawl_boards SET due=now() WHERE source=$1", source)
	exec("UPDATE crawl_boards SET origin='selected',due=now()-interval '2 days' WHERE source=$1", other)
	pause()
	if _, e := q.ClaimBoard(ctx, db.ClaimBoardParams{Target: source, Lease: uuid.NewString()}); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal(e)
	}
	release()
	claim, e := q.ClaimBoard(ctx, db.ClaimBoardParams{Lane: db.NullCrawlKind{CrawlKind: db.CrawlKindWorkday, Valid: true}, Lease: uuid.NewString()})
	require(t, e)
	if claim.Source != source || !claim.RetryRequested || len(claim.ScanIds) != 2 || claim.NextOffset != 2 || claim.Failures != 1 {
		t.Fatal(claim)
	}
	_, e = q.FinishBoard(ctx, db.FinishBoardParams{Source: source, Lease: claim.Lease, Complete: true, Success: true})
	require(t, e)
	refused(operator, request)
	done, e := q.BoardRecord(ctx, source)
	require(t, e)
	if done.RetryRequested || done.Failures != 0 || !done.Complete {
		t.Fatal(done)
	}
	refused(operator, BoardRetry{Source: source, Checked: done.Checked.Time.UTC().Format(time.RFC3339Nano)})
}

// Two old Greenhouse boards cannot monopolize both workers. The other
// host must start while Greenhouse is still reading, even if its own
// board is lower priority. A storage pause stops both after this pair.
func TestIndependentShortFeeds(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	token := uuid.NewString()
	_, err := a.Pool.Exec(ctx, "UPDATE crawl_boards SET due='infinity' WHERE due<=now()+interval '2 minutes'")
	require(t, err)
	_, err = a.Pool.Exec(ctx, `INSERT INTO crawl_boards(source,provider,slug,origin,due) VALUES
	 ('greenhouse:'||$1,'greenhouse',$1,'selected',now()-interval '2 days'),
	 ('greenhouse:'||$1||'b','greenhouse',$1||'b','selected',now()-interval '1 day'),
	 ('lever:'||$1,'lever',$1,'directory',now())`, token)
	require(t, err)
	defer func() { _, _ = a.Pool.Exec(ctx, `DELETE FROM crawl_boards WHERE slug=$1 OR slug=$1||'b'`, token) }()
	gh, lever := make(chan struct{}, 1), make(chan struct{}, 1)
	a.Find.Public = &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		var raw string
		var arrived, peer chan struct{}
		switch r.URL.Host {
		case "boards-api.greenhouse.io":
			if r.URL.Path != "/v1/boards/"+token+"/jobs" {
				t.Errorf("out of order or concurrent Greenhouse read %s", r.URL)
				return nil, find.ErrURL
			}
			raw, arrived, peer = `{"meta":{"total":0},"jobs":[]}`, gh, lever
		case "api.lever.co":
			raw, arrived, peer = "[]", lever, gh
		default:
			t.Errorf("unexpected origin %s", r.URL)
			return nil, find.ErrURL
		}
		arrived <- struct{}{}
		select {
		case <-peer:
		case <-time.After(8 * time.Second):
			t.Error("independent feed was blocked by", r.URL.Host)
		}
		a.resumeCrawl.Store(time.Now().Add(time.Minute).UnixMilli())
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})}
	if n, e := a.syncCatalog(ctx, db.CrawlKindCatalog); e != nil || n != 2 {
		t.Fatal(n, e)
	}
	var complete int
	require(t, a.Pool.QueryRow(ctx, `SELECT count(*) FROM crawl_boards WHERE slug=$1 AND complete`, token).Scan(&complete))
	if complete != 2 {
		t.Fatal("complete boards", complete)
	}
}

func TestPrioritizeFirstCheck(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	q := db.New(a.Pool)
	operator := &App{Pool: a.Pool, Crawl: true}
	exec := func(s string, args ...any) { t.Helper(); _, err := a.Pool.Exec(ctx, s, args...); require(t, err) }
	token := uuid.NewString()
	board := core.Board{Provider: "workday", Slug: token + ".wd9.Careers"}
	sibling := core.Board{Provider: "workday", Slug: uuid.NewString() + ".wd9.Site"}
	source, other := "workday:"+board.Slug, "workday:"+sibling.Slug
	_, err := addBoards(ctx, q, []core.Board{board, sibling}, "discovery")
	require(t, err)
	defer func() { _, _ = a.Pool.Exec(ctx, "DELETE FROM crawl_boards WHERE source IN ($1,$2)", source, other) }()
	status := func() CatalogBoard {
		t.Helper()
		c, err := operator.Catalog(ctx, CatalogQuery{State: "pending", Term: token})
		require(t, err)
		if len(c.Boards) != 1 {
			t.Fatal(c.Total)
		}
		return c.Boards[0]
	}
	request := FirstCheck{Source: source}
	reject := func(op *App, r FirstCheck) {
		t.Helper()
		if _, err := op.PrioritizeBoard(ctx, r); err == nil {
			t.Fatal("prioritized ineligible board", r)
		}
	}
	if s := status(); s.FirstCheck == nil || *s.FirstCheck != request || s.Retry != nil || s.RetryQueued {
		t.Fatal(s)
	}
	reject(a, request)
	reject(operator, FirstCheck{Source: "https://invalid.example"})
	exec("UPDATE crawl_boards SET lease_until=now()+interval '10 minutes' WHERE source=$1", source)
	reject(operator, request)
	if s := status(); s.FirstCheck != nil || !s.Reading {
		t.Fatal(s)
	}
	exec("UPDATE crawl_boards SET lease_until='-infinity',due=now()+interval '1 hour' WHERE source=$1", source)
	pause := func() { exec("UPDATE crawl_boards SET retry_after=now()+interval '10 minutes' WHERE source=$1", other) }
	resume := func() { exec("UPDATE crawl_boards SET retry_after=NULL WHERE source=$1", other) }
	pause()
	reject(operator, request)
	if s := status(); s.FirstCheck != nil || s.RetryAfter == "" {
		t.Fatal(s)
	}
	resume()
	// Queue priority is independent of permission to contact this host.
	before, err := q.BoardRecord(ctx, source)
	require(t, err)
	answers := make(chan error, 2)
	for range 2 {
		go func() { _, err := operator.PrioritizeBoard(ctx, request); answers <- err }()
	}
	if a, b := <-answers, <-answers; (a == nil) == (b == nil) {
		t.Fatal(a, b)
	}
	if s := status(); s.FirstCheck != nil || !s.RetryQueued || s.Due != instant(before.Due) || s.Checked != "" {
		t.Fatal(s)
	}
	reject(operator, request)
	exec("UPDATE crawl_boards SET due=now()-interval '1 minute' WHERE source=$1", source)
	exec("UPDATE crawl_boards SET due=now()-interval '1 day' WHERE source=$1", other)
	pause()
	if _, err := q.ClaimBoard(ctx, db.ClaimBoardParams{Target: source, Lease: uuid.NewString()}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal(err)
	}
	resume()
	claim, err := q.ClaimBoard(ctx, db.ClaimBoardParams{Lane: db.NullCrawlKind{CrawlKind: db.CrawlKindWorkday, Valid: true}, Lease: uuid.NewString()})
	require(t, err)
	if claim.Source != source || !claim.RetryRequested {
		t.Fatal(claim.Source)
	}
	_, err = q.FinishBoard(ctx, db.FinishBoardParams{Source: source, Lease: claim.Lease, Complete: true, Success: true})
	require(t, err)
	reject(operator, request)
	done, err := q.BoardRecord(ctx, source)
	require(t, err)
	if done.RetryRequested || !done.Checked.Valid {
		t.Fatal("first check did not clear priority")
	}
}
