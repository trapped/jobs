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

// Exercise the actual paginated reader, publication, detail lease, job
// snapshot and subsequent inventory confirmations together.
func TestDescriptionLifecycle(t *testing.T) {
	baseApp := testApp(t)
	a := &App{Pool: baseApp.Pool, Find: baseApp.Find, Crawl: true}
	q, ctx := db.New(a.Pool), t.Context()
	token := uuid.NewString()
	b := core.Board{Provider: "smartrecruiters", Slug: token}
	src, base := "smartrecruiters:"+token, "/v1/companies/"+token+"/postings"
	id := find.Identity(find.BoardURL(b) + "/123")
	_, err := addBoards(ctx, q, []core.Board{b}, "discovery")
	require(t, err)
	exec := func(sql string, args ...any) { t.Helper(); _, e := a.Pool.Exec(ctx, sql, args...); require(t, e) }
	exec("UPDATE description_reads SET due='infinity' WHERE due<=now()")
	exec("UPDATE crawl_boards SET retry_after=NULL WHERE provider='smartrecruiters'")
	defer exec("UPDATE crawl_boards SET retry_after=NULL WHERE source=$1", src)
	defer exec("DELETE FROM description_reads WHERE source=$1", src)
	title, body := "Process Engineer", "Design chemistry facilities. In Spain, the Base compensation range for this role is EUR 96,846 – EUR 121,058."
	status, calls, active := 200, 0, true
	a.Find.Public.Transport = feed(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.smartrecruiters.com" || r.Method != "GET" {
			t.Fatal(r.URL)
		}
		row := fmt.Sprintf(`{"id":"123","name":%q,"company":{"name":"Planta","identifier":%q},"location":{"city":"Spain"},"releasedDate":"2025-01-03"`, title, token)
		code := 200
		var reply string
		switch r.URL.Path {
		case base:
			reply = `{"totalFound":1,"offset":0,"content":[` + row + `}]}`
			if title == "" {
				reply = `{"totalFound":0,"offset":0,"content":[]}`
			}
		case base + "/123":
			calls++
			code = status
			reply = row + fmt.Sprintf(`,"active":%t,"visibility":"PUBLIC","postingUrl":%q,"jobAd":{"sections":{"jobDescription":{"text":%q}}}}`, active, find.BoardURL(b)+"/123-process-engineer", body)
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(reply))}, nil
	})
	opening := func() db.Opening { t.Helper(); o, e := q.Opening(ctx, id); require(t, e); return o }
	recrawl := func() db.Opening {
		t.Helper()
		row, e := q.ClaimBoard(ctx, db.ClaimBoardParams{Target: src, Lease: uuid.NewString()})
		require(t, e)
		require(t, a.readBoard(ctx, row, ""))
		return opening()
	}
	current := recrawl()
	if current.Rev != 1 || current.Listing.Description != "" {
		t.Fatal(current)
	}
	priority := func() bool {
		t.Helper()
		var p bool
		require(t, a.Pool.QueryRow(ctx, "SELECT priority FROM description_reads WHERE opening=$1", id).Scan(&p))
		return p
	}
	if priority() {
		t.Fatal("unmatched summary promoted")
	}
	run := func(role string, pinned bool) int32 {
		t.Helper()
		s, e := q.NewSearch(ctx, db.NewSearchParams{ID: uuid.NewString(), Pinned: pinned, Criteria: core.Filter{Role: role, Exact: true, OnlyBoards: true, Boards: []core.Board{b}, Cadence: "manual", Work: "any", Contract: "any", Currency: "EUR"}})
		require(t, e)
		r, e := q.StartRun(ctx, db.StartRunParams{ID: uuid.NewString(), SearchID: s.ID, SearchRev: s.Rev, RequestHash: uuid.NewString()})
		require(t, e)
		require(t, q.LinkRun(ctx, db.LinkRunParams{ID: s.ID, ActiveRun: r.ID}))
		require(t, a.evaluate(ctx, r.ID))
		r, e = q.Run(ctx, r.ID)
		require(t, e)
		return r.Found
	}
	if run("Engineer", false) != 1 || priority() || run("Engineer", true) != 1 || priority() || calls != 0 {
		t.Fatal("enrichment work should stay out of interactive searches")
	}
	require(t, a.prioritizeDescriptions(ctx))
	if !priority() || calls != 0 {
		t.Fatal("search must only prioritize saved matches")
	}
	claim := func() (string, db.ClaimDescriptionRow) {
		t.Helper()
		lease := uuid.NewString()
		task, e := q.ClaimDescription(ctx, db.ClaimDescriptionParams{Lease: lease, Workday: true})
		require(t, e)
		if task.Opening != id || task.Native != "123" {
			t.Fatal(task)
		}
		return lease, task
	}
	request := DescriptionRequest{ID: id, Rev: current.Rev}
	if _, err := baseApp.RequestDescription(ctx, request); err == nil {
		t.Fatal("disabled crawler")
	}
	if _, err := a.RequestDescription(ctx, DescriptionRequest{ID: id, Rev: current.Rev + 1}); err == nil {
		t.Fatal("accepted wrong revision")
	}
	check, err := a.Details(ctx, Open{ID: id})
	require(t, err)
	if state := check.DescriptionCheck; state == nil || !state.Queued || state.Requested || state.Failed {
		t.Fatal(state)
	}
	_, err = a.RequestDescription(ctx, request)
	require(t, err)
	if _, err := a.RequestDescription(ctx, request); err == nil {
		t.Fatal("replayed priority request")
	}
	check, err = a.Details(ctx, Open{ID: id})
	require(t, err)
	if state := check.DescriptionCheck; state == nil || !state.Requested || calls != 0 {
		t.Fatal("request must only change priority", state)
	}
	lease, task := claim()
	if _, e := q.ClaimBoard(ctx, db.ClaimBoardParams{Target: src, Lease: "concurrent"}); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal(e)
	}
	if _, e := q.ClaimDescription(ctx, db.ClaimDescriptionParams{Lease: "concurrent"}); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal(e)
	}
	require(t, a.readDescription(ctx, lease, task))
	enriched := opening()
	if enriched.Rev != 2 || enriched.Listing.Description != body || len(enriched.SummaryDigest) != 32 || !enriched.LastSeen.Time.Equal(current.LastSeen.Time) || calls != 1 {
		t.Fatal(enriched, calls)
	}
	details, e := a.Details(ctx, Open{ID: id})
	require(t, e)
	if details.DescriptionCheck != nil || details.Job.Pay.Low != 96846 || details.Job.Pay.High != 121058 || details.Job.Pay.Period != "unknown" || run("description:chemistry", true) != 1 {
		t.Fatal(details)
	}
	if o := recrawl(); o.Rev != 2 || o.Listing.Description != body || !o.LastSeen.Time.After(enriched.LastSeen.Time) {
		t.Fatal("summary erased detail", o)
	}
	renew := func() {
		t.Helper()
		exec("UPDATE description_reads SET due=now() WHERE opening=$1", id)
		l, row := claim()
		require(t, a.readDescription(ctx, l, row))
	}
	renew()
	if opening().Rev != 2 {
		t.Fatal("identical renewal created a revision")
	}
	body = "Improve vaccine purification systems and downstream production."
	renew()
	if o := opening(); o.Rev != 3 || o.Listing.Description != body || run("description:chemistry", false) != 0 {
		t.Fatal("body change did not replace search terms", o)
	}
	if recrawl().Rev != 3 {
		t.Fatal("repeated enrichment lost its original summary digest")
	}
	status = 429
	renew()
	if o := opening(); o.Rev != 3 || o.Listing.Description != body {
		t.Fatal("temporarily blocked body lost", o)
	}
	board, e := q.BoardRecord(ctx, src)
	require(t, e)
	if !board.RetryAfter.Valid || board.Failures != 0 || !board.Complete || board.Lease != "" {
		t.Fatal(board)
	}
	exec("UPDATE crawl_boards SET retry_after=NULL WHERE source=$1", src)
	status = 200
	if _, err := a.RequestDescription(ctx, DescriptionRequest{ID: id, Rev: opening().Rev}); err == nil {
		t.Fatal("requested description already present")
	}
	title = "Principal Engineer"
	if o := recrawl(); o.Rev != 4 || o.Listing.Description != "" || o.SummaryDigest != nil {
		t.Fatal("new listing inherited a stale description", o)
	}
	status = 429
	renew()
	_, err = a.RequestDescription(ctx, DescriptionRequest{ID: id, Rev: opening().Rev})
	require(t, err)
	check, err = a.Details(ctx, Open{ID: id})
	require(t, err)
	if state := check.DescriptionCheck; state == nil || !state.Failed || !state.Requested || state.Earliest == "" {
		t.Fatal("missing pause", state)
	}
	exec("UPDATE crawl_boards SET retry_after=NULL WHERE source=$1", src)
	if _, err := q.ClaimDescription(ctx, db.ClaimDescriptionParams{Lease: "paused"}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("request reset backoff", err)
	}
	exec("UPDATE description_reads SET due=now() WHERE opening=$1", id)
	status = 200
	lease, task = claim()
	// A newer page won a race while the first worker was waiting on HTTP.
	exec("UPDATE crawl_boards SET lease_until='-infinity' WHERE source=$1", src)
	title = "Senior Engineer"
	recrawl()
	title = "Principal Engineer"
	active = false
	require(t, a.readDescription(ctx, lease, task))
	active = true
	if o := opening(); o.Closed || o.Rev != 5 || o.Listing.Description != "" {
		t.Fatal("expired lease changed opening", o)
	}
	title = "Senior Engineer"
	renew()
	if o := opening(); o.Rev != 6 || o.Listing.Description != body {
		t.Fatal(o)
	}

	// An expired posting can still serve HTTP 200 with a full body.
	// An old revision cannot withdraw a newer observation.
	active = false
	exec("UPDATE description_reads SET due=now() WHERE opening=$1", id)
	lease, task = claim()
	task.Rev--
	require(t, a.readDescription(ctx, lease, task))
	if o := opening(); o.Closed || o.Rev != 6 {
		t.Fatal("stale revision withdrew job", o)
	}
	// Another live native reference can independently support the role.
	exec("INSERT INTO postings(source,native_id,opening,url) VALUES ($1,'234',$2,$3)", src, id, find.BoardURL(b)+"/234")
	renew()
	var missing int
	require(t, a.Pool.QueryRow(ctx, "SELECT missing FROM postings WHERE source=$1 AND native_id='123'", src).Scan(&missing))
	if o := opening(); o.Closed || o.Rev != 6 || missing != 2 {
		t.Fatal("lost alternate posting", o, missing)
	}
	exec("DELETE FROM postings WHERE source=$1 AND native_id='234'", src)
	current = recrawl()
	// Keep the snapshot and hide the role once the last ID is withdrawn.
	renew()
	if o := opening(); !o.Closed || o.Rev != current.Rev+1 || o.Listing.Description != body || !o.LastSeen.Time.Equal(current.LastSeen.Time) || run("Engineer", false) != 0 {
		t.Fatal("explicit withdrawal ignored", o)
	}
	var pending bool
	require(t, a.Pool.QueryRow(ctx, "SELECT EXISTS(SELECT FROM description_reads WHERE opening=$1)", id).Scan(&pending))
	if pending {
		t.Fatal("withdrawn posting still queued")
	}
	active = true
	if o := recrawl(); o.Closed || o.Unlisted || o.Listing.Description != "" || run("Engineer", false) != 1 {
		t.Fatal("fresh posting did not reopen", o)
	}
	title = ""
	if o := recrawl(); !o.Unlisted && !o.Closed {
		t.Fatal(o)
	}
	before := calls
	exec("UPDATE description_reads SET due=now() WHERE opening=$1", id)
	require(t, a.readDescriptions(ctx, q, time.Now().Add(time.Minute)))
	if calls != before {
		t.Fatal("inactive job reached provider")
	}
	var snapshots, queued int
	require(t, a.Pool.QueryRow(ctx, "SELECT count(*),(SELECT count(*) FROM description_reads WHERE opening=$1) FROM revisions WHERE opening=$1", id).Scan(&snapshots, &queued))
	if queued != 0 || snapshots != int(opening().Rev) {
		t.Fatal(snapshots, queued)
	}
}

func TestDescriptionScheduling(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	exec := func(sql string, args ...any) { t.Helper(); _, e := tx.Exec(ctx, sql, args...); require(t, e) }
	// Isolate from other scheduled fixtures. All changes here are rolled back.
	exec("UPDATE description_reads SET due='infinity'")
	exec("UPDATE searches SET pinned=false")
	exec("UPDATE crawl_boards SET retry_after=NULL WHERE provider='workday'")
	token := uuid.NewString()
	site := core.Board{Provider: "workday", Slug: token + ".wd75.Engineers"}
	peer := core.Board{Provider: "workday", Slug: token + ".wd75.Other"}
	source := "workday:" + site.Slug
	_, err = addBoards(ctx, q, []core.Board{site, peer}, "directory")
	require(t, err)
	exec("UPDATE crawl_boards SET verified=now(),checked=now()-interval '2 hours' WHERE source=$1", source)
	s, err := q.NewSearch(ctx, db.NewSearchParams{ID: uuid.NewString(), Pinned: true})
	require(t, err)
	nextRun := func() {
		t.Helper()
		r, e := q.StartRun(ctx, db.StartRunParams{ID: uuid.NewString(), SearchID: s.ID, SearchRev: s.Rev, RequestHash: uuid.NewString()})
		require(t, e)
		require(t, q.LinkRun(ctx, db.LinkRunParams{ID: s.ID, ActiveRun: r.ID}))
		_, e = q.FinishRun(ctx, db.FinishRunParams{ID: r.ID, Status: "partial", Found: 257})
		require(t, e)
	}
	var ads []find.Ad
	for i := range 257 {
		id := fmt.Sprintf("R%d", i)
		ads = append(ads, find.Ad{Native: id, Source: source, Quality: 3, Job: core.Listing{Title: "Engineer", URL: find.BoardURL(site) + "/job/Engineer_" + id}})
	}
	rows, err := storeAds(ctx, q, ads)
	require(t, err)
	var items []db.SaveMatchesParams
	for _, o := range rows {
		items = append(items, db.SaveMatchesParams{Opening: o.ID, OpeningRev: 1, SearchID: s.ID, SearchRev: s.Rev})
	}
	_, err = q.SaveMatches(ctx, items)
	require(t, err)
	nextRun()
	page := func(size int) []string {
		t.Helper()
		ids, e := q.SavedDescriptionPage(ctx)
		require(t, e)
		if len(ids) != size {
			t.Fatal("unexpected saved page size", len(ids), size)
		}
		return ids
	}
	first, last := page(256), page(1)
	page(0)
	nextRun()
	if page(256)[0] != first[0] {
		t.Fatal("did not restart at a new run")
	}
	// A new explicit request can precede the board's first post-upgrade
	// refresh. It should win the next slot after a shared pause.
	n, err := q.RequestDescription(ctx, db.RequestDescriptionParams{Opening: last[0], Rev: 1})
	require(t, err)
	if n != 1 {
		t.Fatal(n)
	}
	require(t, q.QueueDescriptions(ctx, db.QueueDescriptionsParams{Ids: first, Priority: true}))
	claim := func(wd bool) (db.ClaimDescriptionRow, error) {
		return q.ClaimDescription(ctx, db.ClaimDescriptionParams{Lease: "worker", Workday: wd})
	}
	exec("UPDATE crawl_boards SET retry_after=now()-interval '30 minutes' WHERE provider='workday' AND slug=$1", peer.Slug)
	if _, e := claim(true); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal("ignored recovering Workday shard", e)
	}
	exec("UPDATE crawl_boards SET retry_after=NULL WHERE provider='workday' AND slug=$1", peer.Slug)
	if _, e := claim(false); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal("spent exhausted Workday allowance", e)
	}
	exec("UPDATE crawl_boards SET retry_requested=true WHERE source=$1", source)
	if _, e := claim(true); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal("interfered with operator retry", e)
	}
	exec("UPDATE crawl_boards SET retry_requested=false WHERE source=$1", source)
	picked, err := claim(true)
	require(t, err)
	if !picked.Active || picked.Opening != last[0] {
		t.Fatal("missed explicit priority", picked)
	}
}

// Jobvite lists titles separately from individual job pages. The
// scheduler reads the summary first. Only the detail can supply pay.
func TestJobviteEnrichment(t *testing.T) {
	base := testApp(t)
	a := &App{Pool: base.Pool, Find: base.Find, Crawl: true}
	q, ctx := db.New(a.Pool), t.Context()
	token := uuid.NewString()
	board := core.Board{Provider: "jobvite", Slug: token}
	src := "jobvite:" + token
	path := "/" + token + "/job/o31"
	id := find.Identity("https://jobs.jobvite.com" + path)
	_, err := addBoards(ctx, q, []core.Board{board}, "discovery")
	require(t, err)
	defer func() { _, e := a.Pool.Exec(ctx, "DELETE FROM description_reads WHERE source=$1", src); require(t, e) }()
	const body = "Calculate equipment costs for process plants. The annual salary range for this role is EUR 72,000 - EUR 95,000."
	var details int
	a.Find.Public.Transport = feed(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Host != "jobs.jobvite.com" || r.Header.Get("Accept") != "text/html" {
			t.Fatal(r.URL)
		}
		var page string
		switch r.URL.Path {
		case "/" + token + "/jobs":
			page = `<title>Factory Careers</title><ul class="jv-job-list"><li><a href="` + path + `"><div class="jv-job-list-name">Proposal Engineer</div><div class="jv-job-list-location">Lyon, France</div></a></li></ul>`
		case path:
			details++
			page = `<title>Factory Careers - Proposal Engineer</title><meta property="og:title" content="Factory is looking for Proposal Engineer."><h2 class="jv-header">Proposal Engineer</h2><div class="jv-job-detail-description">` + body + `</div><a href="` + path + `/apply">Apply</a>`
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(page))}, nil
	})
	row, err := q.ClaimBoard(ctx, db.ClaimBoardParams{Target: src, Lease: uuid.NewString()})
	require(t, err)
	require(t, a.readBoard(ctx, row, ""))
	current, err := a.Details(ctx, Open{ID: id})
	require(t, err)
	if current.DescriptionCheck == nil || !current.DescriptionCheck.Queued || details != 0 || current.Job.Company != "Factory" {
		t.Fatal(current, details)
	}
	_, err = a.RequestDescription(ctx, DescriptionRequest{ID: id, Rev: 1})
	require(t, err)
	lease := uuid.NewString()
	task, err := q.ClaimDescription(ctx, db.ClaimDescriptionParams{Lease: lease})
	require(t, err)
	if task.Opening != id || task.Native != "o31" || task.Provider != "jobvite" {
		t.Fatal(task)
	}
	require(t, a.readDescription(ctx, lease, task))
	enriched, err := a.Details(ctx, Open{ID: id})
	require(t, err)
	if enriched.DescriptionCheck != nil || details != 1 || enriched.Job.Description != body || enriched.Job.Pay.Period != "year" || enriched.Job.Pay.Low != 72000 || enriched.Job.Pay.High != 95000 {
		t.Fatal(enriched, details)
	}
}
