package find

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func unifiedFixture(t *testing.T, b core.Board, result func(string, int) string) *Client {
	t.Helper()
	c := New("")
	c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.String() != "https://"+b.Slug+"/services/recruiting/v1/jobs" || r.Header.Get("Authorization") != "" || r.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL)
		}
		var q struct {
			Locale string `json:"locale"`
			Page   int    `json:"pageNumber"`
			Sort   string `json:"sortBy"`
		}
		body, e := io.ReadAll(r.Body)
		if e != nil || json.Unmarshal(body, &q) != nil || q.Locale == "" || q.Sort != "date" {
			t.Fatal(string(body), e)
		}
		return mockPage(200, result(q.Locale, q.Page)), nil
	})
	return c
}

func TestSwissPostLanguagesAndBrands(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "successfactors", Slug: "job.post.ch", Name: "Swiss Post"}
		seen := []string{}
		client := unifiedFixture(t, b, func(locale string, page int) string {
			if page != 0 {
				t.Fatal(page)
			}
			seen = append(seen, locale)
			switch locale {
			case "en_US":
				return `{"totalJobs":1,"jobSearchResult":[{"response":{"id":"322","unifiedStandardTitle":"Platform &amp; AI","urlTitle":"Platform-%26-AI","supportedLocales":["en_US","de_DE"],"unifiedStandardStart":"1/18/99","jobLocationShort":["Bellinzona|Ticino|TI|Switzerland|CHE ","homeoffice|Switzerland|CHE "],"brandUrl":"PostFinance","cust_brandCompanyJobSearch":["PostFinance"]}}]}`
			case "de_DE":
				return `{"totalJobs":2,"jobSearchResult":[{"response":{"id":"322","unifiedStandardTitle":"Plattform","urlTitle":"Plattform","supportedLocales":["de_DE"],"unifiedStandardStart":"18.01.99","brandUrl":"PostFinance","jobLocationShort":["Bern|Bern|BE|Schweiz|CHE"]}},{"response":{"id":"330","unifiedStandardTitle":"Softwarearchitekt","urlTitle":"Softwarearchitekt","supportedLocales":["de_DE"],"brandUrl":"PostKG","unifiedStandardStart":"18.01.99","jobLocationShort":["Bern|Bern|BE|Schweiz|CHE"]}}]}`
			default:
				return `{"totalJobs":0,"jobSearchResult":[]}`
			}
		})
		batch, err := client.Board(t.Context(), b)
		if err != nil || !batch.Complete || len(batch.Ads) != 2 || strings.Join(seen, ",") != "en_US,de_DE,fr_FR,it_IT" {
			t.Fatal(batch, err, seen)
		}
		a := batch.Ads[0]
		if a.Source != "successfactors:job.post.ch" || a.Native != "322" || a.Job.Title != "Platform & AI" || a.Job.Published != "1999-01-18" || a.Job.Company != "PostFinance" || a.Job.Location != "Bellinzona, Switzerland · homeoffice, Switzerland" || a.Job.URL != "https://jobs.postfinance.ch/job/Platform-%26-AI/322-en_US/" {
			t.Fatal(a)
		}
		if b2, ok := fromURL("https://jobs.postfinance.ch/job/Plattform/322-de_DE/"); !ok || b2.Provider != b.Provider || b2.Slug != b.Slug {
			t.Fatal(b2, ok)
		}
		if j := batch.Ads[1].Job; j.Company != "Swiss Post" || j.URL != "https://job.post.ch/PostKG/job/Softwarearchitekt/330-de_DE/" {
			t.Fatal(j)
		}
	})
}

func TestUnifiedSAPIncompleteIndexes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "successfactors", Slug: "jobs.zkb.ch"}
		row := func(id int) string {
			return fmt.Sprintf(`{"response":{"id":"%d","unifiedStandardTitle":"AI Engineer","urlTitle":"AI-Engineer","supportedLocales":["de_DE"],"unifiedStandardStart":"01.02.99","jobLocationShort":["Zürich"]}}`, id)
		}
		var ten []string
		for i := 1; i <= 10; i++ {
			ten = append(ten, row(i))
		}
		for _, test := range []struct {
			last     string
			complete bool
			count    int
		}{
			{`{"totalJobs":11,"jobSearchResult":[` + row(11) + `]}`, true, 11},
			{`{"totalJobs":11,"jobSearchResult":[` + row(10) + `]}`, false, 10},
			{`{"totalJobs":12,"jobSearchResult":[` + row(11) + `]}`, false, 10},
			{`{"totalJobs":11,"jobSearchResult":[]}`, false, 10},
			{`{"totalJobs":11,"jobSearchResult":[` + strings.Replace(row(11), "AI-Engineer", "..%2fother", 1) + `]}`, false, 10},
		} {
			c := unifiedFixture(t, b, func(locale string, page int) string {
				if locale != "de_DE" || page > 1 {
					t.Fatal(locale, page)
				}
				if page == 0 {
					return `{"totalJobs":11,"jobSearchResult":[` + strings.Join(ten, ",") + `]}`
				}
				return test.last
			})
			batch, e := c.Board(t.Context(), b)
			if e != nil || batch.Complete != test.complete || len(batch.Ads) != test.count {
				t.Fatal(test.last, batch, e)
			}
		}
		for _, raw := range []string{`{}`, `{"totalJobs":0,"jobSearchResult":[]}`, `{"totalJobs":1,"jobSearchResult":[{}]}`} {
			c := unifiedFixture(t, b, func(string, int) string { return raw })
			if batch, e := c.Board(t.Context(), b); e == nil || batch.Complete {
				t.Fatal(raw, batch, e)
			}
		}
	})
}

func TestUnifiedSAPPostingIdentity(t *testing.T) {
	const title = "Software Engineer"
	for _, tc := range []struct{ host, link, shell, attrs string }{
		{"job.post.ch", "https://jobs.postfinance.ch/job/Software-Engineer/345-de_DE/", `id="search-wrapper"`, ""},
		{"job.post.ch", "https://job.post.ch/job/Software-Engineer/345-it_IT/", `class="jobDisplayShell"`, ""},
		{"jobs.zkb.ch", "https://jobs.zkb.ch/job/Software-Engineer/345-de_DE/", `class="jobDisplayShell"`, ""},
		{"jobs.mobiliar.ch", "https://jobs.mobiliar.ch/Protekta/job/Software-Engineer/345-de_DE/", `class="jobDisplayShell"`, ""},
		{"jobs.mobiliar.ch", "https://jobs.mobiliar.ch/Xpertcenter/job/Software-Engineer/345-it_IT/", `class="jobDisplayShell"`, ""},
		{"jobs.worldline.com", "https://jobs.worldline.com/payone/job/Software-Engineer/345-en_US/", `class="jobDisplayShell"`, `itemprop="description"`},
		{"careers.hexagon.com", "https://careers.hexagon.com/job/Software-Engineer/345-en_GB/", `class="jobDisplayShell"`, `itemprop="description"`},
	} {
		b := core.Board{Provider: "successfactors", Slug: tc.host}
		j := core.Listing{Title: title, URL: tc.link}
		body := `<span class="rtltextaligneligible" ` + tc.attrs + `><ul><li>` + sampleDescription + `</li></ul></span>`
		raw := `<link rel="canonical" href="` + tc.link + `"><meta property="og:title" content="` + title + `"><div ` + tc.shell + `><span class="rtltextaligneligible" itemprop="description">[[placeholder]]</span>` + body + body + `</div>`
		c := indexFixture(t, func(r *http.Request) (int, string) {
			if r.URL.String() != tc.link {
				t.Fatal(r.URL)
			}
			return 200, raw
		})
		desc, err := c.Description(t.Context(), b, "345", j)
		if err != nil || strings.Count(desc, sampleDescription) != 1 || strings.Contains(desc, "placeholder") {
			t.Fatal(tc.link, desc, err)
		}
		for _, bad := range []string{strings.Replace(raw, "345", "777", 1), strings.Replace(raw, title, "Another title", 1), strings.Replace(raw, "canonical", "alternate", 1), strings.ReplaceAll(raw, "rtltextaligneligible", "other")} {
			if s, e := unifiedText([]byte(bad), b, "345", j); e == nil || s != "" {
				t.Fatal(s, e)
			}
		}
	}
	for _, bad := range []string{
		"https://jobs.zkb.ch/job/Title/346-de_DE/",
		"https://jobs.zkb.ch/job/Title/345-en_US/",
		"https://jobs.zkb.ch/job/Title/345-de_DE/?redirect=elsewhere",
		"https://jobs.zkb.ch/job/Title%2fother/345-de_DE/",
		"https://jobs.zkb.ch/job/%2e/345-de_DE/",
		"https://jobs.zkb.ch/payone/job/Title/345-de_DE/",
		"https://jobs.postfinance.ch/job/Title/345-de_DE/",
		"https://jobs.zkb.ch.invalid/job/Title/345-de_DE/",
	} {
		c := indexFixture(t, func(r *http.Request) (int, string) { t.Fatal(r.URL); return 500, "" })
		if _, e := c.Description(t.Context(), core.Board{Provider: "successfactors", Slug: "jobs.zkb.ch"}, "345", core.Listing{URL: bad, Title: title}); e == nil {
			t.Fatal(bad)
		}
	}
}

func TestHexagonLocales(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "successfactors", Slug: "careers.hexagon.com", Name: "Hexagon"}
		client := unifiedFixture(t, b, func(locale string, page int) string {
			id, date := "1234", "28/12/1999"
			switch locale {
			case "en_GB":
			case "de_DE":
				id, date = "3456", "29.12.99"
			default:
				t.Fatal(locale)
			}
			return fmt.Sprintf(`{"totalJobs":1,"jobSearchResult":[{"response":{"id":%q,"unifiedStandardTitle":"Software Engineer","urlTitle":"Software-Engineer","unifiedStandardStart":%q,"supportedLocales":[%q],"jobLocationShort":["Heerbrugg, SG, CHE, 9435<br/>"]}}]}`, id, date, locale)
		})
		got, err := client.Board(t.Context(), b)
		if err != nil || !got.Complete || len(got.Ads) != 2 || got.Ads[0].Job.Published != "1999-12-28" || got.Ads[1].Job.Published != "1999-12-29" || got.Ads[0].Job.Location != "Heerbrugg, SG, CHE, 9435" {
			t.Fatal(got, err)
		}
	})
}
