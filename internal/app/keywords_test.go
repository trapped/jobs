package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

func TestMultiOfficePlaceKeywords(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	token := uuid.NewString()
	source := "greenhouse:" + token
	var ads []find.Ad
	for i, location := range []string{"Palo Alto; Zurich", "Palo Alto; Lake Zurich, IL", "Palo Alto", "Remote"} {
		url := fmt.Sprintf("https://example.org/%s/%d", token, i)
		areas := "United States"
		if location == "Remote" {
			areas = "ES"
		}
		ads = append(ads, find.Ad{Native: find.Identity(url), Source: source, Quality: 3,
			Job: core.Listing{URL: url, Company: token, Title: "Principal Engineer", Location: location, Areas: areas,
				Work: "unknown", Contract: "unknown", Pay: core.Pay{Period: "unknown"}}})
	}
	_, err = storeAds(ctx, q, ads)
	require(t, err)
	for _, scope := range []string{"", "description:systems OR "} {
		// With the description field, the catalog uses the keyset path.
		// The cheaper live projection must return the same set of jobs.
		for _, place := range []string{"Switzerland", "Spain"} {
			query, err := core.CompileFilter(scope + "place:" + place + " NOT location:" + place)
			require(t, err)
			ids, err := keywordIDs(ctx, q, query, db.KeywordRowsParams{Sources: []string{source}}, nil)
			require(t, err)
			if len(ids) != 1 {
				t.Fatal(scope, place, ids)
			}
		}
	}
}

func TestExactCatalog(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	token := uuid.NewString()
	var ads []find.Ad
	for i := range 1061 {
		title := "Process Engineer"
		if i%20 == 0 {
			title = "Process Engineering"
		}
		if i == 1 {
			title = "Process Technician"
		}
		source := "oracle"
		if i%2 == 0 {
			source = "successfactors"
		}
		url := fmt.Sprintf("https://example.org/%s/%d", token, i)
		ads = append(ads, find.Ad{
			Native: find.Identity(url), Source: source + ":" + token, Quality: 3,
			Job: core.Listing{URL: url, Title: title, Description: "Chemistry & water", Company: "Planta " + token, Location: "São Paulo", Areas: "Brasil", Work: "unknown", Contract: "unknown", Pay: core.Pay{Period: "unknown"}},
		})
	}
	q := db.New(a.Pool)
	saved, err := storeAds(ctx, q, ads)
	require(t, err)
	if len(saved) != len(ads) {
		t.Fatal(len(saved))
	}
	f := core.Filter{Role: `title:"process engineer" location:brasil company:"` + token + `" NOT description:technician`, Assist: true, TitleOnly: true, Cadence: "manual", Work: "any", Contract: "any", Currency: "EUR"}
	launch := func(role string) string {
		f.Role = role
		r, err := a.Search(ctx, SearchInput{Request: uuid.NewString(), Criteria: f})
		require(t, err)
		if run := waitFor(t, a, r.Run); run.Status != "done" {
			t.Fatal(run)
		}
		return r.ID
	}
	id := launch(f.Role)
	search, err := q.Search(ctx, id)
	require(t, err)
	if !search.Criteria.Exact || search.Criteria.Assist {
		t.Fatal("strict criteria sent to AI")
	}
	query, err := core.Compile(search.Criteria)
	require(t, err)
	m := a.evaluations.start("count-fixture")
	ranked, _, err := matches(ctx, q, search, query, m)
	require(t, err)
	snapshot := a.evaluations.snapshot("count-fixture", "running", time.Now(), nil)
	m.close()
	if len(ranked) != 1006 || snapshot.Stage != "ranking" || snapshot.Scanned < 1006 || snapshot.Candidates != 1006 || snapshot.Evaluated != 1006 || snapshot.Matched != 1006 {
		t.Fatal(snapshot, len(ranked))
	}
	lookup := func(sel Selection, total int64) Workspace {
		sel.View = "discover"
		w, e := a.Workspace(ctx, sel)
		require(t, e)
		if w.Progress != nil {
			t.Fatal("completed query still in progress")
		}
		if w.Total != total {
			t.Fatalf("expected %d, got %d (%s)", total, w.Total, w.FilterError)
		}
		return w
	}
	// A complete title expression can stay inside the live catalog query.
	// Conjunctions, exclusions and location checks still use the evaluator.
	for term, want := range map[string]int64{
		`title:"prócess engineer"`:          477,
		`title:(engineer OR technician)`:    477,
		`title:engineer*`:                   531,
		`title:(engineer* NOT engineering)`: 477,
		`title:engineer location:Lisbon`:    0,
	} {
		lookup(Selection{Source: "successfactors:" + token, Term: term}, want)
	}
	// No fuzzy candidate limit, no substring hit on "engineering", no
	// repetition across keyset scans. Both providers participate.
	last := lookup(Selection{Search: id, Bucket: "match", Offset: 1000}, 1006)
	if len(last.Jobs) != 6 {
		t.Fatal(len(last.Jobs))
	}
	lookup(Selection{Search: id, Source: "oracle:" + token, Term: `location:"sao paulo" AND description:water`}, 529)
	lookup(Selection{Search: id, Term: "=engineering"}, 0)
	bad := lookup(Selection{Search: id, Term: `"broken`}, 0)
	if bad.FilterError == "" {
		t.Fatal("missing filter feedback")
	}
	lookup(Selection{Search: launch(`title:engineer* description:"chemistry water" company:"` + token + `"`), Term: "=engineer"}, 1006)
	lookup(Selection{Search: launch(`description:"engineer chemistry" company:"` + token + `"`)}, 0)
	for _, term := range []string{"-senior", "title:", "foo OR", `"incomplete`} {
		f.Role = term
		req := uuid.NewString()
		if _, err = a.Search(ctx, SearchInput{Request: req, Criteria: f}); err == nil {
			t.Fatal(term)
		}
		if _, err = q.Run(ctx, req); err == nil {
			t.Fatal("enqueued malformed query")
		}
	}
	// More than a full page of old matches can become unavailable between
	// runs. The remaining jobs must still be found by a keyword filter.
	tag, err := a.Pool.Exec(ctx, `UPDATE openings SET closed=true
	WHERE id IN (SELECT opening FROM matches WHERE search_id=$1 ORDER BY opening LIMIT 513)`, id)
	require(t, err)
	if tag.RowsAffected() != 513 {
		t.Fatal(tag.RowsAffected())
	}
	lookup(Selection{Search: id, Term: `company:"` + token + `" AND description:water`}, 493)
	lookup(Selection{Search: id, Term: `title:"process engineer"`, Offset: 480}, 493)
}

func TestStrictBoardReadsNoSearchEngine(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	token := uuid.NewString()
	a.Find.Searx = "https://search.example.org/search"
	c := &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Host {
		case "search.example.org":
			t.Error("interactive run reached search engine")
			return nil, find.ErrURL
		case "api.ashbyhq.com":
			body = fmt.Sprintf(`{"jobs":[{"title":"Bid engineer","id":"first","jobUrl":"https://jobs.ashbyhq.com/%[1]s/first"},{"title":"Bid assistant","id":"other","jobUrl":"https://jobs.ashbyhq.com/%[1]s/other"}]}`, token)
		default:
			return nil, find.ErrURL
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	a.Find.Public = c
	a.Find.Search = c
	f := core.Filter{Role: "=bid", TitleOnly: true, TitleAny: "estimator, engineer", OnlyBoards: true, Boards: []core.Board{{Provider: "ashby", Slug: token}}, Cadence: "manual", Work: "any", Contract: "any", Currency: "EUR"}
	r, err := a.Search(ctx, SearchInput{Request: uuid.NewString(), Criteria: f})
	require(t, err)
	if run := waitFor(t, a, r.Run); run.Status != "done" {
		t.Fatal(run)
	}
	w, err := a.Workspace(ctx, Selection{Search: r.ID, View: "discover"})
	require(t, err)
	if w.Total != 1 || w.Jobs[0].Bucket != "match" || w.Jobs[0].Source != "ashby:"+token {
		t.Fatal(w.Total, w.Jobs)
	}
}

func TestManualSearchDuringRefresh(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	started := make(chan struct{})
	gate, release := context.WithCancel(ctx)
	defer release()
	a.Find.Public = &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		close(started)
		select {
		case <-gate.Done():
		case <-r.Context().Done():
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{\"jobs\":[]}"))}, nil
	})}
	f := core.Filter{Role: "Chemist", Exact: true, Cadence: "manual", Work: "any", Contract: "any", Currency: "EUR", Boards: []core.Board{{Provider: "ashby", Slug: uuid.NewString()}}}
	refresh, err := a.Search(ctx, SearchInput{Request: uuid.NewString(), Criteria: f})
	require(t, err)
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("board read never started")
	}
	waiting, err := a.Workspace(ctx, Selection{View: "discover", Search: refresh.ID})
	require(t, err)
	if waiting.Progress == nil || waiting.Progress.Stage != "boards" || len(waiting.Boards) != 1 || waiting.Boards[0].Current {
		t.Fatal(waiting.Progress, waiting.Boards)
	}
	f.Boards = nil
	manual, err := a.Search(ctx, SearchInput{Request: uuid.NewString(), Criteria: f})
	require(t, err)
	if run := waitFor(t, a, manual.Run); run.Status != "done" {
		t.Fatal(run)
	}
	finished, err := a.Workspace(ctx, Selection{View: "discover", Search: manual.ID})
	require(t, err)
	if finished.Progress != nil {
		t.Fatal(finished.Progress)
	}
	watch := WatchSearch{Run: refresh.Run}
	update, err := a.SearchProgress(ctx, watch)
	require(t, err)
	if update.Progress == nil || update.Progress.Run != refresh.Run || update.Progress.Stage != "boards" ||
		len(update.Boards) != 1 || update.Boards[0].Current || update.Boards[0].Board != waiting.Boards[0].Board {
		t.Fatal("wrong run or board", update)
	}
	for _, run := range []string{manual.Run, uuid.NewString()} {
		other, err := a.SearchProgress(ctx, WatchSearch{Run: run})
		require(t, err)
		if other.Progress != nil || len(other.Boards) != 0 {
			t.Fatal("unrelated run returned live progress", other)
		}
	}
	release()
	if run := waitFor(t, a, refresh.Run); run.Status != "done" {
		t.Fatal(run)
	}
	update, err = a.SearchProgress(ctx, watch)
	require(t, err)
	if update.Progress != nil || len(update.Boards) != 0 {
		t.Fatal("completed run still visible", update)
	}
}

// An explicit refresh and a scheduled refresh must show the same previous
// snapshot while the provider is pending. A real criteria edit must hide it.
func TestRefreshKeepsMatchingSnapshot(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	marker := uuid.NewString()
	job := postFixture(t, a, core.Listing{URL: "https://example.org/" + marker, Title: "Analyst " + marker, Company: "Studio", Location: "London", Work: "unknown", Contract: "unknown", Pay: core.Pay{Period: "unknown"}})
	gate, release := context.WithCancel(ctx)
	defer release()
	events := make(chan chan struct{}, 3)
	a.Find.Public = &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		wait := make(chan struct{})
		select {
		case events <- wait:
		case <-gate.Done():
			return nil, gate.Err()
		}
		select {
		case <-wait:
		case <-gate.Done():
			return nil, gate.Err()
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"jobs":[]}`))}, nil
	})}
	in := SearchInput{Pinned: true, Criteria: core.Filter{Role: "Analyst " + marker, Exact: true, Work: "any", Contract: "any", Cadence: "daily", Currency: "EUR", Boards: []core.Board{{Provider: "ashby", Slug: marker}}}}
	var earlier string
	for i := range 3 {
		if i == 2 {
			in.Criteria.Role = "Designer " + marker
		}
		in.Request = uuid.NewString()
		next, err := a.Search(ctx, in)
		require(t, err)
		if i == 1 && next.Rev != in.Rev || i == 2 && next.Rev != in.Rev+1 || next.Run == earlier {
			t.Fatalf("unexpected revision %d on turn %d", next.Rev, i)
		}
		in.ID, in.Rev, earlier = next.ID, next.Rev, next.Run
		var unblock chan struct{}
		select {
		case unblock = <-events:
		case <-time.After(10 * time.Second):
			t.Fatal("feed never called")
		}
		sel := Selection{Search: next.ID, View: "discover"}
		work, err := a.Workspace(ctx, sel)
		require(t, err)
		if work.Progress == nil || work.Progress.Stage != "boards" || (work.Total != 0) != (i == 1) || i == 1 && work.Jobs[0].ID != job.ID {
			t.Fatalf("while reading %d got %d %v", i, work.Total, work.Progress)
		}
		close(unblock)
		if r := waitFor(t, a, next.Run); r.Status != "done" {
			t.Fatal(r)
		}
		done, err := a.Workspace(ctx, sel)
		require(t, err)
		if done.Progress != nil || (done.Total != 0) != (i != 2) {
			t.Fatalf("after %d got %d", i, done.Total)
		}
	}
}

func TestLiveTermStream(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	id := uuid.NewString()
	source := "lever:" + id
	_, err = tx.Exec(ctx, `INSERT INTO openings(id,source,quality,listing,title_terms,match_terms,closed)
 SELECT $1||n,$2,3,
 jsonb_build_object('title',title,'location','São Paulo','areas','BR','company',company),
 lower(title),lower(title),n=5
 FROM (VALUES (1,'Lead Process Engineer','Example'),(2,'Lead Process Engineer','Lab'),(3,'Proposal Engineer','Lab'),(4,'Proposal Analyst','Example'),(5,'Proposal Engineer','Lab')) v(n,title,company)`, id, source)
	require(t, err)
	for bits := range 32 {
		p := db.LiveTermsParams{Sources: []string{source}, NeedCompany: bits&1 != 0, NeedLocation: bits&2 != 0}
		if bits&4 != 0 {
			p.ScopedBoards = []string{source}
			p.ScopedEmployers = []string{"Lab"}
		}
		if bits&8 != 0 {
			p.Qualifiers = []string{"% proposal %"}
		}
		if bits&16 != 0 {
			for i := range 64 {
				p.Sources = append(p.Sources, fmt.Sprintf("ashby:%s-%d", id, i))
			}
		}
		// Catch drift in argument or column order without expecting the
		// two executions to choose the same physical scan order.
		materialized, e := q.LiveTerms(ctx, p)
		require(t, e)
		want := map[string]db.LiveTermsRow{}
		for _, r := range materialized {
			want[r.ID] = r
		}
		count := 4
		if bits&4 != 0 {
			count /= 2
		}
		if bits&8 != 0 {
			count /= 2
		}
		if len(want) != count {
			t.Fatal(bits, len(want))
		}
		require(t, q.EachLiveTerm(ctx, p, func(r db.LiveTermsRow) {
			if r != want[r.ID] {
				t.Fatalf("binding %d, got %+v, want %+v", bits, r, want[r.ID])
			}
			delete(want, r.ID)
		}))
		if len(want) != 0 {
			t.Fatal("skipped cards", bits, want)
		}
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if q.EachLiveTerm(cancelled, db.LiveTermsParams{Sources: []string{source}}, func(db.LiveTermsRow) { t.Error("read after cancellation") }) == nil {
		t.Error("cancellation lost")
	}
}

func TestRelatedRankingKeepsOnlyReviewEvidence(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	q := db.New(a.Pool)
	id := uuid.NewString()
	b := core.Board{Provider: "lever", Slug: id}
	source := b.Provider + ":" + id
	title := "Illustration Designer " + id
	job, err := find.Validate(core.Listing{Title: title, URL: "https://example.org/jobs/" + id, Company: "Exhibit Studio", Description: "Design exhibits", Location: "Lisboa", Contract: "full-time"})
	require(t, err)
	saved, err := storeAds(ctx, q, []find.Ad{{Source: source, Quality: 3, Native: id, Job: job}})
	require(t, err)
	criteria := core.Filter{Role: "Exhibit Designer", OnlyBoards: true, Boards: []core.Board{b}, Assist: true, Location: "Lisboa", Work: "any", Contract: "full-time"}
	search := db.Search{ID: uuid.NewString(), Rev: 7, Criteria: criteria}
	items, related, err := matches(ctx, q, search, nil, &meter{})
	require(t, err)
	if len(items) != 1 || related.limited || items[0].SearchID != search.ID || items[0].SearchRev != 7 || items[0].Opening != saved[0].ID || items[0].Fit.RoleHit || related.listings[items[0].Opening].Title != title {
		t.Fatal(items, related)
	}
	fingerprint := find.Hash("titles-v1/" + a.AI.Model() + "/" + criteria.Role + "\x00" + title)
	require(t, q.CacheChoice(ctx, db.CacheChoiceParams{Fingerprint: fingerprint, Route: "decisions", Choice: "match"}))
	if !a.assist(ctx, criteria, items, related.listings, &meter{}) || !items[0].Fit.RoleHit || items[0].Fit.Route != "decisions" || items[0].Fit.LocationHit != "Lisboa" {
		t.Fatal(items)
	}
	search.Criteria.Role = "Designer"
	search.Criteria.Exact, search.Criteria.TitleOnly = true, true
	compiled, err := core.Compile(search.Criteria)
	require(t, err)
	exact, window, err := matches(ctx, q, search, compiled, &meter{})
	require(t, err)
	if len(exact) != 1 || window.listings != nil || exact[0].Fit.Route != "local" || exact[0].Opening != items[0].Opening || exact[0].OpeningRev != items[0].OpeningRev {
		t.Fatal(exact, window)
	}
}
