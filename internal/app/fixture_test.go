package app

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

// Playwright uses the real discovery store. No debug ingest route, credentials,
// internet access or test-only hooks are required in the application binary.
func TestBrowserSeed(t *testing.T) {
	if os.Getenv("JOBS_BROWSER_FIXTURE") != "1" {
		t.Skip("only seed the disposable browser test database")
	}
	a := testApp(t)
	a.Find.Public = &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "boards-api.greenhouse.io" || r.URL.Path != "/v1/boards/example-arts/jobs" {
			return nil, io.ErrUnexpectedEOF
		}
		const body = `{"jobs":[
 {"id":1,"first_published":"2025-11-12T23:45:00-07:00","title":"Process Engineer Exhibit","company_name":"Example Arts","location":{"name":"Visp, CH"},"content":"In Switzerland, the Base compensation range for this role is CHF 96,846 – CHF 121,058. Benefits include annual leave.","absolute_url":"https://example.org/careers/exhibit"},
 {"id":2,"title":"Process Engineer Exhibit","company_name":"Other Arts","location":{"name":"Prague, CZ"},"content":"In Czechia, the OTE compensation range for this role is CZK 2,050,000 - CZK 2,180,000.","absolute_url":"https://example.org/careers/other"},
 {"id":3,"title":"Process Engineering Exhibit","company_name":"Example Arts","location":{"name":"Suisse"},"absolute_url":"https://example.org/careers/miss"}],"meta":{"total":3}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	ctx := t.Context()
	q := db.New(a.Pool)
	_, e := addBoards(ctx, q, []core.Board{{Provider: "greenhouse", Slug: "example-arts", Name: "Example Arts"}}, "discovery")
	require(t, e)
	require(t, q.RecordPlatsbanken(ctx, db.RecordPlatsbankenParams{Sources: []string{"greenhouse:example-arts"}}))
	rec, e := q.ClaimBoard(ctx, db.ClaimBoardParams{Target: "greenhouse:example-arts", Lease: uuid.NewString()})
	require(t, e)
	require(t, a.readBoard(ctx, rec, ""))
	require(t, includeMembers(ctx, q, []find.Member{
		{Key: "example.org", Name: "Example Arts", Domain: "example.org", Funds: []string{"tech", "frontier", "swiss", "yc", "a16z", "accel"}, Boards: []core.Board{{Provider: "greenhouse", Slug: "example-arts", Name: "Example Arts"}}},
		{Key: "unlinked.example.org", Name: "Independent Studio", Domain: "unlinked.example.org", Probe: true, Funds: []string{"a16z", "yc"}},
		{Key: "other.example.org", Name: "Other Arts", Domain: "other.example.org", Funds: []string{"tech", "atomico"}},
		{Key: "@team:other-arts", Name: "Other Arts Research", Funds: []string{"index"}},
		{
			Key: "crosslisted.example.org", Domain: "crosslisted.example.org", Name: "Crosslisted Tools", YC: "crosslisted-tools",
			Funds: []string{"balderton"}, Boards: []core.Board{{Provider: "yc", Slug: "crosslisted-tools"}, {Provider: "ashby", Slug: "crosslisted-tools"}},
		},
	}, true))
	for _, key := range []string{"other.example.org", "@team:other-arts"} {
		require(t, q.IncludeLinks(ctx, db.IncludeLinksParams{Companies: []string{key}, Sources: []string{"greenhouse:example-arts"}, Employers: []string{"Other Arts"}, Via: "directory"}))
	}
	// Simulate a later partial check that did not reach the Prague listing.
	_, e = a.Pool.Exec(ctx, `UPDATE openings SET last_seen=last_seen-interval '2 hours'
        WHERE source='greenhouse:example-arts' AND listing->>'location'='Prague, CZ'`)
	require(t, e)
	_, e = addBoards(ctx, q, []core.Board{{Provider: "eures", Slug: "portal", Name: "EURES · Central portal"}, {Provider: "eures", Slug: "job-days", Name: "EURES · European Job Days"}, {Provider: "eures", Slug: "slovakia", Name: "EURES · Slovakia"}}, "directory")
	require(t, e)
	_, e = a.Pool.Exec(ctx, `UPDATE crawl_boards SET checked=now(),verified=now(),complete=true,observed=1 WHERE source IN ('eures:job-days','eures:slovakia')`)
	require(t, e)
	_, e = a.Pool.Exec(ctx, `UPDATE crawl_boards SET checked=now(),verified=now(),complete=false,observed=1 WHERE source='eures:portal'`)
	require(t, e)
	portal := find.Ad{
		Source: find.PortalSource, Native: "Uk9MRS0xMjMgMzM", Quality: 3,
		Job: core.Listing{Title: "Proposal Engineer Gent", Company: "Sample Instruments", Location: "Gent, Belgium", Published: "2026-03-03", Expires: "2099-12-29", Work: "onsite", Contract: "full-time", Pay: core.Pay{Period: "unknown"}, URL: "https://europa.eu/eures/portal/jv-se/jv-details/Uk9MRS0xMjMgMzM?lang=en", Description: "Scope process skids and prepare technical proposals for manufacturing teams. Build cost estimates, check customer requirements with the process engineering team and assemble project documentation. You will work with suppliers to validate final delivery schedules and support the technical review of each bid before submission."},
	}
	_, e = saveAd(ctx, q, portal)
	require(t, e)
	portal.Native = "Uk9MRS0xMjQgMzM"
	portal.Job.URL = "https://europa.eu/eures/portal/jv-se/jv-details/Uk9MRS0xMjQgMzM?lang=en"
	portal.Job.Title = "Junior Proposal Engineer Gent"
	_, e = saveAd(ctx, q, portal)
	require(t, e)
	_, e = saveAd(ctx, q, find.Ad{
		Source: "eures:slovakia", Native: "91002", Quality: 3,
		Job: core.Listing{Title: "C++ Software Engineer Aalborg", Company: "Example Robotics", Location: "Dánsko | Aalborg", Published: "2026-03-02", Expires: "2099-12-30", Work: "onsite", Contract: "full-time", Pay: core.Pay{Period: "unknown"}, URL: "https://www.eures.sk/pracovne-ponuky/software-engineer-aalborg/", Description: "Develop controls for robotic assembly cells in Denmark."},
	})
	require(t, e)
	_, e = saveAd(ctx, q, find.Ad{
		Source: "eures:job-days", Native: "91001", Quality: 3,
		Job: core.Listing{Title: "Quotation Engineer Torino", Company: "Example Process Works", Location: "Italy, Torino",
			Published: "2026-03-01", Expires: "2099-12-31", Work: "onsite", Contract: "full-time", Pay: core.Pay{Period: "unknown"},
			URL: "https://europeanjobdays.eu/en/job/quotation-engineer-torino", Description: "Prepare technical offers for pharmaceutical production lines."},
	})
	require(t, e)
	_, e = a.Pool.Exec(ctx, `UPDATE crawl_boards SET checked=now(),verified=now(),complete=true,observed=1,due='infinity'
		WHERE source IN ('yc:crosslisted-tools','ashby:crosslisted-tools')`)
	require(t, e)
	_, e = saveAd(ctx, q, find.Ad{Source: "workday:example.wd3.Careers", Native: "R777", Quality: 3, Job: core.Listing{
		Title: "Downstream Frontline Engineer II", Company: "Example Labs", Location: "US - Vacaville, CA", Work: "onsite", Contract: "full-time",
		Pay: core.Pay{Period: "unknown"}, URL: "https://example.wd3.myworkdayjobs.com/Careers/job/US---Vacaville-CA/Downstream-Frontline-Engineer-II_R777", Description: "Automation Interfaces What you will get The full-time base annual salary for this position is expected to range between $93,000 to $155,000. In addition, we offer a bonus.",
	}})
	require(t, e)
	for provider, link := range map[string]string{
		"yc":    "https://www.ycombinator.com/companies/crosslisted-tools/jobs/example-purchasing-specialist",
		"ashby": "https://jobs.ashbyhq.com/crosslisted-tools/812afea4-5511-4651-9aff-e28359bbc0c4",
	} {
		_, e = saveAd(ctx, q, find.Ad{Source: provider + ":crosslisted-tools", Native: provider + "-one", Quality: 3, Job: core.Listing{
			Title: "Purchasing Specialist", Company: "Crosslisted Tools", Location: "Lisbon, Portugal", Work: "onsite", Contract: "full-time",
			Pay: core.Pay{Period: "unknown"}, URL: link, Description: "Original posting from " + provider + " for a purchasing team.",
		}})
		require(t, e)
	}
}
