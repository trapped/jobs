package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
	"github.com/trapped/jobs/internal/store"
)

func TestStrictAPI(t *testing.T) {
	a := &App{}
	handler, e := a.Handler(Config{Base: "https://jobs.example.test", Dist: "."})
	if e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct {
		path, host, origin, body string
		status                   int
	}{
		{"/api/v1/profile", "jobs.example.test", "https://other.example.test", "{}", 403},
		{"/api/v1/profile", "jobs.example.test", "", "{}", 403},
		{"/api/v1/profile", "spoofed.local", "https://jobs.example.test", "{}", 404},
		{"/api/v1/profile", "jobs.example.test", "https://jobs.example.test", `{"candidate":{}}`, 422},
		{"/api/v1/workspace", "jobs.example.test", "https://jobs.example.test", `{"view":"pipeline","view":"discover","search":"","profile":"","offset":0,"term":""}`, 422},
		{"/api/v1/workspace", "jobs.example.test", "https://jobs.example.test", `{"view":"pipeline","extra":false,"search":"","profile":"","offset":0,"term":""}`, 422},
		{"/api/v1/workspace", "jobs.example.test", "https://jobs.example.test", `{"view":"invalid","search":"","profile":"","offset":0,"term":""}`, 422},
		{"/api/v1/submit", "jobs.example.test", "https://jobs.example.test", "{}", 404},
	} {
		req := httptest.NewRequest("POST", test.path, strings.NewReader(test.body))
		req.Host = test.host
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", test.origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != test.status || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Errorf("%v got %d", test, w.Code)
		}
	}
}
func require(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func testApp(t *testing.T) *App {
	t.Helper()
	if testing.Short() {
		t.Skip("requires disposable PostgreSQL")
	}
	url := os.Getenv("JOBS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("Set JOBS_TEST_DATABASE_URL to use a disposable *_test database")
	}
	ctx := t.Context()
	cfg, e := pgxpool.ParseConfig(url)
	require(t, e)
	if !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("only disposable *_test databases are accepted")
	}
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	require(t, e)
	t.Cleanup(pool.Close)
	require(t, store.Migrate(ctx, pool))
	require(t, store.Migrate(ctx, pool))
	a := &App{Pool: pool, Find: find.New(""), Build: "test"}
	require(t, a.Start(context.Background()))
	t.Cleanup(func() { require(t, a.Stop()) })
	return a
}

type feed func(*http.Request) (*http.Response, error)

func (f feed) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func waitFor(t *testing.T, a *App, id string) db.Run {
	t.Helper()
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		r, e := db.New(a.Pool).Run(t.Context(), id)
		require(t, e)
		if r.Finished.Valid {
			return r
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("workflow did not finish")
	return db.Run{}
}

func TestPostgresWorkflows(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	var reads atomic.Int32
	tag := uuid.NewString()
	var mode atomic.Int32
	a.Find.Public = &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		reads.Add(1)
		if r.Method != "GET" || r.URL.Host != "boards-api.greenhouse.io" {
			return nil, errors.New("unexpected request")
		}
		if mode.Load() == 1 {
			return nil, errors.New("outage")
		}
		data := fmt.Sprintf(`{"jobs":[{"id":32,"title":"Nurse %s","company_name":"Clinic","absolute_url":"https://boards.greenhouse.io/t/jobs/%s","location":{"name":"London"}},{"id":44,"title":"Lecturer","absolute_url":"https://example.org/%s"}],"meta":{"total":2}}`, tag, tag, tag)
		if mode.Load() == 2 {
			data = `{"jobs":[],"meta":{"total":0}}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}
	in := SearchInput{Request: uuid.NewString(), Pinned: true, Criteria: core.Filter{Role: "Nurse " + tag, Location: "London", Work: "any", Contract: "any", Currency: "GBP", Cadence: "manual", Boards: []core.Board{{Provider: "greenhouse", Slug: tag}}}}
	// Queue insert and the business row must have identical commit fate.
	tx, e := a.Pool.Begin(ctx)
	require(t, e)
	q := db.New(tx)
	s, e := q.NewSearch(ctx, db.NewSearchParams{ID: uuid.NewString(), Criteria: in.Criteria})
	require(t, e)
	rolled, e := a.enqueue(ctx, tx, s, uuid.NewString(), "")
	require(t, e)
	require(t, tx.Rollback(ctx))
	var n int
	require(t, a.Pool.QueryRow(ctx, `SELECT count(*) FROM dbos.workflow_status WHERE workflow_uuid=$1`, rolled.Run).Scan(&n))
	if n != 0 {
		t.Fatal("workflow escaped aborted request")
	}

	r, e := a.Search(ctx, in)
	require(t, e)
	retry, e := a.Search(ctx, in)
	require(t, e)
	if r != retry {
		t.Fatalf("idempotency failure: %v %v", r, retry)
	}
	changed := in
	changed.Criteria.Role = "An unrelated second request"
	if _, e = a.Search(ctx, changed); !errors.Is(e, conflict) {
		t.Fatal("request key allowed for different payload", e)
	}
	run := waitFor(t, a, r.Run)
	if run.Status != "done" || reads.Load() != 1 {
		t.Fatal(run, reads.Load())
	}
	w, e := a.Workspace(ctx, Selection{Search: r.ID, View: "discover", Term: tag})
	require(t, e)
	if w.Total != 1 || w.Jobs[0].Job.Company != "Clinic" || w.Jobs[0].Fit.Score < 70 {
		t.Fatal(w.Jobs)
	}
	o := w.Jobs[0]
	if e = a.fetch(ctx, r.Run, 0); e != nil || reads.Load() != 1 {
		t.Fatal("replayed fetch", e)
	}
	f := core.Candidate{Name: "One", Skills: "Nurse", Facts: "Private history"}
	one, e := a.Profile(ctx, ProfileInput{Candidate: f})
	require(t, e)
	two, e := a.Profile(ctx, ProfileInput{Candidate: core.Candidate{Name: "Two"}})
	require(t, e)
	edit := Change{ID: o.ID, Rev: o.Rev, Profile: one.ID, ProfileRev: one.Rev, Stage: "preparing", Approve: true, Packet: core.Packet{Letter: "First private draft"}}
	saved, e := a.Change(ctx, edit)
	require(t, e)
	if _, e = a.Change(ctx, edit); !errors.Is(e, conflict) {
		t.Fatal("duplicate application accepted", e)
	}
	edit.Profile = two.ID
	edit.Stage = "applied"
	edit.Approve = false
	edit.Packet = core.Packet{}
	_, e = a.Change(ctx, edit)
	require(t, e)
	second, e := a.Details(ctx, Open{two.ID, o.ID})
	require(t, e)
	data, e := json.Marshal(second)
	require(t, e)
	if strings.Contains(string(data), "private") || second.Change.Stage != "applied" || len(second.History) != 1 {
		t.Fatal("profile isolation failure")
	}
	before, e := a.Workspace(ctx, Selection{Profile: one.ID, View: "review"})
	require(t, e)
	if before.Counts.Review != 0 {
		t.Fatal("reviewed packet remains in queue")
	}
	f.Name = "Edited"
	_, e = a.Profile(ctx, ProfileInput{one.ID, one.Rev, f})
	require(t, e)
	edit.Profile = one.ID
	edit.ApplicationRev = saved.Rev
	if _, e = a.Change(ctx, edit); !errors.Is(e, conflict) {
		t.Fatal("stale profile permitted", e)
	}
	after, e := a.Details(ctx, Open{one.ID, o.ID})
	require(t, e)
	if !after.Stale || after.Change.Approve {
		t.Fatal("stale review still active")
	}
	queue, e := a.Workspace(ctx, Selection{Profile: one.ID, View: "review"})
	require(t, e)
	if queue.Counts.Review != 1 || queue.Total != 1 {
		t.Fatal(queue.Counts)
	}
	_, e = db.New(a.Pool).SaveDocument(ctx, db.SaveDocumentParams{ID: tag, Profile: one.ID, Digest: tag, Name: "test.pdf", Content: []byte("private")})
	require(t, e)
	test := *second.Change
	test.Packet.Document = tag
	if _, e = a.Change(ctx, test); e == nil {
		t.Fatal("foreign attachment allowed")
	}
	for i, m := range []int32{1, 2, 2} {
		mode.Store(m)
		in.ID = r.ID
		in.Rev = r.Rev
		in.Request = uuid.NewString()
		r, e = a.Search(ctx, in)
		require(t, e)
		run = waitFor(t, a, r.Run)
		expected := "done"
		if m == 1 {
			expected = "partial"
		}
		if run.Status != expected {
			t.Fatal(run.Status)
		}
		if m == 1 {
			partial, e := a.Workspace(ctx, Selection{Search: r.ID, View: "discover"})
			require(t, e)
			if len(partial.Boards) != 1 || partial.Boards[0].Verified == "" || partial.Boards[0].Report == "" || !partial.Boards[0].Current || partial.Boards[0].Complete || partial.Progress != nil {
				t.Fatal("outage lost last good read or status", partial.Boards)
			}
		}
		latest, e := db.New(a.Pool).Opening(ctx, o.ID)
		require(t, e)
		if latest.Closed != (i == 2) {
			t.Fatalf("closed too early or late, %d", i)
		}
	}
	if _, e = db.New(a.Pool).Application(ctx, db.ApplicationParams{Profile: two.ID, Opening: o.ID}); errors.Is(e, pgx.ErrNoRows) {
		t.Fatal("closing a listing lost history")
	}
}

func postFixture(t *testing.T, a *App, j core.Listing) db.Opening {
	t.Helper()
	j, err := find.Validate(j)
	require(t, err)
	o, err := saveAd(t.Context(), db.New(a.Pool), find.Ad{Job: j, Source: "lever:test", Native: find.Identity(j.URL), Quality: 3})
	require(t, err)
	return o
}

func TestCatalogIdentityAndRanking(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tag := uuid.NewString()
	q := db.New(a.Pool)

	// Prefer a stable board identity even when a company migrates its website.
	ad := find.Ad{Job: core.Listing{Title: "Specialist " + tag, URL: "https://example.org/a/" + tag, Work: "unknown", Contract: "unknown", Pay: core.Pay{Period: "unknown"}}, Native: tag, Source: "lever:test", Quality: 3}
	original, e := saveAd(ctx, q, ad)
	require(t, e)
	ad.Job.URL = "https://example.com/relocated/" + tag
	ad.Job.Company, ad.Job.Location, ad.Job.Areas = "Équipe", "Visp", "Suisse"
	moved, e := saveAd(ctx, q, ad)
	require(t, e)
	ad.Job.Company, ad.Job.Location, ad.Job.Areas = "Other", "Madrid", ""
	manual, e := a.Import(ctx, ImportInput{Job: ad.Job})
	require(t, e)
	if original.ID != moved.ID || moved.ID != manual.ID || moved.Rev != 2 {
		t.Fatal("relocation lost the canonical opening")
	}

	latest, e := q.Opening(ctx, moved.ID)
	require(t, e)
	if latest.CompanyText.String != "Équipe" || latest.LocationText.String != "Visp Suisse" {
		t.Fatal("provider projection lost after import", latest.CompanyText, latest.LocationText)
	}
	filtered, e := a.Workspace(ctx, Selection{View: "discover", Term: `company:equipe location:"Visp Suisse" title:"` + tag + `"`})
	require(t, e)
	if filtered.Total != 1 || filtered.Jobs[0].ID != moved.ID {
		t.Fatal("company or location filter lost a current listing")
	}

	// Put the one matching skill beyond page one in ordinary recency order.
	var unique string
	for i := range 44 {
		j := core.Listing{Title: "Enfermería " + tag, URL: fmt.Sprintf("https://example.org/%s/%d", tag, i)}
		if i == 0 {
			j.Description = "Experiencia en pediatría"
		}
		o := postFixture(t, a, j)
		if i == 0 {
			unique = o.ID
		}
	}
	// Only the description matches the role. The 44 exact title matches
	// are also indexed as body text and must each occupy just one slot.
	postFixture(t, a, core.Listing{
		Title: "Hospital staff", Company: "Clinic " + tag, Description: "Enfermería " + tag,
		URL: "https://example.org/department/" + tag,
	})
	person, e := a.Profile(ctx, ProfileInput{Candidate: core.Candidate{Name: "One", Skills: "Pediatria, PEDIATRÍA"}})
	require(t, e)
	criteria := core.Filter{Role: "enfermeria " + tag, Work: "any", Contract: "any", Currency: "EUR", Cadence: "manual"}
	search, e := a.Search(ctx, SearchInput{Request: uuid.NewString(), Criteria: criteria})
	require(t, e)
	if r := waitFor(t, a, search.Run); r.Status != "done" {
		t.Fatal(r.Status)
	}
	_, e = a.Pin(ctx, Pin{search.ID, search.Rev})
	require(t, e)
	s, e := q.Search(ctx, search.ID)
	require(t, e)
	if !s.Pinned || s.ActiveRun != search.Run {
		t.Fatal("pin repeated the request")
	}
	w, e := a.Workspace(ctx, Selection{Profile: person.ID, View: "discover", Search: search.ID, Term: tag})
	require(t, e)
	if len(w.Jobs) != 40 || w.Total != 46 || w.Jobs[0].ID != unique || w.Jobs[0].Fit.Score != 73 {
		t.Fatalf("catalog pagination or accent handling: total=%d page=%d", w.Total, len(w.Jobs))
	}
	public, e := a.Workspace(ctx, Selection{View: "discover", Search: search.ID, Term: tag})
	require(t, e)
	if len(public.Jobs) == 0 || public.Jobs[0].ID == unique || public.Jobs[0].Fit.Score != 70 {
		t.Fatal("profile score leaked into Explore")
	}
	for filter, want := range map[string]int{"match": 44, "check": 2, "flagged": 0} {
		group, err := a.Workspace(ctx, Selection{View: "discover", Search: search.ID, Term: tag, Bucket: filter})
		require(t, err)
		if int(group.Total) != want {
			t.Fatalf("%s expected %d, got %d", filter, want, group.Total)
		}
		for _, card := range group.Jobs {
			if card.Bucket != filter {
				t.Fatal("mismatched evidence")
			}
		}
	}
	// A changed listing needs a refresh to move back into the matches group.
	old, err := q.Opening(ctx, unique)
	require(t, err)
	old.Listing.Description = "A different department"
	postFixture(t, a, old.Listing)
	group, err := a.Workspace(ctx, Selection{View: "discover", Search: search.ID, Term: tag, Bucket: "check"})
	require(t, err)
	if group.Total != 3 {
		t.Fatal("changed listing hidden from recheck", group.Total)
	}
}

// Simulate the failure window after the client commits a command and before a
// worker can ever see it. No provider request is needed to recover this search.
func TestPendingWorkSurvivesProcessRestart(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	conn, e := pgx.Connect(ctx, os.Getenv("JOBS_TEST_DATABASE_URL"))
	require(t, e)
	defer conn.Close(context.Background())
	tx, e := conn.Begin(ctx)
	require(t, e)
	defer tx.Rollback(context.Background())
	q := db.New(tx)
	s, e := q.NewSearch(ctx, db.NewSearchParams{ID: uuid.NewString(), Criteria: core.Filter{Role: "Curator", Cadence: "manual", Work: "any", Contract: "any", Currency: "EUR"}})
	require(t, e)
	receipt, e := a.enqueue(ctx, tx, s, uuid.NewString(), "")
	require(t, e)
	require(t, a.Stop())
	require(t, tx.Commit(ctx))
	r, e := db.New(a.Pool).Run(ctx, receipt.Run)
	require(t, e)
	if r.Status != "queued" {
		t.Fatal("request executed before it became visible")
	}
	require(t, a.Start(context.Background()))
	r = waitFor(t, a, receipt.Run)
	if r.Status != "done" {
		t.Fatalf("queued work did not recover: %s", r.Status)
	}
}

type batchFailure struct {
	pgx.BatchResults
	err    error
	closes int
}

func (b *batchFailure) QueryRow() pgx.Row { return b }
func (b *batchFailure) Scan(...any) error { return b.err }
func (b *batchFailure) Close() error {
	b.closes++
	return b.err
}

type batchDB struct {
	db.DBTX
	result pgx.BatchResults
}

func (b batchDB) SendBatch(context.Context, *pgx.Batch) pgx.BatchResults { return b.result }

func TestRejectedBatchIsClosedOnce(t *testing.T) {
	failed := &batchFailure{err: errors.New("batch rejected")}
	q := db.New(batchDB{result: failed})
	if _, err := storeAds(t.Context(), q, []find.Ad{{Source: "web"}}); !errors.Is(err, failed.err) {
		t.Fatalf("lost error %v", err)
	}
	if failed.closes != 1 {
		t.Fatalf("closed batch %d times", failed.closes)
	}
}

func TestCatalogPageMatchesFullQuery(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, e := a.Pool.Begin(ctx)
	require(t, e)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	person := uuid.NewString()
	exec := func(sql string, args ...any) { t.Helper(); _, err := tx.Exec(ctx, sql, args...); require(t, err) }
	exec(`INSERT INTO profiles(id,candidate) VALUES($1,'{}')`, person)
	exec(`INSERT INTO openings(id,source,quality,listing,title_terms,match_terms,closed,last_seen)
	 SELECT $1::text||n,CASE WHEN n=7 THEN 'manual' ELSE 'lever:'||$1::text END,CASE WHEN n=7 THEN 2 ELSE 3 END,
	 jsonb_build_object('title','Teacher '||n),'teacher','teacher',n=8,
	 CASE WHEN n=9 THEN now()-interval '16 days' ELSE now() END FROM generate_series(1,56) n`, person)
	exec(`INSERT INTO applications(profile,opening,stage,profile_rev,opening_rev,packet,next_action)
	 VALUES ($1,$1||'1','dismissed',1,1,'{}','Unsupported location'),($1,$1||'2','saved',1,1,'{}','Check salary')`, person)
	exec(`INSERT INTO crawl_boards(source,provider,slug,origin,checked)
	 VALUES ('lever:'||$1,'lever',$1,'selected',now()+interval '1 minute')`, person)
	for _, profile := range []string{"", person} {
		seen := map[string]bool{}
		for _, offset := range []int32{0, 40} {
			p := db.ResultsParams{View: "discover", Person: profile, Bucket: "all", SkipRows: offset}
			want, err := q.Results(ctx, p)
			require(t, err)
			got, err := results(ctx, q, p, nil)
			require(t, err)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("catalog differs from ranked query at offset %d", offset)
			}
			for _, r := range got {
				if seen[r.ID] {
					t.Fatal("opening repeated across pages")
				}
				seen[r.ID] = true
				if r.ID == person+"2" && profile != "" && (r.Stage != "saved" || r.NextAction != "Check salary" || !r.Stale) {
					t.Fatal("missing saved state", r)
				}
			}
		}
		if seen[person+"1"] != (profile == "") || !seen[person+"2"] || seen[person+"7"] || seen[person+"8"] || seen[person+"9"] {
			t.Fatal("profile visibility, expiry or manual exclusion failed")
		}
	}
}

func TestManualEntryIsNotAProviderPosting(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	url := "https://example.org/careers/" + uuid.NewString()
	j, e := find.Validate(core.Listing{Title: "Teacher", URL: url})
	require(t, e)
	q := db.New(a.Pool)
	if _, e = saveAd(ctx, q, find.Ad{Job: j, Source: "web", Native: find.Identity(url), Quality: 1}); e == nil {
		t.Fatal("web excerpt accepted")
	}
	o, e := a.Import(ctx, ImportInput{Job: j})
	require(t, e)
	update := ImportInput{ID: o.ID, Rev: o.Rev, Job: j}
	update.Job.Company = "A public museum"
	saved, e := a.Import(ctx, update)
	require(t, e)
	if saved.ID != o.ID || saved.Rev != o.Rev+1 {
		t.Fatal("manual identity changed")
	}
	if _, e = a.Import(ctx, update); !errors.Is(e, conflict) {
		t.Fatal("stale edit", e)
	}
	if _, e = a.Import(ctx, ImportInput{Job: j}); e == nil {
		t.Fatal("duplicate overwrote review")
	}
	update.Rev = saved.Rev
	update.Job.Title = "Guide"
	_, e = a.Import(ctx, update)
	require(t, e)
	kept, e := q.Opening(ctx, o.ID)
	require(t, e)
	if kept.Listing.Title != "Guide" || kept.Source != "manual" {
		t.Fatal("manual edit lost")
	}
	for _, source := range []string{"", "manual"} {
		w, err := a.Workspace(ctx, Selection{Source: source, View: "discover", Term: "Guide"})
		require(t, err)
		found := false
		for _, card := range w.Jobs {
			if card.ID == o.ID {
				found = true
			}
		}
		if found != (source == "manual") {
			t.Fatal("manual entry in the wrong catalog", source)
		}
	}
	update.Rev = kept.Rev
	update.Job.URL += "/other"
	if _, e = a.Import(ctx, update); !errors.Is(e, conflict) {
		t.Fatal("retargeted listing")
	}
}

func TestPipelineDueFilter(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	exec := func(sql string, args ...any) { t.Helper(); _, err := tx.Exec(ctx, sql, args...); require(t, err) }
	id := uuid.NewString()
	exec(`INSERT INTO profiles(id,candidate) VALUES($1,'{}')`, id)
	exec(`INSERT INTO openings(id,source,quality,listing,title_terms,match_terms)
  SELECT $1::text||n,'manual',2,jsonb_build_object('title','Designer '||n),'designer','designer' FROM generate_series(1,8) n`, id)
	exec(`INSERT INTO applications(profile,opening,stage,profile_rev,opening_rev,packet,follow_up)
  SELECT $1,$1::text||n,s,1,1,'{}',d FROM (VALUES
   (1,'applied','2026-03-03'),(2,'offer','2026-03-01'),(3,'interview','2026-03-02'),(4,'interview','2026-03-04'),
   (5,'withdrawn','2026-01-10'),(6,'rejected','2025-02-01'),(7,'saved','2026-03-01'),(8,'applied','')
  ) v(n,s,d)`, id)
	for _, due := range []string{"2026-02-01", "2026-03-01", "2026-03-03", "2026-04-04"} {
		stats, e := q.Counts(ctx, db.CountsParams{Profile: id, ProfileRev: 1, Today: due})
		require(t, e)
		rows, e := q.Results(ctx, db.ResultsParams{View: "pipeline", Person: id, Bucket: "all", DueBy: due})
		require(t, e)
		if int64(len(rows)) != stats.Due || (due == "2026-03-03" && (len(rows) != 3 || rows[0].ID != id+"2" || rows[2].ID != id+"1")) {
			t.Fatal(due, stats, rows)
		}
	}
	all, e := q.Results(ctx, db.ResultsParams{View: "pipeline", Person: id, Bucket: "all"})
	require(t, e)
	if len(all) != 7 {
		t.Fatal(all)
	}
}

func TestWorkdayDisplayNameWithoutCatalog(t *testing.T) {
	const site = "studio.wd3.StudioCareers"
	for _, tc := range []struct{ source, company, expected string }{
		{"workday:" + site, site, site},
		{"workday:" + site, "River Studio", "River Studio"},
		{"workday:other.wd3.External", "other.wd3.External", "other.wd3.External"},
		{"manual", site, site},
	} {
		in := core.Listing{Company: tc.company, Title: "Designer"}
		got := displayListing(tc.source, in)
		if got.Company != tc.expected || got.Title != in.Title || in.Company != tc.company {
			t.Error(tc, got)
		}
	}
}
