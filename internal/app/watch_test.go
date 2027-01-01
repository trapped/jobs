package app

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
)

func TestBoardChecks(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	token := uuid.NewString()
	// The simulated 503 creates a real shared cooldown in the disposable
	// database. Remove only this test's limit after checking its receipt.
	defer func() {
		_, e := a.Pool.Exec(ctx, "UPDATE crawl_boards SET retry_after=null WHERE source=$1", "gem:"+token)
		require(t, e)
	}()
	var outage atomic.Bool
	var unknownHosts atomic.Int32
	a.Find.Public = &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		status := 200
		var body string
		switch r.URL.Host {
		case "api.ashbyhq.com":
			body = fmt.Sprintf(`{"jobs":[
   {"title":"Staff Teacher","id":"first","jobUrl":"https://jobs.ashbyhq.com/%[1]s/first"},
   {"title":"Teacher","id":"other","jobUrl":"https://jobs.ashbyhq.com/%[1]s/other","descriptionPlain":"Staff"},
   {"title":"Staff Driver","id":"driver","jobUrl":"https://jobs.ashbyhq.com/%[1]s/driver"}]}`, token)
		case "api.gem.com":
			if outage.Load() {
				status = 503
				break
			}
			body = fmt.Sprintf(`[{"title":"Staff Teacher","id":"v1","absolute_url":"https://jobs.gem.com/%s/v1"}]`, token)
		default:
			unknownHosts.Add(1)
			return nil, fmt.Errorf("unexpected host %s", r.URL)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	_, err := a.Import(ctx, ImportInput{Job: core.Listing{Title: "Staff Teacher", Company: "Outside", URL: "https://example.org/" + token}})
	require(t, err)
	criteria := core.Filter{Name: "Schools", TitleOnly: true, TitleAny: "Teacher, Professor", Role: "Staff, Principal", OnlyBoards: true, Work: "any", Contract: "any", Cadence: "daily", Currency: "EUR",
		Boards: []core.Board{{Provider: "ashby", Slug: token, Name: "Academy"}, {Provider: "gem", Slug: token, Name: "Learning"}}}
	in := SearchInput{Pinned: true, Request: uuid.NewString(), Criteria: criteria}
	receipt, err := a.Search(ctx, in)
	require(t, err)
	if run := waitFor(t, a, receipt.Run); run.Status != "done" {
		t.Fatal(run)
	}
	sel := Selection{Search: receipt.ID, View: "discover"}
	w, err := a.Workspace(ctx, sel)
	require(t, err)
	if len(w.Boards) != 2 || !w.Boards[0].Current || w.Boards[0].Observed != 3 || w.Boards[0].Added != 3 || !w.Boards[1].Complete || w.Total != 2 || unknownHosts.Load() != 0 {
		t.Fatal(w.Boards, w.Total)
	}
	fresh := sel
	fresh.NewOnly = true
	justAdded, err := a.Workspace(ctx, fresh)
	require(t, err)
	if justAdded.Total != 2 {
		t.Fatal("missing initial discoveries", justAdded.Total)
	}
	browse, err := a.Workspace(ctx, Selection{Source: "ashby:" + token, View: "discover"})
	require(t, err)
	if browse.Total != 3 {
		t.Fatal("browsing restricted to the saved filter", browse.Total)
	}
	outage.Store(true)
	in.ID, in.Rev, in.Request = receipt.ID, receipt.Rev, uuid.NewString()
	receipt, err = a.Search(ctx, in)
	require(t, err)
	if run := waitFor(t, a, receipt.Run); run.Status != "partial" {
		t.Fatal(run)
	}
	w, err = a.Workspace(ctx, sel)
	require(t, err)
	if w.Total != 2 || len(w.Boards) != 2 || w.Boards[0].Added != 0 || w.Boards[1].Complete || !strings.Contains(w.Boards[1].Report, "503") || unknownHosts.Load() != 0 {
		t.Fatal(w.Total, w.Boards)
	}
	justAdded, err = a.Workspace(ctx, fresh)
	require(t, err)
	if justAdded.Total != 0 {
		t.Fatal("repeat counted old roles as new", justAdded.Total)
	}
	for _, item := range w.Jobs {
		switch item.Source {
		case "gem:" + token:
			if item.Closed || item.Bucket != "check" || !slices.Contains(item.Fit.Unknown, "Not confirmed on the last board check") {
				t.Fatal(item)
			}
		case "ashby:" + token:
			if item.Bucket != "match" {
				t.Fatal(item)
			}
		default:
			t.Fatal("unexpected listing", item)
		}
	}
	if _, err = a.Archive(ctx, Archive{Kind: "search", ID: receipt.ID, Rev: receipt.Rev}); err != nil {
		t.Fatal(err)
	}
}

func TestLocationSignalsBeforePagination(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tag := uuid.NewString()
	title := "Archivist " + tag
	f := core.Filter{Role: title, TitleOnly: true, Location: "Lisboa, Portugal", Regions: "Europe, EU, Worldwide", Work: "remote", Contract: "any", Cadence: "manual", Currency: "EUR", Salary: 60000, Prefer: "Books, Arts, History, Music, Science"}
	person, err := a.Profile(ctx, ProfileInput{Candidate: core.Candidate{Name: "Reviewer", Skills: "Books, Arts, History, Music, Science"}})
	require(t, err)
	for i := range 44 {
		j := core.Listing{Title: title, Work: "remote", Description: f.Prefer, Location: "United States", URL: fmt.Sprintf("https://example.org/%s/%d", tag, i)}
		switch i {
		case 0:
			j.Location = "Lisboa"
			j.Description = "Base salary €70,000"
		case 1:
			j.Location = "Europe"
			j.Description = ""
		}
		postFixture(t, a, j)
	}
	s, err := a.Search(ctx, SearchInput{Request: uuid.NewString(), Criteria: f})
	require(t, err)
	if r := waitFor(t, a, s.Run); r.Status != "done" {
		t.Fatal(r.Status)
	}
	sel := Selection{Search: s.ID, Profile: person.ID, View: "discover", Bucket: "check"}
	first, err := a.Workspace(ctx, sel)
	require(t, err)
	if first.Total != 44 || len(first.Jobs) != 40 {
		t.Fatal(first.Total, len(first.Jobs))
	}
	l, r, u := first.Jobs[0], first.Jobs[1], first.Jobs[2]
	if l.Fit.LocationHit != "Lisboa" || l.Fit.RegionHit != "" || r.Fit.RegionHit != "Europe" || r.Fit.LocationHit != "" || u.Fit.LocationHit != "" || u.Fit.RegionHit != "" || u.Fit.Score <= l.Fit.Score {
		t.Fatal(l.Fit, r.Fit, u.Fit)
	}
	if !slices.Contains(l.Fit.Unknown, "Annual pay unverified") || !slices.Contains(r.Fit.Unknown, "Europe listed, check location eligibility") {
		t.Fatal(l.Fit, r.Fit)
	}
	sel.Offset = 40
	last, err := a.Workspace(ctx, sel)
	require(t, err)
	if last.Total != 44 || len(last.Jobs) != 4 {
		t.Fatal(last.Total, len(last.Jobs))
	}
	for _, card := range last.Jobs {
		if card.ID == l.ID || card.ID == r.ID {
			t.Fatal("duplicate across pages")
		}
	}
}
func TestComparableSalaryTies(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tag := uuid.NewString()
	role := "Translator " + tag
	annual := func(low int) core.Pay { return core.Pay{Low: low, High: low + 10000, Currency: "EUR", Period: "year"} }
	for i, base := range []int{80000, 80000, 60000} {
		title := role
		if i == 0 {
			title += " • Legal"
		}
		postFixture(t, a, core.Listing{Title: title, URL: fmt.Sprintf("https://example.org/%s/%d", tag, i), Company: fmt.Sprint(i), Pay: annual(base), Description: "Legal"})
	}
	s, err := a.Search(ctx, SearchInput{Request: uuid.NewString(), Criteria: core.Filter{Role: role, Prefer: "Legal", TitleOnly: true, Cadence: "manual", Salary: 60000, Currency: "EUR", Work: "any", Contract: "any"}})
	require(t, err)
	if r := waitFor(t, a, s.Run); r.Status != "done" {
		t.Fatal(r.Status)
	}
	w, err := a.Workspace(ctx, Selection{Search: s.ID, View: "discover", Bucket: "match"})
	require(t, err)
	if w.Total != 3 || len(w.Jobs) != 3 {
		t.Fatal(w.Total)
	}
	for i, x := range w.Jobs {
		if x.Job.Company != fmt.Sprint(i) || x.Fit.AnnualLow != x.Job.Pay.Low || x.Fit.PreferredTitle != (i == 0) {
			t.Fatal(i, x.Job.Company, x.Fit)
		}
	}
}
func TestPublicIndexCooldownAndResume(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	token := uuid.NewString()
	board := core.Board{Provider: "workday", Slug: token + ".wd5.Careers"}
	source := board.Provider + ":" + board.Slug
	q := db.New(a.Pool)
	var reads atomic.Int32
	a.Find.Public = &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		n := reads.Add(1)
		// Exercise persistence using two IDs on one real page. The separate
		// clock-controlled provider test checks pauses over multiple pages.
		offsets := []int{0, 2, 2}
		raw, _ := io.ReadAll(r.Body)
		if int(n) > len(offsets) || !strings.Contains(string(raw), fmt.Sprintf(`"offset":%d`, offsets[n-1])) {
			return nil, fmt.Errorf("unexpected index page, request %d", n)
		}
		resp := &http.Response{StatusCode: 200, Header: make(http.Header)}
		if n == 2 {
			resp.StatusCode = 429
			resp.Header.Set("Retry-After", "7200")
			resp.Body = io.NopCloser(strings.NewReader("private provider response"))
		} else if n == 1 {
			resp.Body = io.NopCloser(strings.NewReader(`{"total":3,"jobPostings":[{"title":"Archivist","externalPath":"/job/Office/Archivist_R0"},{"title":"Archivist","externalPath":"/job/Office/Archivist_R1"}]}`))
		} else {
			resp.Body = io.NopCloser(strings.NewReader(`{"total":3,"jobPostings":[{"title":"Archivist","externalPath":"/job/Office/Archivist_R2"}]}`))
		}
		return resp, nil
	})}
	f := core.Filter{Role: "Archivist", Work: "any", Contract: "any", Currency: "EUR", Cadence: "manual", OnlyBoards: true, Boards: []core.Board{board}}
	// Different searches share the provider limit and committed page position.
	run := func(status string) (Workspace, db.CrawlBoard) {
		s, err := a.Search(ctx, SearchInput{Request: uuid.NewString(), Criteria: f})
		require(t, err)
		if r := waitFor(t, a, s.Run); r.Status != status {
			t.Fatal(r.Status)
		}
		w, err := a.Workspace(ctx, Selection{Search: s.ID, View: "discover"})
		require(t, err)
		checkpoint, err := q.BoardRecord(ctx, source)
		require(t, err)
		if len(w.Boards) != 1 || w.Boards[0].Complete != (status == "done") || strings.Contains(w.Boards[0].Report, "private provider response") {
			t.Fatal(w.Boards)
		}
		return w, checkpoint
	}
	first, position := run("partial")
	if reads.Load() != 2 || first.Total != 2 || position.NextOffset != 2 || !position.RetryAfter.Valid || time.Until(position.RetryAfter.Time) < 110*time.Minute || !strings.Contains(first.Boards[0].Report, "Read 2 of 3") {
		t.Fatal(first.Boards, position, reads.Load())
	}
	paused, pos := run("partial")
	if reads.Load() != 2 || !strings.Contains(paused.Boards[0].Report, "Paused") || paused.Total != 2 || pos.NextOffset != 2 || !pos.RetryAfter.Time.Equal(position.RetryAfter.Time) {
		t.Fatal(paused.Boards, pos, reads.Load())
	}
	// Advance the clock only for this simulated board in the disposable DB.
	_, err := a.Pool.Exec(ctx, "UPDATE crawl_boards SET retry_after=now()-interval '1 minute' WHERE source=$1", source)
	require(t, err)
	// The two saved IDs and the final one now prove the entire board.
	// A resumed request by itself would still be a partial observation.
	if len(pos.ScanIds) != 2 || pos.ScanTotal != 3 || !pos.ScanStarted.Valid || pos.ScanStarted != position.ScanStarted {
		t.Fatal("lost the partial checkpoint", pos)
	}
	resumed, pos := run("done")
	if !pos.Complete || pos.ScanTotal != 0 || len(pos.ScanIds) != 0 || pos.ScanStarted != position.ScanStarted || resumed.Boards[0].Report != "" {
		t.Fatal("complete inventory still pending", pos, resumed.Boards)
	}
	for _, job := range resumed.Jobs {
		if job.Closed || job.Unconfirmed {
			t.Fatal("marked an earlier page missing", job.ID)
		}
	}
	if reads.Load() != 3 || resumed.Total != 3 || resumed.Boards[0].Observed != 1 || resumed.Boards[0].Added != 1 || pos.NextOffset != 0 || pos.RetryAfter.Valid {
		t.Fatal(resumed.Boards, pos, reads.Load())
	}
	var missing int
	require(t, a.Pool.QueryRow(ctx, "SELECT sum(missing) FROM postings WHERE source=$1", source).Scan(&missing))
	if missing != 0 {
		t.Fatal("An earlier page advanced the closure counter")
	}
}

func TestSalaryFromCachedPosting(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	token := uuid.NewString()
	title := "Engineer " + token
	j := core.Listing{
		Title: title, Company: "Example Labs", Location: "Spain (Remote)", URL: "https://example.org/" + token,
		Description: strings.Repeat("Research. ", 50) + "\nIn Spain, the Base compensation range for this role is EUR 96,846 – EUR 121,058. Other benefits include annual leave."}
	o := postFixture(t, a, j)
	ctxSearch := func() Workspace {
		r, err := a.Search(ctx, SearchInput{Request: uuid.NewString(), Criteria: core.Filter{Role: title, Exact: true, TitleOnly: true, Cadence: "manual", Work: "any", Contract: "any", Location: "Spain", Currency: "EUR", Salary: 140000}})
		require(t, err)
		if run := waitFor(t, a, r.Run); run.Status != "done" {
			t.Fatal(run)
		}
		w, err := a.Workspace(ctx, Selection{Search: r.ID, View: "discover"})
		require(t, err)
		return w
	}
	w := ctxSearch()
	if w.Total != 1 || w.Jobs[0].Job.Pay.High != 121058 || w.Jobs[0].Job.Pay.Period != "unknown" || w.Jobs[0].Bucket != "check" || !slices.Contains(w.Jobs[0].Fit.Unknown, "Below salary floor if annual · verify pay period") {
		t.Fatal(w.Jobs)
	}
	d, err := a.Details(ctx, Open{ID: o.ID})
	require(t, err)
	if d.Rev != o.Rev || d.Job.Pay != w.Jobs[0].Job.Pay || len(d.SalaryQuotes) != 1 || len(d.PayExcerpts) > 0 || d.SalaryQuotes[0].Region != "Spain" {
		t.Fatal(d.Job.Pay, d.SalaryQuotes)
	}
	raw, err := db.New(a.Pool).Opening(ctx, o.ID)
	require(t, err)
	if raw.Listing.Pay.Low != 0 || raw.Rev != o.Rev {
		t.Fatal("reader rewrote provider evidence")
	}
	j.Description = "In Spain, the OTE compensation range for this role is EUR 180,000–EUR 200,000 per year."
	target := postFixture(t, a, j)
	d, err = a.Details(ctx, Open{ID: target.ID})
	require(t, err)
	if d.Job.Pay.High != 0 || len(d.SalaryQuotes) != 0 || len(d.PayDisclosures) != 1 || len(d.PayExcerpts) > 0 || d.PayDisclosures[0].Kind != "target" || d.PayDisclosures[0].Pay.High != 200000 {
		t.Fatal(d.Job.Pay, d.SalaryQuotes, d.PayDisclosures, d.PayExcerpts)
	}
	w = ctxSearch()
	if w.Total != 1 || w.Jobs[0].Fit.AnnualLow != 0 || w.Jobs[0].Bucket != "check" || w.Jobs[0].Job.Pay.High != 0 {
		t.Fatal("target earnings entered salary comparison", w.Jobs)
	}
	j.Description = "ESP base pay range per year: €103,000–€139,000"
	postFixture(t, a, j)
	w = ctxSearch()
	if w.Total != 1 || w.Jobs[0].Job.Pay.Period != "year" || w.Jobs[0].Bucket != "flagged" || !slices.Contains(w.Jobs[0].Fit.Conflicts, "Below salary floor") {
		t.Fatal(w.Jobs)
	}
}

func TestWorkdayRecoveryAcrossEmployers(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	token := uuid.NewString()
	boards := []core.Board{{Provider: "workday", Slug: token + ".wd831.Careers"}, {Provider: "workday", Slug: "site-" + token + ".wd831.Jobs"}}
	q := db.New(a.Pool)
	_, e := addBoards(ctx, q, boards, "directory")
	require(t, e)
	source := "workday:" + boards[0].Slug
	sibling := "workday:" + boards[1].Slug
	exec := func(query string, site string) {
		t.Helper()
		_, err := a.Pool.Exec(ctx, query, site)
		require(t, err)
	}
	defer exec(`UPDATE crawl_boards SET retry_after=null,due='infinity' WHERE source=$1`, sibling)
	exec(`UPDATE crawl_boards SET next_offset=2,scan_started=now()-interval '2 hours',
    scan_total=3,scan_ids=ARRAY['R0','R1'],checked=now()-interval '2 hours' WHERE source=$1`, source)
	exec(`UPDATE crawl_boards SET retry_after=now()-interval '2 minutes',due=now()+interval '1 hour' WHERE source=$1`, sibling)
	recent := func(handle string, want bool) {
		t.Helper()
		got, e := q.RecentWorkdayPause(ctx, handle)
		require(t, e)
		if got != want {
			t.Fatal(handle, got)
		}
	}
	recent(boards[0].Slug, true)
	recent(token+".wd832.Careers", false)
	var requests int
	a.Find.Public = &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		requests++
		raw, err := io.ReadAll(r.Body)
		if err != nil || requests != 1 || !strings.Contains(string(raw), `"offset":2`) {
			return nil, fmt.Errorf("unexpected replay %d", requests)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"jobPostings":[{"title":"Archivist","externalPath":"/job/Office/Archivist_R2"}]}`))}, nil
	})}
	row, e := q.ClaimBoard(ctx, db.ClaimBoardParams{Target: source, Lease: uuid.NewString()})
	require(t, e)
	if row.RetryAfter.Valid {
		t.Fatal("wrong pause owner")
	}
	require(t, a.readBoard(ctx, row, ""))
	row, e = q.BoardRecord(ctx, source)
	require(t, e)
	if requests != 1 || row.NextOffset != 0 || !row.Complete || row.Observed != 1 || row.RetryAfter.Valid {
		t.Fatal(requests, row)
	}
	exec(`UPDATE crawl_boards SET retry_after=now()-interval '61 minutes' WHERE source=$1`, sibling)
	recent(boards[0].Slug, false)
}
