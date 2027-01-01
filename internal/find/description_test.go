package find

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/trapped/jobs/internal/core"
)

const sampleSmart = `{"id":"1234","name":"Quotation Engineer","releasedDate":"2025-08-03","active":true,"visibility":"PUBLIC",
 "location":{"city":"Berlin"},"company":{"name":"Tools","identifier":"Tools"},
 "postingUrl":"https://jobs.smartrecruiters.com/Tools/1234-quotation-engineer",
 "applyUrl":"https://example.org/ignore",
 "jobAd":{"sections":{"jobDescription":{"text":"<p>Build and price chemical processing plants.</p><script>doNotInclude()</script>"},
 "qualifications":{"text":"<p>Engineering degree</p>"}}}}`

const sampleSAP = `<link rel="canonical" href="https://careers.example.org/job/Parets-Process-Engineer/456/">
<div class="jobDisplayShell" itemscope itemtype="http://schema.org/JobPosting">
<meta itemprop="datePosted" content="Thu Dec 10 00:00:00 UTC 2026">
<meta itemprop="validThrough" content="Fri Jan 01 05:00:00 UTC 2099">
<meta itemprop="hiringOrganization" content="Company">
<span itemprop="title">Process Engineer</span>
<span itemprop="description"></span>
<span itemprop="description"><p>Design and maintain the manufacturing process.</p><p>GMP required.</p></span>
<span itemprop="description"><br></span></div>
<a href="/talentcommunity/apply/456/?locale=es_ES">Apply</a>`

const sampleWorkday = `<link rel="canonical" href="https://group.wd3.myworkdayjobs.com/en-US/Careers/job/Engineer_R456">
<script type="application/ld+json">{"@type":"JobPosting","identifier":{"value":"R456"},
"title":"Engineer","datePosted":"2026-03-08","validThrough":"2099-01-01","hiringOrganization":{"name":"Local subsidiary"},
"description":"<p>Design and maintain the manufacturing process.</p><p>GMP required.</p>"}</script>`

func TestDescription(t *testing.T) {
	for _, tc := range []struct {
		provider, slug, id  string
		j                   core.Listing
		raw, want, endpoint string
		bad                 [][2]string
	}{
		{"smartrecruiters", "Tools", "1234", core.Listing{Title: "Quotation Engineer", Company: "Tools", Published: "2025-08-03", Location: "Berlin", URL: "https://jobs.smartrecruiters.com/Tools/1234"},
			sampleSmart, "Build and price chemical processing plants.\nEngineering degree", "https://api.smartrecruiters.com/v1/companies/Tools/postings/1234",
			[][2]string{{"true", "false"}, {"PUBLIC", "PRIVATE"}, {"Berlin", "Paris"}, {"Quotation", "Sales"}, {"2025-08", "2025-09"}, {"1234-", "12345-"}, {"1234", "1235"}, {"Tools", "Wrong"}, {"Tools/", "Wrong/"}, {"jobDescription", "companyDescription"}}},
		{"workday", "group.wd3.Careers", "R456", core.Listing{Title: "Engineer", URL: "https://group.wd3.myworkdayjobs.com/Careers/job/California/Engineer_R456"},
			sampleWorkday, "Design and maintain the manufacturing process.\nGMP required.", "",
			[][2]string{{"group.wd3", "other.wd3"}, {"Careers", "Elsewhere"}, {"_R456", "_R4567"}, {`"R456"`, `"R789"`}, {`"Engineer"`, `"Analyst"`}, {"2099", "2000"}, {"2099", "bad"}, {"canonical", "alternate"}, {"JobPosting", "FAQPage"}}},
		{"successfactors", "careers.example.org", "456", core.Listing{Title: "Process Engineer", Published: "2026-12-10", URL: "https://careers.example.org/job/Parets-Process-Engineer/456/"},
			sampleSAP, "Design and maintain the manufacturing process.\nGMP required.", "",
			[][2]string{{"apply/456", "apply/457"}, {"apply/", "ignore/"}, {"2099", "2000"}, {"UTC 2026", "UTC 2025"}, {"example.org", "other.org"}, {"Process Engineer", "Engineer"}, {"JobPosting", "Article"}, {"canonical", "alternate"}}},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			b := core.Board{Provider: tc.provider, Slug: tc.slug}
			if !SupportsDescription(b.Provider + ":" + b.Slug) {
				t.Fatal(b)
			}
			var calls int
			endpoint := tc.endpoint
			if endpoint == "" {
				endpoint = tc.j.URL
			}
			try := func(j core.Listing, id string, raw string, want string) {
				t.Helper()
				c := New("")
				c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
					calls++
					if r.Method != "GET" || r.URL.String() != endpoint || r.Body != nil || r.Header.Get("Authorization") != "" {
						t.Fatal(r.Method, r.URL)
					}
					accept := "text/html"
					if b.Provider == "smartrecruiters" {
						accept = "application/json"
					}
					if r.Header.Get("Accept") != accept {
						t.Fatalf("expected %s, got %s", accept, r.Header.Get("Accept"))
					}
					if raw == "redirect" {
						res := mockPage(http.StatusFound, "")
						res.Header.Set("Location", "https://example.org/")
						return res, nil
					}
					return mockPage(200, raw), nil
				})
				got, err := c.Description(t.Context(), b, id, j)
				if got != want || (err == nil) != (want != "") {
					t.Fatalf("got %q, err=%v, expected %q", got, err, want)
				}
			}
			try(tc.j, tc.id, tc.raw, tc.want)
			try(tc.j, tc.id, "redirect", "")
			try(tc.j, tc.id, tc.raw+tc.raw, "")
			for _, bad := range tc.bad {
				try(tc.j, tc.id, strings.Replace(tc.raw, bad[0], bad[1], 1), "")
			}
			calls = 0
			try(tc.j, tc.id+"7", tc.raw, "")
			for _, raw := range []string{"https://example.org/", tc.j.URL + "?source=other", strings.Replace(tc.j.URL, "https://", "https://user@", 1)} {
				j := tc.j
				j.URL = raw
				try(j, tc.id, tc.raw, "")
			}
			if calls != 0 {
				t.Fatal("unverified target reached the transport", calls)
			}
		})
	}
}

func TestDescriptionSharesWorkdayPace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("")
		c.Public.Transport = transport(func(*http.Request) (*http.Response, error) { return mockPage(200, sampleWorkday), nil })
		b := core.Board{Provider: "workday", Slug: "group.wd3.Careers"}
		j := core.Listing{Title: "Engineer", URL: BoardURL(b) + "/job/Engineer_R456"}
		if _, err := c.Description(t.Context(), b, "R456", j); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 9*time.Second)
		defer cancel()
		if _, err := c.Board(ctx, core.Board{Provider: "workday", Slug: "other.wd3.Public"}); err != context.DeadlineExceeded {
			t.Fatal(err)
		}
	})
}

func TestWorkdayPublishedHost(t *testing.T) {
	b := core.Board{Provider: "workday", Slug: "nxp.wd3.careers"}
	const base = "https://nxp.myworkdayjobs.com"
	const endpoint = base + "/wday/cxs/nxp/careers/jobs"
	const link = base + "/careers/job/Dresden/Engineer_R456"
	for _, raw := range []string{
		"https://nxp.wd3.myworkdayjobs.com/careers", base + "/en-US/careers", endpoint, link,
	} {
		if got, ok := fromURL(raw); !ok || got != b || BoardURL(got) != base+"/careers" {
			t.Error(raw, got, ok)
		}
	}
	for _, raw := range []string{
		base + "/Other", base + "/wday/cxs/other/careers/jobs",
		"https://other.myworkdayjobs.com/careers", base + "/wd3.careers",
	} {
		if got, ok := fromURL(raw); ok {
			t.Error("unexpected board", raw, got)
		}
	}

	synctest.Test(t, func(t *testing.T) {
		c := New("")
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			switch {
			case r.Method == "POST" && r.URL.String() == endpoint:
				return mockPage(200, `{"total":1,"jobPostings":[{"title":"Engineer","locationsText":"Dresden","externalPath":"/job/Dresden/Engineer_R456"}]}`), nil
			case r.Method == "GET" && r.URL.String() == link:
				// JSON represents a browser navigation instruction, even on HTTP 200.
				if strings.Contains(r.Header.Get("Accept"), "application/json") {
					return mockPage(200, `{"widget":"redirect","url":"/careers/job/Dresden/Engineer_R456"}`), nil
				}
				return mockPage(200, strings.NewReplacer("group.wd3", "nxp", "Careers", "careers").Replace(sampleWorkday)), nil
			}
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			return mockPage(400, ""), nil
		})
		batch, err := c.Board(t.Context(), b)
		if err != nil || !batch.Complete || len(batch.Ads) != 1 {
			t.Fatal(batch, err)
		}
		ad := batch.Ads[0]
		if ad.Source != "workday:nxp.wd3.careers" || ad.Native != "R456" || ad.Job.URL != link {
			t.Fatal(ad)
		}
		before := time.Now()
		body, err := c.Description(t.Context(), b, ad.Native, ad.Job)
		if err != nil || !strings.Contains(body, "GMP required.") || time.Since(before) < 10*time.Second {
			t.Fatal(body, err, time.Since(before))
		}
	})
}

func TestSAPSummaryTitle(t *testing.T) {
	// Endress+Hauser publishes the role title in page metadata. The
	// structured job still supplies the rest of the posting.
	j := core.Listing{Title: "Process Engineer", Company: "Company", Published: "2026-12-10", URL: "https://careers.example.org/job/Parets-Process-Engineer/456/"}
	b := core.Board{Provider: "successfactors", Slug: "careers.example.org"}
	const meta = `<meta property="og:title" content="Process Engineer">`
	const pageTitle = `<title>Process Engineer Job Details | Company</title>`
	raw := pageTitle + meta + strings.Replace(sampleSAP, `<span itemprop="title">Process Engineer</span>`, "", 1)
	if _, ok := sapDetail(j.URL, []byte(raw)); ok {
		t.Fatal("metadata cannot create a posting")
	}
	for _, bad := range [][2]string{{"", ""}, {meta, ""}, {meta, meta + meta}, {pageTitle, ""}, {pageTitle, pageTitle + pageTitle},
		{"Engineer Job", "Chemist Job"}, {"Engineer\"", "Manager\""}, {"456", "457"}, {"apply/", "ignore/"}, {"UTC 2026", "UTC 2025"},
		{`content="Company"`, `content="Other"`}, {`<p>Design and maintain the manufacturing process.</p>`, ``},
		{`<span itemprop="description"></span>`, `<span itemprop="title">Other</span>`},
	} {
		c := New("")
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != j.URL || r.Method != "GET" {
				t.Fatal(r.URL)
			}
			return mockPage(200, strings.Replace(raw, bad[0], bad[1], 1)), nil
		})
		body, err := c.Description(t.Context(), b, "456", j)
		if (err == nil) != (bad[0] == "") || (err == nil && !strings.Contains(body, "GMP required.")) {
			t.Errorf("mutation %q, got %q, %v", bad, body, err)
		}
	}
}

func TestExplicitWithdrawal(t *testing.T) {
	b := core.Board{Provider: "smartrecruiters", Slug: "Tools"}
	j := core.Listing{Title: "Quotation Engineer", Company: "Tools", Published: "2025-08-03", Location: "Berlin", URL: BoardURL(b) + "/1234"}
	closed := strings.Replace(sampleSmart, `"active":true`, `"active":false`, 1)
	for _, change := range [][2]string{{"", ""}, {`"active":false,`, ""}, {`"active":false`, `"active":null`}, {"false", "0"}, {"PUBLIC", "PRIVATE"}, {"Berlin", "Paris"}, {"Quotation", "Sales"}, {"2025-08", "2025-09"}, {"1234-", "12345-"}, {"1234", "1235"}, {"Tools", "Other"}, {"smartrecruiters.com", "example.org"}} {
		raw := strings.Replace(closed, change[0], change[1], 1)
		body, err := smartText([]byte(raw), b, "1234", j)
		if body != "" || err == nil || (err == ErrPostingInactive) != (change[0] == "") {
			t.Errorf("mutation %q, got %q %v", change, body, err)
		}
	}
}

func TestSmartRecruitersCombinedSections(t *testing.T) {
	b := core.Board{Provider: "smartrecruiters", Slug: "Tools"}
	j := core.Listing{Title: "Quotation Engineer", Company: "Tools", Published: "2025-08-03", Location: "Berlin", URL: BoardURL(b) + "/1234"}
	// Some ATS forms put the entire advert in the company field.
	head, _, _ := strings.Cut(sampleSmart, `"jobAd":`)
	const body = `<p>About us</p><p><strong>Job Description</strong></p><p>We need a <strong>Quotation Engineer</strong> in Berlin.</p><p>Evaluate proposals and estimate material costs.</p>`
	for _, mutation := range [][2]string{
		{"", ""}, {"Job Description", "About our company"}, {"Job Description", "Our Job Description"},
		{"Job Description", "Job Description</p><p>Job Description"},
		{"Quotation Engineer", "Quotation Engineering"}, {"Quotation Engineer", "Chemical Engineer"},
		{"in Berlin.</p><p>Evaluate proposals and estimate material costs.", "here."},
	} {
		raw := head + `"jobAd":{"sections":{"companyDescription":{"text":"` + strings.Replace(body, mutation[0], mutation[1], 1) + `"},"jobDescription":{"text":""}}}}`
		got, err := smartText([]byte(raw), b, "1234", j)
		if mutation[0] != "" {
			if err != ErrFeed || got != "" {
				t.Errorf("accepted unrelated content for %q: %q, %v", mutation, got, err)
			}
			continue
		}
		if err != nil || got != "We need a Quotation Engineer in Berlin.\nEvaluate proposals and estimate material costs.\nAbout us" {
			t.Errorf("combined sections %q %v", got, err)
		}
	}
}

func TestNovoNordiskDescription(t *testing.T) {
	b := core.Board{Provider: "successfactors", Slug: "careers.novonordisk.com"}
	j := core.Listing{Title: "Process Engineer", Company: "Novo Nordisk", Location: "Kalundborg, DK", Published: "2026-12-10", URL: "https://careers.novonordisk.com/job/Process/456/"}
	const raw = `<title>Process Engineer Job Details | Novo Nordisk</title><meta property="og:title" content="Process Engineer">
	<link rel="canonical" href="https://careers.novonordisk.com/job/Process/456/">
	<div class="jobDisplayShell" itemscope="itemscope">
	<h1><span itemprop="title" data-careersite-propertyid="title">Process Engineer</span></h1>
	<p id="job-location"><span data-careersite-propertyid="location">Kalundborg, DK</span></p>
	<span itemprop="description" data-careersite-propertyid="description">Build and maintain production systems in Denmark.</span>
	<a href="/talentcommunity/apply/456/?locale=en_GB">Apply now</a></div>`
	for _, tc := range [][2]string{{"", ""}, {"og:title", "og:site_name"}, {"456", "458"}, {"Novo Nordisk", "Other"}, {"Kalundborg", "Copenhagen"}, {"apply/", "open/"}, {"jobDisplayShell", "widget"}, {"itemscope=", `itemtype="https://schema.org/Article" itemscope=`}, {"title\">Process", "title\">Other"}, {"description\">Build", "other\">Build"}} {
		body, err := sapText([]byte(strings.Replace(raw, tc[0], tc[1], 1)), b, "456", j)
		if (err == nil) != (tc[0] == "") || err == nil && !strings.Contains(body, "production systems") {
			t.Fatal(tc, err)
		}
	}
	if _, ok := sapDetail(j.URL, []byte(raw)); ok {
		t.Fatal("untyped markup cannot create a posting")
	}
}

func TestNestleRepeatedSAPFields(t *testing.T) {
	const title = `<span itemprop="title" data-careersite-propertyid="title">Process Engineer</span>`
	const body = `<span itemprop="description" data-careersite-propertyid="description">Build and maintain chemical production systems.</span>`
	b := core.Board{Provider: "successfactors", Slug: "jobdetails.nestle.com"}
	j := core.Listing{Title: "Process Engineer", Company: "Nestlé", Published: "2026-12-10", URL: "https://jobdetails.nestle.com/job/Parets-Process-Engineer/456/"}
	raw := strings.NewReplacer("careers.example.org", b.Slug, `content="Company"`, `content="Nestle Operational Services Worldwide SA"`).Replace(sampleSAP)
	start, end := strings.Index(raw, `<span itemprop="title"`), strings.Index(raw, "</div>")
	for _, tc := range [][2]string{{title, body}, {strings.Replace(title, "Process", "Chemical", 1), body}, {title, strings.Replace(body, "chemical", "pharma", 1)}} {
		got, err := sapText([]byte(raw[:start]+title+body+tc[0]+tc[1]+raw[end:]), b, "456", j)
		if (err == nil) != (tc[0] == title && tc[1] == body) || err == nil && strings.Count(got, "production systems") != 1 {
			t.Fatal(got, err)
		}
	}
}

func TestSharedWorkdaySite(t *testing.T) {
	const base = "https://wd3.myworkdaysite.com/en-us/recruiting/almirall/external"
	const endpoint = "https://wd3.myworkdaysite.com/wday/cxs/almirall/external/jobs"
	const link = base + "/job/Malaga/Engineer_002004"
	const canonical = "https://wd3.myworkdaysite.com/en-US/External/job/Engineer_002004"
	b := core.Board{Provider: "workday", Slug: "almirall.wd3.external"}
	if BoardURL(b) != base {
		t.Fatal(BoardURL(b))
	}
	for _, raw := range []string{base, base + "/", link, endpoint, strings.Replace(base, "en-us", "es-ES", 1)} {
		if board, ok := fromURL(raw); !ok || board.Slug != b.Slug || board.Provider != b.Provider {
			t.Errorf("unrecognized: %s", raw)
		}
	}
	for _, raw := range []string{canonical, strings.Replace(base, "almirall", "other", 1), strings.Replace(base, "wd3.", "wd4.", 1), strings.Replace(base, "external", "internal", 1), base + ".bad", strings.Replace(endpoint, "almirall", "other", 1), base + "/apply"} {
		if _, ok := fromURL(raw); ok {
			t.Errorf("wrong tenant: %s", raw)
		}
	}
	synctest.Test(t, func(t *testing.T) {
		c := New("")
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != endpoint || r.Method != "POST" {
				t.Fatal(r.URL)
			}
			return mockPage(200, `{"total":1,"jobPostings":[{"title":"Engineer","externalPath":"/job/Malaga/Engineer_002004","locationsText":"Malaga"}]}`), nil
		})
		data, e := c.Board(t.Context(), b)
		if e != nil || !data.Complete || len(data.Ads) != 1 || data.Ads[0].Job.URL != link || data.Ads[0].Native != "002004" {
			t.Fatal(data, e)
		}
		j := data.Ads[0].Job
		raw := `<meta property="og:url" content="` + link + `">` + strings.NewReplacer("https://group.wd3.myworkdayjobs.com/en-US/Careers/job/Engineer_R456", canonical, "R456", "002004", "Local subsidiary", "ALMIRALL SA").Replace(sampleWorkday)
		if s, e := workdayText([]byte(raw), b, "002004", j); e != nil || s == "" {
			t.Fatal(s, e)
		}
		subsidiary := strings.Replace(raw, "ALMIRALL SA", "ALMIRALL HERMAL GMBH", 1)
		if s, e := workdayText([]byte(subsidiary), b, "002004", j); e != nil || s == "" {
			t.Fatal("missing regional employer", e)
		}
		for _, change := range [][2]string{{"og:url", "alternate"}, {"almirall/", "other/"}, {"Malaga", "London"}, {"/External/", "/Internal/"}, {"External/job/Engineer_002004", "External/job/Engineer_002005"}, {"ALMIRALL SA", "Other company"}, {"ALMIRALL SA", "ALMIRALLISH"}, {`"002004"`, `"002005"`}} {
			bad := strings.Replace(raw, change[0], change[1], 1)
			if _, e := workdayText([]byte(bad), b, "002004", j); e == nil {
				t.Errorf("accepted mismatched job: %s", change[0])
			}
		}
	})
}
func TestWorkdayRequisitionSuffix(t *testing.T) {
	b := core.Board{Provider: "workday", Slug: "group.wd3.Careers"}
	j := core.Listing{Title: "Engineer", URL: "https://group.wd3.myworkdayjobs.com/Careers/job/Berlin/Engineer_R456-1"}
	raw := `<meta property="og:url" content="https://group.wd3.myworkdayjobs.com/en-US/Careers/job/Berlin/Engineer_R456-1">` + strings.NewReplacer("_R456", "_R456-1", `"value":"R456"`, `"name":"Engineer","value":"R456"`).Replace(sampleWorkday)
	if s, e := workdayText([]byte(raw), b, "R456-1", j); e != nil || s == "" {
		t.Fatal(s, e)
	}
	for _, change := range [][2]string{{"og:url", "alternate"}, {"Berlin", "London"}, {`"R456"`, `"R45"`}, {`"name":"Engineer"`, `"name":"Analyst"`}, {"R456-1", "R456-2"}, {"Careers/job/Engineer_R456-1", "Careers/job/Engineer_R456"}} {
		bad := strings.Replace(raw, change[0], change[1], 1)
		if _, e := workdayText([]byte(bad), b, "R456-1", j); e == nil {
			t.Errorf("accepted wrong posting: %s", change[0])
		}
	}
	for _, suffix := range []string{"-one", "-0", "-1-2", "-"} {
		bad := strings.ReplaceAll(raw, "R456-1", "R456"+suffix)
		k := j
		k.URL = strings.Replace(j.URL, "R456-1", "R456"+suffix, 1)
		if _, e := workdayText([]byte(bad), b, "R456"+suffix, k); e == nil {
			t.Errorf("invalid suffix %s", suffix)
		}
	}
}
