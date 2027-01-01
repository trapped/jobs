package find

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/trapped/jobs/internal/core"
)

func mockPage(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}
func TestBoardAddresses(t *testing.T) {
	for link, want := range map[string]core.Board{
		"https://jobs.ashbyhq.com/museum.art":                                         {Provider: "ashby", Slug: "museum.art"},
		"https://api.ashbyhq.com/posting-api/job-board/school":                        {Provider: "ashby", Slug: "school"},
		"https://job-boards.eu.greenhouse.io/library/jobs/13":                         {Provider: "greenhouse", Slug: "library"},
		"https://arts.wd12.myworkdayjobs.com/en-US/Public_Careers/job/Berlin/Test_12": {Provider: "workday", Slug: "arts.wd12.Public_Careers"},
		"https://jobs.gem.com/office/id":                                              {Provider: "gem", Slug: "office"},
		"https://school.jobs.personio.de/job/22":                                      {Provider: "personio", Slug: "school.de"},
		"https://example.factorialhr.com/job_posting/role-23":                         {Provider: "factorial", Slug: "example.factorialhr.com"},
		"https://museum.org/jobs/feed.xml":                                            {Provider: "atom", Slug: "museum.org"},
		"https://office.org/careers":                                                  {Provider: "careers", Slug: "office.org"},
	} {
		got, ok := fromURL(link)
		if !ok || got != want || BoardURL(got) == "" {
			t.Error(link, got, ok)
		}
	}
	for _, b := range []core.Board{{Provider: "workday", Slug: "a.site.org.wd1.foo"}, {Provider: "gem", Slug: "a.b"}, {Provider: "careers", Slug: "desk.home.arpa"}, {Provider: "atom", Slug: "127.0.0.1"}, {Provider: "greenhouse", Slug: "a.b"}, {Provider: "ashby", Slug: "a..b"}} {
		if ValidBoard(b) || BoardURL(b) != "" {
			t.Error(b)
		}
	}
	if Identity("https://job-boards.eu.greenhouse.io/library/jobs/13") != Identity("https://job-boards.greenhouse.io/library/jobs/13") {
		t.Error("board region split identity")
	}
}

func TestAdditionalBoards(t *testing.T) {
	for _, tc := range []struct {
		provider, slug, url, body string
	}{
		{"atom", "museum.org", "https://museum.org/jobs/feed.xml", `<feed xmlns="http://www.w3.org/2005/Atom"><entry><id>one</id><title>Curator</title><link rel="alternate" href="https://museum.org/jobs/curator/"/><content type="html">&lt;b&gt;Plan exhibits&lt;/b&gt;</content></entry></feed>`},
		{"personio", "arts", "https://arts.jobs.personio.com/xml?language=en", `<workzag-jobs><position><id>12</id><name>Curator</name><office>Berlin</office><schedule>part-time</schedule><jobDescriptions><jobDescription><name>Role</name><value><![CDATA[<p>Plan exhibits</p>]]></value></jobDescription></jobDescriptions></position></workzag-jobs>`},
		{"factorial", "work.art.org", "https://work.art.org/", `<section><h3>Valencia</h3><ul><li class="job-offer-item" data-job-postings-url="https://work.art.org/job_posting/curator-123"><span>Curator</span><div>Onsite</div></li></ul></section>`},
		{"gem", "example", "https://api.gem.com/job_board/v0/example/job_posts/", `[{"id":"job-711","internal_job_id":"private-42","absolute_url":"https://jobs.gem.com/example/job-711?utm_source=feed","title":"Curator","first_published_at":"2026-03-26T14:00:00Z","content_plain":"Plan exhibits","location":{"name":"Vienna"},"location_type":"remote","employment_type":"full_time","offices":[{"location":{"name":"Vienna"}},{"location":{"name":"Berlin"},"deleted_at":null},{"location":{"name":"London"},"deleted_at":"2026-03-28T13:00:00Z"}]}]`},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			c := New("")
			c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != tc.url || r.Header.Get("Authorization") != "" {
					t.Fatal(r.URL)
				}
				if r.Method != "GET" || r.ContentLength != 0 || r.Header.Get("X-API-Key") != "" {
					t.Fatal(r.Method)
				}
				return mockPage(200, tc.body), nil
			})
			b, e := c.Board(t.Context(), core.Board{Provider: tc.provider, Slug: tc.slug, Name: "museum"})
			if e != nil || !b.Complete || len(b.Ads) != 1 || b.Ads[0].Job.Title != "Curator" || b.Ads[0].Job.Company != "museum" {
				t.Fatal(b, e)
			}
			j := b.Ads[0].Job
			switch tc.provider {
			case "atom", "personio":
				if !strings.Contains(j.Description, "Plan exhibits") {
					t.Error(j)
				}
			case "factorial":
				if j.Location != "Valencia" || j.Work != "onsite" || b.Ads[0].Native != "123" {
					t.Error(j)
				}
			case "gem":
				if b.Ads[0].Native != "job-711" || j.Areas != "Berlin" || j.Published != "2026-03-26T14:00:00Z" || j.Description != "Plan exhibits" || j.Location != "Vienna" || j.Contract != "full-time" || j.Work != "remote" || j.URL != "https://jobs.gem.com/example/job-711" {
					t.Error(j)
				}
			}
		})
	}
}

func TestGemFeedUsesOnlyMatchingPublishedPostLinks(t *testing.T) {
	b := core.Board{Provider: "gem", Slug: "example"}
	c := New("")
	const good = `{"id":"a-1","title":"Bid Engineer","content":"<p>Build <b>estimates</b></p>","absolute_url":"https://jobs.gem.com/example/a-1/"}`
	for _, bad := range []string{
		`{"id":"b","title":"Process Engineer","absolute_url":"https://jobs.gem.com/other/b"}`,
		`{"id":"b","title":"Quotation Engineer","absolute_url":"https://jobs.gem.com/example/not-b"}`,
		`{"id":"b","title":"Estimator","absolute_url":"https://jobs.gem.com.evil.example/example/b"}`,
		`{"id":"b","title":"Estimator","absolute_url":"https://jobs.gem.com/example/b/applications"}`,
		`{"id":"b","title":"Estimator"}`, good,
	} {
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "GET" || r.URL.Path != "/job_board/v0/example/job_posts/" {
				t.Fatal(r.Method, r.URL)
			}
			return mockPage(200, "["+good+","+bad+"]"), nil
		})
		got, err := c.Board(t.Context(), b)
		if err != nil || got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != "a-1" || got.Ads[0].Job.Description != "Build estimates" {
			t.Fatal(bad, got, err)
		}
	}
	for _, code := range []int{302, 429, 503} {
		calls := 0
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			calls++
			resp := mockPage(code, "temporarily unavailable")
			resp.Header.Set("Location", "https://example.com/other")
			resp.Header.Set("Retry-After", "7200")
			return resp, nil
		})
		start := time.Now()
		got, err := c.Board(t.Context(), b)
		if err == nil || calls != 1 || len(got.Ads) != 0 || got.Complete {
			t.Fatal(code, calls, got, err)
		}
		got.Failed(err)
		if code != 302 && got.RetryAfter.Before(start.Add(2*time.Hour)) {
			t.Fatal(code, got.RetryAfter)
		}
	}
}

func TestWorkdayPages(t *testing.T) {
	synctest.Test(t, workdayPages)
}
func workdayPages(t *testing.T) {
	for _, test := range []struct {
		second   string
		complete bool
		count    int
	}{
		{`{"total":0,"jobPostings":[{"title":"Teacher","externalPath":"/job/School/Teacher_R2"}]}`, true, 2},
		{`{"total":2,"jobPostings":[{"title":"Teacher","externalPath":"/job/School/Teacher_R1"}]}`, false, 1},
		{`{"total":4,"jobPostings":[]}`, false, 1},
		{`{"total":0,"jobPostings":[{"title":"Teacher","externalPath":"https://other.invalid"}]}`, false, 1},
	} {
		n := 0
		c := New("")
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			data, e := io.ReadAll(r.Body)
			if e != nil || r.Method != "POST" || r.URL.String() != "https://art.wd5.myworkdayjobs.com/wday/cxs/art/Jobs/jobs" || !strings.Contains(string(data), fmt.Sprintf(`"offset":%d`, n)) {
				t.Fatal(r.URL, string(data))
			}
			n++
			if n == 1 {
				return mockPage(200, `{"total":2,"jobPostings":[{"title":"Teacher","externalPath":"/job/School/Teacher_R1","locationsText":"Madrid"}]}`), nil
			}
			if n > 2 {
				t.Fatal("unbounded paging")
			}
			return mockPage(200, test.second), nil
		})
		b, e := c.Board(t.Context(), core.Board{Provider: "workday", Slug: "art.wd5.Jobs"})
		if e != nil || b.Complete != test.complete || len(b.Ads) != test.count || b.Ads[0].Native != "R1" {
			t.Fatal(b, e)
		}
	}
}

func TestPacedWorkdayWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("")
		now := time.Now()
		offsets := []int{0, 1, 2, 3, 0, 4}
		calls := 0
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			if calls >= len(offsets) {
				t.Fatal("too many requests")
			}
			want := offsets[calls]
			raw, err := io.ReadAll(r.Body)
			if err != nil || !strings.Contains(string(raw), fmt.Sprintf(`"offset":%d`, want)) {
				t.Fatal(string(raw), err)
			}
			if calls > 0 && calls != 4 && time.Since(now) < 10*time.Second {
				t.Fatal("unpaced page")
			}
			calls++
			now = time.Now()
			return mockPage(200, fmt.Sprintf(`{"total":5,"jobPostings":[{"title":"Project Engineer","externalPath":"/job/Office/Project-Engineer_R%d"}]}`, want)), nil
		})
		board := core.Board{Provider: "workday", Slug: "site.wd1.Careers"}
		window, err := c.Board(t.Context(), board)
		if err != nil || window.Complete || calls != 4 || window.NextOffset != 4 || len(window.Ads) != 4 {
			t.Fatal(window, err)
		}
		if window.Page == nil || window.Page.Total != 5 || window.Page.RowOffset != 0 || !slices.Equal(window.Page.IDs, []string{"R0", "R1", "R2", "R3"}) {
			t.Fatal("initial IDs", window.Page)
		}
		last, err := c.BoardFrom(t.Context(), board, Cursor{Offset: window.NextOffset})
		if last.Page == nil || last.Page.RowOffset != 4 || !slices.Equal(last.Page.Prefix, []string{"R0"}) || !slices.Equal(last.Page.IDs, []string{"R4"}) {
			t.Fatal("reread prefix must not count twice", last.Page)
		}
		if err != nil || last.Complete || calls != 6 || last.NextOffset != 0 || len(last.Ads) != 2 || last.Ads[1].Native != "R4" {
			t.Fatal(last, err)
		}
	})
}

func TestWorkdayFirstPageAfterLimit(t *testing.T) {
	b := core.Board{Provider: "workday", Slug: "example.wd5.Public"}
	for _, test := range []struct {
		at, n int
		total string
		next  int
	}{
		{0, 20, `"total":300,`, 20},
		{20, 20, "", 40},
		{40, 20, `"total":0,`, 60},
		{60, 4, `"total":64,`, 0},
		{80, 5, "", 0},
		{100, 0, `"total":0,`, 0},
	} {
		c := New("")
		calls := 0
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			calls++
			raw, err := io.ReadAll(r.Body)
			if calls != 1 || err != nil || !strings.Contains(string(raw), fmt.Sprintf(`"offset":%d,`, test.at)) {
				t.Fatal(calls, string(raw), err)
			}
			jobs := make([]string, test.n)
			for i := range jobs {
				jobs[i] = fmt.Sprintf(`{"title":"Project Engineer","externalPath":"/job/Office/Engineer_R%d"}`, test.at+i)
			}
			return mockPage(200, "{"+test.total+`"jobPostings":[`+strings.Join(jobs, ",")+"]}"), nil
		})
		got, err := c.BoardFrom(t.Context(), b, Cursor{Offset: test.at, AfterLimit: true})
		if err != nil || calls != 1 || got.Complete || len(got.Ads) != test.n || got.NextOffset != test.next || got.Warning == "" || strings.Contains(got.Warning, "-1") {
			t.Fatal(test, calls, len(got.Ads), got.NextOffset, got.Warning, err)
		}
		if test.n > 0 && (got.Page == nil || got.Page.RowOffset != test.at || len(got.Page.IDs) != test.n || len(got.Page.Prefix) > 0) {
			t.Fatal("wrong offset after pause", test, got.Page)
		}
	}
}

func TestRestrictedListingLinks(t *testing.T) {
	c := New("")
	c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "arts.org" || r.Method != "GET" {
			t.Fatal(r.URL)
		}
		switch r.URL.Path {
		case "/careers":
			return mockPage(200, `<a href="/careers/teacher">Teacher</a><a href="/careers/teacher">Again</a><a href="https://other.org/careers/person">Offsite</a><a href="/careers/../account">Other</a>`), nil
		case "/careers/teacher":
			return mockPage(200, `<link rel="canonical" href="https://arts.org/careers/teacher"><script type="application/ld+json">{"@graph":[{"@type":"JobPosting","title":"Teacher","description":"Lead the curriculum for a visual arts class.","datePosted":"2026-01-03","hiringOrganization":{"name":"Arts"},"applicantLocationRequirements":[{"@type":"Country","name":"ES"}],"jobLocationType":"TELECOMMUTE","baseSalary":{"currency":"EUR","value":{"minValue":40000,"maxValue":60000,"unitText":"YEAR"}}}]}</script>`), nil
		}
		t.Fatal("unexpected page", r.URL)
		return nil, nil
	})
	b, e := c.Board(t.Context(), core.Board{Provider: "careers", Slug: "arts.org"})
	if e != nil || !b.Complete || len(b.Ads) != 1 || b.Ads[0].Job.Areas != "Spain" || b.Ads[0].Job.Pay.Low != 40000 {
		t.Fatal(b, e)
	}
}

func TestRegionalPay(t *testing.T) {
	raw := `{"jobs":[{"title":"Designer","id":"123","jobUrl":"https://jobs.ashbyhq.com/library.art/123","location":"EU","secondaryLocations":[{"location":"Madrid","address":{"postalAddress":{"addressCountry":"Spain"}}}],"shouldDisplayCompensationOnJobPostings":true,"compensation":{"compensationTiers":[{"title":"Mid level","components":[{"compensationType":"Salary","interval":"1 YEAR","currencyCode":"EUR","minValue":55000,"maxValue":60000}]},{"title":"Lead","components":[{"compensationType":"EquityPercentage"},{"compensationType":"Salary","interval":"1 YEAR","currencyCode":"EUR","minValue":65000,"maxValue":70000}]}]}}]}`
	b, e := decodeBoard([]byte(raw), core.Board{Provider: "ashby", Slug: "library.art"})
	if e != nil || len(b.Ads) != 1 {
		t.Fatal(b, e)
	}
	j := b.Ads[0].Job
	if j.Areas != "Madrid · Spain" || len(j.Bands) != 2 || j.Pay.Low != 0 || j.Bands[1].Pay.Low != 65000 {
		t.Fatal(j)
	}
	for _, test := range []struct {
		min               int
		unknown, conflict bool
	}{{45000, false, false}, {62000, true, false}, {75000, false, true}} {
		fit := core.Match(j, core.Filter{Role: "Designer", Location: "Spain", Salary: test.min, Currency: "EUR"}, "local", "")
		if (len(fit.Unknown) > 0) != test.unknown || (len(fit.Conflicts) > 0) != test.conflict {
			t.Error(test, fit)
		}
	}
}

func TestEmptyOrInvalidBoards(t *testing.T) {
	for provider, slug := range map[string]string{"careers": "art.org", "atom": "art.org", "personio": "art", "factorial": "art.org", "workday": "art.wd5.Jobs", "gem": "gallery"} {
		c := New("")
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			return mockPage(200, `<html><title>Not available</title></html>`), nil
		})
		if b, err := c.Board(t.Context(), core.Board{Provider: provider, Slug: slug}); err == nil || b.Complete {
			t.Error(provider, b)
		}
	}
}

func TestWorkFromLocation(t *testing.T) {
	for label, want := range map[string]string{
		"Remote, Canada; Remote, United States": "remote", "Remote Spain": "remote", "France (Remote)": "remote",
		"United States (Remote);Canada (Remote)": "remote", "Remote (United States)": "remote",
		"Europe (Remote)": "remote", "Remote US": "remote", "Remote": "remote", "Hybrid": "hybrid",
		"Remote-friendly, London": "unknown", "Canada (not remote)": "unknown", "Remote Spain; Office": "unknown", "Hybrid or remote": "unknown", "Remote team": "unknown", "Paris": "unknown", "": "unknown",
	} {
		if got := workFromLocation(label); got != want {
			t.Errorf("%q got %q want %q", label, got, want)
		}
	}
}
func TestPayExcerpts(t *testing.T) {
	for description, n := range map[string]int{
		"Base salary €70,000–95,000 plus bonus.":             1,
		"Compensation & benefits\nEUR 96,000 - EUR 120,000.": 1,
		"Salario entre 40.000 € y 55.000 €.":                 1,
		"Pay range £20 per hour\nPay range £20 per hour":     1,
		"Salary review in 2026.":                             0, "Home setup €800 annually": 0, "Our user base doubled in 2025.": 0,
		"Base pay USD 90,000\nSalary $100k\nCompensation CHF 80k\nSalary range 50k EUR": 3,
	} {
		if got := PayExcerpts(description); len(got) != n {
			t.Errorf("excerpt for %q: %#v", description, got)
		}
	}
}
func TestProviderRetryWindows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, test := range []struct {
			code   int
			header string
			wait   time.Duration
		}{
			{429, "", time.Hour}, {429, "invalid", time.Hour}, {429, "2", time.Hour}, {429, "7200", 2 * time.Hour},
			{503, time.Now().UTC().Add(4 * time.Hour).Format(http.TimeFormat), 4 * time.Hour},
			{503, "", 0}, {403, "7200", 0},
		} {
			resp := mockPage(test.code, "private")
			resp.Header.Set("Retry-After", test.header)
			var b Batch
			b.Failed(providerError(resp))
			if test.wait == 0 {
				if !b.RetryAfter.IsZero() {
					t.Fatal("invalid cooldown", b.RetryAfter)
				}
			} else if time.Until(b.RetryAfter) != test.wait {
				t.Fatal(test, b.RetryAfter)
			}
		}
	})
}

func TestSharedProviderPacing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := New("")
		tr := client.Public.Transport.(*publicTransport)
		start := time.Now()
		if e := reserveRequest(t.Context(), tr.smart, 4*time.Second); e != nil {
			t.Fatal(e)
		}
		if e := reserveRequest(t.Context(), tr.eightfold, 2*time.Second); e != nil || time.Since(start) != 0 {
			t.Fatal("unrelated provider delayed", e)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := reserveRequest(ctx, tr.smart, 4*time.Second); err != context.DeadlineExceeded || time.Since(start) != time.Second {
			t.Fatal(err)
		}
		if err := reserveRequest(t.Context(), tr.eightfold, 2*time.Second); err != nil || time.Since(start) != 2*time.Second {
			t.Fatal(err)
		}
		if err := reserveRequest(t.Context(), tr.smart, 4*time.Second); err != nil || time.Since(start) != 4*time.Second {
			t.Fatal(err)
		}
	})
}

func TestStructuredCareersPagination(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "careers", Slug: "solar.com"}
		const board = "https://solar.com/careers"
		var html strings.Builder
		html.WriteString(`<a href="https://other.com/careers/1">Other</a><a href="/careers/track?unsubscribe=true">Other</a><a href="/careers/one/two">Subpage</a>`)
		pages := map[string]string{}
		for i := range 23 {
			link := fmt.Sprintf("%s/engineer-%d", board, i)
			fmt.Fprintf(&html, `<a href="%s">Role</a><a href="%s">Role</a>`, link, link)
			pages[link] = strings.Replace(jobDocument(link, "Solar", "Engineer"), "2025-03-07", "2000-01-01", 1)
		}
		pages[board] = html.String()
		client := New("")
		client.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			raw, ok := pages[r.URL.String()]
			if !ok {
				t.Fatal(r.URL)
			}
			return mockPage(200, raw), nil
		})
		first, e := client.Board(t.Context(), b)
		if e != nil || len(first.Ads) != 20 || first.NextOffset != 20 || first.Page.Total != 23 || first.Page.Partial || first.Complete || first.Ads[0].Native != Identity(board+"/engineer-0") {
			t.Fatal(e, len(first.Ads), first.Page)
		}
		pages[board+"/engineer-21"] = pages[board+"/engineer-0"]
		pages[board+"/engineer-22"] += pages[board+"/engineer-22"]
		last, e := client.BoardFrom(t.Context(), b, Cursor{Offset: 20})
		if e != nil || len(last.Ads) != 1 || last.Ads[0].Job.URL != board+"/engineer-20" || !last.Page.Partial || last.NextOffset != 0 {
			t.Fatal(last, e)
		}
	})
}

func TestEmployerSampleStaysLocal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const base = "https://solar.com"
		const path = "/careers/engineering-lead"
		const link = base + path
		const roles = `<a href="/careers/apply-now">Apply</a><a href="/careers/sign-up">Join</a><a href="/careers/engineer?submit=1">Apply</a><a href="https://evil.com/careers/job-1">Other</a><a href="` + path + `">Role</a><a href="/careers/engineering-senior">Role</a>`
		for _, tc := range []struct{ body, provider, tenant string }{
			{jobDocument(link, "Solar", "Engineering Lead"), "careers", "solar.com"},
			{jobDocument(link, "Another Company", "Engineering Lead"), "", ""},
			{jobDocument(link+"-other", "Solar", "Engineering Lead"), "", ""},
			{`<a href="https://jobs.ashbyhq.com/solar/` + examplePosition + `/application">Apply for this job</a>`, "ashby", "solar"},
			{`<a href="https://app.dover.com/apply/Solar/` + examplePosition + `">Apply for this job</a>`, "dover", "solar"},
			{`<a href="mailto:hr@example.org">Apply</a>`, "", ""},
		} {
			c := New("")
			const employer = "994eef1f-6f67-458d-9069-1a970cc20d2b"
			pages := map[string]string{
				base + "/":        `<a href="/careers">Jobs</a>`,
				base + "/careers": roles,
				link:              tc.body,
				doverPublic + "inbound/application-portal-job/" + examplePosition: `{"id":"` + examplePosition + `","title":"Engineer","client_id":"` + employer + `","client_name":"Solar","active":true,"is_private":false,"is_sample":false,"is_description_published":true,"is_on_careers_page":true,"created":"2025-11-02"}`,
				doverPublic + "careers-page/" + employer:                          `{"id":"` + employer + `","name":"Solar","slug":"solar","primary_domain":"solar.com"}`,
			}
			c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
				data, ok := pages[r.URL.String()]
				if !ok || r.Method != "GET" || r.Header.Get("Authorization") != "" {
					t.Fatal(r.URL)
				}
				delete(pages, r.URL.String())
				res := mockPage(http.StatusOK, data)
				res.Header.Set("Content-Type", "text/html")
				return res, nil
			})
			b, e := c.EmployerBoards(t.Context(), "solar.com")
			if e != nil || tc.provider == "" && len(b) != 0 || tc.provider != "" && (len(b) != 1 || b[0].Slug != tc.tenant || b[0].Provider != tc.provider) {
				t.Fatal(tc.provider, b, e)
			}
		}
	})
}

func TestPacedWorkdayRateLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("")
		calls := 0
		start := time.Now()
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			raw, e := io.ReadAll(r.Body)
			offset := calls
			if e != nil || calls >= 3 || !strings.Contains(string(raw), fmt.Sprintf(`"offset":%d`, offset)) || time.Since(start) != time.Duration(offset)*10*time.Second {
				t.Fatalf("request %d at %v, %s", offset, time.Since(start), raw)
			}
			calls++
			if offset == 2 {
				resp := mockPage(http.StatusTooManyRequests, "non-public response")
				resp.Header.Set("Retry-After", "7200")
				return resp, nil
			}
			return mockPage(http.StatusOK, fmt.Sprintf(`{"total":3,"jobPostings":[{"title":"Archivist","externalPath":"/job/Office/Archivist_R%d"}]}`, offset)), nil
		})
		batch, e := c.Board(t.Context(), core.Board{Provider: "workday", Slug: "example.wd5.Public"})
		if e != nil || calls != 3 || batch.Complete || batch.Page == nil || batch.Page.Total != 3 || batch.NextOffset != 2 ||
			!slices.Equal(batch.Page.IDs, []string{"R0", "R1"}) || len(batch.Ads) != 2 || time.Until(batch.RetryAfter) != 2*time.Hour || strings.Contains(batch.Warning, "non-public") {
			t.Fatal(batch, batch.Page, calls, e)
		}
	})
}

func TestPublicBoardDiagnostics(t *testing.T) {
	for code, want := range map[int]string{301: "redirected", 400: "an error", 401: "denied", 403: "denied", 404: "requested page", 405: "request method", 410: "requested page", 429: "limited", 500: "an error", 503: "unavailable", 504: "an error"} {
		res := mockPage(code, "private feed response")
		res.Header.Set("Location", "https://private.example")
		res.Header.Set("Retry-After", "private header")
		b := Batch{Complete: true, Ads: []Ad{{Native: "123"}}}
		b.Failed(fmt.Errorf("private transport context: %w", providerError(res)))
		if b.Complete || len(b.Ads) != 1 || strings.Contains(b.Warning, "private") || !strings.Contains(b.Warning, fmt.Sprintf("HTTP %d", code)) || !strings.Contains(b.Warning, want) || (code == 429) == b.RetryAfter.IsZero() {
			t.Fatal(code, b)
		}
	}
	var b Batch
	b.Failed(fmt.Errorf("private transport context: %w", context.DeadlineExceeded))
	if !strings.Contains(b.Warning, "timed out") || strings.Contains(b.Warning, "private") {
		t.Fatal(b)
	}
	b.Failed(fmt.Errorf("private transport context: %w", ErrFeed))
	if strings.Contains(b.Warning, "HTTP") || strings.Contains(b.Warning, "private") {
		t.Fatal(b)
	}
}

func TestBoardTimeoutAcrossTransport(t *testing.T) {
	client := New("")
	client.Public.Transport = transport(func(*http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("private transport context: %w", context.DeadlineExceeded)
	})
	batch, err := client.Board(t.Context(), core.Board{Provider: "tech", Slug: "apple"})
	if !errors.Is(err, ErrFeed) || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "jobs.apple.com") {
		t.Fatal(err)
	}
	batch.Failed(err)
	if !strings.Contains(batch.Warning, "timed out") || batch.Complete || !batch.RetryAfter.IsZero() {
		t.Fatal(batch)
	}
}

func TestWorkdayRecoverySpacing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("")
		start := time.Now()
		var times []time.Duration
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			times = append(times, time.Since(start))
			return mockPage(200, `{"total":2,"jobPostings":[{"title":"Archivist","externalPath":"/job/Office/Archivist_R1"}]}`), nil
		})
		visit := func(ctx context.Context, slug string) error {
			batch, err := c.BoardFrom(ctx, core.Board{Provider: "workday", Slug: slug}, Cursor{AfterLimit: true})
			if err == nil && (len(batch.Ads) != 1 || batch.Complete || batch.NextOffset != 1) {
				t.Fatal(batch)
			}
			return err
		}
		if err := visit(t.Context(), "one.wd5.Public"); err != nil {
			t.Fatal(err)
		}
		if err := visit(t.Context(), "other.wd2.Public"); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		if err := visit(ctx, "timeout.wd5.Public"); err != context.DeadlineExceeded {
			t.Fatal(err)
		}
		if err := visit(t.Context(), "next.wd5.Public"); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(times, []time.Duration{0, 0, 10 * time.Second}) {
			t.Fatal(times)
		}
	})
}

func TestZeroEyesJobHeader(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const base = "https://zeroeyes.com/careers"
		const link = base + "/" + examplePosition
		const listing = `<a href="` + link + `">Engineer</a>`
		const ld = `<link rel="canonical" href="` + link + `"><script type="application/ld+json">{"@type":"JobPosting","title":"Engineer","description":"` + sampleDescription + `","datePosted":"2026-01-03","hiringOrganization":{"name":"ZeroEyes"}}</script>`
		const place = `<div><span>Location</span><span>Remote / Hybrid / Conshohocken, PA</span></div>`
		const header = `<h1>Engineer</h1><div><div><span>Department</span><span>Technology</span></div><div><span>Employment Type</span><span>Full-time</span></div>` + place + `</div>`
		time.Sleep(time.Date(2026, 1, 7, 0, 0, 0, 0, time.UTC).Sub(time.Now()))
		for _, tc := range []struct {
			html string
			ok   bool
		}{
			{ld + header, true},
			{ld + strings.Replace(header, "Engineer", "Chemist", 1), false},
			{ld + strings.Replace(header, place, place+place, 1), false},
			{ld + strings.Replace(header, place, "", 1) + place, false},
			{ld + header + header, false},
			{strings.Replace(ld, "ZeroEyes", "Someone Else", 1) + header, false},
			{strings.Replace(ld, examplePosition, "different", 1) + header, false},
		} {
			got := readPages(t, core.Board{Provider: "careers", Slug: "zeroeyes.com"}, map[string]string{base: listing, link: tc.html})
			if got.Complete != tc.ok || (len(got.Ads) == 1) != tc.ok {
				t.Fatal(tc.ok, got)
			}
			if tc.ok && (got.Ads[0].Job.Location != "Remote / Hybrid / Conshohocken, PA" || got.Ads[0].Job.Work == "remote") {
				t.Fatal(got.Ads[0].Job)
			}
		}
	})
}
