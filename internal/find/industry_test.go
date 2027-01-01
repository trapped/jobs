package find

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

func TestUnsupportedBoardAddresses(t *testing.T) {
	for _, raw := range []string{"https://foo.oraclecloud.com/hcmUI/CandidateExperience/en/sites/CX_1", "https://www.careers.jnj.com.evil.example/en/jobs/", "https://foo.fa.us2.oraclecloud.com/hcmUI/CandidateExperience/en/sites/CX%2F_1"} {
		if b, ok := fromURL(raw); ok {
			t.Error(raw, b)
		}
	}
	for _, b := range []core.Board{{Provider: "successfactors", Slug: "local.home.arpa"}, {Provider: "oracle", Slug: "foo.fa.us2.CX_2/abc"}, {Provider: "job-sitemap", Slug: "example.org"}, {Provider: "workday-index", Slug: "not.a.handle"}} {
		if ValidBoard(b) {
			t.Error(b)
		}
	}
}
func indexFixture(t *testing.T, body func(*http.Request) (int, string)) *Client {
	t.Helper()
	c := New("")
	c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.URL.Scheme != "https" {
			t.Fatal(r.Method, r.URL)
		}
		code, data := body(r)
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	return c
}

func TestEmployerSitemapIsNotAJob(t *testing.T) {
	b := core.Board{Provider: "employer", Slug: "jobs.bayer.com"}
	for _, valid := range []bool{false, true} {
		c := indexFixture(t, func(r *http.Request) (int, string) {
			if r.URL.Host != b.Slug {
				t.Fatal("untrusted follow-up", r.URL)
			}
			switch r.URL.Path {
			case "/sitemap.xml":
				return 200, `<sitemapindex><sitemap><loc>https://bad.example/sitemap-01234567-en.xml</loc></sitemap><sitemap><loc>https://jobs.bayer.com/sitemap-1234abcd-en.xml</loc></sitemap></sitemapindex>`
			case "/sitemap-1234abcd-en.xml":
				return 200, `<urlset><url><loc>https://jobs.bayer.com/incorrect-slug/job/JR1000</loc></url>
   <url><loc>https://jobs.bayer.com/incorrect-slug/job/JR1000</loc></url>
   <url><loc>https://other.invalid/bid-engineer/job/JR1000</loc></url></urlset>`
			case "/incorrect-slug/job/JR1000":
				if !valid {
					return 200, `<title>Job title</title><p>Job seeker FAQ</p>`
				}
				return 200, `<script type="application/ld+json">{"@type":"JobPosting","title":"Process Engineer","description":"Clean manufacturing"}</script>`
			}
			t.Fatal("unexpected route", r.URL)
			return 500, ""
		})
		batch, err := c.Board(t.Context(), b)
		if !valid {
			if err == nil || len(batch.Ads) > 0 {
				t.Fatal("published an inferred title", batch)
			}
			continue
		}
		if err != nil || len(batch.Ads) != 1 || batch.Ads[0].Job.Title != "Process Engineer" || batch.Ads[0].Native != "JR1000" || batch.Ads[0].Quality != 3 {
			t.Fatal(batch, err)
		}
	}
}
func TestSAPDetailEvidence(t *testing.T) {
	raw := `<div class="jobDisplayShell" itemtype="https://schema.org/JobPosting"><span itemprop="title">Process Engineer</span><p itemprop="description">Build reactors</p><div itemprop="jobLocation">Berlin</div></div>`
	j, ok := sapDetail("https://basf.jobs/job/other/123/", []byte(raw))
	if !ok || j.Title != "Process Engineer" || j.Location != "Berlin" {
		t.Fatal(j, ok)
	}
	for _, bad := range []string{raw + raw, "<title>Jobs</title>", strings.Replace(raw, "JobPosting", "Thing", 1)} {
		if _, ok = sapDetail("https://basf.jobs/job/other/123/", []byte(bad)); ok {
			t.Fatal("accepted ambiguous listing")
		}
	}
}

const sapFixture = `<span class="paginationLabel">Results <b>%d – %d</b> of <b>2</b></span>
 <table><tr class="data-row"><td><a class="jobTitle-link" href="/job/S%%C3%%A3o-Bid-Engineer/%d/">Bid Engineer</a>
 <a class="jobTitle-link" href="/job/ignored/2/">Duplicate mobile link</a></td><td class="colLocation hidden-phone"><span>São Paulo, BR</span></td>
 <td class="colDate">Mar 2, 2025</td></tr></table>`

func TestPageCursorUsesSourcePositions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "smartrecruiters", Slug: "workshop"}
		var offsets []int
		c := indexFixture(t, func(r *http.Request) (int, string) {
			n, e := strconv.Atoi(r.URL.Query().Get("offset"))
			if e != nil {
				t.Fatal(e)
			}
			offsets = append(offsets, n)
			// Pinned and malformed rows have no additional job to save.
			// Their positions still count at the provider.
			return 200, fmt.Sprintf(`{"totalFound":168,"offset":%d,"content":[
			{"id":"featured","name":"Quotation Engineer"},{"id":"invalid id","name":"Invalid"},{"id":"P%d","name":"Process Engineer"}]}`, n, n)
		})
		first, err := c.Board(t.Context(), b)
		if err != nil || first.Complete || first.NextOffset != 165 || len(first.Ads) != 56 || len(offsets) != 55 {
			t.Fatalf("complete %v next %d jobs %d pages %d: %v", first.Complete, first.NextOffset, len(first.Ads), len(offsets), err)
		}
		last, err := c.BoardFrom(t.Context(), b, Cursor{Offset: first.NextOffset})
		if err != nil || last.Complete || last.NextOffset != 0 || len(last.Ads) != 3 || last.Ads[2].Native != "P165" || !slices.Equal(offsets[55:], []int{0, 165}) {
			t.Fatal("resumed window", last, err)
		}
	})
}

func TestInconsistentWindowCannotSkipJobs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "smartrecruiters", Slug: "workshop"}
		for _, next := range []string{
			`{"totalFound":3,"offset":1,"content":[{"id":"one","name":"Analyst"}]}`,
			`{"totalFound":3,"offset":1,"content":[]}`,
			`{"totalFound":70,"offset":1,"content":[{"id":"two","name":"Designer"}]}`,
			`{"totalFound":3,"offset":1,"content":[{"id":"two","name":"Designer"},{"id":"three","name":"Tester"},{"id":"four","name":"Artist"}]}`,
		} {
			c := indexFixture(t, func(r *http.Request) (int, string) {
				if r.URL.Query().Get("offset") == "0" {
					return 200, `{"totalFound":3,"offset":0,"content":[{"id":"one","name":"Analyst"}]}`
				}
				return 200, next
			})
			first, err := c.BoardFrom(t.Context(), b, Cursor{Offset: 1})
			if err != nil || first.Complete || first.NextOffset != 0 || len(first.Ads) < 1 || first.Warning == "" {
				t.Fatal("unreliable snapshot", first, err)
			}
		}
	})
}

func TestSAPRows(t *testing.T) {
	b := core.Board{Provider: "successfactors", Slug: "jobs.example.org"}
	for _, limited := range []bool{false, true} {
		c := indexFixture(t, func(r *http.Request) (int, string) {
			if r.URL.Host != b.Slug || r.URL.Path != "/search/" || r.URL.Query().Get("locale") != "en_US" {
				t.Fatal(r.URL)
			}
			switch r.URL.Query().Get("startrow") {
			case "0":
				return 200, fmt.Sprintf(sapFixture, 1, 1, 101)
			case "1":
				if limited {
					return 429, ""
				}
				return 200, fmt.Sprintf(sapFixture, 2, 2, 102)
			}
			t.Fatal(r.URL)
			return 500, ""
		})
		batch, err := c.Board(t.Context(), b)
		if err != nil || batch.Complete == limited || len(batch.Ads) == 0 {
			t.Fatal(batch, err)
		}
		if limited && (batch.RetryAfter.IsZero() || batch.NextOffset != 1) {
			t.Fatal(batch)
		}
		if !limited && len(batch.Ads) != 2 {
			t.Fatal(batch)
		}
		a := batch.Ads[0]
		if a.Quality != 3 || a.Job.Published != "2025-03-02" || a.Job.Location != "São Paulo, BR" || a.Native != "101" {
			t.Error(a)
		}
	}
}
func TestSAPTiles(t *testing.T) {
	raw := `<ul id="job-tile-list" aria-rowcount="1" data-record-returned="1"><li><div class="job-row"><a class="jobTitle-link" href="/job/Barcelona/1234/">Validation Engineer</a><div id="job-1-section-location-value">Barcelona</div></div></li></ul>`
	page, err := parseSAP([]byte(raw), "example.org", 25)
	if err != nil || page.total != 26 || len(page.rows) != 1 || page.rows[0].job.Location != "Barcelona" {
		t.Fatal(page, err)
	}
	for _, bad := range []string{`<html>no jobs</html>`, fmt.Sprintf(sapFixture, 26, 26, 101), strings.Replace(raw, `returned="1"`, `returned="2"`, 1)} {
		if _, err := parseSAP([]byte(bad), "example.org", 0); err == nil {
			t.Error("accepted inconsistent page")
		}
	}
	for _, bad := range []string{"//host.invalid/job/Name/123/", "https://other.example/job/Name/123/", "/job/../123/", "/job/%2F/123/", "/job/Name/123/?query", "https://u@example.org/job/Name/123/"} {
		if employerURL("example.org", bad) != nil {
			t.Error("unsafe link", bad)
		}
	}
}
func TestOracleSite(t *testing.T) {
	b, ok := fromURL("https://hcm.fa.eu1.oraclecloud.com/hcmUI/CandidateExperience/en/sites/CX_1/job/789")
	if !ok || b.Provider != "oracle" || b.Slug != "hcm.fa.eu1.CX_1" {
		t.Fatal(b)
	}
	c := indexFixture(t, func(r *http.Request) (int, string) {
		if r.URL.String() == BoardURL(b) {
			return 200, `<html><head>` + oracleBase(b, "CX_1") + `<meta property="og:site_name" content="Hawthorn &amp; Sons Career Site"></head><body>Open jobs</body></html>`
		}
		if r.URL.Host != "hcm.fa.eu1.oraclecloud.com" || r.URL.Path != "/hcmRestApi/resources/latest/recruitingCEJobRequisitions" || !strings.HasSuffix(r.URL.RawQuery, "finder=findReqs;siteNumber=CX_1,limit=100,offset=0") {
			t.Fatal(r.URL)
		}
		return 200, `{"items":[{"TotalJobsCount":2,"Offset":0,"SiteNumber":"CX_1","organizationsFacet":[{"Name":"EMEA"}],"requisitionList":[{"Id":"expired","Title":"Old Job","PostingEndDate":"2000-01-01"},{"Id":"789","Title":"Proposal Engineer","PrimaryLocationCountry":"DE","PrimaryLocation":"Berlin","ShortDescriptionStr":"<p>New projects</p>","WorkplaceType":"Hybrid","PostedDate":"2024-01-03"}]}]}`
	})
	batch, e := c.Board(t.Context(), b)
	if e != nil || !batch.Complete || len(batch.Ads) != 1 {
		t.Fatal(batch, e)
	}
	j := batch.Ads[0].Job
	if j.Company != "Hawthorn & Sons" || j.Work != "hybrid" || j.Areas != "Germany" || j.Description != "New projects" || !strings.HasSuffix(j.URL, "/job/789") {
		t.Error(j)
	}
}

func TestOracleEmployerEvidence(t *testing.T) {
	b := core.Board{Provider: "oracle", Slug: "hcm.fa.eu1.CX_2"}
	for _, data := range []string{
		`<title>Career opportunities</title>`,
		`<meta property="og:site_name" content="Candidate Experience">`,
		`<meta property="og:site_name" content="One"><meta property="og:site_name" content="Two">`,
		`<body><meta property="og:site_name" content="Not a brand"></body>`,
	} {
		doc, err := html.Parse(strings.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if name := oracleName(doc); name != "" {
			t.Error("accepted generic or ambiguous branding", name)
		}
	}
	for _, site := range []string{"CX_1", "CX_2"} {
		n := 0
		c := indexFixture(t, func(r *http.Request) (int, string) {
			if r.URL.String() == BoardURL(b) {
				return 200, oracleBase(b, "CX_2")
			}
			n++
			return 200, fmt.Sprintf(`{"items":[{"TotalJobsCount":1,"Offset":0,"SiteNumber":"%s","requisitionList":[{"Id":"952","Title":"Engineer","LegalEmployer":"Plant BV","JobSchedule":"Full time","PostingEndDate":"2999-12-01T22:00:00Z"}]}]}`, site)
		})
		got, err := c.Board(t.Context(), b)
		if n != 1 {
			t.Fatal(n)
		}
		if site == "CX_1" {
			if err == nil || len(got.Ads) > 0 {
				t.Fatal(got, err)
			}
		} else if err != nil || len(got.Ads) != 1 || got.Ads[0].Job.Company != "Plant BV" || got.Ads[0].Job.Contract != "full-time" {
			t.Fatal(got, err)
		}
	}
}

func TestOraclePageOfExpiredJobs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "oracle", Slug: "chem.fa.eu1.CX_3", Name: "Named board"}
		calls := 0
		c := indexFixture(t, func(r *http.Request) (int, string) {
			if r.URL.String() == BoardURL(b) {
				return 200, oracleBase(b, "CX_3")
			}
			calls++
			if !strings.HasSuffix(r.URL.RawQuery, "offset="+strconv.Itoa(calls-1)) {
				t.Fatal(r.URL)
			}
			if calls == 1 {
				return 200, `{"items":[{"TotalJobsCount":2,"Offset":0,"SiteNumber":"CX_3","requisitionList":[{"Id":"a","Title":"Old role","PostingEndDate":"1999-01-01T22:00:00Z"}]}]}`
			}
			return 200, `{"items":[{"TotalJobsCount":2,"Offset":1,"SiteNumber":"CX_3","requisitionList":[{"Id":"b","Title":"Bid Engineer"}]}]}`
		})
		got, err := c.Board(t.Context(), b)
		if err != nil || calls != 2 || len(got.Ads) != 1 || got.Ads[0].Job.Company != b.Name || !got.Complete {
			t.Fatal(calls, got, err)
		}
	})
}

func oracleBase(b core.Board, number string) string {
	origin, site := oracleSite(b)
	return `<base href="/hcmUI/CandidateExperience/en/sites/` + site + `" data-sitenumber="` + number + `" data-apibaseurl="` + origin + `:443">`
}

func TestOracleSiteEvidence(t *testing.T) {
	b := core.Board{Provider: "oracle", Slug: "hcm.fa.eu1.IndiaCareers"}
	base := oracleBase(b, "CX_5001")
	for _, body := range []string{"", base + base, strings.Replace(base, "IndiaCareers", "USCareers", 1),
		strings.Replace(base, "hcm.fa.", "other.fa.", 1), strings.Replace(base, "CX_5001", "IndiaCareers", 1),
		strings.Replace(base, "CX_5001", "CX_1,offset=2", 1), "<body>" + base, strings.Replace(base, "<base", "<base data-sitenumber=\"CX_5002\"", 1)} {
		c := indexFixture(t, func(r *http.Request) (int, string) {
			if r.URL.String() != BoardURL(b) {
				t.Fatalf("unproven site queried %v", r.URL)
			}
			return 200, body
		})
		if batch, err := c.Board(t.Context(), b); err == nil || len(batch.Ads) > 0 {
			t.Error("accepted invalid board metadata", body)
		}
	}
}

func TestOraclePublicHandleIsNotASiteNumber(t *testing.T) {
	b := core.Board{Provider: "oracle", Slug: "hcm.fa.eu1.IndiaCareers"}
	c := indexFixture(t, func(r *http.Request) (int, string) {
		if r.URL.String() != BoardURL(b) || r.Header.Get("Accept") != "text/html" {
			t.Fatalf("unscoped API request %v", r.URL)
		}
		return 200, oracleBase(b, "CX_5001")
	})
	batch, err := c.BoardFrom(t.Context(), b, Cursor{Offset: 600})
	if err != nil || batch.Complete || len(batch.Ads) != 0 || batch.NextOffset != 0 || batch.OracleSlug != "hcm.fa.eu1.CX_5001" {
		t.Fatalf("wrong site %+v %v", batch, err)
	}
}

func TestOracleBoardRedirects(t *testing.T) {
	b := core.Board{Provider: "oracle", Slug: "one.fa.us2.CX_1"}
	origin, _ := oracleSite(b)
	for _, tc := range []struct {
		to string
		ok bool
	}{
		{origin + ":443/hcmUI/CandidateExperience/it/sites/CX_1/jobs", true},
		{origin + "/hcmUI/CandidateExperience/errors/404", false},
		{"https://two.fa.us2.oraclecloud.com/hcmUI/CandidateExperience/en/sites/CX_1/jobs", false},
		{"https://enterpriseplatform.dell.com/hcmUI/CandidateExperience/en/sites/CX_1/jobs", false},
		{origin + "/hcmUI/CandidateExperience/en/sites/CX_1/jobs?site=CX", false},
		{origin + "/hcmUI/CandidateExperience/en/sites/CX_1%2Fjobs", false},
	} {
		c := New("")
		calls := 0
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			calls++
			switch calls {
			case 1:
				return &http.Response{StatusCode: 302, Header: http.Header{"Location": {tc.to}}, Body: http.NoBody}, nil
			case 2:
				if !tc.ok || r.URL.String() != tc.to {
					t.Fatalf("followed unsafe redirect %s", r.URL)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(strings.Replace(oracleBase(b, "CX_1"), "/en/", "/it/", 1)))}, nil
			case 3:
				if !strings.HasPrefix(r.URL.String(), origin+"/hcmRestApi/") {
					t.Fatal("wrong API origin", r.URL)
				}
				return &http.Response{StatusCode: 302, Header: http.Header{"Location": {origin + "/unexpected"}}, Body: http.NoBody}, nil
			default:
				t.Fatal("followed an API redirect")
				return nil, ErrURL
			}
		})
		if batch, err := c.Board(t.Context(), b); err == nil || batch.OracleSlug != "" || len(batch.Ads) > 0 || (tc.ok && calls != 3) || (!tc.ok && calls != 1) {
			t.Error(tc, calls, batch, err)
		}
	}
}

func TestSAPAccessibleCounts(t *testing.T) {
	const table = `<table id="searchresults" aria-label="Search results for . Page 0 of 0, Results 1 to 1 of 1">
	<tr class="data-row"><td><a class="jobTitle-link" href="/job/Test/100/">Process Engineer</a></td><td class="colLocation">Vista, CA, US</td></tr></table>`
	const tile = `<span id="tile-search-results-label">Showing 1 to 1 of 1 Jobs</span>
	<ul id="job-tile-list" aria-rowcount="0" data-per-page="25" data-record-returned="1"><li><div class="job-row">
	<a class="jobTitle-link" href="/job/Test/101/">Process Leader</a>
	<span id="job-101-desktop-section-country-value">ES</span></div></li></ul>`
	for _, tc := range []struct{ raw, host, id, location string }{
		{table, "careers.bachem.com", "100", "Vista, CA, US"},
		{tile, "careers.esteve.com", "101", "Spain"},
		{strings.Replace(tile, ">ES<", ">PT<", 1), "careers.esteve.com", "101", "Portugal"},
	} {
		p, err := parseSAP([]byte(tc.raw), tc.host, 0)
		if err != nil || p.total != 1 || len(p.rows) != 1 || p.rows[0].id != tc.id || p.rows[0].job.Location != tc.location {
			t.Fatal(p, err)
		}
		if _, err := parseSAP([]byte(tc.raw), tc.host, 25); err == nil {
			t.Fatal("repeated page accepted")
		}
	}
	for _, bad := range []string{
		strings.Replace(table, "to 1 of 1", "to 2 of 2", 1),
		strings.Replace(table, "to 1 of 1", "to 1 of 0", 1),
		strings.Replace(tile, "returned=\"1\"", "returned=\"2\"", 1),
		strings.Replace(tile, "rowcount=\"0\"", "rowcount=\"21\"", 1),
		strings.Replace(tile, "Showing 1 to 1", "Showing 2 to 2", 1),
		strings.Replace(tile, "tile-search-results-label", "other", 1),
	} {
		if _, err := parseSAP([]byte(bad), "example.org", 0); err == nil {
			t.Fatal("accepted inconsistent SAP page", bad)
		}
	}
}

func TestEsteveTitleAndPostingDate(t *testing.T) {
	const employer = "ESTEVE HEALTHCARE S.L."
	b := core.Board{Provider: "successfactors", Slug: "careers.esteve.com"}
	j := core.Listing{Title: "Process Engineer", Company: employer, Location: "Spain", URL: "https://careers.esteve.com/job/Parets-Process-Engineer/456/"}
	raw := `<title>Process Engineer Job Details | ESTEVE HEALTHCARE S.L.</title><meta property="og:title" content="Process Engineer">` +
		strings.NewReplacer(`<span itemprop="title">Process Engineer</span>`, "", "careers.example.org", b.Slug, `content="Company"`, `content="ESTEVE HEALTHCARE S.L."`).Replace(sampleSAP)
	for _, tc := range [][2]string{{"", ""}, {"og:title", "og:site_name"}, {"456", "458"}, {"Job Details", "Job"}, {"datePosted", "dateModified"}, {"apply/", "open/"}, {`content="ESTEVE`, `content="OTHER`}} {
		body, err := sapText([]byte(strings.Replace(raw, tc[0], tc[1], 1)), b, "456", j)
		if (err == nil) != (tc[0] == "") || err == nil && !strings.Contains(body, "GMP required.") {
			t.Fatal(tc, err)
		}
	}
}

// The second number in a tile label is the page size, even on page
// two and beyond. The aria count excludes this page's vacancies.
func TestSAPRemainingTiles(t *testing.T) {
	const tile = `<span id="tile-search-results-label">Showing %d to %d of %d Jobs</span>
	<ul id="job-tile-list" aria-rowcount="%d" data-record-returned="1"><li><div class="job-row">
	<a class="jobTitle-link" href="/job/Test/100/">Engineer</a></div></li></ul>`
	for _, tc := range []struct {
		offset, first, size, total, remaining int
		ok                                    bool
	}{
		{0, 1, 1, 3, 2, true}, {1, 2, 1, 3, 1, true}, {2, 3, 1, 3, 0, true},
		{2, 2, 1, 3, 0, false}, {1, 2, 2, 3, 1, false}, {1, 2, 1, 3, 0, false}, {1, 2, 1, 3, 2, false},
		{2, 3, 1, 3, 1, false}, {1, 1, 1, 3, 2, false},
	} {
		raw := fmt.Sprintf(tile, tc.first, tc.size, tc.total, tc.remaining)
		p, err := parseSAP([]byte(raw), "jobs.boehringer-ingelheim.com", tc.offset)
		if (err == nil) != tc.ok || err == nil && (p.total != 3 || len(p.rows) != 1) {
			t.Error(tc, p, err)
		}
	}
}

func TestSAPOrdering(t *testing.T) {
	for _, tc := range []struct{ host, col, order string }{
		{"jobs.lubrizol.com", "sort_title", "asc"},
		{"jobdetails.nestle.com", "referencedate", "desc"},
		{"jobsearch.grifols.com", "referencedate", "desc"},
	} {
		c := indexFixture(t, func(r *http.Request) (int, string) {
			if q := r.URL.Query(); q.Get("sortColumn") != tc.col || q.Get("sortDirection") != tc.order {
				t.Fatal(r.URL)
			}
			return 200, fmt.Sprintf(sapFixture, 1, 1, 101)
		})
		if _, err := c.sapPage(t.Context(), core.Board{Provider: "successfactors", Slug: tc.host}, 0); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSAPChangingPages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "successfactors", Slug: "jobdetails.nestle.com"}
		for _, tc := range []struct {
			name         string
			ids, totals  []int
			want, visits int
		}{
			{"repeated", []int{101, 101, 103}, []int{3, 3, 3}, 2, 3},
			{"growing", []int{101, 102, 103}, []int{2, 3, 3}, 3, 3},
			{"shrinking", []int{101, 102, 103}, []int{4, 3, 3}, 3, 3},
			{"stuck", []int{101, 101, 101, 104}, []int{4, 4, 4, 4}, 1, 3},
			{"wrong offset", []int{101, 102, 103}, []int{3, 3, 3}, 1, 2},
			{"invalid", []int{101, 0, 103}, []int{3, 3, 3}, 1, 2},
		} {
			calls := 0
			c := indexFixture(t, func(r *http.Request) (int, string) {
				i, err := strconv.Atoi(r.URL.Query().Get("startrow"))
				if err != nil || i != calls || i >= len(tc.ids) {
					t.Fatal(tc.name, r.URL)
				}
				calls++
				pos := i + 1
				if i == 1 && tc.name == "wrong offset" {
					pos--
				}
				raw := strings.Replace(fmt.Sprintf(sapFixture, pos, pos, tc.ids[i]), "of <b>2", "of <b>"+strconv.Itoa(tc.totals[i]), 1)
				if i == 1 && tc.name == "invalid" {
					raw = strings.ReplaceAll(raw, "/job/", "/bad/")
				}
				return 200, raw
			})
			data, err := c.Board(t.Context(), b)
			if err != nil || data.Complete || data.Page != nil || len(data.Ads) != tc.want || calls != tc.visits || data.Warning == "" {
				t.Errorf("%s: complete %t, %d jobs from %d pages, warning %q: %v", tc.name, data.Complete, len(data.Ads), calls, data.Warning, err)
			}
		}
	})
}
