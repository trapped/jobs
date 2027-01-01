package find

import (
	"encoding/json/v2"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

const sampleUUID = "edac405a-2bea-4cb7-8dca-d37b53ee0be8"

func TestHostedInternationalSites(t *testing.T) {
	for link, want := range map[string]core.Board{
		luccaBase + "studio/process-engineer-" + sampleUUID: {Provider: "lucca", Slug: "studio"},
		pyjamaBase + "studio/process-engineer-4a8554":       {Provider: "pyjama", Slug: "studio"},
		heroHome("au") + "organisations/studio/":            {Provider: "employmenthero", Slug: "au.studio"},
		heroHome("en-ca") + "organisations/studio/":         {Provider: "employmenthero", Slug: "en-ca.studio"},
		heroHome("sg") + "organisations/studio/":            {Provider: "employmenthero", Slug: "sg.studio"},
		"https://careers.factorial.com/":                    {Provider: "factorial", Slug: "careers.factorial.com"},
	} {
		got, ok := discoveredBoard(link)
		back, roundTrip := discoveredBoard(BoardURL(want))
		if !ok || !roundTrip || got != want || back != want {
			t.Error(link, got, back)
		}
	}
	for _, raw := range []string{luccaBase + "studio/open-jobs", luccaBase + "studio/name-" + sampleUUID + "/details", pyjamaBase + "studio/job/apply", pyjamaBase + "studio/../demo", heroHome("sg") + "position/any-role/", heroHome("other") + "organisations/studio/", "https://employmenthero.com.evil.com/jobs/organisations/studio/", "https://labs.factorialhr.com/", "https://apidoc.factorialhr.com/"} {
		if b, ok := discoveredBoard(raw); ok {
			t.Errorf("%s became %+v", raw, b)
		}
	}
}

// Use a date before the synctest clock's epoch.
func hostedDocument(link string) string {
	return strings.Replace(jobDocument(link, "Studio", "Process Engineer"), "2025-03-07", "1999-03-07", 1)
}

func TestLuccaStructuredOffer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "lucca", Slug: "studio"}
		site := BoardURL(b)
		path := "/studio/process-engineer-" + sampleUUID
		link := luccaBase + strings.TrimPrefix(path, "/")
		index := `<title>Studio</title><link rel="canonical" href="` + site + `">
   <ul class="jobBoard-offers">
    <li class="jobBoard-offers-item"><a class="jobBoard-offers-item-link" href="` + path + `">Process Engineer</a></li>
    <li class="jobBoard-offers-item"><a class="jobBoard-offers-item-link" href="/studio/talent-pool-ddac405a-2bea-4cb7-8dca-d37b53ee0be8">Talent Pool</a></li>
   </ul>`
		detail := `<link rel="canonical" href="` + link + `">
   <a class="jobOffer-link" href="/studio">Back</a><p class="jobOffer-article-company">Studio</p>
   <h1 data-testid="job-offer-title">Process Engineer</h1>
   <span data-testid="job-offer-publication-date">Le 10/04/1999</span>
   <span data-testid="job-offer-location">Lausanne, Switzerland</span>
   <span data-testid="job-offer-salary-range">55K - 60K € par an</span>
   <span data-testid="job-offer-remote-work">Télétravail partiel</span>
   <div class="jobOffer-article-content">
   <p data-testid="job-offer-description"><p>Design and assess new manufacturing and production lines.</p></p>
   <h2>Qualifications</h2><p data-testid="job-offer-expected-profile"><p>Chemical engineering degree.</p></p>
   <h2>Unrelated</h2><p>Other jobs</p></div>`
		batch := readPages(t, b, map[string]string{site: index, link: detail})
		if !batch.Complete || len(batch.Ads) != 1 || batch.Ads[0].Native != sampleUUID || len(batch.Page.IDs) != 2 {
			t.Fatal(batch)
		}
		j := batch.Ads[0].Job
		if j.Company != "Studio" || j.Published != "1999-04-10" || j.Pay.Low != 55000 || j.Pay.High != 60000 || j.Work != "hybrid" || !strings.Contains(j.Description, "Chemical engineering") || strings.Contains(j.Description, "Other jobs") {
			t.Fatal(j)
		}
		for _, wrong := range []string{strings.Replace(index, "/studio/", "/other/", 1), strings.Replace(index, "jobBoard-offers-item-link", "unparsed", 1), strings.Replace(index, "ddac405a", "edac405a", 1)} {
			if _, _, err := luccaIndex([]byte(wrong), "studio"); err == nil {
				t.Fatal("accepted incomplete or foreign index")
			}
		}
		for _, bad := range []string{strings.Replace(detail, link, site, 1), strings.Replace(detail, "Studio", "Other", 1), strings.Replace(detail, "Process Engineer", "Unknown", 1)} {
			if _, ok := luccaPosting([]byte(bad), jobLink{url: link, title: "Process Engineer"}, "studio", "Studio"); ok {
				t.Fatal("unrelated role")
			}
		}
		if luccaAnnual("45,000 - 55,000 € per year").Low != 45000 || luccaAnnual("3K - 4K € per month").High != 0 {
			t.Fatal("unreliable pay conversion")
		}
	})
}

func TestPyjamaPublicCompanyJobs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "pyjama", Slug: "studio"}
		site := BoardURL(b)
		company := `"companyDetails":{"id":47,"name":"Studio","slug":"studio"},"companySlug":"studio"`
		start := `<script id="__NEXT_DATA__">{"props":{"pageProps":{` + company
		end := `}}}</script>`
		link := site + "/process-engineer-42"
		role := `{"id":42,"title":"Process Engineer","slug":"process-engineer-42","published_internally":false,"location":"London, UK"}`
		first := pyjamaAPI + "studio&page=1"
		second := pyjamaAPI + "studio&page=2"
		detail := start + `,"jobDetails":` + role + end + strings.Replace(hostedDocument(link), `"@type":"JobPosting"`, `"@type":"JobPosting","identifier":{"value":42}`, 1)
		pages := map[string]string{
			site:   start + end,
			first:  `{"count":2,"results":[` + role + `],"next":"https://other.invalid/private"}`,
			second: `{"count":2,"results":[{"id":45,"slug":"internal-45","title":"Manager","published_internally":true}],"next":null}`,
			link:   detail,
		}
		batch := readPages(t, b, pages)
		if !batch.Complete || len(batch.Ads) != 1 || batch.Ads[0].Native != "42" || batch.Ads[0].Job.Location != "London, UK" || !slices.Equal(batch.Page.IDs, []string{"42", "45"}) {
			t.Fatal(batch)
		}
		for _, change := range [][2]string{{`"value":42`, `"value":4`}, {`"id":47`, `"id":79`}, {`"id":42`, `"id":43`}, {"false", "true"}} {
			pages[link] = strings.Replace(detail, change[0], change[1], 1)
			invalid := readPages(t, b, pages)
			if invalid.Complete || len(invalid.Ads) != 0 || !invalid.Page.Partial {
				t.Fatal(invalid)
			}
		}
	})
}

func TestEmploymentHeroRegionalPosting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "employmenthero", Slug: "au.studio"}
		site := BoardURL(b)
		home := heroHome("au") + "position/"
		link := home + "process-engineer-42/"
		title := "Process Engineer"
		active, demo := true, false
		r := heroRow{ID: sampleUUID, Org: "14209299-9109-40ad-a935-c3b24cebf118", Name: "Studio", Tenant: "studio", Slug: "process-engineer-42", Title: title, URL: link, Active: &active, Demo: &demo, Country: "GB"}
		pool := r
		pool.EOI, pool.ID = true, "5dac405a-2bea-4cb7-8dca-d37b53ee0be8"
		pending := r
		pending.Active, pending.ID = &demo, "9dac405a-2bea-4cb7-8dca-d37b53ee0be8"
		total := 3
		l := heroList{Total: &total, Pages: 1, Index: heroAPI + "studio/jobs", Base: home, Rows: []heroRow{r, pool, pending}}
		raw, err := json.Marshal(l)
		if err != nil {
			t.Fatal(err)
		}
		index := `<script id="wp-script-module-data-@wordpress/interactivity">{"state":{"companyJobsList":` + string(raw) + `}}</script>`
		regional := heroHome("uk") + "position/" + r.Slug + "/"
		page := hostedDocument(regional) + `<a class="company-link" href="` + heroHome("uk") + `organisations/studio/">Studio</a><button data-career-page-job-id="` + r.ID + `"></button>`
		for _, target := range []string{regional, link + "other", strings.Replace(regional, "/uk/", "/zz/", 1), regional + "?id=1", "https://unrelated.org/uk/jobs/position/" + r.Slug + "/"} {
			c := New("")
			c.Public.Transport = transport(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case site:
					return mockPage(200, index), nil
				case link:
					res := mockPage(http.StatusMovedPermanently, "")
					res.Header.Set("Location", target)
					return res, nil
				case regional:
					return mockPage(200, page), nil
				default:
					t.Fatal("unexpected target", req.URL)
				}
				return nil, nil
			})
			batch, err := c.Board(t.Context(), b)
			if err != nil {
				t.Fatal(err)
			}
			if target == regional {
				if !batch.Complete || len(batch.Ads) != 1 || batch.Ads[0].Job.URL != regional || batch.Ads[0].Native != r.ID || len(batch.Page.IDs) != total {
					t.Fatal(batch)
				}
			} else if batch.Complete || !batch.Page.Partial || len(batch.Ads) != 0 {
				t.Fatal("accepted unrelated redirect", batch)
			}
		}
		for _, bad := range []string{strings.Replace(page, "/studio/", "/unrelated/", 1), strings.Replace(page, r.ID, pool.ID, 1), strings.Replace(page, title, "Admin", 1)} {
			if _, ok := heroDetail([]byte(bad), regional, site, r); ok {
				t.Fatal("accepted mismatched posting")
			}
		}
	})
}

func TestEmploymentHeroPagination(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		count := 11
		list := heroList{Total: &count, Pages: 2, Index: heroAPI + "studio/jobs"}
		good := `{"data":{"page_index":"2","item_per_page":"10","page_index":2,"item_per_page":10,"total_pages":2,"total_items":11,"items":[{"id":"job"}]}}`
		for i, s := range []string{good, strings.Replace(good, `"2"`, `"3"`, 1), strings.Replace(good, `"page_index":2`, `"page_index":1`, 1), strings.Replace(good, `"id":"job"`, `"id":"job","id":"other"`, 1)} {
			v := visit{ctx: t.Context(), client: http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
				if req.URL.String() != list.Index+"?page_index=2&item_per_page=10" {
					t.Fatal(req.URL)
				}
				return mockPage(200, s), nil
			})}}
			rows, err := v.heroPage(list, 2)
			if (err == nil) != (i == 0) || err == nil && (len(rows) != 1 || rows[0].ID != "job") {
				t.Fatal(i, rows, err)
			}
		}
	})
}
