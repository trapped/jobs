package app

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

// Pages are committed independently. No multi-page board may prove
// omissions on a retry, an overlapping page or an incomplete inventory.
func TestPageEvidence(t *testing.T) {
	start := timestamp(time.Now().Add(-time.Hour))
	first := boardProgress(db.CrawlBoard{}, find.Batch{Page: &find.Page{Total: 3, IDs: []string{"a", "b"}}, NextOffset: 1}, start)
	if first.Complete || !first.Success || first.ScanTotal != 3 || len(first.ScanIds) != 2 {
		t.Fatal(first)
	}
	row := db.CrawlBoard{NextOffset: first.NextOffset, ScanTotal: first.ScanTotal, ScanStarted: first.ScanStarted, ScanIds: first.ScanIds}
	at := timestamp(time.Now())
	retry := boardProgress(row, find.Batch{NextOffset: 1, Warning: "provider unavailable"}, at)
	if retry.Success || retry.Complete || retry.NextOffset != 1 || retry.ScanTotal != 3 || len(retry.ScanIds) != 2 {
		t.Fatal(retry)
	}
	for _, test := range []struct {
		last find.Page
		want bool
	}{
		{find.Page{Total: 3, IDs: []string{"c"}}, true},
		{find.Page{Total: 3, IDs: []string{"b"}}, false},
		{find.Page{Total: 3, IDs: []string{"c"}, Partial: true}, false},
		{find.Page{Total: 3, IDs: []string{"c"}, Sample: true}, false},
		{find.Page{Total: 4, IDs: []string{"c", "d"}}, false},
		{find.Page{Total: 2}, false},
	} {
		got := boardProgress(row, find.Batch{Page: &test.last}, at)
		if got.Complete != test.want || len(got.ScanIds) > 0 || got.ScanTotal != 0 || got.ScanStarted != start {
			t.Errorf("%+v => %+v", test, got)
		}
	}
}

func TestPagedCatalogExpiry(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	start, err := q.WriteTime(ctx)
	require(t, err)
	key := uuid.NewString()
	source := "eures:job-days"
	entries := make([]find.Ad, 3)
	for i, id := range []string{"current", "past", "missing"} {
		j := core.Listing{Title: "Process Engineer", Company: "Workshop", URL: "https://europeanjobdays.eu/en/job/" + key + "-" + id, Location: "Italy", Expires: start.Time.UTC().Format(time.DateOnly)}
		if i == 1 {
			j.Expires = "2000-12-01"
		}
		entries[i] = find.Ad{Job: j, Source: source, Native: key + id, Quality: 3}
	}
	rows, err := storeAds(ctx, q, entries)
	require(t, err)
	ids := []string{rows[0].ID, rows[1].ID, rows[2].ID}
	visible := func(want int) {
		t.Helper()
		var n int
		require(t, tx.QueryRow(ctx, `SELECT count(*) FROM catalog_openings WHERE id=ANY($1) AND available`, ids).Scan(&n))
		if n != want {
			t.Fatalf("expected %d, got %d", want, n)
		}
	}
	visible(2)
	past, err := q.Opening(ctx, ids[1])
	require(t, err)
	if past.Closed || !closed(past) {
		t.Fatal("expiry not immediate")
	}
	require(t, q.ExpireVacancies(ctx))
	require(t, q.ExpireVacancies(ctx))
	past, err = q.Opening(ctx, ids[1])
	require(t, err)
	if !past.Closed || past.Rev != 2 {
		t.Fatal(past)
	}
	// The first page predates the final transaction but belongs to this sweep.
	for _, table := range []string{"openings", "postings"} {
		col := "id"
		if table == "postings" {
			col = "opening"
		}
		_, e := tx.Exec(ctx, "UPDATE "+table+" SET last_seen=now()-interval '2 hours' WHERE "+col+"=$1", ids[2])
		require(t, e)
	}
	require(t, q.MissingAds(ctx, db.MissingAdsParams{Source: source, ScanStarted: timestamp(start.Time.Add(-time.Hour))}))
	visible(1)
	for i, id := range ids {
		o, e := q.Opening(ctx, id)
		require(t, e)
		if o.Unlisted != (i == 2) || o.Closed != (i == 1) {
			t.Fatalf("bad availability for row %d", i)
		}
	}
}

// A slow or paused Workday worker cannot claim, hold up or double-read
// offers on either EURES board. Explicit watchlist reads share the lease.
func TestIndependentCrawlLanes(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	exec := func(query string) { t.Helper(); _, e := tx.Exec(ctx, query); require(t, e) }
	exec(`UPDATE crawl_boards SET due='infinity',retry_after=null`)
	exec(`UPDATE crawl_lanes SET lease='',lease_until='-infinity'`)
	_, err = addBoards(ctx, q, []core.Board{
		{Provider: "eures", Slug: "job-days"},
		{Provider: "eures", Slug: "slovakia"},
		{Provider: "workday", Slug: "sample.wd9.Engineering"},
		{Provider: "smartrecruiters", Slug: "SampleTestingEngineering"},
	}, "directory")
	require(t, err)
	exec(`UPDATE crawl_boards SET checked=now(),verified=now(),origin='directory',lease_until='-infinity',failures=0, next_offset=1, due=now()-interval '2 minutes' WHERE source IN ('eures:job-days','workday:sample.wd9.Engineering')`)
	exec(`UPDATE crawl_boards SET due=now()-interval '1 minute',origin='directory',checked=NULL,lease_until='-infinity' WHERE source='eures:slovakia'`)
	exec(`UPDATE crawl_boards SET due=now()-interval '1 hour',origin='discovery',checked=NULL,discovered=now(),lease_until='-infinity' WHERE source='smartrecruiters:SampleTestingEngineering'`)
	for _, lane := range []db.CrawlKind{db.CrawlKindWorkday, db.CrawlKindPaged, db.CrawlKindCatalog} {
		for _, want := range []int64{1, 0} {
			got, e := q.TakeCatalog(ctx, db.TakeCatalogParams{Lane: lane, Lease: uuid.NewString()})
			require(t, e)
			if got != want {
				t.Fatal(lane, got, want)
			}
		}
	}
	claim := func(lane db.CrawlKind, want string) {
		t.Helper()
		row, e := q.ClaimBoard(ctx, db.ClaimBoardParams{Lane: db.NullCrawlKind{Valid: true, CrawlKind: lane}, Lease: uuid.NewString()})
		require(t, e)
		if row.Source != want {
			t.Fatal(lane, row.Source, want)
		}
		if _, e = q.ClaimBoard(ctx, db.ClaimBoardParams{Target: want, Lease: uuid.NewString()}); e != pgx.ErrNoRows {
			t.Error("board already leased", e)
		}
	}
	claim(db.CrawlKindWorkday, "workday:sample.wd9.Engineering")
	claim(db.CrawlKindPaged, "eures:job-days")
	claim(db.CrawlKindPaged, "eures:slovakia")
	claim(db.CrawlKindPaged, "smartrecruiters:SampleTestingEngineering")
	_, err = addBoards(ctx, q, []core.Board{{Provider: "factorial", Slug: "studio.factorialhr.com"}}, "directory")
	require(t, err)
	exec("UPDATE crawl_boards SET due=now(),lease_until='-infinity' WHERE source='factorial:studio.factorialhr.com'")
	claim(db.CrawlKindPaged, "factorial:studio.factorialhr.com")
}

func TestResumedInventory(t *testing.T) {
	start := timestamp(time.Now().Add(-time.Hour))
	at := timestamp(time.Now())
	row := db.CrawlBoard{Provider: "workday", NextOffset: 2, ScanStarted: start, ScanTotal: 4, ScanIds: []string{"a", "b"}}
	for _, tc := range []struct {
		name     string
		page     find.Page
		complete bool
	}{
		{"prefix", find.Page{Total: 4, RowOffset: 2, Prefix: []string{"a"}, IDs: []string{"c", "d"}}, true},
		{"after provider pause", find.Page{Total: -1, RowOffset: 2, IDs: []string{"c", "d"}}, true},
		{"moved first page", find.Page{Total: 4, RowOffset: 2, Prefix: []string{"b"}, IDs: []string{"c", "d"}}, false},
		{"missing window", find.Page{Total: 4, RowOffset: 3, IDs: []string{"c", "d"}}, false},
		{"unseen prefix", find.Page{Total: 4, RowOffset: 2, Prefix: []string{"a", "b", "c"}, IDs: []string{"c", "d"}}, false},
		{"changed total", find.Page{Total: 5, RowOffset: 2, IDs: []string{"c", "d"}}, false},
		{"overlap", find.Page{Total: 4, RowOffset: 2, IDs: []string{"a", "d"}}, false},
	} {
		got := boardProgress(row, find.Batch{Page: &tc.page, Warning: "resumed"}, at)
		if got.Complete != tc.complete || got.ScanStarted != start || got.Complete != (got.Report == "") {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
	fresh := boardProgress(row, find.Batch{Complete: true}, at)
	if !fresh.Complete || fresh.ScanStarted.Valid || fresh.ScanTotal != 0 || len(fresh.ScanIds) > 0 {
		t.Fatal("fresh full read must not inherit stale evidence", fresh)
	}
}

func TestConfirmListing(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	key := uuid.NewString()
	ad := find.Ad{Source: "ashby:" + key, Native: key, Quality: 3, Job: core.Listing{
		URL: "https://jobs.ashbyhq.com/solar/" + key, Title: "Process Engineer", Company: "Workshop", Location: "Rome, Italy",
		Description: "Design a low-emission manufacturing process for a small engineering team.",
		Pay:         core.Pay{Low: 64000, High: 82000, Currency: "EUR", Period: "year"},
	}}
	initial, err := saveAd(ctx, q, ad)
	require(t, err)
	check := func(input find.Ad, rev int, closed bool) {
		t.Helper()
		o, e := q.Opening(ctx, initial.ID)
		require(t, e)
		if int(o.Rev) != rev || o.Closed != closed || o.Quality != 3 || o.FirstSeen != initial.FirstSeen || o.Source != input.Source ||
			o.Listing.Title != input.Job.Title || o.Listing.Description != input.Job.Description || o.Listing.Pay != input.Job.Pay {
			t.Fatalf("unexpected revision %d, closed %t, source %s", o.Rev, o.Closed, o.Source)
		}
		var valid bool
		require(t, tx.QueryRow(ctx, `SELECT o.listing_digest=sha256(jsonb_send(o.listing)) AND o.last_seen=now()
		  AND NOT o.unlisted AND c.last_seen=o.last_seen AND c.source=o.source AND c.closed=o.closed
		  AND NOT c.unlisted AND c.title=o.listing->>'title' AND p.missing=0 AND p.last_seen=now()
		  AND p.url=o.listing->>'url' AND (SELECT count(*) FROM revisions WHERE opening=o.id)=o.rev
		  AND EXISTS(SELECT FROM revisions WHERE opening=o.id AND rev=o.rev AND listing=o.listing)
		  FROM openings o JOIN catalog_cards c USING(id) JOIN postings p ON p.opening=o.id
		  WHERE o.id=$1 AND p.source=$2 AND p.native_id=$3`, o.ID, input.Source, input.Native).Scan(&valid))
		if !valid {
			t.Fatalf("inconsistent observation, card or history for revision %d", rev)
		}
	}
	save := func(input find.Ad) {
		t.Helper()
		o, e := saveAd(ctx, q, input)
		require(t, e)
		if o.ID != initial.ID {
			t.Fatalf("identity changed on repeat %s", o.ID)
		}
	}
	check(ad, 1, false)
	for _, legacy := range []bool{true, false} {
		_, err = tx.Exec(ctx, `UPDATE openings SET listing_digest=CASE WHEN $2 THEN NULL ELSE listing_digest END,
			last_seen=now()-interval '16 days',unlisted=true WHERE id=$1`, initial.ID, legacy)
		require(t, err)
		_, err = tx.Exec(ctx, `UPDATE postings SET last_seen=now()-interval '16 days',missing=1 WHERE opening=$1`, initial.ID)
		require(t, err)
		save(ad)
		check(ad, 1, false)
	}
	first := ad
	ad.Job.Description += " Responsibility for estimates and bids."
	save(ad)
	check(ad, 2, false)
	ad.Job.Pay.High += 4000
	save(ad)
	check(ad, 3, false)
	first.Source = "manual"
	first.Quality = 2
	save(first)
	check(ad, 3, false)
	ad.Native = uuid.NewString()
	save(ad)
	check(ad, 3, false)
	ad.Job.Title = "Senior Process Engineer"
	save(ad)
	check(ad, 4, false)
	_, err = tx.Exec(ctx, `UPDATE postings SET missing=2 WHERE opening=$1`, initial.ID)
	require(t, err)
	require(t, q.CloseMissing(ctx, ad.Source))
	o, err := q.Opening(ctx, initial.ID)
	require(t, err)
	if !o.Closed || o.Rev != 5 {
		t.Fatal("missing job must close once")
	}
	save(ad)
	check(ad, 6, false)
	save(ad)
	check(ad, 6, false)
	ad.Source = "ashby:rebranded-" + key
	save(ad)
	check(ad, 6, false)
}

func TestOverdueEuresDuringPortfolioSweep(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	_, err = addBoards(ctx, q, []core.Board{{Provider: "eures", Slug: "portal"}, {Provider: "dover", Slug: "solar"}, {Provider: "dover", Slug: "lunar"}}, "directory")
	require(t, err)
	exec := func(query string) { t.Helper(); _, e := tx.Exec(ctx, query); require(t, e) }
	exec(`UPDATE crawl_boards SET due='infinity',retry_after=null`)
	exec(`UPDATE crawl_boards SET due=now()-interval '1 day',lease_until='-infinity',origin='directory',checked=null WHERE source IN ('dover:solar','dover:lunar')`)
	exec(`UPDATE crawl_boards SET due=now()-interval '6 minutes',lease_until='-infinity',origin='directory',checked=now()-interval '7 minutes' WHERE source='eures:portal'`)
	claim := func(want string) {
		t.Helper()
		r, e := q.ClaimBoard(ctx, db.ClaimBoardParams{Lane: db.NullCrawlKind{Valid: true, CrawlKind: db.CrawlKindPaged}, Lease: uuid.NewString()})
		require(t, e)
		if r.Source != want {
			t.Fatal(r.Source, want)
		}
	}
	claim("eures:portal")
	exec(`UPDATE crawl_boards SET retry_after=now()+interval '60 minutes' WHERE source='dover:lunar'`)
	if _, e := q.ClaimBoard(ctx, db.ClaimBoardParams{Target: "dover:solar", Lease: uuid.NewString()}); e != pgx.ErrNoRows {
		t.Error("shared host cooldown", e)
	}
	exec(`UPDATE crawl_boards SET due=now()-interval '1 minute',lease_until='-infinity' WHERE source='eures:portal'`)
	exec(`UPDATE crawl_boards SET retry_after=null,verified=now()-interval '3 hours',checked=now()-interval '3 hours',next_offset=20,due=now()-interval '150 minutes' WHERE source='dover:lunar'`)
	claim("dover:lunar")
	claim("dover:solar")
	claim("eures:portal")
}

func TestExplicitWithdrawalPreservesOtherIDs(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	key := uuid.NewString()
	source := "tech:" + key
	add := func(id, link string) string {
		t.Helper()
		ad := find.Ad{Source: source, Native: id, Quality: 3, Job: core.Listing{
			URL: "https://careers.example.org/jobs/" + key + "/" + link, Title: "Process Engineer", Company: "Workshop", Location: "Rome, Italy",
			Description: "Work on a new manufacturing process with a small engineering team.",
		}}
		o, e := saveAd(ctx, q, ad)
		require(t, e)
		return o.ID
	}
	one := add("1", "one")
	alias := add("2", "one")
	two := add("3", "two")
	if one != alias || two == one {
		t.Fatal("alias")
	}
	mark := func(id string, closed bool, rev int32) {
		t.Helper()
		require(t, q.WithdrawPostings(ctx, db.WithdrawPostingsParams{Source: source, NativeIds: []string{id}}))
		require(t, q.CloseMissing(ctx, source))
		for _, k := range []string{one, two} {
			o, e := q.Opening(ctx, k)
			require(t, e)
			if o.Closed != (closed && k == one) || k == one && o.Rev != rev || k == two && o.Rev != 1 {
				t.Fatal(id, o.Closed, o.Rev)
			}
		}
	}
	mark("1", false, 1)
	mark("unrelated", false, 1)
	mark("2", true, 2)
	mark("2", true, 2)
	if one != add("2", "one") {
		t.Fatal("identity changed")
	}
	mark("1", false, 3)
	known, e := q.KnownReferences(ctx, source)
	require(t, e)
	if len(known) != 2 || known[0] != "2" || known[1] != "3" {
		t.Fatal(known)
	}
}

func TestBackgroundWritePressure(t *testing.T) {
	var a App
	end := time.Now()
	a.observeWrite(end.Add(-20*time.Second), end, 1000, false)
	a.observeWrite(end.Add(-time.Second), end, 0, false)
	if a.busy() {
		t.Fatal("normal write rate")
	}
	a.observeWrite(end.Add(-5*time.Second), end, 1, false)
	if !a.busy() || a.resumeCrawl.Load() != end.Add(20*time.Second).UnixMilli() {
		t.Fatal("slow commit")
	}
	// An otherwise healthy YC stream can still fetch one detail every
	// four seconds. The bulk workers honor the original pause.
	if a.laneBusy(db.CrawlKindYc) || !a.laneBusy(db.CrawlKindPaged) || !a.laneBusy(db.CrawlKindWorkday) {
		t.Fatal("bulk upload pressure crossed lanes")
	}
	if n, e := a.syncCatalog(t.Context(), db.CrawlKindTech); n != 0 || e != nil {
		t.Fatal(n, e)
	}
	if n, e := a.explorePortfolios(t.Context()); n != 0 || e != nil {
		t.Fatal(n, e)
	}
	a.observeWrite(end.Add(-time.Minute), end, 25, true)
	a.observeWrite(end.Add(-5*time.Second), end, 10, true)
	if a.resumeCrawl.Load() != end.Add(2*time.Minute).UnixMilli() || a.resumeYC.Load() != a.resumeCrawl.Load() {
		t.Fatal("longer delay lost")
	}
	if n, e := a.syncCatalog(t.Context(), db.CrawlKindYc); n != 0 || e != nil {
		t.Fatal(n, e)
	}
	a.resumeCrawl.Store(end.Add(-time.Millisecond).UnixMilli())
	a.resumeYC.Store(end.Add(-time.Millisecond).UnixMilli())
	if a.busy() || a.laneBusy(db.CrawlKindYc) {
		t.Fatal("delay didn't expire")
	}
}

func TestRecoveredPortfolioBoardGetsOneEarlyRetry(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	exec := func(sql string) { t.Helper(); _, e := tx.Exec(ctx, sql); require(t, e) }
	names := []string{"recovered", "regular", "repeated", "limited"}
	for i, name := range names {
		group := "tech"
		if i == 1 || i == 3 {
			group = "sequoia"
		}
		b := core.Board{Provider: "greenhouse", Slug: name}
		m := find.Member{Key: name + ".example.org", Domain: name + ".example.org", Funds: []string{group}, Name: name, Boards: []core.Board{b}}
		require(t, includeMembers(ctx, q, []find.Member{m}, false))
	}
	exec(`UPDATE crawl_boards SET due='infinity',retry_after=null`)
	exec(`UPDATE crawl_boards SET due=now()-interval '5 days',lease_until='-infinity',checked=now()-interval '6 days',failures=1,verified=null WHERE provider='greenhouse' AND slug IN ('recovered','regular','repeated','limited')`)
	exec(`UPDATE crawl_boards SET verified=checked,failures=0,due=now()-interval '1 hour' WHERE source='greenhouse:regular'`)
	exec(`UPDATE crawl_boards SET failures=2 WHERE source='greenhouse:repeated'`)
	exec(`UPDATE crawl_boards SET retry_after=now()+interval '1 hour' WHERE source='greenhouse:limited'`)
	claim := func() (db.CrawlBoard, error) {
		return q.ClaimBoard(ctx, db.ClaimBoardParams{FirstCheckFunds: []string{"tech"}, Lane: db.NullCrawlKind{Valid: true, CrawlKind: db.CrawlKindCatalog}, Lease: uuid.NewString()})
	}
	if _, err := claim(); err != pgx.ErrNoRows {
		t.Fatal("tenant retry bypassed shared cooldown", err)
	}
	exec(`UPDATE crawl_boards SET retry_after=NULL,due='infinity' WHERE source='greenhouse:limited'`)
	for _, want := range []string{"recovered", "regular", "repeated"} {
		got, err := claim()
		if err != nil || got.Source != "greenhouse:"+want {
			t.Fatal(got.Source, err, want)
		}
	}
}

// A prepared claim can serve many lanes over its lifetime. Each execution
// sees the current cooldowns, including affected siblings of the tenant
// that supplied the retry time. Unrelated providers can still be claimed.
func TestClaimDuringProviderPause(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, e := a.Pool.Begin(ctx)
	require(t, e)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	exec := func(s string) { t.Helper(); _, err := tx.Exec(ctx, s); require(t, err) }
	exec(`SET LOCAL plan_cache_mode=force_generic_plan`)
	exec(`UPDATE crawl_boards SET due='infinity',retry_after=NULL`)
	exec(`INSERT INTO crawl_boards(source,provider,slug,origin,due)
	 SELECT 'greenhouse:pause-'||n,'greenhouse','pause-'||n,'selected',now()-interval '2 hours' FROM generate_series(1,500) n`)
	exec(`INSERT INTO crawl_boards(source,provider,slug,origin) VALUES ('ashby:unaffected','ashby','unaffected','directory')`)
	exec(`UPDATE crawl_boards SET retry_after=now()+interval '10 minutes' WHERE source='greenhouse:pause-1'`)
	claim := func(target string) (db.CrawlBoard, error) {
		p := db.ClaimBoardParams{Target: target, Lease: uuid.NewString()}
		if target == "" {
			p.Lane = db.NullCrawlKind{Valid: true, CrawlKind: db.CrawlKindCatalog}
		}
		return q.ClaimBoard(ctx, p)
	}
	first, err := claim("")
	if err != nil || first.Source != "ashby:unaffected" {
		t.Fatal(first.Source, err)
	}
	if _, err = claim(""); err != pgx.ErrNoRows {
		t.Fatal("paused provider scheduled", err)
	}
	if _, err = claim("greenhouse:pause-400"); err != pgx.ErrNoRows {
		t.Fatal("target bypassed pause", err)
	}
	exec(`UPDATE crawl_boards SET retry_after=now()-interval '1 second' WHERE source='greenhouse:pause-1'`)
	if b, e := claim("greenhouse:pause-400"); e != nil || b.Source != "greenhouse:pause-400" {
		t.Fatal(b.Source, e)
	}
	if b, e := claim(""); e != nil || b.Provider != "greenhouse" || b.Source == "greenhouse:pause-400" {
		t.Fatal(b.Source, e)
	}
	exec(`UPDATE crawl_boards SET retry_after=now()+interval '20 minutes' WHERE source='greenhouse:pause-375'`)
	if _, e := claim(""); e != pgx.ErrNoRows {
		t.Fatal("did not see new pause", e)
	}
}

func TestNewBoardFamiliesShareProviderLimits(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	for _, provider := range []string{"omnihr", "moka", "talentio", "greeting", "werecruit", "humi", "homerun"} {
		_, err = tx.Exec(ctx, `INSERT INTO crawl_boards(source,provider,slug,origin,retry_after)
      VALUES ($1||':pause-a',$1,'pause-a','directory',now()+interval '1 hour'),
      ($1||':pause-b',$1,'pause-b','directory',NULL)`, provider)
		require(t, err)
		wait, e := q.BoardWait(ctx, provider+":pause-b")
		require(t, e)
		if wait.RetryAfter.Valid != (provider != "homerun") {
			t.Errorf("%s unexpected sibling pause %+v", provider, wait)
		}
	}
}

func TestFirstEngineeringVisit(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	exec := func(query string) { t.Helper(); _, e := tx.Exec(ctx, query); require(t, e) }
	_, err = addBoards(ctx, q, []core.Board{
		{Provider: "eures", Slug: "job-days"},
		{Provider: "smartrecruiters", Slug: "assystem"},
		{Provider: "smartrecruiters", Slug: "OtherEngineering"},
		{Provider: "werecruit", Slug: "thepenier-pharma-cosmetics.fr"},
		{Provider: "humi", Slug: "nanoone"},
		{Provider: "humi", Slug: "bqewaterinc"},
		{Provider: "moka", Slug: "sgs.social.74103"},
		{Provider: "moka", Slug: "fapon.social.146351"},
	}, "directory")
	require(t, err)
	exec(`UPDATE crawl_boards SET due='infinity',retry_after=NULL,lease_until='-infinity',retry_requested=false`)
	exec(`UPDATE crawl_boards SET due=now(),origin='directory',checked=NULL,verified=NULL,failures=0 WHERE source IN (
 'eures:job-days','smartrecruiters:assystem','smartrecruiters:OtherEngineering',
 'werecruit:thepenier-pharma-cosmetics.fr','humi:nanoone','humi:bqewaterinc','moka:sgs.social.74103')`)
	exec(`UPDATE crawl_boards SET due=now()-interval '6 minutes' WHERE source='eures:job-days'`)
	exec(`UPDATE crawl_boards SET due=now()-interval '8 hours' WHERE source='smartrecruiters:OtherEngineering'`)
	exec(`UPDATE crawl_boards SET origin='discovery',due=now()-interval '2 minutes' WHERE source='smartrecruiters:assystem'`)
	exec(`UPDATE crawl_boards SET origin='selected',due=now()-interval '10 minutes' WHERE source='humi:bqewaterinc'`)
	exec(`UPDATE crawl_boards SET checked=now()-interval '1 hour',verified=now()-interval '1 hour',next_offset=6 WHERE source='humi:nanoone'`)
	exec(`UPDATE crawl_boards SET retry_after=now()+interval '1 hour' WHERE source='moka:fapon.social.146351'`)
	claim := func(want string) {
		t.Helper()
		b, e := q.ClaimBoard(ctx, db.ClaimBoardParams{Lane: db.NullCrawlKind{Valid: true, CrawlKind: db.CrawlKindPaged}, Lease: uuid.NewString(), SeedTurn: true, InitialSources: []string{"smartrecruiters:assystem", "werecruit:thepenier-pharma-cosmetics.fr", "humi:nanoone", "moka:sgs.social.74103"}})
		if want == "" && e == pgx.ErrNoRows {
			return
		}
		require(t, e)
		if b.Source != want {
			t.Fatalf("expected %q got %q", want, b.Source)
		}
		if want == "humi:nanoone" && b.NextOffset != 6 {
			t.Fatal("lost the saved page")
		}
	}
	claim("humi:bqewaterinc")
	claim("eures:job-days")
	// An existing spelling from discovery is still the registry key.
	claim("smartrecruiters:assystem")
	claim("werecruit:thepenier-pharma-cosmetics.fr")
	claim("smartrecruiters:OtherEngineering")
	// Normal scheduling resumes once an engineering board was checked.
	claim("humi:nanoone")
	claim("")
	exec(`UPDATE crawl_boards SET retry_after=now()-interval '1 minute' WHERE source='moka:fapon.social.146351'`)
	claim("moka:sgs.social.74103")
	claim("")
}

// An initial sweep can contain thousands of boards on a single ATS.
// New readers get an early observation, never repeated priority retries.
func TestFirstProviderVisit(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	exec := func(sql string) { t.Helper(); _, e := tx.Exec(ctx, sql); require(t, e) }
	_, err = addBoards(ctx, q, []core.Board{
		{Provider: "smartrecruiters", Slug: "OldQueue"},
		{Provider: "smartrecruiters", Slug: "Confirmed"},
		{Provider: "pyjama", Slug: "first"},
		{Provider: "pyjama", Slug: "second"},
		{Provider: "pyjama", Slug: "third"},
		{Provider: "pyjama", Slug: "fourth"},
	}, "directory")
	require(t, err)
	exec(`UPDATE crawl_boards SET due='infinity',retry_after=NULL,lease_until='-infinity',retry_requested=false`)
	exec(`UPDATE crawl_boards SET checked=NULL,verified=NULL,failures=0,origin='directory' WHERE provider='pyjama' OR source='smartrecruiters:OldQueue'`)
	exec(`UPDATE crawl_boards SET checked=now(),verified=now() WHERE source='smartrecruiters:Confirmed'`)
	exec(`UPDATE crawl_boards SET due=now()-interval '2 days' WHERE source='smartrecruiters:OldQueue'`)
	exec(`UPDATE crawl_boards SET due=now() WHERE source='pyjama:fourth'`)
	claim := func(first bool, want string) {
		t.Helper()
		lease := uuid.NewString()
		row, e := q.ClaimBoard(ctx, db.ClaimBoardParams{Lane: db.NullCrawlKind{Valid: true, CrawlKind: db.CrawlKindPaged}, Lease: lease, FirstProvider: first})
		require(t, e)
		if row.Source != want {
			t.Fatalf("expected %q got %q", want, row.Source)
		}
		_, e = tx.Exec(ctx, `UPDATE crawl_boards SET lease_until='-infinity',lease='' WHERE lease=$1`, lease)
		require(t, e)
	}
	const old = "smartrecruiters:OldQueue"
	const newer = "pyjama:fourth"
	claim(false, old)
	claim(true, newer)
	exec(`UPDATE crawl_boards SET origin='selected' WHERE source='smartrecruiters:OldQueue'`)
	claim(true, old)
	exec(`UPDATE crawl_boards SET origin='directory' WHERE source='smartrecruiters:OldQueue'`)
	exec(`UPDATE crawl_boards SET retry_after=now()+interval '1 hour' WHERE source='pyjama:fourth'`)
	claim(true, old)
	exec(`UPDATE crawl_boards SET retry_after=NULL WHERE source='pyjama:fourth'`)
	exec(`UPDATE crawl_boards SET checked=now(),verified=now() WHERE source='pyjama:first'`)
	claim(true, old)
	exec(`UPDATE crawl_boards SET checked=now(),verified=NULL,failures=4 WHERE source IN ('pyjama:first','pyjama:second')`)
	claim(true, newer)
	exec(`UPDATE crawl_boards SET checked=now(),verified=NULL,failures=1 WHERE source='pyjama:third'`)
	claim(true, old)
}

// Ten detail reads per page on a thousand-job site must not incur
// the generic hour-long bulk interval after every ten records.
func TestDedicatedPhenomSchedule(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	const fast = "phenom:careers.hpe.com.us.en"
	const general = "phenom:jobs.thermofisher.com.global.en"
	_, err = addBoards(ctx, q, []core.Board{{Provider: "phenom", Slug: "careers.hpe.com.us.en"}, {Provider: "phenom", Slug: "jobs.thermofisher.com.global.en"}}, "directory")
	require(t, err)
	_, err = tx.Exec(ctx, `UPDATE crawl_boards SET due=case when source=$1 then now()-interval '2 hours' when source=$2 then now() else 'infinity' end,lease_until='-infinity',retry_after=null,failures=0,next_offset=0`, fast, general)
	require(t, err)
	for _, tc := range []struct {
		source string
		lane   db.CrawlKind
		delay  int
	}{
		{general, db.CrawlKindPaged, 3600},
		{fast, db.CrawlKindTech, 30},
	} {
		r, e := q.ClaimBoard(ctx, db.ClaimBoardParams{Lease: uuid.NewString(), Lane: db.NullCrawlKind{CrawlKind: tc.lane, Valid: true}, DedicatedSources: dedicatedSources})
		require(t, e)
		if r.Source != tc.source {
			t.Fatalf("%s read %s", tc.lane, r.Source)
		}
		if _, e = q.ClaimBoard(ctx, db.ClaimBoardParams{Target: r.Source, Lease: uuid.NewString()}); e != pgx.ErrNoRows {
			t.Error("board already leased", e)
		}
		observed := boardProgress(r, find.Batch{Page: &find.Page{Total: 100, IDs: []string{"1234567"}}, NextOffset: 1}, timestamp(time.Now()))
		n, e := q.FinishBoard(ctx, observed)
		require(t, e)
		var seconds int
		require(t, tx.QueryRow(ctx, `SELECT extract(epoch from due-now())::int FROM crawl_boards WHERE source=$1 AND next_offset=1 AND scan_total=100 AND scan_ids=ARRAY['1234567']::text[]`, r.Source).Scan(&seconds))
		if n != 1 || seconds != tc.delay {
			t.Error(tc.source, n, seconds)
		}
		observed.RetryAfter = timestamp(time.Now().Add(2 * time.Hour))
		second, err := q.ClaimBoard(ctx, db.ClaimBoardParams{Target: r.Source, Lease: uuid.NewString()})
		require(t, err)
		observed.Lease = second.Lease
		n, e = q.FinishBoard(ctx, observed)
		require(t, e)
		require(t, tx.QueryRow(ctx, `SELECT extract(epoch from due-now())::int FROM crawl_boards WHERE source=$1`, r.Source).Scan(&seconds))
		if n != 1 || seconds < 7100 {
			t.Error("lost provider pause", seconds)
		}
	}
}

// A stalled store must not consume a connection for each waiting feed.
// Waiting for a turn is cancellable independently of the active writer.
func TestBackgroundBoardWrites(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := new(App)
		ctx := t.Context()
		require(t, a.writer.acquire(ctx))
		if a.busy() {
			t.Fatal("fast write stopped discovery")
		}
		queued, cancel := context.WithCancel(ctx)
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- a.writer.acquire(queued) }()
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("two background writers entered")
		default:
		}
		time.Sleep(2 * time.Second)
		if !a.busy() || !a.laneBusy(db.CrawlKindYc) {
			t.Fatal("waiting for slow commit before throttling")
		}
		cancel()
		if err := <-done; err != context.Canceled {
			t.Fatal(err)
		}
		a.writer.release()
		if a.busy() {
			t.Fatal("in-flight signal did not clear")
		}
		require(t, a.writer.acquire(ctx))
		go func() { done <- a.writer.acquire(ctx) }()
		synctest.Wait()
		a.resumeCrawl.Store(time.Now().Add(time.Minute).UnixMilli())
		a.writer.release()
		require(t, <-done)
		a.writer.release()
		if !a.busy() || a.laneBusy(db.CrawlKindYc) {
			t.Fatal("finishing an import changed the completed-write cooldown")
		}
	})
}

func TestImportedHintsSurviveRepeatImports(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	hints := db.ImportPostingHintsParams{Source: "tech:cider", Ids: []string{"7777777777777777771", "7777777777777777771", "7777777777777777772"}}
	for range 2 {
		require(t, q.ImportPostingHints(ctx, hints))
	}
	known, err := q.KnownReferences(ctx, hints.Source)
	require(t, err)
	if len(known) != 2 || known[0] != hints.Ids[0] || known[1] != hints.Ids[2] {
		t.Fatalf("expected two distinct references, got %v", known)
	}
	other, err := q.KnownReferences(ctx, "tech:unrelated")
	require(t, err)
	if len(other) != 0 {
		t.Fatal("cross-board reference")
	}
	var found bool
	require(t, tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM postings WHERE source=$1) OR EXISTS (SELECT FROM crawl_boards WHERE source=$1)`, hints.Source).Scan(&found))
	if found {
		t.Fatal("a hint created a board or a listing")
	}
}
