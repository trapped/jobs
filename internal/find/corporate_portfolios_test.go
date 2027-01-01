package find

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
)

func TestCorporateDirectoryCards(t *testing.T) {
	const active = `<div class="c-portfolio_item">
 <div class="c-data"><div portfolioname="">Studio</div></div>
 <div class="c-modal_item"><div><div>Website</div><a class="w-inline-block" href="https://studio.example.com"><span>studio.example.com</span></a></div></div>
 <div class="c-exited cc-modal w-condition-invisible"></div></div>`
	const invested = `<a class="portfolio__item" href="https://inveready.com/portfolio/studio/" data-portfolio-detail='{"title":"Studio","permalink":"https://inveready.com/portfolio/studio/","url":"https://studio.example.com","fields":[{"label":"Status","value":"Active"}]}'></a>`
	for _, tc := range []struct{ id, page string }{
		{"nventures", `[{"companyName":"Studio","websiteUrl":"https://studio.example.com"},{"companyName":"Ad","websiteUrl":"https://linkedin.com/in/not-a-company"}]`},
		{"mubadala", `<a class="collection_list_item is--portfolio" aria-label="Go to company website" href="https://studio.example.com"><span class="u-text-h3">Studio</span></a><a class="collection_list_item" href="https://other.example.com"><span class="u-text-h3">Another</span></a>`},
		{"comcast", `<div class="portfolio-item active_alt"><h5>Studio</h5><a target="_blank" href="https://studio.example.com"></a></div><div class="portfolio-item active_alt exits"><h5>Exit</h5><a target="_blank" href="https://other.example.com"></a></div>`},
		{"lift", `<div class="card"><h5>Studio</h5><a href="https://studio.example.com">View Website</a></div><div class="card"><h5>Former</h5><p class="acquired">Acquired</p><a href="https://other.example.com">View Website</a></div>`},
		{"acrew", `<div class="collection-companies_list"><div class="w-dyn-item"><a class="w-inline-block" href="https://studio.example.com"><img alt="Studio"></a></div></div><a class="w-inline-block" href="https://other.example.com"><img alt="Another"></a>`},
		{"openaifund", `<div class="rich-text"><h2 id="studio">Studio</h2><p><a href="https://studio.example.com">Studio</a></p><h2 id="other">Other</h2><p><a href="https://other.example.com">News</a></p></div>`},
		{"inveready", invested + strings.NewReplacer("Studio", "Exit", "studio", "exit", "Active", "Former").Replace(invested) + strings.Replace(strings.ReplaceAll(invested, "studio", "wrong"), "wrong/", "different/", 1)},
		{"jungle", active + strings.Replace(strings.ReplaceAll(active, "studio", "exited"), "w-condition-invisible", "", 1) + strings.Replace(active, "studio.example.com", "unrelated.example.com", 1)},
	} {
		const nav = `<a href="https://other.example.com">Website</a>`
		payload := tc.page
		if tc.id != "nventures" {
			payload = nav + payload + nav
		}
		f, err := directoryPage(tc.id, []byte(payload))
		if err != nil || len(f.Members) != 1 || f.Members[0].Name != "Studio" || f.Members[0].Domain != "studio.example.com" || !slices.Equal(f.Members[0].Funds, []string{tc.id}) || !f.Members[0].Probe || len(f.Members[0].Boards) != 0 {
			t.Errorf("%s %+v %v", tc.id, f, err)
		}
	}
}

func TestCompanyPagesAreBoundToInvestor(t *testing.T) {
	for _, tc := range []struct{ id, list, detail string }{
		{"canaan", `<a class="list-item company-status--current" href="/companies/alpha"></a><a class="list-item company-status--former" href="/companies/beta"></a>`, `<div class="content"><h1>Studio</h1><h2>Website</h2><a href="https://studio.example.com">Official site</a></div>`},
		{"ciscoinvest", `<a class="portfolio-card-link" href="/portfolio/alpha"><span class="status-badge status-active">Active</span></a><a class="portfolio-card-link" href="/portfolio/beta"><span class="status-badge status-former">Acquired</span></a>`, `<title>Studio | Cisco Investments</title><div class="social-links"><a aria-label="Website" href="https://studio.example.com"></a></div>`},
		{"workdayventures", `<div class="resource-card"><a href="/en-us/partner-companies/alpha.html"></a></div><a href="/en-us/partner-companies/beta.html"></a>`, `<h1>Studio</h1><a class="cmp-link" href="https://studio.example.com">Website</a>`},
	} {
		f, e := directoryPage(tc.id, []byte(tc.list))
		if e != nil || len(f.Profiles) != 1 || f.Profiles[0].Slug != "alpha" {
			t.Fatal(tc.id, e, f)
		}
		ref := f.Profiles[0]
		page := `<link rel="canonical" href="` + investorProfileLink(tc.id, ref) + `">` + tc.detail + `<a href="https://other.example.com">News</a>`
		m, e := investorProfile(tc.id, ref, []byte(page))
		if e != nil || m.Domain != "studio.example.com" || m.Name != "Studio" || len(m.Boards) != 0 {
			t.Fatal(tc.id, e, m)
		}
		for _, bad := range []string{tc.detail, strings.Replace(page, "alpha", "beta", 1), page + strings.Replace(tc.detail, "studio.example.com", "other.example.com", 1)} {
			if _, e = investorProfile(tc.id, ref, []byte(bad)); e == nil {
				t.Error(tc.id, "ambiguous profile")
			}
		}
	}
}

func TestCustomDirectoryPayloads(t *testing.T) {
	const row = `{"company":{"model":"company","id":"alpha","value":{"id":"alpha","published":"published","data":{"name":"Studio","websiteUrl":"https://studio.example.com/"}}}}`
	page := segmentScript(`{"companies":[` + row + "," + strings.NewReplacer("alpha", "beta", "Studio", "Exit", "studio.example.com/", "other.example.com/news/exit").Replace(row) + "," + strings.Replace(row, "alpha", "mismatch", 1) + `]}`)
	f, err := directoryPage("capone", []byte(page))
	if err != nil || len(f.Members) != 2 || f.Members[0].Domain != "studio.example.com" || f.Members[1].Probe || f.Members[1].Domain != "" || !strings.HasPrefix(f.Members[1].Key, "@capone:") {
		t.Fatal(f, err)
	}
	const list = `<script id="__NEXT_DATA__">{"page":"/portfolio","props":{"pageProps":{"initialData":{"portfolioItems":[{"active":true,"slug":"alpha","currentStage":"Growth"},{"active":true,"slug":"beta","currentStage":"Acquired"},{"active":false,"slug":"delta"}]}}}}</script>`
	f, err = directoryPage("walden", []byte(list))
	if err != nil || len(f.Profiles) != 1 || f.Profiles[0].Slug != "alpha" {
		t.Fatal(f, err)
	}
	const prof = `<script id="__NEXT_DATA__">{"page":"/portfolio/[slug]","query":{"slug":"alpha"},"props":{"pageProps":{"initialData":{"portfolioItem":{"slug":"alpha","title":"Studio","link":"https://studio.example.com"}}}}}</script>`
	m, err := investorProfile("walden", f.Profiles[0], []byte(prof))
	if err != nil || m.Domain != "studio.example.com" {
		t.Fatal(m, err)
	}
	if _, err = investorProfile("walden", f.Profiles[0], []byte(strings.Replace(prof, "alpha", "other", 1))); err == nil {
		t.Fatal("wrong query")
	}
	for _, id := range []string{"comcast", "index", "theventurecity"} {
		if InvestorFund(id+"-jobs") != id || !isGetro(id+"-jobs") {
			t.Error(id)
		}
	}
}

func TestSamsungDirectoryPinnedAssets(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("")
		footer := samsungAssets + strings.Repeat("a", 40) + "/site-footer.js"
		link := samsungAssets + strings.Repeat("b", 40) + "/data/pf-companies-v3.json"
		page := `<script src="` + footer + `"></script>`
		raw := `fetch('` + link + `')`
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			switch r.URL.String() {
			case investorURL("samsungnext"):
				return mockPage(200, page), nil
			case footer:
				return mockPage(200, raw), nil
			case link:
				return mockPage(200, `[{"n":"Studio","s":"AI","w":"https://studio.example.com"},{"n":"Pending","s":"AI"}]`), nil
			}
			t.Fatalf("untrusted request %s", r.URL)
			return nil, ErrURL
		})
		read := func() (PortfolioFeed, error) { return c.InvestorFeed(t.Context(), "samsungnext") }
		f, e := read()
		if e != nil || len(f.Members) != 2 || f.Members[0].Domain != "studio.example.com" || f.Members[1].Domain != "" || f.Members[1].Probe {
			t.Fatal(f, e)
		}
		raw += raw
		if _, e = read(); e == nil {
			t.Fatal("ambiguous data source")
		}
		raw = strings.ReplaceAll(raw, "snext-site-assets", "untrusted")
		if _, e = read(); e == nil {
			t.Fatal("other repository")
		}
		page = strings.Replace(page, strings.Repeat("a", 40), "main", 1)
		if _, e = read(); e == nil {
			t.Fatal("unversioned footer")
		}
	})
}

func TestInvestmentPaginationUsesPublishedControls(t *testing.T) {
	for _, tc := range []struct{ fund, query, card string }{
		{"theventurecity", "?bf2ad195_page=", `<div class="our-companies-cms-item"><span class="microhead-large">Studio</span><a class="button-red" href="https://studio.example.com"></a></div>`},
		{"dellcapital", "?819642f6_page=", `<div class="companies_collection-item"><span class="company_name">Studio</span><a href="https://studio.example.com" class="link-absolute"></a><span class="company-details-text">Active</span></div>`},
	} {
		synctest.Test(t, func(t *testing.T) {
			c := New("")
			u := investorURL(tc.fund)
			c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
				switch r.URL.String() {
				case u:
					return mockPage(200, tc.card+`<a href="`+tc.query+`2">Next</a>`), nil
				case u + tc.query + "2":
					return mockPage(200, strings.NewReplacer("Studio", "Orbit", "studio", "orbit").Replace(tc.card)+`<a href="https://other.example.com/`+tc.query+`3">More</a>`), nil
				}
				t.Fatal(r.URL)
				return nil, ErrURL
			})
			f, e := c.InvestorFeed(t.Context(), tc.fund)
			if e != nil || len(f.Members) != 2 || f.Members[1].Domain != "orbit.example.com" {
				t.Fatal(f, e)
			}
		})
	}
}
