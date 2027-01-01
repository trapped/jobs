package find

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

const sampleDescription = "Build and maintain distributed systems for a global engineering organization."

func jobDocument(link, name, title string) string {
	return `<link rel="canonical" href="` + link + `"><script type="application/ld+json">{"@type":"JobPosting","title":"` + title + `","hiringOrganization":{"name":"` + name + `"},"datePosted":"2025-03-07","jobLocation":{"address":{"addressCountry":"GB","addressLocality":"London"}},"description":"` + sampleDescription + `"}</script>`
}

func readPages(t *testing.T, b core.Board, pages map[string]string) Batch {
	t.Helper()
	client := New("")
	client.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		data, ok := pages[r.URL.String()]
		if !ok || r.Method != "GET" || r.Header.Get("Authorization") != "" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL)
		}
		return mockPage(200, data), nil
	})
	batch, e := client.Board(t.Context(), b)
	if e != nil {
		t.Fatal(e)
	}
	return batch
}

func TestTechnologyOrigins(t *testing.T) {
	for _, site := range techSites {
		b := core.Board{Provider: "tech", Slug: site.slug}
		if !ValidBoard(b) || BoardURL(b) != site.url {
			t.Fatal(site)
		}
		got, ok := discoveredBoard(site.url)
		if !ok || got != b {
			t.Fatal("unrecognized career link", site, got)
		}
	}
	for _, raw := range []string{"https://www.amazon.jobs.evil.example/en/jobs/12345/apply", "https://jobs.apple.com@localhost/en-us/search", "https://www.google.com/search?q=jobs", "https://www.ycombinator.com/companies/industry/health", "https://www.ycombinator.com/jobs", "https://www.metacareers.com/blog/foo"} {
		if b, ok := discoveredBoard(raw); ok {
			t.Fatal(raw, b)
		}
	}
	for _, tc := range []struct{ slug, path string }{{"snap", "/job?id=R123456"}, {"shopify", "/careers/engineer_acebad00-fee1-4da6-a009-863134d505cd"}, {"atlassian", "/company/careers/details/12345"}} {
		jobs, e := careersLinks([]byte(`<a href="/blog">Careers</a><a href="`+tc.path+`"></a><a href="`+tc.path+`"></a><a href="https://attacker.example`+tc.path+`"></a>`), tc.slug)
		if e != nil || len(jobs) != 1 || !strings.HasSuffix(jobs[0].url, tc.path) {
			t.Fatal(tc.slug, jobs, e)
		}
	}
}

func TestPublicTechnologyPostings(t *testing.T) {
	for _, key := range []string{"meta", "netflix", "microsoft", "nvidia", "qualcomm", "arm", "intuit", "zoom"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			site := technologySite(key)
			const id = "103452196620"
			var url, index, payload string
			switch key {
			case "meta":
				url = "https://www.metacareers.com/profile/job_details/" + id + "/"
				index = site.url + "sitemap.xml"
			case "arm":
				url = "https://careers.arm.com/job/london/architect/33099/" + id
				index = "https://careers.arm.com/sitemap.xml"
			case "zoom":
				url = "https://www.careers.zoom.us/job-details/engineer-jobs-" + id
				index = site.url + "sitemap.xml"
			case "intuit":
				url = "https://jobs.intuit.com/job/london/engineer/27595/" + id
				index = "https://jobs.intuit.com/sitemap.xml"
			case "netflix":
				url = site.url + "/job/" + id
				index = "https://explore.jobs.netflix.net/api/apply/v2/jobs?domain=netflix.com&start=0&num=10&sort_by=timestamp"
				payload = `{"count":1,"positions":[{"id":"` + id + `","name":"Engineer","canonicalPositionUrl":"` + url + `"}]}`
			default:
				url = site.url + "/job/" + id
				index = strings.TrimSuffix(site.url, "/careers") + "/api/pcsx/search?domain=" + key + ".com&start=0"
				payload = `{"data":{"count":1,"positions":[{"id":` + id + `,"name":"Engineer","positionUrl":"/careers/job/` + id + `","locations":["London, UK"]}]}}`
			}
			if payload == "" {
				payload = "<urlset><url><loc>" + url + "</loc></url></urlset>"
			}
			doc := jobDocument(url, site.name, "Engineer")
			if key == "zoom" {
				doc = strings.ReplaceAll(doc, "2025-03-07", "07-Mar-2025")
			}
			batch := readPages(t, core.Board{Provider: "tech", Slug: key}, map[string]string{index: payload, url: doc})
			if !batch.Complete || len(batch.Ads) != 1 || batch.Ads[0].Native != id || batch.Ads[0].Job.Company != site.name || batch.Ads[0].Job.Published != "2025-03-07" {
				t.Fatal(batch)
			}
			if _, ok := officialPosting([]byte(doc+doc), url, false); ok {
				t.Fatal("accepted multiple roles")
			}
			if _, ok := officialPosting([]byte(doc), url+"3", true); ok {
				t.Fatal("changed ID")
			}
		})
	}
}

func TestOnTranslations(t *testing.T) {
	const link = "https://jobs.on.com/careers/job/563980771365274"
	page := func(lang, desc string) string {
		doc := jobDocument(link, "On", "Software Engineer")
		doc = strings.Replace(doc, `"title":`, `"inLanguage":"`+lang+`","url":"`+link+`","title":`, 1)
		return strings.Replace(doc, sampleDescription, desc, 1)
	}
	en := page("en", sampleDescription)
	de := page("de-CH", "Die Entwicklung verteilter Systeme gehört zu deinen Aufgaben.")
	for _, doc := range []string{de + en, en + de} {
		if j, ok := officialPosting([]byte(doc), link, true); !ok || j.Description != sampleDescription {
			t.Fatal(j, ok)
		}
	}
	for _, other := range []string{en, strings.Replace(de, "London", "Paris", 1), strings.Replace(de, "Software Engineer", "Tech Lead", 1), strings.ReplaceAll(de, link, link+"1"), de + de} {
		if _, ok := officialPosting([]byte(en+other), link, true); ok {
			t.Fatal(other)
		}
	}
}

func TestOnSwissOffices(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const index = "https://jobs.on.com/api/pcsx/search?domain=on.com&start=0"
		const link = "https://jobs.on.com/careers/job/563980770758276"
		const rows = `{"data":{"count":3,"positions":[
			{"id":563980770758271,"name":"Retail","positionUrl":"/careers/job/563980770758271","locations":["Tokyo"],"standardizedLocations":["Tokyo,JP"]},
			{"id":563980770758274,"name":"Sales","positionUrl":"/careers/job/563980770758274","locations":["Lake Zurich"],"standardizedLocations":["Lake Zurich, IL, US"]},
			{"id":563980770758276,"name":"Engineer","positionUrl":"/careers/job/563980770758276","locations":["Europe","Zurich"],"standardizedLocations":["Europe","Zürich, ZH, CH"]}
		]}}`
		b := core.Board{Provider: "tech", Slug: "on-ch"}
		doc := strings.Replace(jobDocument(link, "On", "Engineer"), "2025-03-07", "1999-03-07", 1)
		pages := map[string]string{index: rows, link: doc}
		got := readPages(t, b, pages)
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.Location != "Europe · Zürich, ZH, CH" || got.Ads[0].Job.URL != link {
			t.Fatal(got)
		}
		for _, invalid := range []string{`["Europe"]`, `["Europe","Unknown"]`, "null"} {
			pages[index] = strings.Replace(rows, `["Europe","Zürich, ZH, CH"]`, invalid, 1)
			if got := readPages(t, b, pages); got.Complete || len(got.Ads) != 0 || !got.Page.Partial {
				t.Fatal(invalid, got)
			}
		}
	})
}

func TestAppleJobsExcludePipelines(t *testing.T) {
	t.Parallel()
	page := func(v string) string {
		b, _ := json.Marshal(v)
		return "<script>window.__staticRouterHydrationData = JSON.parse(" + string(b) + ");</script>"
	}
	raw := page(`{"loaderData":{"search":{"searchResults":[
 {"type":"PIPE","id":"PIPE-200123456","positionId":"200123456","postingTitle":"Engineer"},
 {"type":"REQ","id":"200123457","positionId":"200123457","postingTitle":"Engineer","postExternal":true,"transformedPostingTitle":"engineer","locations":[{"name":"London","countryName":"UK"}]}
 ],"totalRecords":2,"page":1}}}`) + `<a href="/en-us/details/200123457/engineer"></a>`
	detail := page(`{"loaderData":{"jobDetails":{"jobsData":{"id":"REQ-200123457","positionId":"200123457","type":"REQ","postingTitle":"Engineer","description":"` + sampleDescription + `"}}}}`)
	b := readPages(t, core.Board{Provider: "tech", Slug: "apple"}, map[string]string{
		"https://jobs.apple.com/en-us/search?search=&page=1":      raw,
		"https://jobs.apple.com/en-us/details/200123457/engineer": detail,
	})
	if !b.Complete || len(b.Ads) != 1 || b.Ads[0].Native != "200123457" || b.Ads[0].Job.Location != "London, UK" {
		t.Fatal(b)
	}
}

func TestAppleReusesOnlyVerifiedLocationCopies(t *testing.T) {
	t.Parallel()
	const common = `"type":"REQ","positionId":"200123456","postingTitle":"Engineer","transformedPostingTitle":"engineer","jobSummary":"Build and test distributed systems."`
	const index = common + `,"postExternal":true,"isMultiLocation":true,"postDateInGMT":"2026-03-01T10:00:00Z","localeInfo":{"languageCode":"en_US"}`
	const london = `{` + index + `,"id":"200123456-01","locations":[{"postLocationId":"lon","name":"London","countryID":"GB"}]}`
	const leeds = `{` + index + `,"id":"200123456-02","locations":[{"postLocationId":"lds","name":"Leeds","countryID":"GB"}]}`
	const opening = `{` + common + `,"id":"REQ-200123456","jobNumber":"200123456-01","postDateInGMT":"2026-03-01T10:00:00+00:00",
 "selectedLocale":"en_US","description":"Lead the team","localizations":{"en_US":{"posting":{` + common + `,"description":"Lead the team"}}},
 "locations":[{"id":"lon","active":true,"name":"London","countryID":"GB","postingIdentifier":"01"},
 {"id":"lds","active":true,"name":"Leeds","countryID":"GB","postingIdentifier":"02"}]}`
	page := func(v string) string {
		data, _ := json.Marshal(v)
		return `<script>window.__staticRouterHydrationData = JSON.parse(` + string(data) + `);</script>`
	}
	const root = "https://jobs.apple.com"
	const first = "/en-us/details/200123456-01/engineer"
	const second = "/en-us/details/200123456-02/engineer"
	raw := page(`{"loaderData":{"search":{"searchResults":[`+london+","+leeds+`],"totalRecords":2,"page":1}}}`) +
		`<a href="` + first + `"></a><a href="` + second + `"></a>`
	// Only the London detail is available. The posting lists both offices.
	b := readPages(t, core.Board{Provider: "tech", Slug: "apple"}, map[string]string{
		root + "/en-us/search?search=&page=1": raw,
		root + first:                          page(`{"loaderData":{"jobDetails":{"jobsData":` + opening + `}}}`),
	})
	if !b.Complete || len(b.Ads) != 2 || b.Ads[0].Job.Location != "London" || b.Ads[1].Job.Location != "Leeds" || b.Ads[1].Job.URL != root+second || b.Ads[1].Native != "200123456-02" {
		t.Fatal(b)
	}
	parse := func(s string) appleOpening {
		var item appleOpening
		if err := json.Unmarshal([]byte(s), &item); err != nil {
			t.Fatal(err)
		}
		return item
	}
	original := parse(opening)
	for _, changed := range []string{
		strings.Replace(leeds, "-02", "-03", 1),
		strings.Replace(leeds, "lds", "elsewhere", 1),
		strings.Replace(leeds, "GB", "US", 1),
		strings.Replace(leeds, "Leeds", "Manchester", 1),
		strings.Replace(leeds, "en_US", "en_GB", 1),
		strings.Replace(leeds, "2026-03", "2026-04", 1),
		strings.Replace(leeds, "Build", "Design", 1),
		strings.Replace(leeds, "200123456", "200999999", 1),
	} {
		if original.covers(parse(changed)) {
			t.Fatal("shared a different posting", changed)
		}
	}
	for _, changed := range []string{
		strings.Replace(opening, `"lds","active":true`, `"lds","active":false`, 1),
		strings.Replace(opening, `"postingIdentifier":"02"`, `"postingIdentifier":"03"`, 1),
		strings.Replace(opening, "Lead the team", "Office-specific duties", 1),
	} {
		other := parse(changed)
		if other.covers(parse(leeds)) {
			t.Fatal("unconfirmed sibling office", changed)
		}
	}
}

func TestGoogleBoardNeedsMatchingLink(t *testing.T) {
	raw := `<script>AF_initDataCallback({key: 'ds:1', hash: '10', data:[[["123456789","Process Engineer",null,[0,"` + sampleDescription + `"],null,null,null,"Google",null,[["Madrid"]],null]],[],1,20], sideChannel:{}})</script>`
	url := technologySite("google").url + "?page=1"
	b := core.Board{Provider: "tech", Slug: "google"}
	incomplete := readPages(t, b, map[string]string{url: raw})
	if incomplete.Complete || len(incomplete.Ads) != 0 {
		t.Fatal("accepted an unlinked tuple")
	}
	got := readPages(t, b, map[string]string{url: raw + `<a href="jobs/results/123456789-engineer"></a>`})
	if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.Location != "Madrid" || got.Ads[0].Native != "123456789" {
		t.Fatal(got)
	}
}

func TestAmazonPartitionsAndRequisitions(t *testing.T) {
	raw := []byte(`{"hits":10000,"facets":{"category_facet":[{"Software Development":6000},{"a":6900},{"c":5100}]}}`)
	parts, total, e := amazonShards(raw)
	if e != nil || total != 18000 || !slices.Equal(parts[0], []string{"Software Development"}) || len(parts[1]) != 1 || len(parts[3]) != 1 {
		t.Fatal(parts, total, e)
	}
	var page amazonResults
	page.Request = `{"jobPostingSearchRequest":{"accessLevel":"EXTERNAL","start":"100","filterFacets":[{"name":"category","values":[{"name":"Software Development"}]}]}}`
	if !page.agrees(100, parts[0]) || page.agrees(200, parts[0]) || page.agrees(100, parts[1]) {
		t.Fatal("wrong offset or shard")
	}
	page.Request = strings.Replace(page.Request, "EXTERNAL", "INTERNAL", 1)
	if page.agrees(100, parts[0]) {
		t.Fatal("internal search")
	}
	r := amazonRecord{ID: "987654", Path: "/en/jobs/987654/engineer", Other: []string{`{"locationNonStemming":"Madrid, Spain"}`}, Published: "January 12, 2025"}
	if j, ok := r.listing(); !ok || j.Location != "Madrid, Spain" || j.Published != "2025-01-12" {
		t.Fatal(j, ok)
	}
	r.Path = "/en/jobs/987654/"
	if j, ok := r.listing(); !ok || j.URL != "https://www.amazon.jobs/en/jobs/987654/" {
		t.Fatal("valid posting without transliteration", j, ok)
	}
	r.Path = "/en/jobs/987654/%2e%2e"
	if _, ok := r.listing(); ok {
		t.Fatal("encoded path")
	}
	r.Path = "/en/jobs/999999/engineer"
	if _, ok := r.listing(); ok {
		t.Fatal("wrong requisition ID")
	}
}

func TestYCSitemapAndVacancy(t *testing.T) {
	const path = "/companies/solar/jobs/xyz-senior-engineer"
	sitemap := `<urlset><url><loc>` + ycSite + path + `</loc></url><url><loc>` + ycSite + path + `</loc></url>
 <url><loc>https://www.ycombinator.com.evil.example/companies/other/jobs/foo-bar</loc></url><url><loc>` + ycSite + `/companies/industry/solar</loc></url></urlset>`
	got, e := ycBoards([]byte(sitemap))
	if e != nil || !slices.Equal(got, []core.Board{{Provider: "yc", Slug: "solar"}}) {
		t.Fatal(got, e)
	}
	data := []byte(`<div data-page='{"props":{"company":{"name":"Solar","slug":"solar"},"job":{"id":573,"title":"Engineer","companyName":"Solar","url":"` + path + `","companyUrl":"/companies/solar","location":"London, UK"}}}'></div>` + jobDocument(ycSite+path, "Solar", "Engineer"))
	page, e := ycPage(data, "solar")
	r := page.Props.Job
	if j, ok := ycListing(data, "solar", r); e != nil || !ok || j.Title != "Engineer" || j.Location != "London, UK" {
		t.Fatal(j, ok, e)
	}
	r.ID++
	if _, ok := ycListing(data, "solar", r); ok {
		t.Fatal("URL reused by a different native ID")
	}
	pay := core.Pay{Low: 80000, High: 150000, Currency: "USD", Period: "year"}
	if got := ycSalary(pay, "£80K - £150K"); got.Currency != "GBP" || got.Low != 80000 {
		t.Fatal(got)
	}
	for _, shown := range []string{"£80K - £145K", "€80K - £150K", "£80K - £150K USD", "$85K monthly"} {
		if ycSalary(pay, shown).Low != 0 {
			t.Fatal(shown)
		}
	}
}

func TestStreamedGreenhouseValidation(t *testing.T) {
	b := core.Board{Provider: "greenhouse", Slug: "solar"}
	job := `{"id":402,"title":"Engineer","absolute_url":"https://job-boards.greenhouse.io/solar/jobs/402"}`
	for _, n := range []int{1, 2} {
		body := fmt.Sprintf(`{"meta":{"total":%d},"other":[],"jobs":[%s]}`, n, job)
		got, err := streamGreenhouse(strings.NewReader(body), b)
		if err != nil || got.Complete != (n == 1) || len(got.Ads) != 1 {
			t.Fatal(err, got)
		}
	}
	for _, raw := range []string{`{"meta":{"total":0}}`, `{"jobs":[],"jobs":[]}`, `{"jobs":null}`, `{"jobs":[` + job, `{"jobs":[]}{}`, `{"jobs":[{"content":"` + strings.Repeat("x", 3<<20) + `"}]}`} {
		if got, err := streamGreenhouse(strings.NewReader(raw), b); err == nil || got.Complete || len(got.Ads) != 0 {
			t.Fatal("malformed feed accepted", len(raw))
		}
	}
}

func TestRappiPublicVacancies(t *testing.T) {
	t.Parallel()
	const board = "https://careers.rappi.com/en/careers"
	const index = "https://careers.rappi.com/sitemap.xml"
	const other = "805cad11-0988-4a0f-998e-6a66702db5fb"
	const job = `{"jobId":"JC123","vacancyId":"` + examplePosition + `","isConfidential":false,"status":"open","title":"Operations Analyst","locations":[{"cities":["Bogotá"],"country":"Colombia"},{"cities":["Santiago"],"country":"Chile"}],"description":"` + sampleDescription + `","responsibilities":["Forecast demand"]}`
	tags := func(id string) string { return "<url><loc>" + board + "/" + id + "</loc></url>" }
	contents := segmentScript(`"jobs":[` + job + "," + strings.Replace(strings.Replace(job, examplePosition, other, 1), "false", "true", 1) + "]")
	pages := map[string]string{board: contents, index: "<urlset>" + tags(examplePosition) + tags(other) + "</urlset>"}
	got := readPages(t, core.Board{Provider: "tech", Slug: "rappi"}, pages)
	if got.Complete || len(got.Ads) != 1 {
		t.Fatal(got)
	}
	j := got.Ads[0].Job
	if j.URL != board+"/"+examplePosition || !strings.Contains(j.Description, "Forecast demand") || !strings.Contains(j.Location, "Chile") || !strings.Contains(j.Location, "Bogotá") {
		t.Fatal(j)
	}
	pages[index] = "<urlset>" + tags(other) + "</urlset>"
	if got = readPages(t, core.Board{Provider: "tech", Slug: "rappi"}, pages); got.Complete || len(got.Ads) != 0 {
		t.Fatal(got)
	}
}

func TestNetrisBoundPosting(t *testing.T) {
	t.Parallel()
	const link = "https://netris.io/jobs/estimator/"
	markup := `<ul><li class="type-jobs post-22 status-publish"><div class="job-card"><h2 class="job-card__title">Estimator</h2><p class="job-card__location">Remote, US</p><a class="job-card__btn" href="` + link + `">Read</a></div></li></ul>`
	refs, e := careersLinks([]byte(markup), "netris")
	if e != nil || len(refs) != 1 || refs[0].id != "22" {
		t.Fatal(refs, e)
	}
	detail := `<link rel="canonical" href="` + link + `"><body class="single-jobs postid-22"><div><h2>Estimator</h2><div class="fl-rich-text">About this position and its requirements. ` + sampleDescription + `</div><div><h2>Apply for this job</h2><form>Private fields</form></div></div></body>`
	parse := func(s string) (core.Listing, bool) {
		return careerPosting([]byte(s), technologySite("netris"), refs[0])
	}
	j, ok := parse(detail)
	if !ok || j.Title != "Estimator" || j.URL != link || strings.Contains(j.Description, "Private") {
		t.Fatal(j)
	}
	for _, k := range []string{"Estimator", "postid-22", link, "Apply for this job", "single-jobs"} {
		if _, ok = parse(strings.Replace(detail, k, "wrong", 1)); ok {
			t.Fatal(k)
		}
	}
	if _, err := careersLinks([]byte(strings.Replace(markup, "netris.io", "netris.io.evil.org", 1)), "netris"); err == nil {
		t.Fatal("unrelated employer")
	}
}

func TestByteDancePublicSupplier(t *testing.T) {
	const posting = `{"id":"7712345678901234567","title":"Software Engineer","description":"` + sampleDescription + `","requirement":"Go and TypeScript","code":"AV4","city_info":{"en_name":"Helsinki","parent":{"en_name":"Finland"}},"channel_online_status":null,"recruit_type":{"en_name":"Intern"}}`
	for _, tc := range []struct{ slug, tenant, host string }{{"bytedance", "en", "jobs.bytedance.com"}, {"tiktok", "tiktok", "api.lifeattiktok.com"}} {
		t.Run(tc.slug, func(t *testing.T) {
			t.Parallel()
			c := New("")
			b := core.Board{Provider: "tech", Slug: tc.slug}
			body := `{"code":0,"data":{"count":102,"job_post_list":[` + posting + `]}}`
			c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
				if r.Method != "POST" || r.URL.String() != "https://"+tc.host+"/api/v1/public/supplier/search/job/posts" || r.Header.Get("Website-Path") != tc.tenant || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Fatal(r.URL)
				}
				var q struct {
					Offset  int    `json:"offset"`
					Limit   int    `json:"limit"`
					Keyword string `json:"keyword"`
				}
				if json.UnmarshalRead(r.Body, &q) != nil || q.Offset != 100 || q.Limit != 100 || q.Keyword != "" {
					t.Fatal(q)
				}
				return mockPage(200, body), nil
			})
			read := func() (Batch, error) { return c.BoardFrom(t.Context(), b, Cursor{Offset: 100}) }
			got, e := read()
			if e != nil || len(got.Ads) != 1 || got.NextOffset != 101 || got.Complete || got.Page.Total != 102 {
				t.Fatal(got, e)
			}
			j := got.Ads[0].Job
			if j.URL != BoardURL(b)+"/7712345678901234567" || j.Location != "Helsinki, Finland" || j.Contract != "internship" || !strings.Contains(j.Description, "Go and TypeScript") {
				t.Fatal(j)
			}
			orig := body
			for _, pair := range [][2]string{{"7712345678901234567", "../wrong"}, {"null", "0"}, {`"code":0`, `"code":1`}, {`"count":102`, `"count":-1`}, {`"code":"AV4"`, `"code":""`}, {`"recruit_type":`, `"job_post_info":{"expiry_time":1577836800000},"recruit_type":`}} {
				body = strings.Replace(orig, pair[0], pair[1], 1)
				if got, _ = read(); len(got.Ads) > 0 || got.Complete {
					t.Fatal(pair, got)
				}
			}
		})
	}
}

func TestFoodologyPublicOnly(t *testing.T) {
	t.Parallel()
	const sample = `[{"id":"` + examplePosition + `","titulo":"Ingeniero de planta","sucursalId":"mx","abierta":true,"archivada":false,"pausada":false,"cupo":1,"createdAt":"2025-03-01T04:05:06Z","reabiertaAt":"2025-04-04T04:05:06Z","requisitos":"` + sampleDescription + `","salario":1234,"sucursal":{"id":"mx","nombre":"Santa Fe","estadoMx":"CDMX","pais":"MX"},"reclutador":{"email":"private@example.org"}}]`
	b := core.Board{Provider: "tech", Slug: "foodology"}
	read := func(body string) Batch { return readPages(t, b, map[string]string{foodologyPublic: body}) }
	got := read(sample)
	if !got.Complete || len(got.Ads) != 1 {
		t.Fatal(got)
	}
	j := got.Ads[0].Job
	if j.Published != "2025-04-04" || j.Location != "Santa Fe, CDMX, México" || j.Description != sampleDescription || j.Pay.Low != 0 || j.URL != BoardURL(b)+"postulacion/index.html?vacanteId="+examplePosition {
		t.Fatal(j)
	}
	for _, pair := range [][2]string{{"true", "false"}, {`"archivada":false`, `"archivada":true`}, {`"pausada":false`, `"pausada":true`}, {`"sucursalId":"mx"`, `"sucursalId":"co"`}, {`"cupo":1`, `"cupo":0`}, {examplePosition, "/apply"}} {
		if other := read(strings.Replace(sample, pair[0], pair[1], 1)); len(other.Ads) > 0 {
			t.Fatal(pair, other)
		}
	}
}

func TestProtocolLabsOnlyOwnVacancies(t *testing.T) {
	t.Parallel()
	const path = "/jobs/openings/finance-lead"
	const link = "https://os.pl.xyz" + path
	const team = `"team":{"uid":"` + labID + `","name":"Protocol Labs","inAppApplyAvailable":true}`
	const job = `{"uid":"finance-lead","roleTitle":"Finance Lead","location":["London"],"applyUrl":null}`
	const outside = `{"uid":"external","roleTitle":"Another lead","applyUrl":"https://other.example.org"}`
	const links = `<a href="` + path + `">Finance</a><a href="/jobs/openings/external">Second</a>`
	board := links + segmentScript(`"groups":[{"team":{"uid":"outsider","name":"Other"},"roles":[`+job+`]},{`+team+`,"roles":[`+job+","+outside+`],"totalRoles":2}]`)
	detail := segmentScript(`"group":{`+team+`,"totalRoles":1,"roles":[`+job+`]}`) + strings.Replace(jobDocument(link, "Protocol Labs", "Finance Lead"), `"title":`, `"identifier":{"value":"finance-lead"},"title":`, 1)
	rs, e := labRoles([]byte(board), false)
	if e != nil || len(rs) != 2 {
		t.Fatal(e)
	}
	b := readPages(t, core.Board{Provider: "tech", Slug: "protocol-labs"}, map[string]string{labJobs: board, link: detail})
	if !b.Complete || len(b.Ads) != 1 || b.Ads[0].Native != "finance-lead" {
		t.Fatal(b)
	}
	if _, ok := officialPosting([]byte(strings.Replace(detail, `"value":"finance-lead"`, `"value":"other"`, 1)), link, false); ok {
		t.Fatal("wrong native ID")
	}
	if _, e = labRoles([]byte(strings.ReplaceAll(board, labID, "another")), false); e == nil {
		t.Fatal("missing Protocol Labs")
	}
}

func TestCiderUsesEmployerOnly(t *testing.T) {
	t.Parallel()
	const id = "7777777777777777771"
	const older = "7666666666666666660"
	const other = "7777777777777777772"
	hint := func(k, ref, link string) string {
		return `{"company_id":"` + k + `","ats_posting_id":"` + ref + `","apply_url":"` + link + `","title":"Unverified title"}`
	}
	page := segmentScript(`"jobs":[` + strings.Join([]string{
		hint(ciderCompany, id, ciderLink(id)), hint(ciderCompany, id, ciderLink(id)),
		hint("other", other, ciderLink(other)), hint(ciderCompany, other, ciderLink(id)),
		hint(ciderCompany, other, "https://other.invalid/"+other), hint(ciderCompany, "../secrets", ciderLink("../secrets")),
	}, ",") + `]`)
	refs := ciderReferences([]byte(page), older+"\n", []string{older, "../secrets"})
	if !slices.Equal(refs, []string{older, id}) {
		t.Fatal(refs)
	}
	if got := ciderReferences(nil, "", []string{older}); !slices.Equal(got, []string{older}) {
		t.Fatal(got)
	}
	const record = `{"code":0,"data":{"job_post_detail":{"id":"` + id + `","job_id":"` + older + `","publish_time":1735689600000,"channel_online_status":1,"title":"Design Lead","city_list":[{"en_name":"London"}],"description":"` + sampleDescription + `","requirement":"Design experience"}}}`
	j, ok := verifyCider([]byte(record), id)
	if !ok || j.Company != "Cider" || j.Title != "Design Lead" || j.URL != ciderLink(id) || j.Published != "2025-01-01" || j.Location != "London" {
		t.Fatal(j, ok)
	}
	for _, pair := range [][2]string{{id, other}, {older, "0"}, {"1735689600000", "0"}, {`"code":0`, `"code":1`}, {`"channel_online_status":1`, `"channel_online_status":42`}, {`"channel_online_status"`, `"missing"`}, {sampleDescription, ""}} {
		if _, ok = verifyCider([]byte(strings.Replace(record, pair[0], pair[1], 1)), id); ok {
			t.Fatal(pair)
		}
	}
	for _, i := range []string{id, other} {
		inactive, valid := verifyCider([]byte(strings.Replace(record, `"channel_online_status":1`, `"channel_online_status":0`, 1)), i)
		if valid || inactive.URL != "" {
			t.Fatal("inactive channel is not a withdrawal", i, valid)
		}
	}
	client := New("")
	client.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != ciderBoard {
			t.Fatal(r.URL)
		}
		return mockPage(200, `<script id="js-websiteInfo">{"tenant_info":{"tenant_name":"Different"},"website_info":{"path":"index"}}</script>`), nil
	})
	if _, err := client.Board(t.Context(), core.Board{Provider: "tech", Slug: "cider"}); err == nil {
		t.Fatal("wrong tenant")
	}
}

func TestLegacyGreenhouseLinks(t *testing.T) {
	b := core.Board{Provider: "greenhouse", Slug: "solar"}
	for raw, want := range map[string]string{
		"http://solar.jobs?gh_jid=63":                                                      "https://solar.jobs/?gh_jid=63",
		"http://careers.solar.org/engineering?gh_jid=63":                                   "https://careers.solar.org/engineering?gh_jid=63",
		"https://boards.greenhouse.io/embed/job_app?for=solar&token=63&gh_jid=63":          "https://job-boards.greenhouse.io/solar/jobs/63",
		"http://careers.solar.org/engineering?gh_jid=62":                                   "",
		"http://careers.solar.org/engineering":                                             "",
		"http://op:secret@careers.solar.org/engineering?gh_jid=63":                         "",
		"http://careers.solar.org/engineering?gh_jid=63&token=63":                          "",
		"http://careers.solar.org/engineering?gh_jid=63#apply":                             "",
		"http://careers.solar.org:8080/engineering?gh_jid=63":                              "",
		"http://router.home.arpa/engineering?gh_jid=63":                                    "",
		"https://boards.greenhouse.io/embed/job_app?for=solar&token=secret&gh_jid=63":      "",
		"https://boards.greenhouse.io/embed/job_app?for=solar&token=63&token=63&gh_jid=63": "",
		"https://boards.greenhouse.io/embed/job_app?for=solar&token=63&gh_jid=63&extra=1":  "",
		"https://boards.greenhouse.io/embed/job_app?for=other&token=63&gh_jid=63":          "",
		"https://boards.greenhouse.io/embed/job_app?for=solar&token=63&gh_jid=64":          "",
		"https://other.example.com/embed/job_app?for=solar&token=63&gh_jid=63":             "",
	} {
		body := fmt.Sprintf(`{"meta":{"total":1},"jobs":[{"title":"Engineer","id":63,"absolute_url":%q}]}`, raw)
		got, err := streamGreenhouse(strings.NewReader(body), b)
		if err != nil || got.Complete != (want != "") || want == "" && len(got.Ads) > 0 || want != "" && (len(got.Ads) != 1 || got.Ads[0].Job.URL != want) {
			t.Errorf("%q: %#v %v", raw, got, err)
		}
	}
	j := greenhouseJob{URL: "http://www.nordeus.com/careers?gh_jid=601"}
	if j.link("nordeus", "601") != "" {
		t.Fatal("missing department")
	}
	if err := json.Unmarshal([]byte(`{"departments":[{"name":"Engineering & Science"}]}`), &j); err != nil || j.link("nordeus", "601") != "https://nordeus.com/open-positions/engineering_&_science/601" {
		t.Fatal(j, err)
	}
	j.Departments[0].Name = "../elsewhere"
	if j.link("nordeus", "601") != "" {
		t.Fatal("invalid department")
	}
}

func TestAmazonCategoryCursor(t *testing.T) {
	b := core.Board{Provider: "tech", Slug: "amazon"}
	const group = "Software Development"
	const index = `{"hits":2,"facets":{"category_facet":[{"Software Development":1},{"Applied Science":1}]}}`
	page := func(category string) string {
		return fmt.Sprintf(`{"hits":1,"job_posting_search_request":%q,"jobs":[{"job_category":%q,"id_icims":"1298123","company_name":"Amazon","job_path":"/en/jobs/1298123/engineer","title":"Software Engineer","description":%q,"normalized_location":"Chicago"}]}`, `{"jobPostingSearchRequest":{"accessLevel":"EXTERNAL","start":"0","filterFacets":[{"name":"category","values":[{"name":"Software Development"}]}]}}`, category, sampleDescription)
	}
	for _, tt := range []struct {
		cursor  int
		family  string
		partial bool
		count   int
	}{
		{0, group, false, 1}, {16900, group, true, 1}, {0, "Other", true, 0},
	} {
		c := New("")
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			q := r.URL.Query()
			switch {
			case q.Get("facets[]") == "category":
				return mockPage(200, index), nil
			case q.Get("category[]") == group && q.Get("offset") == "0" && len(q["category[]"]) == 1:
				return mockPage(200, page(tt.family)), nil
			}
			t.Fatalf("unrecognized category %s", r.URL)
			return nil, ErrURL
		})
		result, err := c.BoardFrom(t.Context(), b, Cursor{Offset: tt.cursor})
		if err != nil || len(result.Ads) != tt.count || result.Complete || result.Page == nil || result.Page.Partial != tt.partial || result.NextOffset <= amazonFamilyCursor {
			t.Fatal(tt, result, err)
		}
	}
}

func TestZalandoPublishedRequisitions(t *testing.T) {
	const base = "https://jobs.zalando.com"
	const link = base + "/en/jobs/2717964"
	const data = `{"job":{"id":"2717964","closed":false,"title":"Proposal Engineer","offices":["Germany - Ansbach","Remote Work"],"rawData":{"Job_Req_Id":"2717964","Posting_Title":"Proposal Engineer","Company":"Tradebyte Software GmbH","Time_Type":"Full time","Job_Posting_Status":"In Review","Job_Posting_Start_Date":"2025-01-02","Recruiter_Email":"ignore@example.org"}}}`
	makePage := func(body string) string {
		payload, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		return `<link rel="canonical" href="` + link + `"><h1>Proposal Engineer</h1><button>Apply</button><form>Applicant questions</form><article><h1>Responsibilities</h1><p>` + sampleDescription + `</p></article><script>self.__next_f.push([1,` + string(payload) + `])</script>`
	}
	page := makePage(data)
	batch := readPages(t, core.Board{Provider: "tech", Slug: "zalando"}, map[string]string{
		base + "/sitemap.xml": `<urlset><url><loc>` + base + `/en/jobs/2717964-Proposal-%2F-Quote</loc></url><url><loc>` + base + `/de/jobs/2717964-Deutsch</loc></url><url><loc>` + base + `/en/blog/jobs</loc></url></urlset>`,
		link:                  page,
	})
	if !batch.Complete || len(batch.Ads) != 1 || batch.Ads[0].Native != "2717964" {
		t.Fatalf("inventory %+v", batch)
	}
	j := batch.Ads[0].Job
	if j.Contract != "full-time" || j.Work != "remote" || j.URL != link || j.Company != "Tradebyte Software GmbH" || j.Description != "Responsibilities\n"+sampleDescription || j.Location != "Germany - Ansbach · Remote Work" {
		t.Fatal(j)
	}
	for _, bad := range []string{
		makePage(strings.Replace(data, `"closed":false`, `"closed":true`, 1)),
		makePage(strings.Replace(data, `"closed":false,`, "", 1)),
		makePage(strings.Replace(data, `"Job_Req_Id":"2717964"`, `"Job_Req_Id":"2700000"`, 1)),
		makePage(strings.Replace(data, "Proposal Engineer", "Other", 1)),
		makePage(strings.Replace(data, "In Review", "Closed", 1)),
		strings.Replace(page, link, link+"2", 1), strings.Replace(page, "Apply", "Related roles", 1),
		strings.Replace(page, "<h1>Proposal Engineer</h1>", "", 1),
	} {
		if _, ok := zalandoPosting([]byte(bad), "2717964", link); ok {
			t.Fatal("accepted inconsistent or closed posting")
		}
	}
}

func TestEmployerRequisitions(t *testing.T) {
	for _, tc := range []struct{ key, site, employer, wd, id string }{
		{"paypal", "https://paypal.eightfold.ai", "PayPal", "paypal.wd1.jobs", "R0139721"},
		{"autodesk", "https://jobs.autodesk.com", "Autodesk", "autodesk.wd1.Ext", "26WD102291"},
		{"globalfoundries", "https://careers.gf.com", "GlobalFoundries", "globalfoundries.wd1.External", "JR-2605527"},
		{"micron", "https://careers.micron.com", "Micron Technology", "micron.wd1.External", "JR106736"},
		{"hp", "https://apply.hp.com", "HP", "hp.wd5.ExternalCareerSite", "3169549"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			b := core.Board{Provider: "tech", Slug: tc.key}
			endpoint := tc.site + "/api/pcsx/search?domain=" + tc.key + ".com&start=0"
			const path = "/careers/job/103452196620"
			payload := `{"data":{"count":1,"positions":[{"id":103452196620,"name":"Engineer","atsJobId":"` + tc.id + `","displayJobId":"` + tc.id + `","positionUrl":"` + path + `","locations":["London, UK"]}]}}`
			link := tc.site + path
			doc := jobDocument(link, tc.employer, "Engineer")
			got := readPages(t, b, map[string]string{endpoint: payload, link: doc})
			if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != tc.id || got.Ads[0].Job.Company != tc.employer || got.Ads[0].Job.URL != link {
				t.Fatal(got)
			}
			ad := got.Ads[0]
			key, peer := ad.CatalogIdentity()
			if peer != "workday:"+tc.wd {
				t.Fatal(peer)
			}
			for _, raw := range []string{"https://example.com/careers/job/123456", link + "/apply", link + "?url=other"} {
				wrong := ad
				wrong.Job.URL = raw
				if _, source := wrong.CatalogIdentity(); source != "" {
					t.Fatal("unverified URL", raw)
				}
			}
			alt := ad
			alt.Quality = 2
			if _, source := alt.CatalogIdentity(); source != "" {
				t.Fatal("unverified record")
			}
			alt = ad
			alt.Source = peer
			alt.Job.URL = BoardURL(core.Board{Provider: "workday", Slug: tc.wd}) + "/job/London/Engineer_" + tc.id
			if altKey, source := alt.CatalogIdentity(); altKey != key || source != ad.Source {
				t.Fatal(altKey, source)
			}
			alt.Job.URL += "-2"
			if _, source := alt.CatalogIdentity(); source != "" {
				t.Fatal("different workday requisition suffix")
			}
			for _, bad := range []string{
				strings.Replace(payload, tc.id, "other", 1),
				strings.ReplaceAll(payload, tc.id, "other/role"),
				strings.ReplaceAll(payload, tc.id, ""),
				strings.ReplaceAll(payload, "Engineer", "Marketing Manager"),
			} {
				c := indexFixture(t, func(r *http.Request) (int, string) {
					switch r.URL.String() {
					case endpoint:
						return 200, bad
					case link:
						return 200, doc
					}
					t.Fatal(r.URL)
					return 500, ""
				})
				if batch, err := c.Board(t.Context(), b); err == nil && (len(batch.Ads) > 0 || batch.Complete) {
					t.Fatal(bad, batch)
				}
			}
		})
	}
}

func TestDSMExternalPosition(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "dsm"}
		const base = "https://jobs.dsm-firmenich.com"
		const index = base + "/api/pcsx/search?domain=dsm.com&start=0"
		const link = base + "/careers/job/562949978940111"
		const payload = `{"data":{"count":1,"positions":[{"id":"562949978940111","name":"Process Engineer","atsJobId":"83942","displayJobId":"83942","positionUrl":"/careers/job/562949978940111"}]}}`
		if got, ok := discoveredBoard(link); !ok || got != b {
			t.Fatal(got, ok)
		}
		detail := strings.Replace(jobDocument(link, "dsm-firmenich", "Process Engineer"), "2025-03-07", "1999-10-10", 1)
		for _, tc := range [][2]string{{payload, detail},
			{strings.Replace(payload, "83942", "83943", 1), detail},
			{strings.ReplaceAll(payload, "83942", "invalid"), detail},
			{strings.Replace(payload, "Process Engineer", "Other", 1), detail},
			{payload, strings.ReplaceAll(detail, "dsm-firmenich", "other")},
			{payload, strings.ReplaceAll(detail, "562949978940111", "562949978940113")},
		} {
			got := readPages(t, b, map[string]string{index: tc[0], link: tc[1]})
			if tc[0] == payload && tc[1] == detail {
				if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != "562949978940111" || got.Ads[0].Job.Company != "dsm-firmenich" {
					t.Fatal(got)
				}
			} else if len(got.Ads) > 0 || got.Complete {
				t.Fatal(got)
			}
		}
	})
}
