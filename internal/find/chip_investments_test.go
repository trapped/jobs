package find

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestIntelCapitalPublishedKeys(t *testing.T) {
	const card = `<li class="company frontier" data-post-id="5586"><span class="company-title">Beep</span></li>`
	for _, tc := range []struct{ card, site string }{{card, "ridebeep.com"}, {strings.Replace(card, "Beep", "Renamed", 1), ""}, {strings.Replace(card, "5586", "5587", 1), ""}} {
		feed, e := directoryPage("intelcapital", []byte(card+`<article class="all-companies"><ul>`+tc.card+`</ul></article>`))
		if e != nil || len(feed.Members) != 1 || feed.Members[0].Domain != tc.site || feed.Members[0].Probe != (tc.site != "") {
			t.Fatal(feed, e)
		}
	}
	for key, site := range investmentSites {
		if companyDomain(site) != site {
			t.Fatal(key, site)
		}
	}
	b := core.Board{Provider: "lever", Slug: "upscale-ai"}
	for _, host := range []string{"upscale.ai", "upscale.com"} {
		m := Member{Domain: host, Name: "Upscale AI"}
		m.Attach([]core.Board{b})
		if (len(m.Boards) > 0) != (host == "upscale.com") {
			t.Fatal(m)
		}
	}
}

func qualcommRow(id int, slug, name, link, label string) qualcommCompany {
	row := qualcommCompany{ID: id, Slug: slug, Type: "companies", Status: "publish", Classes: []string{"company-status-active"}, Link: "https://www.qualcommventures.com/portfolio/" + slug + "/"}
	row.Title.Text = name
	row.Body.Protected = new(false)
	row.Body.Text = `<section class="bs-section--company-slide-in-meta"><h2>` + name + `</h2><p class="wp-block-paragraph"><a href="` + link + `">` + label + `</a></p></section><a href="https://other.example.com/">More articles</a>`
	return row
}

func TestQualcommCompanyIdentity(t *testing.T) {
	for _, test := range []struct {
		row    qualcommCompany
		domain string
	}{
		{qualcommRow(10, "azion", "Azion", "https://www.azion.com/en/", "www.azion.com"), "azion.com"},
		{qualcommRow(8148, "gopass", "Gopass", "https://zoom.us/", "www.gopass.com.co"), "gopass.com.co"},
		{qualcommRow(8148, "gopass", "Changed", "https://zoom.us/", "www.gopass.com.co"), ""},
		{qualcommRow(8123, "gopass", "Gopass", "https://zoom.us/", "www.gopass.com.co"), ""},
	} {
		got, ok := test.row.holding()
		if !ok || got.Domain != test.domain || got.Probe != (test.domain != "") {
			t.Fatal(got, ok)
		}
	}
	sample := qualcommRow(25, "moon", "Moon", "https://moon.com", "moon.com")
	for _, change := range []func(*qualcommCompany){
		func(c *qualcommCompany) { c.Status = "draft" },
		func(c *qualcommCompany) { c.Type = "post" },
		func(c *qualcommCompany) { c.Body.Protected = new(true) },
		func(c *qualcommCompany) { c.Link += "other" },
		func(c *qualcommCompany) { c.Title.Text = "Other" },
		func(c *qualcommCompany) { c.Classes = []string{"company-status-ipo"} },
		func(c *qualcommCompany) { c.Classes = append(c.Classes, "company-status-acquired") },
	} {
		row := sample
		change(&row)
		if m, ok := row.holding(); ok {
			t.Fatal(row, m)
		}
	}
}

func TestQualcommPortfolioPages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("")
		calls := 0
		var failure string
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls > 2 || r.Method != "GET" || r.URL.String() != fmt.Sprintf("%s%d", qualcommPortfolio, calls) {
				t.Fatal(calls, r.URL)
			}
			size := 100
			if calls == 2 || failure == "short" {
				size = 2
			}
			var page []qualcommCompany
			for i := range size {
				id := i + 100*calls
				if failure == "duplicate" && calls == 2 {
					id -= 100
				}
				slug := fmt.Sprintf("company-%d", id)
				page = append(page, qualcommRow(id, slug, "Example", slug+".com", slug+".com"))
			}
			raw, e := json.Marshal(page)
			if e != nil {
				t.Fatal(e)
			}
			resp := mockPage(200, string(raw))
			resp.Header.Set("X-WP-Total", "102")
			resp.Header.Set("X-WP-TotalPages", "2")
			switch failure {
			case "exact":
				resp.Header.Set("X-WP-Total", "100")
				resp.Header.Set("X-WP-TotalPages", "1")
			case "pages":
				resp.Header.Set("X-WP-TotalPages", "1")
			case "missing":
				resp.Header.Del("X-WP-Total")
			case "changed":
				if calls == 2 {
					resp.Header.Set("X-WP-Total", "103")
				}
			}
			return resp, nil
		})
		feed, e := c.InvestorFeed(t.Context(), "qualcommventures")
		if e != nil || len(feed.Members) != 102 || calls != 2 {
			t.Fatal(e, len(feed.Members), calls)
		}
		calls, failure = 0, "exact"
		if feed, e = c.InvestorFeed(t.Context(), "qualcommventures"); e != nil || len(feed.Members) != 100 || calls != 1 {
			t.Fatal(e, len(feed.Members), calls)
		}
		for _, scenario := range []string{"pages", "short", "missing", "changed", "duplicate"} {
			calls, failure = 0, scenario
			if feed, e = c.InvestorFeed(t.Context(), "qualcommventures"); e == nil || len(feed.Members) > 0 {
				t.Fatal(failure, e)
			}
		}
	})
}
