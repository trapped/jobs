package find

import (
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
)

func TestInvestmentCardsRestrictCompaniesAndSites(t *testing.T) {
	const active = `<h3><a class="teaser__link-wrapper" href="https://studio.example.com/">Studio</a></h3>`
	const roche = `<button role="tab" aria-controls="current">Current Investment Portfolio</button><div class="tabs__panel" id="current">` + active + `</div><div class="tabs__panel" id="past"><h3><a class="teaser__link-wrapper" href="https://other.example.com/">Other</a></h3></div>`
	const modal = `<div class="modal--company" id="studio"><img class="image-style-company-modal" alt="Studio"><span class="field--name-field-company-type">Private</span><p class="field--name-field-company-website"><a href="https://studio.example.com/">studio.example.com</a></p></div>`
	const z = `<div class="portfolio_inner-item"><img class="portfolio-img" alt="100ms"><a class="portfolio_link" href="/portfolio/100ms"></a></div>`
	sold := strings.ReplaceAll(z, "100ms", "sold")
	for _, tt := range []struct{ id, html, name, domain string }{
		{"rocheventures", roche, "Studio", "studio.example.com"},
		{"rocheventures", strings.Replace(roche, "studio.example.com/", "news.example.com/article", 1), "Studio", ""},
		{"sanofiventures", modal + strings.NewReplacer("Private", "Acquired", "Studio", "Sold", "studio", "sold").Replace(modal), "Studio", "studio.example.com"},
		{"sanofiventures", strings.Replace(modal, "studio.example.com/", "other.example.com/", 1), "Studio", ""},
		{"sanofiventures", strings.Replace(modal, ">studio.example.com<", ">Press coverage<", 1), "Studio", ""},
		{"z47", z + sold + strings.Replace(sold, "</div>", `<span class="port-tag">Acquired</span></div>`, 1), "100ms", "100ms.live"},
		{"z47", strings.Replace(z, `alt="100ms"`, `alt="Renamed"`, 1), "Renamed", ""},
	} {
		feed, err := directoryPage(tt.id, []byte(tt.html))
		if err != nil || len(feed.Members) != 1 {
			t.Fatal(tt.id, feed, err)
		}
		m := feed.Members[0]
		if m.Name != tt.name || m.Domain != tt.domain || m.Probe != (tt.domain != "") || len(m.Boards) != 0 {
			t.Fatal(tt.id, m)
		}
	}
}

func TestHoldingProfilesMatchPublishedCompany(t *testing.T) {
	const site = "studio.example.com"
	const grid = `<div class="views-view-grid"><p class="views-field-field-portfolio-link"><a href="/portfolio/alpha">Studio</a></p></div>`
	const card = `<figure class="card--company"><a href="https://www.m-ventures.com/portfolio/alpha">Studio</a></figure>`
	const wc = `<div class="portfolio_company-wrap"><span fs-cmsfilter-field="name">Studio</span><span fs-cmsfilter-field="status">Active</span><a class="portfolio-list" href="/portfolio/alpha"></a></div>`
	const kc = `<div class="portfolio-grid-item"><a href="/portfolio/alpha" aria-label="Studio"></a></div>`
	const kd = `<title>Portfolio Details</title><img class="image-91" alt="Studio"><span class="text-block-140">Status</span><span>Active</span><a class="link-block-55" href="https://studio.example.com/">Website</a>`
	const drug = `<title>Studio | Venture Fund | Boehringer Ingelheim</title><article><p class="gds-paragraph"><a href="https://other.example.com/">News</a><a href="https://studio.example.com/">studio.example.com</a></p></article>`
	for _, tt := range []struct{ id, list, detail, want string }{
		{"bivfund", `<h3>Digital Health</h3>` + grid + `<h3>Former</h3>` + strings.Replace(grid, "alpha", "other", 1), drug, site},
		{"mventures", card + strings.NewReplacer("alpha", "beta", "</figure>", `<span class="card__exit"></span></figure>`).Replace(card), `<title>Studio - M Ventures</title><a class="button" href="https://studio.example.com/">Visit website</a>`, site},
		{"blume", `<article><a class="self-start" href="https://blume.vc/alpha"></a><span data-highlight-term="Studio">Studio</span></article>`, `<title>Studio - Blume</title><a href="https://studio.example.com/">Website</a>`, site},
		{"kalaari", kc, kd, site},
		{"kalaari", kc, strings.Replace(kd, "Active", "Exited", 1), ""},
		{"stellaris", wc + strings.NewReplacer("Active", "Acquired", "alpha", "beta").Replace(wc), `<title>Studio - Stellaris Venture Partners</title><a class="company_website-link" href="https://studio.example.com/">Visit</a>`, site},
		{"nexusvp", nexusHolding + strings.NewReplacer("Active", "M&amp;A", "alpha", "beta").Replace(nexusHolding), `<title>Studio | Portfolio | Nexus Venture Partners</title><a class="button is-secondary" href="https://studio.example.com/">studio.example.com</a>`, site},
	} {
		f, e := directoryPage(tt.id, []byte(tt.list))
		if e != nil || len(f.Profiles) != 1 || f.Profiles[0].Slug != "alpha" {
			t.Fatal(tt.id, e, f)
		}
		ref := f.Profiles[0]
		page := tt.detail
		if ref.Sample == "" {
			page = `<link rel="canonical" href="` + investorProfileLink(tt.id, ref) + `">` + tt.detail
		}
		m, e := investorProfile(tt.id, ref, []byte(page))
		if e != nil || m.Name != "Studio" || m.Domain != tt.want || len(m.Boards) > 0 {
			t.Fatal(tt.id, e, m)
		}
		bad := ref
		bad.Sample = "Wrong"
		if ref.Sample == "" {
			bad.Slug = "different"
		}
		if _, e = investorProfile(tt.id, bad, []byte(page)); e == nil {
			t.Fatal(tt.id, "company mismatch")
		}
	}
}

const nexusHolding = `<div class="companies_item"><span fs-list-field="name">Studio</span><span fs-list-field="outcome">Active</span><a class="companies_link" href="/companies/alpha"></a></div>`

func TestNexusDirectoryPagination(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("")
		const next = "?3115ed5c_page=2"
		const first = nexusHolding + `<div class="w-page-count">1 / 2</div><a class="w-pagination-next" href="` + next + `"></a>`
		final := strings.NewReplacer("alpha", "beta", "Studio", "Second", "Active", "IPO").Replace(nexusHolding) + `<div class="w-page-count">2 / 2</div>`
		var calls int
		var p1, p2 string
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			calls++
			url := investorURL("nexusvp")
			if calls == 2 {
				url += next
			}
			if calls > 2 || r.Method != "GET" || r.URL.String() != url {
				t.Fatal(calls, r.URL)
			}
			if calls == 1 {
				return mockPage(200, p1), nil
			}
			return mockPage(200, p2), nil
		})
		for _, test := range []struct {
			one, two string
			valid    bool
		}{
			{first, final, true},
			{strings.Replace(first, next, "https://other.example.com/"+next, 1), final, false},
			{strings.Replace(first, "_page=2", "_page=4", 1), final, false},
			{first, strings.Replace(final, "2 / 2", "2 / 3", 1), false},
			{first, strings.Replace(final, "beta", "alpha", 1), false},
		} {
			calls, p1, p2 = 0, test.one, test.two
			feed, e := c.InvestorFeed(t.Context(), "nexusvp")
			if test.valid != (e == nil) || test.valid && (len(feed.Profiles) != 2 || feed.Profiles[1].Sample != "Second") {
				t.Fatal(calls, feed, e)
			}
		}
	})
}
