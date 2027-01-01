package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

func TestPortfolioFilters(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	token := "company-" + uuid.NewString()
	other := "unrelated-" + token
	key := token + ".example.org"
	// Keep the empty baseline independent of TestBrowserSeed. A second
	// run of make verify can still have the shared Atomico brand fixture.
	group := []string{"bain", "norwest"}
	b := core.Board{Provider: "ashby", Slug: token, Name: "Alpha " + token}
	member := find.Member{Key: key, Name: b.Name, Domain: key, Funds: group, Boards: []core.Board{b}}
	q := db.New(a.Pool)
	require(t, includeMembers(ctx, q, []find.Member{member}, false))
	t.Cleanup(func() {
		_, err := a.Pool.Exec(context.WithoutCancel(ctx), "DELETE FROM portfolio_companies WHERE company=$1", key)
		require(t, err)
		_, err = a.Pool.Exec(context.WithoutCancel(ctx), "DELETE FROM crawl_boards WHERE provider='ashby' AND slug IN ($1,$2)", token, other)
		require(t, err)
	})
	source := b.Provider + ":" + b.Slug
	_, err := a.Pool.Exec(ctx, "UPDATE crawl_boards SET checked=now(),verified=now(),complete=true,due='infinity' WHERE source=$1", source)
	require(t, err)
	title := "Software Engineer " + token
	_, err = storeAds(ctx, q, []find.Ad{
		{Source: source, Native: "role", Quality: 3, Job: core.Listing{URL: "https://jobs.ashbyhq.com/" + token + "/posting", Title: title, Company: b.Name, Location: "Stockholm", Work: "unknown", Contract: "unknown", Pay: core.Pay{Period: "unknown"}}},
		{Source: "ashby:" + other, Native: token, Quality: 3, Job: core.Listing{URL: "https://jobs.ashbyhq.com/" + other + "/" + token, Title: title, Company: b.Name, Location: "Stockholm", Work: "unknown", Contract: "unknown", Pay: core.Pay{Period: "unknown"}}},
	})
	require(t, err)
	for _, fund := range group {
		out, err := a.Portfolios(ctx, PortfolioQuery{Fund: fund, Term: token, State: "verified"})
		require(t, err)
		if out.Fund != fund || out.Openings != 1 || out.Hiring != 1 {
			t.Fatal("incorrect portfolio counts", fund, out.Fund, out.Openings, out.Hiring)
		}
		if out.Total != 1 || len(out.Companies) != 1 || len(out.Companies[0].Boards) != 1 || out.Companies[0].Boards[0].Cached != 1 {
			t.Fatal(out.Total, out.Companies)
		}
		for _, term := range []string{"", `title:"Software Engineer"`, `location:Stockholm`} {
			w, err := a.Workspace(ctx, Selection{Source: "portfolio:" + fund, View: "discover", Term: term})
			require(t, err)
			if w.Network == nil || w.Network.ID != fund || w.Total != 1 || len(w.Jobs) != 1 || w.Jobs[0].Source != source {
				t.Fatal(fund, term, w.FilterError, w.Total)
			}
		}
	}
	combined, err := a.Portfolios(ctx, PortfolioQuery{Fund: "all", State: "hiring", Term: key})
	require(t, err)
	if combined.Total != 1 || len(combined.Companies) != 1 || combined.Companies[0].ID != key || !slices.Equal(combined.Companies[0].Funds, group) {
		t.Fatal("company in two funds missing or repeated", combined.Companies)
	}
	// The same saved criteria must resolve the live membership on each run.
	criteria := core.Filter{Portfolio: "bain", Role: `title:"` + title + `"`, Exact: true, TitleOnly: true, Work: "any", Contract: "any", Currency: "EUR", Cadence: "manual"}
	query, err := core.Compile(criteria)
	require(t, err)
	want := func(count int) {
		rows, _, e := matches(ctx, q, db.Search{Criteria: criteria}, query, &meter{})
		require(t, e)
		if len(rows) != count {
			t.Fatal(criteria.Portfolio, len(rows), count)
		}
	}
	want(1)
	criteria.Portfolio = "all"
	want(1)
	criteria.Portfolio = "bain"
	member.Boards = []core.Board{{Provider: "ashby", Slug: other}}
	require(t, includeMembers(ctx, q, []find.Member{member}, false))
	want(2)
	hiring, err := a.Portfolios(ctx, PortfolioQuery{Fund: "bain", State: "hiring"})
	require(t, err)
	if hiring.Total != 1 || hiring.Hiring != 1 || hiring.Openings != 2 || len(hiring.Companies[0].Boards) != 2 {
		t.Fatal(hiring.Total, hiring.Hiring, hiring.Openings, hiring.Companies)
	}
	criteria.Portfolio = "kindred"
	want(0)
	criteria.Portfolio = "unknown"
	if _, err = a.Search(ctx, SearchInput{Request: uuid.NewString(), Criteria: criteria}); err == nil {
		t.Fatal("unrecognized saved portfolio accepted")
	}
	empty, err := a.Workspace(ctx, Selection{Source: "portfolio:kindred", View: "discover"})
	require(t, err)
	if empty.Total != 0 || len(empty.Jobs) != 0 || empty.Network == nil {
		t.Fatal("empty portfolio exposed the catalog")
	}
	if _, err = a.Workspace(ctx, Selection{Source: "portfolio:anything", View: "discover"}); err == nil {
		t.Fatal("unknown group accepted")
	}
}

func TestYCSitemapCooldown(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	handle := "yc-" + uuid.NewString()
	_, err = addBoards(ctx, q, []core.Board{{Provider: "yc", Slug: handle}}, "directory")
	require(t, err)
	_, err = tx.Exec(ctx, `UPDATE crawl_control SET yc_due=now(),yc_pause=NULL`)
	require(t, err)
	a.Find.Public = &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://www.ycombinator.com/jobs/sitemap" || r.Method != "GET" {
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": []string{"7200"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	require(t, a.discoverYC(ctx, q))
	wait, err := q.BoardWait(ctx, "yc:"+handle)
	require(t, err)
	if !wait.RetryAfter.Valid || time.Until(wait.RetryAfter.Time) < 119*time.Minute {
		t.Fatal("sitemap cooldown missing", wait)
	}
	if _, err = q.ClaimBoard(ctx, db.ClaimBoardParams{Target: "yc:" + handle, Lease: uuid.NewString()}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("manual check ignored pause", err)
	}
	n, err := q.TakeYCSitemap(ctx)
	require(t, err)
	if n != 0 {
		t.Fatal("repeated sitemap")
	}
	if err = q.IncludeYCCompanies(ctx, []string{handle}); err != nil {
		t.Fatal(err)
	}
	require(t, q.ConnectYC(ctx))
	sources, err := portfolioScope(ctx, q, "yc")
	require(t, err)
	if !slices.Contains(sources.sources, "yc:"+handle) {
		t.Fatal("new company absent")
	}
}

func TestDirectoryToBoard(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	q := db.New(a.Pool)
	const fund = "a16z-hiring"
	a.policy.InvestorFeeds = []string{fund}
	slug := "orbit-" + uuid.NewString()
	domain := slug + ".example.org"
	require(t, q.EnsureFeeds(ctx, []string{fund}))
	t.Cleanup(func() {
		c := context.WithoutCancel(ctx)
		_, err := a.Pool.Exec(c, "DELETE FROM portfolio_companies WHERE company=$1", domain)
		require(t, err)
		_, err = a.Pool.Exec(c, "DELETE FROM crawl_boards WHERE provider='ashby' AND slug=$1", slug)
		require(t, err)
		_, err = a.Pool.Exec(c, "DELETE FROM portfolio_profiles WHERE fund=$1", fund)
		require(t, err)
		_, err = a.Pool.Exec(c, "DELETE FROM portfolio_feeds WHERE fund=$1", fund)
		require(t, err)
	})
	requests := 0
	a.Find.Public = &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.Method != "GET" || r.URL.Host != "jobs.a16z.com" || r.Header.Get("Authorization") != "" {
			t.Fatal(r.Method, r.URL)
		}
		var body string
		switch r.URL.Path {
		case "/companies":
			if requests > 1 {
				return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": []string{"96000"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
			}
			body = `<script>self.__next_f.push([1,"{\"companies\":[{\"id\":\"co123\",\"slug\":\"orbit\",\"domain\":\"` + domain + `\",\"name\":\"Orbit\",\"jobCount\":1}]}"])</script>`
		case "/jobs/orbit":
			body = `<script>self.__next_f.push([1,"{\"jobs\":[{\"company_id\":\"other\",\"apply_url\":\"https://jobs.lever.co/other/123\"},{\"company_id\":\"co123\",\"apply_url\":\"https://jobs.ashbyhq.com/` + slug + `/123\",\"title\":\"Fake title\"}]}"])</script>`
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	ok, err := a.updateDirectory(ctx, q, false)
	require(t, err)
	if !ok || requests != 1 {
		t.Fatal(ok, requests)
	}
	ok, err = a.updateDirectory(ctx, q, false)
	require(t, err)
	if ok {
		t.Fatal("feed read too soon")
	}
	ok, err = a.updateCompanyProfile(ctx, q, db.NextProfileParams{Enabled: []string{fund}, FirstVisit: true})
	require(t, err)
	if !ok || requests != 2 {
		t.Fatal(ok, requests)
	}
	check := func() {
		out, err := a.Portfolios(ctx, PortfolioQuery{Fund: "a16z", Term: domain, State: "all"})
		require(t, err)
		if out.Total != 1 || len(out.Companies) != 1 || len(out.Companies[0].Boards) != 1 {
			t.Fatal("membership", out.Companies)
		}
		b := out.Companies[0].Boards[0]
		if b.Board.Slug != slug || b.Checked != "" || b.Verified != "" || b.Cached != 0 {
			t.Fatal("directory created a vacancy or verified a board", b)
		}
	}
	check()
	_, err = a.Pool.Exec(ctx, "UPDATE portfolio_feeds SET due=now() WHERE fund=$1", fund)
	require(t, err)
	ok, err = a.updateDirectory(ctx, q, false)
	require(t, err)
	if !ok || requests != 3 {
		t.Fatal("feed did not retry")
	}
	_, err = a.Pool.Exec(ctx, "UPDATE portfolio_profiles SET due=now() WHERE fund=$1", fund)
	require(t, err)
	ok, err = a.updateCompanyProfile(ctx, q, db.NextProfileParams{Enabled: []string{fund}, FirstVisit: true})
	require(t, err)
	if ok || requests != 3 {
		t.Fatal("profile ignored provider cooldown")
	}
	check()
}

func TestBackfillPreservesVisibility(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	token := uuid.NewString()
	source := "greenhouse:" + token
	put := func(key string) string {
		rows, e := storeAds(ctx, q, []find.Ad{{Source: source, Quality: 3, Native: key, Job: core.Listing{URL: "https://job-boards.greenhouse.io/" + token + "/jobs/" + key, Title: "Proposal Engineer", Company: "Production", Location: "Ireland"}}})
		require(t, e)
		return rows[0].ID
	}
	first, second := put("344"), put("345")
	_, err = tx.Exec(ctx, "UPDATE catalog_build SET after_id='',ready=false")
	require(t, err)
	_, err = tx.Exec(ctx, "DELETE FROM catalog_cards WHERE source=$1", source)
	require(t, err)
	verify := func(ids ...string) {
		rows, e := tx.Query(ctx, "SELECT id FROM live_catalog WHERE source=$1 ORDER BY id", source)
		require(t, e)
		got, e := pgx.CollectRows(rows, pgx.RowTo[string])
		require(t, e)
		slices.Sort(ids)
		if !slices.Equal(ids, got) {
			t.Fatal(ids, got)
		}
	}
	verify(first, second)
	_, err = q.BuildCatalog(ctx, 1)
	require(t, err)
	verify(first, second)
	_, err = tx.Exec(ctx, "UPDATE openings SET unlisted=true WHERE id=$1", first)
	require(t, err)
	third := put("346")
	verify(second, third)
	for {
		n, e := q.BuildCatalog(ctx, 256)
		require(t, e)
		if n == 0 {
			break
		}
	}
	verify(second, third)
	_, err = tx.Exec(ctx, "UPDATE openings SET last_seen=now()-interval '16 days' WHERE id=$1", second)
	require(t, err)
	verify(third)
	_, err = tx.Exec(ctx, "UPDATE openings SET closed=true WHERE id=$1", third)
	require(t, err)
	verify()
}

func TestPortfolioCorrectionPreservesIndependentEvidence(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	const listed = "portfolio-owner.example.org"
	const unrelated = "portfolio-unrelated.example.org"
	const removed = "portfolio-historic.example.org"
	const newlyFound = "new-investor"
	const lost = "former-investor"
	const direct = "direct-investor"
	const tenant = "portfolio-owner-test"
	b := core.Board{Provider: "ashby", Slug: tenant}
	require(t, includeMembers(ctx, q, []find.Member{
		{Key: listed, Domain: listed, Name: "New owner", Funds: []string{lost, direct, newlyFound}, Boards: []core.Board{b}},
		{Key: unrelated, Domain: unrelated, Name: "Other owner", Funds: []string{lost}},
		{Key: removed, Domain: removed, Name: "Old portfolio URL", Funds: []string{lost}, Boards: []core.Board{b}},
	}, false))
	corrections := []find.Member{
		{Key: "@former:" + listed + ":1", Name: "Former startup", Funds: []string{lost, direct}},
		{Key: "@former:" + removed + ":2", Name: "Older startup", Funds: []string{lost}},
		{Key: listed, Name: "New owner", Domain: listed, Funds: []string{direct}},
	}
	require(t, includeMembers(ctx, q, corrections, false))
	for range 2 {
		require(t, detachFormerCompanies(ctx, q, corrections))
	}
	for _, f := range []string{lost, direct, newlyFound} {
		sources, e := portfolioScope(ctx, q, f)
		require(t, e)
		if slices.Contains(sources.sources, "ashby:"+tenant) != (f != lost) {
			t.Fatalf("%s: %v", f, sources)
		}
	}
	var companies int
	require(t, tx.QueryRow(ctx, `SELECT count(*) FROM portfolio_companies WHERE funds @> ARRAY[$1]::text[]`, lost).Scan(&companies))
	if companies != 3 {
		t.Fatal("unrelated employer or historical record lost", companies)
	}
}

func TestInterruptedBoardKeepsVerifiedPrefix(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	q := db.New(a.Pool)
	board := core.Board{Provider: "careers", Slug: "example-" + uuid.NewString() + ".org", Name: "Solar"}
	source := "careers:" + board.Slug
	_, err := addBoards(ctx, q, []core.Board{board}, "directory")
	require(t, err)
	t.Cleanup(func() {
		for _, statement := range []string{
			"DELETE FROM crawl_boards WHERE source=$1",
			"DELETE FROM revisions WHERE opening IN (SELECT opening FROM postings WHERE source=$1)",
			"DELETE FROM postings WHERE source=$1",
			"DELETE FROM openings WHERE source=$1",
		} {
			_, err := a.Pool.Exec(context.WithoutCancel(ctx), statement, source)
			require(t, err)
		}
	})
	first, second := 0, 0
	a.Find.Public = &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != board.Slug || r.Method != "GET" {
			t.Fatal(r.URL)
		}
		status := http.StatusOK
		raw := `<link rel="canonical" href="` + r.URL.String() + `"><script type="application/ld+json">{"@type":"JobPosting","title":"Developer","datePosted":"2025-11-02","description":"Work with customers to design and build systems.","hiringOrganization":{"name":"Solar"},"jobLocation":{"address":{"addressCountry":"ES"}}}</script>`
		switch r.URL.Path {
		case "/careers":
			raw = `<a href="/careers/first-role">First</a><a href="/careers/second-role">Second</a>`
		case "/careers/first-role":
			first++
		case "/careers/second-role":
			second++
			if second == 1 {
				status = 429
				raw = "busy"
			}
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Retry-After": []string{"7200"}}, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})}
	claim := func() (db.CrawlBoard, error) {
		return q.ClaimBoard(ctx, db.ClaimBoardParams{Target: source, Lease: uuid.NewString()})
	}
	page, e := claim()
	require(t, e)
	require(t, a.readBoard(ctx, page, ""))
	state, e := q.BoardWait(ctx, source)
	require(t, e)
	if state.NextOffset != 1 || !state.RetryAfter.Valid || time.Until(state.RetryAfter.Time) < 119*time.Minute {
		t.Fatal(state)
	}
	if _, e = claim(); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatalf("claimed throttled board: %v", e)
	}
	_, e = a.Pool.Exec(ctx, "UPDATE crawl_boards SET retry_after=now()-interval '1 minute',due=now() WHERE source=$1", source)
	require(t, e)
	page, e = claim()
	require(t, e)
	if !page.ScanStarted.Valid || len(page.ScanIds) != 1 || page.Complete {
		t.Fatal(page)
	}
	require(t, a.readBoard(ctx, page, ""))
	var total int
	require(t, a.Pool.QueryRow(ctx, `SELECT count(*) FROM postings p JOIN crawl_boards b USING(source)
 WHERE b.source=$1 AND b.complete AND b.next_offset=0 AND p.missing=0`, source).Scan(&total))
	if first != 1 || second != 2 || total != 2 {
		t.Fatal(first, second, total)
	}
}

func TestSharedPortfolioBoard(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	token := "shared-" + uuid.NewString()
	source := "greenhouse:" + token
	one, two, parent := token+".org", token+".net", token+".com"
	q := db.New(a.Pool)
	board := core.Board{Provider: "greenhouse", Slug: token, Name: "Example Group"}
	require(t, includeMembers(ctx, q, []find.Member{
		{Key: parent, Domain: parent, Name: board.Name, Funds: []string{"generalatlantic"}, Boards: []core.Board{board}},
		{Key: one, Domain: one, Name: "Blue Tools", Funds: []string{"generalatlantic", "northzone", "bain"}},
		{Key: two, Domain: two, Name: "Green Tools", Funds: []string{"northzone"}},
	}, false))
	t.Cleanup(func() {
		_, err := a.Pool.Exec(context.WithoutCancel(ctx), "DELETE FROM portfolio_companies WHERE company IN ($1,$2,$3)", parent, one, two)
		require(t, err)
		_, err = a.Pool.Exec(context.WithoutCancel(ctx), "DELETE FROM crawl_boards WHERE source=$1", source)
		require(t, err)
	})
	require(t, q.IncludeLinks(ctx, db.IncludeLinksParams{Companies: []string{one, two}, Sources: []string{source, source}, Employers: []string{"Blue Tools", "Green Tools"}, Via: "directory"}))
	_, err := a.Pool.Exec(ctx, "UPDATE crawl_boards SET checked=now(),verified=now(),complete=true,due='infinity' WHERE source=$1", source)
	require(t, err)
	title := "Mechanical Engineer " + token
	var ads []find.Ad
	for _, company := range []string{"Blue Tools", "Green Tools", "Example Group", "Blue Tools Lab"} {
		id := uuid.NewString()
		ads = append(ads, find.Ad{Source: source, Native: id, Quality: 3, Job: core.Listing{URL: "https://job-boards.greenhouse.io/" + token + "/jobs/" + id, Title: title, Company: company, Location: "Basel", Description: "Maintain the reactor automation and process instrumentation.", Work: "unknown", Contract: "unknown", Pay: core.Pay{Period: "unknown"}}})
	}
	_, err = storeAds(ctx, q, ads)
	require(t, err)
	for key, want := range map[string]int{"division:" + one: 1, "division:" + two: 1, "portfolio:bain": 1, "portfolio:northzone": 2, "portfolio:generalatlantic": 4, source: 4} {
		for _, term := range []string{"", `title:"Mechanical Engineer"`, `title:mechanical AND location:Basel`, `description:reactor`} {
			w, e := a.Workspace(ctx, Selection{Source: key, View: "discover", Term: term})
			require(t, e)
			if int(w.Total) != want || len(w.Jobs) != want {
				t.Fatal(key, term, w.FilterError, w.Total)
			}
			if key == "division:"+one && w.Employer != "Blue Tools" {
				t.Fatal(w.Employer)
			}
		}
		if group, ok := strings.CutPrefix(key, "portfolio:"); ok {
			res, e := a.Portfolios(ctx, PortfolioQuery{Fund: group, State: "hiring"})
			require(t, e)
			expected := map[string]int32{"generalatlantic": 2, "northzone": 2, "bain": 1}
			if res.Hiring != expected[group] || res.Openings != int64(want) || res.Total != int64(res.Hiring) {
				t.Fatal(group, res.Hiring, res.Openings, res.Total)
			}
			for _, exact := range []bool{false, true} {
				f := core.Filter{Portfolio: group, Role: title, Exact: exact, TitleOnly: true, Work: "any", Contract: "any", Currency: "EUR", Cadence: "manual"}
				query, e := core.Compile(f)
				require(t, e)
				list, _, e := matches(ctx, q, db.Search{Criteria: f}, query, &meter{})
				require(t, e)
				if len(list) != want {
					t.Fatal(group, exact, len(list))
				}
			}
		}
	}
	if _, e := a.Workspace(ctx, Selection{Source: "division:" + parent, View: "discover"}); e == nil {
		t.Fatal("unknown division widened filter")
	}
	p, e := a.Portfolios(ctx, PortfolioQuery{Fund: "northzone", Term: "Blue Tools", State: "verified"})
	require(t, e)
	if p.Total != 1 || p.Hiring != 2 || p.Openings != 2 || len(p.Companies[0].Boards) != 1 {
		t.Fatal(p.Companies)
	}
	b := p.Companies[0].Boards[0]
	if b.Cached != 1 || b.Source != "division:"+one || b.Employer != "Blue Tools" {
		t.Fatal(b)
	}
}

func TestPortfolioAvailability(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	exec := func(sql string, args ...any) {
		t.Helper()
		_, e := tx.Exec(ctx, sql, args...)
		require(t, e)
	}
	token := uuid.NewString()
	board := core.Board{Provider: "ashby", Slug: token, Name: "Example"}
	first, second := token+".org", token+".net"
	require(t, includeMembers(ctx, q, []find.Member{
		{Key: first, Domain: first, Name: "Example", Funds: []string{token}, Boards: []core.Board{board}},
		{Key: second, Domain: second, Name: "Example Europe", Funds: []string{token}, Boards: []core.Board{board}},
	}, false))
	source := "ashby:" + token
	exec(`UPDATE crawl_boards SET checked=now(),verified=now(),complete=true WHERE source=$1`, source)
	check := func(n int64) {
		t.Helper()
		rows, e := q.PortfolioAvailability(ctx, token)
		require(t, e)
		var out Portfolios
		counts, hiring := out.availability(rows)
		if out.Openings != n || len(rows) != 1 || counts[boardBrand{source: source}] != int32(n) {
			t.Fatal(rows, counts, out.Openings)
		}
		companies, e := q.PortfolioCompanies(ctx, db.PortfolioCompaniesParams{Fund: token, State: "hiring", Hiring: hiring})
		require(t, e)
		expect := 0
		if n > 0 {
			expect = 2
		}
		if len(companies) != expect || int(out.Hiring) != expect {
			t.Fatal(companies, out.Hiring)
		}
	}
	check(0)
	exec(`INSERT INTO openings(id,source,quality,listing,title_terms,match_terms)
 SELECT $1||n,$1,3,'{"title":"Engineer","company":"Example"}','engineer','engineer'
 FROM generate_series(1,4) n`, source)
	exec(`UPDATE catalog_build SET counted=false,ready=false`)
	exec(`DELETE FROM catalog_totals WHERE source=$1`, source)
	check(4)
	exec(`UPDATE catalog_build SET ready=true`)
	require(t, q.PrimeTotals(ctx))
	require(t, q.FillTotals(ctx, []string{source}))
	check(4)
	exec(`UPDATE catalog_totals SET visible=9999,valid_until=now() WHERE source=$1`, source)
	check(4)
	exec(`UPDATE openings SET unlisted=true WHERE id=$1`, source+"1")
	exec(`UPDATE openings SET last_seen=now()-interval '15 days' WHERE id=$1`, source+"2")
	exec(`UPDATE openings SET expires=(now() AT TIME ZONE 'UTC')::date-1 WHERE id=$1`, source+"3")
	check(1)
	require(t, q.FillTotals(ctx, []string{source}))
	exec(`UPDATE openings SET closed=true WHERE id=$1`, source+"4")
	check(0)
}

func TestRelatedBoardOffers(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, e := a.Pool.Begin(ctx)
	require(t, e)
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	q := db.New(tx)
	handle := "dual-" + uuid.NewString()
	key := handle + ".example.org"
	yc, ats := "yc:"+handle, "ashby:"+handle
	ycBoard := core.Board{Provider: "yc", Slug: handle}
	atsBoard := core.Board{Provider: "ashby", Slug: handle}
	require(t, includeMembers(ctx, q, []find.Member{
		{Key: key, Name: "Dual", Domain: key, YC: handle, Funds: []string{"yc"}, Boards: []core.Board{ycBoard, atsBoard}},
	}, false))
	put := func(source, title, place string) string {
		t.Helper()
		id := uuid.NewString()
		address := "https://jobs.ashbyhq.com/" + handle + "/" + id
		if source == yc {
			address = "https://www.ycombinator.com/companies/" + handle + "/jobs/" + id + "-engineer"
		}
		o, err := saveAd(ctx, q, find.Ad{Source: source, Native: id, Quality: 3, Job: core.Listing{
			URL: address, Title: title, Location: place, Company: "Dual", Description: "Employers share this description on multiple hiring boards.",
		}})
		require(t, err)
		return o.ID
	}
	exec := func(s string, args ...any) { t.Helper(); _, e := tx.Exec(ctx, s, args...); require(t, e) }
	const title, place = "Staff Engineer", "Berlin"
	y := put(yc, title, place)
	direct := put(ats, title, place)
	if y == direct {
		t.Fatal("merged two independent references")
	}
	put(ats, title, "Bonn")
	put(ats, "Staff Engineer II", place)
	put("lever:"+handle, title, place)
	exec("UPDATE openings SET unlisted=true WHERE id=$1", put(ats, title, place))
	exec("UPDATE openings SET last_seen=now()-interval '16 days' WHERE id=$1", put(ats, title, place))
	exec("UPDATE openings SET closed=true WHERE id=$1", put(ats, title, place))
	person := uuid.NewString()
	exec(`INSERT INTO profiles(id,candidate) VALUES($1,'{}')`, person)
	exec(`INSERT INTO applications(profile,opening,stage,profile_rev,opening_rev,packet) VALUES($1,$2,'saved',1,1,'{}')`, person, direct)
	read := func(source, profile string) []db.RelatedBoardOffersRow {
		t.Helper()
		rows, e := q.RelatedBoardOffers(ctx, db.RelatedBoardOffersParams{Person: profile, CurrentSource: source, Title: strings.ToUpper(title), Place: strings.ToLower(place)})
		require(t, e)
		return rows
	}
	if got := read(yc, person); len(got) != 1 || got[0].ID != direct || got[0].Source != ats || got[0].Stage != "saved" {
		t.Fatal(got)
	}
	if got := read(ats, person); len(got) != 1 || got[0].ID != y || got[0].Stage != "" {
		t.Fatal(got)
	}
	exec("UPDATE applications SET stage='dismissed' WHERE profile=$1", person)
	if len(read(yc, person)) != 0 || len(read(yc, "")) != 1 {
		t.Fatal("a dismissal crossed profiles")
	}
	exec("UPDATE portfolio_companies SET yc='somebody-else' WHERE company=$1", key)
	if len(read(ats, "")) != 0 || len(read(yc, "")) != 0 {
		t.Fatal("linked a different YC company")
	}
	exec("UPDATE portfolio_companies SET yc=$2 WHERE company=$1", key, handle)
	exec("UPDATE portfolio_boards SET employer='Other brand' WHERE source=$1", ats)
	if len(read(yc, "")) != 0 {
		t.Fatal("linked a shared board")
	}
}

func TestPortfolioDomainConsolidation(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	const keep = "current-brand.example.org"
	const oldSite = "old-name.example.org"
	const earlierSite = "previous-brand.example.org"
	const differentYC = "different-startup.example.org"
	const former = "closed-brand.example.org"
	require(t, includeMembers(ctx, q, []find.Member{
		{Key: oldSite, Domain: oldSite, Name: "Brand", Funds: []string{"fund-a", "yc"}, YC: "current-brand", Boards: []core.Board{{Provider: "ashby", Slug: "employer-before-move"}}},
		{Key: earlierSite, Domain: earlierSite, Name: "Brand", Funds: []string{"fund-a", "fund-b"}, Boards: []core.Board{{Provider: "ashby", Slug: "employer-before-move"}, {Provider: "lever", Slug: "employer-legacy"}}},
		{Key: differentYC, Domain: differentYC, Name: "Other", Funds: []string{"yc", "unrelated"}, YC: "other-brand"},
		{Key: former, Domain: former, Name: "Closed", Funds: []string{"unrelated"}},
		{Key: keep, Domain: keep, Name: "New brand", Funds: []string{"tech", "yc"}, YC: "current-brand", Boards: []core.Board{{Provider: "greenhouse", Slug: "employer-current"}}},
	}, false))
	_, err = tx.Exec(ctx, "UPDATE portfolio_boards SET via='website' WHERE company=$1 AND source='lever:employer-legacy'", earlierSite)
	require(t, err)
	for range 2 {
		require(t, q.MergeEmployerDomains(ctx, db.MergeEmployerDomainsParams{
			PreviousSites: []string{oldSite, earlierSite, differentYC, former}, CurrentSites: []string{keep, keep, keep, "absent.example.org"},
		}))
	}
	var funds, links, retained []string
	require(t, tx.QueryRow(ctx, "SELECT funds FROM portfolio_companies WHERE company=$1 AND name='New brand' AND yc='current-brand'", keep).Scan(&funds))
	require(t, tx.QueryRow(ctx, "SELECT array_agg(source||'/'||via ORDER BY source) FROM portfolio_boards WHERE company=$1", keep).Scan(&links))
	require(t, tx.QueryRow(ctx, "SELECT array_agg(company ORDER BY company) FROM portfolio_companies WHERE company=ANY($1::text[])", []string{oldSite, earlierSite, differentYC, former}).Scan(&retained))
	if !slices.Equal(funds, []string{"fund-a", "fund-b", "tech", "yc"}) ||
		!slices.Equal(links, []string{"ashby:employer-before-move/investor", "greenhouse:employer-current/investor", "lever:employer-legacy/website"}) ||
		!slices.Equal(retained, []string{former, differentYC}) {
		t.Fatal(funds, links, retained)
	}
}

// A profile with a sample is evidence for discovery only. It never gives
// the profile permission to publish jobs or override a provider's pause.
func TestFirstDiscoveryRotation(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	_, _, err = registerBoards(ctx, q, []core.Board{{Provider: "ashby", Slug: "linked-rotation"}}, "directory")
	require(t, err)
	_, err = tx.Exec(ctx, `UPDATE portfolio_companies SET due='infinity' WHERE probe;
	INSERT INTO portfolio_companies(company,domain,name,funds,probe,due,checked)
	SELECT site,site,site,ARRAY[fund],true,now()+delta*interval '1 hour',CASE WHEN visited THEN now()-interval '10 days' END
	FROM (VALUES
	 ('old.example','accel',-10,false), ('linked.example','frontier',-9,false),
	 ('checked.example','frontier',-8,true), ('yc.example','yc',-7,false),
	 ('a16z.example','a16z',-6,false),('lab.example','frontier',-5,false),
	 ('tech.example','tech',-2,false),('paused.example','frontier',1,false)
	) v(site,fund,delta,visited);
	INSERT INTO portfolio_boards(company,source,via) VALUES ('linked.example','ashby:linked-rotation','directory')`)
	require(t, err)
	deadline := time.Date(2026, 1, 1, 1, 58, 0, 0, time.UTC)
	for i, want := range []string{"lab.example", "old.example", "tech.example", "linked.example", "yc.example", "checked.example", "a16z.example"} {
		prefer := firstVisitTurn(deadline, i)
		if prefer == firstVisitTurn(deadline.Add(time.Minute), i) {
			t.Fatal("the first turn must rotate even for one-visit windows")
		}
		row, e := q.NextCompany(ctx, db.NextCompanyParams{FirstVisit: prefer, FirstVisitFunds: []string{"frontier", "tech", "swiss"}, NextVisitFunds: []string{"a16z", "yc"}})
		require(t, e)
		if row.Company != want {
			t.Fatalf("company %d: want %s, got %s", i, want, row.Company)
		}
	}
	if _, err := q.NextCompany(ctx, db.NextCompanyParams{FirstVisit: true}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("claimed a paused or leased company: %v", err)
	}
	queue := db.NextProfileParams{Enabled: []string{"test-one", "test-two", "yc"}}
	require(t, q.EnsureFeeds(ctx, queue.Enabled))
	_, err = tx.Exec(ctx, `UPDATE portfolio_feeds SET retry_after=now()+interval '1 day' WHERE fund='test-two';
	INSERT INTO portfolio_profiles(fund,slug,sample,due,checked)
	SELECT fund,slug,sample,now()+delta*interval '1 hour',CASE WHEN visited THEN now()-interval '10 days' END
	FROM (VALUES
	('test-one','old','',-8,false), ('test-one','repeat','id',-7,true),
	('test-one','new','id',-6,false),('test-one','more','id',-3,false),
	('test-one','plain','',-1,false), ('test-one','leased','id',1,false),
	('test-two','paused','id',-10,false), ('yc','separate','id',-10,false)
	) v(fund,slug,sample,delta,visited)`)
	require(t, err)
	for i, want := range []string{"new", "old", "more", "repeat", "plain"} {
		queue.FirstVisit = firstVisitTurn(deadline, i)
		ref, e := q.NextProfile(ctx, queue)
		require(t, e)
		if ref.Slug != want || ref.Fund != "test-one" {
			t.Fatalf("profile %d: want %s, got %+v", i, want, ref)
		}
	}
	if _, err := q.NextProfile(ctx, queue); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("claimed a paused, leased or YC profile: %v", err)
	}
}

func TestWebsiteDiscovery(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	const fund = "a16z-hiring"
	a.policy.InvestorFeeds = []string{fund}
	slug := "lab-" + uuid.NewString()
	sites := []string{slug + ".example.org", "busy-" + slug + ".example.org", "next-" + slug + ".example.org", "empty-" + slug + ".example.org"}
	t.Cleanup(func() {
		c := context.WithoutCancel(ctx)
		_, err := a.Pool.Exec(c, "DELETE FROM portfolio_companies WHERE company=ANY($1::text[])", sites)
		require(t, err)
		_, err = a.Pool.Exec(c, "DELETE FROM crawl_boards WHERE source=$1", "ashby:"+slug)
		require(t, err)
		_, err = a.Pool.Exec(c, "DELETE FROM portfolio_feeds WHERE fund=$1", fund)
		require(t, err)
	})
	require(t, db.New(a.Pool).EnsureFeeds(ctx, []string{fund}))
	_, err := a.Pool.Exec(ctx, `INSERT INTO portfolio_companies(company,domain,name,funds,probe,due,checked)
	SELECT site,site,$2,ARRAY['frontier'],true,now()+delta*interval '1 day',
	CASE WHEN delta=14 THEN now() END FROM unnest($1::text[]) WITH ORDINALITY AS s(site,i)
	JOIN (VALUES(1,-30000),(2,-29999),(3,-29998),(4,14)) AS v(i,delta) USING(i)`, sites, slug)
	require(t, err)

	// A slow investment directory and a slow website must leave room
	// for a second company. Trigger write pressure before the next claim.
	var started atomic.Int32
	release := make(chan struct{})
	a.Find.Public = &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		host := r.URL.Host
		if host != "jobs.a16z.com" && host != sites[0] && host != sites[1] {
			t.Errorf("unexpected discovery request %s", host)
			return nil, find.ErrFeed
		}
		if started.Add(1) == 3 {
			a.resumeCrawl.Store(time.Now().Add(time.Minute).UnixMilli())
			close(release)
		}
		select {
		case <-release:
		case <-time.After(5 * time.Second):
			t.Error("discovery was serialized")
			return nil, find.ErrFeed
		}
		if host == sites[0] {
			body := `<a href="https://jobs.ashbyhq.com/` + slug + `/">View open positions</a>`
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
		}
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"432000"}}, Body: http.NoBody}, nil
	})}
	n, err := a.explorePortfolios(ctx)
	require(t, err)
	if n != 2 || started.Load() != 3 {
		t.Fatalf("checked %d employers in %d reads", n, started.Load())
	}
	out, err := a.Portfolios(ctx, PortfolioQuery{Fund: "frontier", Term: slug, State: "all"})
	require(t, err)
	got := map[string]PortfolioCompany{}
	for _, c := range out.Companies {
		got[c.Domain] = c
	}
	lab := got[sites[0]]
	if lab.Checked == "" || len(lab.Boards) != 1 || lab.Boards[0].Source != "ashby:"+slug ||
		lab.Boards[0].Verified != "" || lab.Boards[0].Cached != 0 {
		t.Fatal("website must only register a board", lab)
	}
	var paused bool
	require(t, a.Pool.QueryRow(ctx, "SELECT due>now()+interval '4 days' FROM portfolio_companies WHERE company=$1", sites[1]).Scan(&paused))
	if !paused || got[sites[1]].Report != "Website limited access (HTTP 429)." ||
		got[sites[2]].Checked != "" || got[sites[2]].Report != "Website check queued" ||
		got[sites[3]].Report != "No supported board found on the website" {
		t.Fatal("incorrect discovery status", paused, out.Companies)
	}
	if lab.Website != "" || lab.WebsiteDue != "" || got[sites[2]].WebsiteDue != "" {
		t.Fatal("unexpected retry time for a linked or unchecked company", out.Companies)
	}
	for _, site := range []string{sites[1], sites[3]} {
		c := got[site]
		var due time.Time
		require(t, a.Pool.QueryRow(ctx, "SELECT due FROM portfolio_companies WHERE company=$1", site).Scan(&due))
		if c.Website != "https://"+site+"/" || c.WebsiteDue != due.UTC().Format(time.RFC3339) {
			t.Fatal("check status did not preserve the website or retry deadline", c)
		}
	}

}
