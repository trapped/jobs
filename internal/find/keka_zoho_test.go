package find

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestHostedCareerSites(t *testing.T) {
	for link, expected := range map[string]core.Board{
		"https://studio.keka.com/careers/jobdetails/32353":                                               {Provider: "keka", Slug: "studio"},
		"https://studio.zohorecruit.eu/jobs/Open-positions/323533623555/Sales-Manager?source=CareerSite": {Provider: "zoho", Slug: "studio.eu.Open-positions"},
		"https://studio.zohorecruit.in/jobs/careers":                                                     {Provider: "zoho", Slug: "studio.in.careers"},
		"https://studio.zohorecruit.com/jobs/Careers/1135":                                               {Provider: "zoho", Slug: "studio.com.Careers"},
	} {
		got, ok := discoveredBoard(link)
		back, roundTrip := discoveredBoard(BoardURL(expected))
		if !ok || !roundTrip || got != expected || back != expected {
			t.Fatal(link, got, back)
		}
	}
	for _, u := range []string{"a.keka.com/careers/faq", "a.keka.com/careers/jobdetails/42/etc", "a.keka.com/employee", "a.b.keka.com/careers", "a.b.zohorecruit.in/jobs/Careers", "a.zohorecruit.in/jobs/Careers/invalid", "a.zohorecruit.eu/jobs/Careers/36/title/application", "a.zohorecruit.com.example/jobs/Careers", "a.zohorecruit.in/jobs/..", "www.zohorecruit.in/jobs/Careers", "x.zohorecruit.com/jobs/bad.name"} {
		if b, ok := discoveredBoard("https://" + u); ok {
			t.Errorf("%s became %+v", u, b)
		}
	}
	b := core.Board{Provider: "keka", Slug: "loop"}
	if (Member{Domain: "loop.com", Name: "Loop"}).matchesBoard(b) || !(Member{Domain: "loophealth.com", Name: "Loop Health"}).matchesBoard(b) {
		t.Fatal("mixed Loop companies")
	}
}

func TestKekaPublishedFeed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "keka", Slug: "sample"}
		const base = "https://sample.keka.com"
		const url = base + "/careers/"
		const id = "a0a0a0a0-81d1-40d1-ae8f-22a3e4e575f3"
		const path = "/ats/documents/" + id + "/careerportal/0123456789abcdef0123456789abcdef.html"
		const embedded = url + "api/embedjobs/default/active/" + id
		const org = url + "api/organization/default/careerportalinfo"
		const rows = `[{"id":418,"title":"Project Engineer","publishedOn":"1999-02-11T09:00:00.001Z","jobLocations":[{"city":"Bengaluru","state":"KA","countryName":"India"}],"description":"<p>` + sampleDescription + `</p>","salaryRangeFormat":"INR 3,00,000.00 - 10,00,000.00"},{"id":77,"title":"Talent Pool","publishedOn":"1999-03-01T04:05:06Z","jobLocations":[{"name":"Remote"}],"description":"` + sampleDescription + `"}]`
		pages := map[string]string{
			url:         `<script>fetch('` + path + `')</script>`,
			base + path: `<script src="` + url + "api/embedjobs/js/" + id + `"></script>`,
			org:         `{"name":"Sample Corp","careersPortalDomain":"sample.keka.com"}`,
			embedded:    rows,
		}
		got := readPages(t, b, pages)
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != "418" || !slices.Equal(got.Page.IDs, []string{"418", "77"}) {
			t.Fatal(got)
		}
		j := got.Ads[0].Job
		if j.Published != "1999-02-11" || j.URL != url+"jobdetails/418" || j.Company != "Sample Corp" || j.Location != "Bengaluru, KA, India" || j.Pay.Low != 0 || !strings.Contains(j.Description, "INR") || !strings.Contains(j.Description, sampleDescription) {
			t.Fatal(j)
		}
		pages[embedded] = strings.Replace(rows, "1999-02-11", "no-date", 1)
		if bad := readPages(t, b, pages); bad.Complete || len(bad.Ads) != 0 {
			t.Fatal(bad)
		}
		delete(pages, embedded)
		pages[url] = `<script src="https://cdn.keka.com/careers/v/2026/scripts/app/app.min.js"></script>`
		pages[url+"api/jobs/default/active"] = rows
		if r := readPages(t, b, pages); !r.Complete || len(r.Ads) != 1 {
			t.Fatal(r)
		}
		delete(pages, url+"api/jobs/default/active")
		pages[org] = strings.Replace(pages[org], "sample.", "different.", 1)
		client := New("")
		client.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			data, ok := pages[r.URL.String()]
			if !ok {
				t.Fatal("unexpected request", r.URL)
			}
			return mockPage(200, data), nil
		})
		if _, err := client.Board(t.Context(), b); err == nil {
			t.Fatal("accepted mismatched portal")
		}
	})
}

func TestZohoPublicPosting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "zoho", Slug: "acme.eu.Public"}
		const site = "https://acme.zohorecruit.eu/jobs/Public"
		const link = site + "/123"
		const head = `<meta property="og:site_name" content="Acme"><meta property="og:url" content="%s">`
		const meta = `<input type="hidden" id="meta" value='{"employee_portal":false,"list_url":"` + site + `","source":"CareerSite","page_name":"Public","org_info":{"company_name":"Acme","hide_company_name":false}}'>`
		const ref = `"id":"123","Publish":true,"Posting_Title":"Process - Engineer"`
		const rows = `<input type="hidden" id="jobs" value='[{` + ref + `},{"id":"125","Publish":false,"Keep_on_Career_Site":true},{"id":"136","Is_Locked":true,"Publish":true}]'>`
		const record = `[{` + ref + `,"Date_Opened":"1998-11-07","Job_Description":"<p>` + sampleDescription + `</p>","City":"Kolar","State":"Karnataka","Country":"India","Job_Type":"Full time","Remote_Job":false}]`
		encode := func(raw string) string {
			return `<script>` + "\nvar jobs = JSON.parse('" + strings.NewReplacer(`"`, `\x22`, "-", `\-`, "/", `\/`).Replace(raw) + "');\n</script>"
		}
		index := fmt.Sprintf(head, site) + meta + rows
		detail := fmt.Sprintf(head, link+"/Process-Engineer?source=CareerSite")
		pages := map[string]string{site: index, link: detail + encode(record)}
		result := readPages(t, b, pages)
		if !result.Complete || len(result.Ads) != 1 || result.Ads[0].Native != "123" || !slices.Equal(result.Withdrawn, []string{"125", "136"}) {
			t.Fatal(result)
		}
		j := result.Ads[0].Job
		if j.Company != "Acme" || j.Published != "1998-11-07" || j.Contract != "full-time" || j.Title != "Process - Engineer" || j.Location != "Kolar, Karnataka, India" || j.URL != link || j.Description != sampleDescription {
			t.Fatal(j)
		}
		for _, pair := range [][2]string{{"123", "124"}, {"Process", "Senior"}, {"Publish", "XPublish"}, {sampleDescription, ""}} {
			pages[link] = detail + encode(strings.Replace(record, pair[0], pair[1], 1))
			r := readPages(t, b, pages)
			if r.Complete || len(r.Ads) > 0 || slices.Contains(r.Withdrawn, "123") {
				t.Fatal(pair, r)
			}
		}
		for _, m := range []string{strings.Replace(detail, "123/", "1234/", 1), strings.Replace(detail, "Acme", "Wrong", 1), strings.Replace(detail, "acme.", "other.", 1), detail + detail, detail + encode(record)} {
			pages[link] = m + encode(record)
			if r := readPages(t, b, pages); r.Complete || len(r.Ads) > 0 {
				t.Fatal(r)
			}
		}
		pages[link] = detail + encode(strings.Replace(record, "true", "false", 1))
		if r := readPages(t, b, pages); !r.Complete || len(r.Ads) > 0 || !slices.Equal(r.Withdrawn, []string{"123", "125", "136"}) {
			t.Fatal(r)
		}
		for _, pair := range [][2]string{{"employee_portal\":false", "employee_portal\":true"}, {"CareerSite", "Employee"}, {"Acme", "Other"}, {"125", "123"}, {"\"Publish\":true", "\"Else\":true"}} {
			c := New("")
			c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != site {
					t.Fatalf("unverified site read %s", r.URL)
				}
				return mockPage(200, strings.Replace(index, pair[0], pair[1], 1)), nil
			})
			if _, e := c.Board(t.Context(), b); e == nil {
				t.Fatal(pair)
			}
		}
	})
}
func TestZohoLiteral(t *testing.T) {
	if s := zohoLiteral(`\x22Développement\u0020\u00e9tude\/dev\-ops\x22`); s != `"Développement étude/dev-ops"` {
		t.Fatal(s)
	}
	for _, v := range []string{`a\`, `a\x`, `a\xGG`, `a\z`, `a\uD800`, `[]');other('[]`} {
		if s := zohoLiteral(v); s != "" {
			t.Fatal(v, s)
		}
	}
}
