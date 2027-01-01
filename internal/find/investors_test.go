package find

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func segmentScript(s string) string {
	raw, _ := json.Marshal(s)
	return "<script>self.__next_f.push([1," + string(raw) + "])</script>"
}

func TestInvestorInputIsNotAPosting(t *testing.T) {
	d, err := directoryPage("a16z-hiring", []byte(segmentScript(`"companies":[{"name":"Anduril","slug":"anduril-industries",`)+segmentScript(`"id":"co42","domain":"www.anduril.com","jobCount":1},{"name":"Other","slug":"other","domain":"anduril.com","jobCount":0}]`)))
	if err != nil || len(d.Members) != 1 || len(d.Members[0].Boards) != 0 || len(d.Profiles) != 1 || d.Members[0].Domain != "anduril.com" {
		t.Fatal(d, err)
	}
	r := d.Profiles[0]
	if investorProfileLink("a16z-hiring", r) != "https://jobs.a16z.com/jobs/anduril" {
		t.Fatal(r)
	}
	raw := segmentScript(`"jobs":[
 {"company_id":"co42","apply_url":"https://boards.greenhouse.io/andurilindustries/jobs/344?ref=ads","title":"Fake job"},
 {"company_id":"co42","apply_url":"https://boards.greenhouse.io/andurilindustries/jobs/345"},
 {"company_id":"co42","apply_url":"https://jobs.lever.co/other/77"},
 {"company_id":"foreign","apply_url":"https://api.lever.co/v0/postings/anduril"},
 {"company_id":"co42","apply_url":"https://127.0.0.1/admin"}]`)
	m, err := investorProfile("a16z-hiring", r, []byte(raw))
	if err != nil || len(m.Boards) != 1 || m.Boards[0].Slug != "andurilindustries" || m.Name != "Anduril" || len(m.Unassigned) != 1 || m.Unassigned[0].Name != "" {
		t.Fatal(m, err)
	}
	if _, err = investorProfile("a16z-hiring", r, []byte(strings.ReplaceAll(raw, "co42", "co99"))); err == nil {
		t.Fatal("different company accepted")
	}
	if _, err = directoryPage("a16z-hiring", []byte("<script>fetch('bad')</script>")); err == nil {
		t.Fatal("malformed feed accepted")
	}
}

func TestHiringProfileBeforeDomainChange(t *testing.T) {
	useCatalog(t, map[string]string{"employer_aliases.tsv": "bland.com\tbland.ai"})
	ref := InvestorRef{Slug: "bland", Sample: "co42|bland.com|Bland AI"}
	job := segmentScript(`"jobs":[{"company_id":"co42","apply_url":"https://jobs.ashbyhq.com/bland/4ecc65e1-4ad6-4c93-8a8c-89e0407807f2"}]`)
	m, err := investorProfile("a16z-hiring", ref, []byte(job))
	if err != nil || m.Domain != "bland.ai" || len(m.Boards) != 1 || m.Boards[0].Slug != "bland" {
		t.Fatal(m, err)
	}
	for _, s := range []string{"other|bland.com|Bland AI", "co42|https://bland.com|Bland AI", "co42|bland.com/about|Bland AI"} {
		ref.Sample = s
		if _, err = investorProfile("a16z-hiring", ref, []byte(job)); err == nil {
			t.Error("accepted invalid profile", s)
		}
	}
}

func TestVCProfilesAndHostBoundaries(t *testing.T) {
	const slug = "solar"
	for _, s := range []string{"..", "../../apply", "solar?params", "a%2fb", "//internal.local", "control\n", "other.test/probe"} {
		for _, f := range []string{"yc", "a16z-hiring", "accel", "index", "bvp", "unknown"} {
			if investorProfileLink(f, InvestorRef{Slug: s}) != "" {
				t.Fatal(f, s)
			}
		}
	}
	for _, s := range []string{"file:///etc/", "https://bad@solar.com/", "127.0.0.1", "https://foo.local/", "https://linkedin.com/company/solar", "https://jobs.lever.co/solar", "https://www.solar.com:443/"} {
		if h := companyDomain(s); h != "" {
			t.Fatal(s, h)
		}
	}
	const origin = "https://jobs.accel.com/companies/"
	const sample = "12345-estimator"
	c := New("")
	c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://jobs.accel.com/sitemap.xml" || r.Method != "GET" {
			t.Fatal(r.URL)
		}
		return mockPage(200, `<urlset><url><loc>`+origin+slug+`</loc></url><url><loc>`+origin+slug+`/jobs/`+sample+`</loc></url>
   <url><loc>https://jobs.accel.com.example.org/companies/bad</loc></url>
   <url><loc>`+origin+`../redirect</loc></url></urlset>`), nil
	})
	f, err := c.InvestorFeed(t.Context(), "accel")
	if err != nil || !slices.Equal(f.Profiles, []InvestorRef{{Slug: slug, Sample: sample}}) || len(f.Members) > 0 {
		t.Fatal(f, err)
	}
	data := []byte(`<script type="application/json" id="__NEXT_DATA__">{"props":{"pageProps":{"initialState":{"jobs":{"currentJob":{
 "id":12345,"slug":"12345-estimator","url":"https://jobs.ashbyhq.com/solar/123?utm_source=vc","organization":{"slug":"solar","name":"Solar Inc","domain":"solar.com","id":13}}}}}}}</script>`)
	m, err := investorProfile("accel", f.Profiles[0], data)
	if err != nil || m.Domain != "solar.com" || len(m.Boards) != 1 || m.Boards[0].Slug != "solar" {
		t.Fatal(m, err)
	}
	if _, err = investorProfile("accel", InvestorRef{Slug: "wrong", Sample: sample}, data); err == nil {
		t.Fatal("wrong organization")
	}
	if _, err = investorProfile("accel", InvestorRef{Slug: slug, Sample: "9999-engineer"}, data); err == nil {
		t.Fatal("wrong sample")
	}
}

func TestEmbeddedDirectories(t *testing.T) {
	for _, tc := range []struct{ id, html, site string }{
		{"a16z", `<div data-companies='[{"id":"13","name":"Nova","external_url":"https://nova.com","status":"Active"}]'></div>`, "nova.com"},
		{"gv", `<script id="schema-itemlist-/portfolio">{"itemListElement":[{"item":{"name":"Solar","url":"https://www.solar.com/team"}}]}</script>`, "solar.com"},
		{"lightspeed", segmentScript(`"companies":[{"name":"Industrial","web":"https://industrial.com"}]`), "industrial.com"},
		{"bain", segmentScript(`"portfolio":[{"title":"Tech","company_website":"https://tech.com"}]`), "tech.com"},
		{"kleiner", `<div class="js-companies" data-id="1"><h2>Forge</h2><a href="https://forge.com">Website</a></div>`, "forge.com"},
	} {
		got, err := directoryPage(tc.id, []byte(tc.html))
		if err != nil || len(got.Members) != 1 || got.Members[0].Domain != tc.site {
			t.Fatal(tc.id, got, err)
		}
	}
}

func TestLinkedEmployerBoards(t *testing.T) {
	base, _ := url.Parse("https://solar.com/")
	raw := []byte(`<a href="https://foo.solar.com/jobs">Hiring</a><a href="https://othersolar.com/careers">Other</a>
 <script>window.__gemJobBoardUrl = "https://jobs.gem.com/solar";</script><script src="https://jobs.gem.com/gem/embed"></script>
 <script src="https://assets-cdn.breezy.hr/integration.js"></script>
 <iframe src="https://boards.greenhouse.io/embed/job_board?for=solar"></iframe>
 <a href="https://jobs.ashbyhq.com@127.0.0.1/foo">Bad</a>`)
	got, next, _ := employerLinks(raw, base)
	if next != "https://foo.solar.com/jobs" || !slices.Equal(got, []core.Board{{Provider: "gem", Slug: "solar"}, {Provider: "greenhouse", Slug: "solar"}}) {
		t.Fatal(got, next)
	}
	c := New("")
	requests := 0
	c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		requests++
		if requests > 1 || r.URL.Host != "solar.com" {
			t.Fatal("followed external redirect")
		}
		res := mockPage(http.StatusFound, "")
		res.Header = make(http.Header)
		res.Header.Set("Location", "https://recruit.solar.com.evil.example/jobs")
		return res, nil
	})
	if boards, err := c.EmployerBoards(t.Context(), "solar.com"); err != nil || len(boards) > 0 || requests != 1 {
		t.Fatal(boards, requests, err)
	}
}

func TestCompanyDirectories(t *testing.T) {
	for fund, html := range map[string]string{
		"initialized": `<a class="logo-item" href="https://solar.com" title="Solar"></a><a href="https://random.example">Contact</a>`,
		"antler":      `<article class="company_wrap"><a class="company_visual" href="https://solar.com"></a><h3>Solar</h3></article><article><h3>Other</h3></article>`,
	} {
		got, err := directoryPage(fund, []byte(html))
		if err != nil || len(got.Members) != 1 || got.Members[0].Domain != "solar.com" || got.Members[0].Name != "Solar" {
			t.Fatal(got, err)
		}
	}
	fixture := func(raw string) []byte {
		return []byte(`<script id="__NEXT_DATA__">{"props":{"pageProps":{"entry":` + raw + `}}}</script>`)
	}
	got, err := directoryPage("softbank", fixture(`{"modules":[{"portfolio_companies":{"data":[{"slug":"solar","published_to_prod":true},{"slug":"private","published_to_prod":false}]}}]}`))
	if err != nil || len(got.Profiles) != 1 || investorProfileLink("softbank", got.Profiles[0]) != "https://visionfund.com/portfolio/solar" {
		t.Fatal(got, err)
	}
	m, err := investorProfile("softbank", got.Profiles[0], fixture(`{"slug":"solar","title":"Solar","link":"https://solar.com/","company_status":{"title":"Private"}}`))
	if err != nil || m.Domain != "solar.com" || !m.Probe {
		t.Fatal(m, err)
	}
	m.Attach([]core.Board{{Provider: "tech", Slug: "amazon"}, {Provider: "yc", Slug: "mismatch"}, {Provider: "ashby", Slug: "solar"}})
	if len(m.Boards) != 1 || m.Boards[0].Slug != "solar" || len(m.Unassigned) != 1 || m.Unassigned[0].Slug != "amazon" {
		t.Fatal(m)
	}
}

func TestSameBrandDifferentEmployers(t *testing.T) {
	for _, d := range []string{"zepto.com.au", "zeptonow.com"} {
		m := Member{Domain: d, Name: "Zepto"}
		m.recognize("https://zepto.bamboohr.com/careers/110")
		if (len(m.Boards) == 1) != (d == "zepto.com.au") || len(m.Boards)+len(m.Unassigned) != 1 {
			t.Fatal(m)
		}
	}
	for _, x := range []struct{ domain, name, wanted, other string }{
		{"endeavornetworks.com", "Endeavor Optical Networks", "EON", "Eon Systems"},
		{"eon.systems", "Eon Systems", "Eon Systems", "EON"},
		{"appliedcompute.com", "Applied Compute", "Applied Compute", "applied"},
		{"appliedintuition.com", "Applied Intuition", "applied", "Applied Compute"},
		{"runwayml.com", "Runway", "runway-ml", "Runway"},
		{"cantina.com", "Cantina", "cantina", "Runway"},
		{"runway.cfo.ai", "CFO.ai", "Runway", "runway-ml"},
	} {
		m := Member{Domain: x.domain, Name: x.name}
		m.Attach([]core.Board{{Provider: "ashby", Slug: x.wanted}})
		m.recognize("https://jobs.ashbyhq.com/" + url.PathEscape(x.other) + "/" + examplePosition)
		if len(m.Boards) != 1 || m.Boards[0].Slug != x.wanted || len(m.Unassigned) != 1 || m.Unassigned[0].Slug != x.other {
			t.Fatal(m)
		}
	}
}

func TestNotableAcquisitions(t *testing.T) {
	t.Parallel()
	d, err := directoryPage("notable", []byte(`<div data-w-tab="Tab 2">
<a class="c-logo_list_wrap" href="https://acquia.com"><img class="c-company_logo_list" alt="Acquia"></a>
<a class="c-logo_list_wrap" href="https://acquirer.com"><img class="c-company_logo_list" alt="Exited">Acquired by Example</a>
</div>`))
	if err != nil || len(d.Members) != 1 || d.Members[0].Domain != "acquia.com" {
		t.Fatal(d, err)
	}
}

func TestCompanyCardBoundaries(t *testing.T) {
	t.Parallel()
	for id, card := range map[string]string{
		"norwest":      `<li class="nwco-tile" data-status="active"><span class="nwco-tile__name">Solar</span><a href="https://solar.com" class="nwco-tile__inner">Visit</a></li><li class="nwco-tile" data-status="alumni"><span class="nwco-tile__name">Acquired</span><a class="nwco-tile__inner" href="https://purchaser.org"></a></li>`,
		"point72":      `<div data-active="1" class="c-portfolio__accordion"><h3>Solar</h3><a href="https://solar.com" class="o-button--external">Site</a></div>`,
		"notable":      `<div data-w-tab="Tab 2"><a class="c-logo_list_wrap" href="https://solar.com"><img class="c-company_logo_list" alt="Solar"></a><a class="c-logo_list_wrap" href="https://someone.com"><img class="c-company_logo_list" alt="Other">ACQ. BY Someone</a></div>`,
		"matrix":       `<div data-list="all"><div class="collection-item" data-item="all"><a class="text-size-large" href="https://solar.com">Solar</a></div><div class="collection-item" data-item="all"><a class="text-size-large" href="https://press.com">Other</a><div fs-list-field="category">IPO</div></div></div>`,
		"m12":          `<div class="back"><h2>Solar</h2><h2>AI</h2><a href="https://m12.vc/blog">Read case study</a><a href="https://solar.com">Visit website</a></div>`,
		"atlasventure": `<article class="company-tile"><div class="title">Solar</div><a href="https://jobs.other.com">Careers</a><a href="https://solar.com"><span>Visit Site</span></a></article>`,
		"ysios":        `<div class="top_brand_logo"><a href="https://solar.com"><img alt="Solar"></a></div>`,
		"contrary":     `<div class="group"><p class="text-h3-mobile">Solar</p><a href="https://news.com"><img alt="News"></a><a href="https://solar.com"><img alt="Website"></a></div>`,
		"pear":         `<div class="companies-all-box"><h5>Solar</h5><a class="stretched-link" href="https://solar.com">Site</a></div>`,
		"spark":        `<div class="company-detail-wrapper"><h3>Solar</h3><a href="https://solar.com" class="company-link">Site</a></div>`,
		"kfund":        `<a class="group" href="https://solar.com"><span>Solar</span><sup>2024</sup></a>`,
		"seedrocket":   `<details><summary>Solar</summary><a href="https://solar.com">Visitar Web</a></details>`,
		"fiveam":       `<li class="company-click" data-title="Solar" data-website="https://solar.com" data-groups="acquired"></li>`,
		"lafamiglia":   `<div class="dropdownwrapper"><div class="headlinesmall">Solar</div><a class="link" href="https://solar.com">Visit</a></div>`,
	} {
		got, err := directoryPage(id, []byte(`<a class="group" href="https://elsewhere.org"><span>Press</span></a>`+card+`<a href="https://elsewhere.org">Visitar Web</a>`))
		if err != nil || len(got.Members) != 1 || got.Members[0].Name != "Solar" || got.Members[0].Domain != "solar.com" || got.Members[0].Probe != (id != "fiveam") {
			t.Fatal(id, got, err)
		}
	}
	for id, proof := range map[string]string{
		"peakxv":   `class="client-info_link"`,
		"flagship": `class="company__logo-link"`,
		"capitalg": `aria-label="Visit the Solar website"`,
	} {
		m, err := investorProfile(id, InvestorRef{Slug: "solar"}, []byte(`<h1>Solar</h1><a href="https://elsewhere.com">Share</a><a href="https://solar.com" `+proof+`>Website</a>`))
		if err != nil || m.Name != "Solar" || m.Domain != "solar.com" || m.Funds[0] != id {
			t.Fatal(id, m, err)
		}
	}
}

func TestPortfolioPageContinuation(t *testing.T) {
	for _, tc := range []struct{ id, query, card string }{
		{"jme", "?60540154_page=", `<div class="companies_item-component"><span class="companies-info">2022</span><span class="companies-info">Solar</span><span class="companies-info">Exited</span><a class="companies_link" href="https://solar.com"></a></div>`},
		{"nauta", "?785a2d0f_page=", `<div class="portfolio_collection-item"><span class="portfolio_hover-heading">Solar</span><span class="portfolio_text-detail">Category</span><span class="portfolio_text-detail">Exited</span><a class="portfolio_item-wrapper" href="https://solar.com"></a></div>`},
	} {
		t.Run(tc.id, func(t *testing.T) {
			t.Parallel()
			base := investorURL(tc.id)
			c := New("")
			c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
				switch r.URL.String() {
				case base:
					return mockPage(200, tc.card+`<a href="`+tc.query+`2">Next</a>`), nil
				case base + tc.query + "2":
					return mockPage(200, strings.NewReplacer("Solar", "Lunar", "solar.com", "lunar.com", "Exited", "Active").Replace(tc.card)+`<a href="https://elsewhere.org/`+tc.query+`3">More</a>`), nil
				}
				t.Fatal(r.URL)
				return nil, ErrURL
			})
			feed, e := c.InvestorFeed(t.Context(), tc.id)
			if e != nil || len(feed.Members) != 2 || feed.Members[0].Probe || !feed.Members[1].Probe || feed.Members[1].Domain != "lunar.com" {
				t.Fatal(feed, e)
			}
		})
	}
}

func TestInvestorStructuredCompanySources(t *testing.T) {
	t.Parallel()
	if investorURL("fivehundred") != "https://500.co/api/startups" || InvestorFund("antler-jobs") != "antler" || !isGetro("antler-jobs") || !isGetro("munichre") || !isGetro("bev") || !isGetro("hv") || isGetro("fivehundred") || isGetro("capitalg") {
		t.Fatal("wrong feed")
	}
	const raw = `{"status":200,"res":[{"organization":{"businessName":"Solar","name":"Solar Inc.","companyUrl":"www.solar.com"}},{"organization":{"businessName":null,"name":"Lunar","companyUrl":"https://lunar.biz/en/"}},{"organization":{"name":"Social","companyUrl":"www.linkedin.com/company/another"}},{"organization":{"name":"No website","companyUrl":null}}]}`
	d, err := directoryPage("fivehundred", []byte(raw))
	if err != nil || len(d.Members) != 2 || d.Members[0].Name != "Solar" || d.Members[0].Domain != "solar.com" || d.Members[1].Name != "Lunar" || d.Members[1].Domain != "lunar.biz" {
		t.Fatal(d, err)
	}
	if _, err := directoryPage("fivehundred", []byte(strings.Replace(raw, "200", "503", 1))); err == nil {
		t.Fatal("failed response accepted")
	}
	f, err := directoryPage("sosv", []byte(`<urlset><url><loc>https://sosv.com/company/solar/</loc></url><url><loc>https://other.example/company/solar/</loc></url><url><loc>https://sosv.com/company/solar/jobs/</loc></url></urlset>`))
	if err != nil || len(f.Profiles) != 1 || investorProfileLink("sosv", f.Profiles[0]) != "https://sosv.com/company/solar/" {
		t.Fatal(f, err)
	}
	m, err := investorProfile("sosv", f.Profiles[0], []byte(`<h1>Solar</h1><a href="https://other.example">Share</a><div class="single-company-header__website"><a href="http://solar.com">Website</a></div>`))
	if err != nil || m.Name != "Solar" || m.Domain != "solar.com" || m.Funds[0] != "sosv" {
		t.Fatal(m, err)
	}
}

func TestFreestyleCompanySource(t *testing.T) {
	t.Parallel()
	const sample = `{"result":{"data":{"json":[{"name":"Solar","status":"Current","websiteUrl":"solar.com"},{"name":"Lunar","status":"Acquired","websiteUrl":"https://lunar.biz"},{"name":"Empty","status":"Acquired"}]}}}`
	data, err := directoryPage("freestyle", []byte(sample))
	if err != nil || len(data.Members) != 2 || !data.Members[0].Probe || data.Members[1].Probe || isGetro("freestyle") {
		t.Fatal(data, err)
	}
}

func TestCareerLinkBesideOtherBoards(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("")
		queries := 0
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			queries++
			var source string
			switch r.URL.String() {
			case "https://solar.com/":
				source = `<a href="https://www.ycombinator.com/companies/solar">YC</a>
      <a href="/pt-br/carreiras?utm_source=email#join">Carreiras</a>`
			case "https://solar.com/pt-br/carreiras":
				source = `<a href="https://solar.inhire.app/vagas">Roles</a><a href="/open-roles">More</a>`
			default:
				t.Fatal("unexpected request", r.URL)
			}
			response := mockPage(200, source)
			response.Header.Set("Content-Type", "text/html")
			return response, nil
		})
		boards, e := c.EmployerBoards(t.Context(), "solar.com")
		if e != nil || queries != 2 || !slices.Equal(boards, []core.Board{{Provider: "yc", Slug: "solar"}, {Provider: "inhire", Slug: "solar"}}) {
			t.Fatal(boards, e, queries)
		}
		base, _ := url.Parse("https://parrylabs.com/")
		site := adpSites["parrylabs"]
		hits, _, _ := employerLinks([]byte(`<recruitment-current-openings cid="`+site.cid+`" ccid="`+site.center+`"></recruitment-current-openings>`), base)
		if !slices.Equal(hits, []core.Board{{Provider: "adp", Slug: "parrylabs"}}) {
			t.Fatal(hits)
		}
	})
}

func TestCorporatePortfolioSources(t *testing.T) {
	t.Parallel()
	for id, anchor := range map[string]string{
		"salesforce": `<a class="profile__link" href="https://solar.com">solar.com</a>`,
		"asabys":     `<p><a data-wpel-link="external" href="https://solar.com/">solar.com</a></p>`,
		"racapital":  `<a href="https://solar.com">Website</a>`,
	} {
		ref := InvestorRef{Slug: "solar"}
		link := investorProfileLink(id, ref)
		feed, e := directoryPage(id, []byte(`<a href="https://other.com/portfolio/other">outside</a><a class="companies" href="`+link+`">Solar</a>`))
		if e != nil || link == "" || !slices.Equal(feed.Profiles, []InvestorRef{ref}) {
			t.Fatal(id, link, feed, e)
		}
		m, e := investorProfile(id, ref, []byte(`<title>Solar | Capital</title><a href="https://other.com">Other</a>`+anchor))
		if e != nil || m.Name != "Solar" || m.Domain != "solar.com" || len(m.Boards) != 0 {
			t.Fatal(id, m, e)
		}
	}
}
func TestPortfolioEncodedPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		base := investorURL("m12")
		const card = `<div class="back"><h2>Solar</h2><a href="https://solar.com">Visit website</a></div>`
		c := New("")
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			switch r.URL.String() {
			case base:
				return mockPage(200, card+`<a href="`+base+`?jsf=jet-engine:portfolio_grid&#038;pagenum=2">2</a>`), nil
			case base + "?jsf=jet-engine:portfolio_grid&pagenum=2":
				return mockPage(200, strings.ReplaceAll(card, "solar.com", "lunar.com")+`<a href="https://other.com/?jsf=jet-engine:portfolio_grid&#038;pagenum=3">3</a>`), nil
			}
			t.Fatal(r.URL)
			return nil, ErrURL
		})
		d, e := c.InvestorFeed(t.Context(), "m12")
		if e != nil || len(d.Members) != 2 || d.Members[1].Domain != "lunar.com" {
			t.Fatal(d, e)
		}
	})
}

func TestSeparateInvestmentsWithReusedWebsites(t *testing.T) {
	useCatalog(t, map[string]string{"portfolios.tsv": formerFixture("microsoft.com", "LinkExchange", "sequoia")})
	var feed PortfolioFeed
	former := feed.add("sequoia", "LinkExchange", "https://www.microsoft.com/legacy", true)
	if former == nil || former.FormerSite() != "microsoft.com" || former.Domain != "" || former.Probe {
		t.Fatal(former)
	}
	former.recognize("https://apply.careers.microsoft.com/careers")
	if len(former.Boards) != 0 || len(former.Unassigned) != 0 {
		t.Fatal(former)
	}
	current := feed.add("sequoia", "Microsoft", "microsoft.com", true)
	if current == nil || current.Key != "microsoft.com" || !current.Probe {
		t.Fatal(current)
	}
	sameName := feed.add("sequoia", "LinkExchange", "linkexchange.example.org", true)
	if sameName == nil || sameName.Domain != "linkexchange.example.org" || !sameName.Probe {
		t.Fatal(sameName)
	}
	normalized, err := feed.normalized()
	if err != nil || len(normalized.Members) != 3 {
		t.Fatal(normalized, err)
	}
}

func TestSpeedrunCohorts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		base := investorURL("speedrun")
		page := func(cohort, name string) string {
			return `<script id="__NEXT_DATA__">{"props":{"pageProps":{"filters":{"cohorts":["` + cohort + `"]},"options":{"cohorts":["SR001","SR002"]},"list":{"companies":[{"slug":"` + name + `","name":"` + name + `","cohort":"` + cohort + `"}],"total":1}}}}</script>`
		}
		c := New("")
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			switch r.URL.String() {
			case base:
				return mockPage(200, page("SR002", "solar")), nil
			case base + "?cohort=SR001":
				return mockPage(200, page("SR001", "orbit")), nil
			case base + "/solar":
				return mockPage(200, `<script id="__NEXT_DATA__">{"props":{"pageProps":{"company":{"name":"Solar","slug":"solar","cohort":"SR002","linkedinUrl":"https://other.invalid"}}}}</script>`), nil
			case base + "/orbit":
				return mockPage(200, `<script id="__NEXT_DATA__">{"props":{"pageProps":{"company":{"name":"Orbit","slug":"orbit","cohort":"SR001","websiteUrl":"https://orbit.com/about","linkedinUrl":"https://evil.com/"}}}}</script>`), nil
			}
			t.Fatal(r.URL)
			return nil, ErrURL
		})
		d, e := c.InvestorFeed(t.Context(), "speedrun")
		if e != nil || len(d.Members) != 0 || !slices.Equal(d.Profiles, []InvestorRef{{"orbit", "SR001"}, {"solar", "SR002"}}) {
			t.Fatal(d, e)
		}
		m, e := c.InvestorProfile(t.Context(), "speedrun", d.Profiles[0])
		if e != nil || m.Domain != "orbit.com" || !slices.Equal(m.Funds, []string{"speedrun", "a16z"}) || len(m.Boards) != 0 {
			t.Fatal(m, e)
		}
		blank, e := c.InvestorProfile(t.Context(), "speedrun", d.Profiles[1])
		if e != nil || blank.Key != "@speedrun:solar" || blank.Domain != "" || blank.Probe || !slices.Equal(blank.Funds, m.Funds) {
			t.Fatal(blank, e)
		}
		if _, e = c.InvestorProfile(t.Context(), "speedrun", InvestorRef{"orbit", "SR002"}); e == nil {
			t.Fatal("mixed cohorts")
		}
		if _, e = speedPage([]byte(strings.Replace(page("SR002", "solar"), `"total":1`, `"total":2`, 1))); e == nil {
			t.Fatal("partial cohort")
		}
		if _, e = speedPage([]byte(page("SR003#invalid", "solar"))); e == nil {
			t.Fatal("bad cohort")
		}
	})
}

func TestInvestmentMapScopes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("")
		const base = "https://www.htgf.de"
		const page = base + "/en/portfolio/htgffamily/mosaic/"
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			switch r.URL.String() {
			case base + "/sitemap_index.xml":
				return mockPage(200, `<sitemapindex><sitemap><loc>`+base+`/post-sitemap.xml</loc></sitemap>
            <sitemap><loc>https://unrelated.example/portfolio-sitemap.xml</loc></sitemap><sitemap><loc>`+base+`/portfolio-sitemap2.xml</loc></sitemap></sitemapindex>`), nil
			case base + "/portfolio-sitemap2.xml":
				return mockPage(200, `<urlset><url><loc>`+page+`</loc></url><url><loc>`+page+`</loc></url>
            <url><loc>`+base+`/portfolio/htgffamily/mosaic/</loc></url><url><loc>`+page+`jobs/</loc></url></urlset>`), nil
			case page:
				return mockPage(200, `<link rel="canonical" href="`+page+`"><h1 class="wp-block-heading">Mosaic</h1>
             <div class="htgf-portfolio-card__tag--exit">Exit</div><a class="wp-block-button__link" href="https://htgf.getro.com/jobs">Jobs</a>
             <main><section class="is-style-narrow-content"><a class="wp-block-button__link" href="https://www.mosaic.com/about">Our site</a></section></main>
             <footer class="is-style-narrow-content"><a class="wp-block-button__link" href="https://not-mosaic.com">Partner</a></footer>
             <a class="wp-block-button__link" href="https://other.example.org">Footer</a>`), nil
			}
			t.Fatal(r.URL)
			return nil, ErrURL
		})
		f, e := c.InvestorFeed(t.Context(), "htgf")
		if e != nil || !slices.Equal(f.Profiles, []InvestorRef{{"mosaic", ""}}) || InvestorFund("htgf-jobs") != "htgf" {
			t.Fatal(e, f)
		}
		m, e := c.InvestorProfile(t.Context(), "htgf", f.Profiles[0])
		if e != nil || m.Domain != "mosaic.com" || m.Name != "Mosaic" || m.Probe || len(m.Boards) > 0 {
			t.Fatal(m, e)
		}
	})
	const id = "generalatlantic"
	t.Run("self-referencing company profile", func(t *testing.T) {
		const target = "https://www.generalatlantic.com/investment/alignment-healthcare/"
		data := `<title>Alignment Healthcare | General Atlantic</title><link rel="canonical" href="` + target + `"><a class="view-site" href="` + target + `">View Site</a>`
		r := InvestorRef{Slug: "alignment-healthcare"}
		m, e := investorProfile(id, r, []byte(data))
		if e != nil || m.Domain != "alignmenthealth.com" || !m.Probe || len(m.Boards) != 0 {
			t.Fatal(m, e)
		}
		m, e = investorProfile(id, r, []byte(strings.Replace(data, "Alignment Healthcare", "Another employer", 1)))
		if e != nil || m.Domain != "" || m.Probe {
			t.Fatal(m, e)
		}
	})
	r := InvestorRef{Slug: "solar"}
	html := `<title>Solar | General Atlantic</title><link rel="canonical" href="https://www.generalatlantic.com/investment/solar/"><a href="https://other.com">Other</a>`
	m, e := investorProfile(id, r, []byte(html))
	if e != nil || !strings.HasPrefix(m.Key, "@generalatlantic:") || m.Name != "Solar" || m.Probe || len(m.Boards) > 0 {
		t.Fatal(m, e)
	}
	html += `<a class="view-site" href="https://solar.com">View Site</a>`
	m, e = investorProfile(id, r, []byte(html))
	if e != nil || m.Domain != "solar.com" || !m.Probe || len(m.Boards) > 0 {
		t.Fatal(m, e)
	}
	if _, e = investorProfile(id, InvestorRef{Slug: "other"}, []byte(html)); e == nil {
		t.Fatal("mismatched canonical")
	}
	if _, e = investorProfile(id, r, []byte(html+`<a class="view-site" href="https://other.com">View Site</a>`)); e == nil {
		t.Fatal("conflicting sites")
	}
}

func TestPinnedHoldingIdentities(t *testing.T) {
	got, err := directoryPage("silverlake", []byte(`<a class="camo-link" href="/portfolio/peloton/">Peloton</a>
 <a class="camo-link" href="/portfolio/generic/">Peloton</a>
 <a class="camo-link" href="/portfolio/unity/">Unity Bank</a>
 <a class="camo-link" href="/portfolio/twitter/">Twitter</a>
 <a class="camo-link" href="https://elsewhere.org/portfolio/waymo/">Waymo</a>`))
	if err != nil || len(got.Members) != 4 || got.Members[0].Domain != "peloton.com" || got.Members[1].Domain != "" || got.Members[2].Probe || got.Members[3].Domain != "x.com" {
		t.Fatal(got, err)
	}
	got, err = directoryPage("meritech", []byte(`<div data-framer-name="Dark Desktop Companies"><a data-framer-name="Dark Large" href="https://www.solar.com/"></a></div><a data-framer-name="Dark Large" href="https://press.com"></a>`))
	if err != nil || len(got.Members) != 1 || got.Members[0].Domain != "solar.com" {
		t.Fatal(got, err)
	}
}

// Some employers put the ATS links on a separate openings index. It
// consumes the existing sample budget. Never request a form or external job.
func TestEmployerOpeningsIndex(t *testing.T) {

	const host = "solar.com"
	const landing = `<a href="/careers">Jobs</a><a href="/careers/application">Apply</a>`
	const listing = `<a href="/careers/engineering-lead">Engineer</a>`
	const feed = `<a href="https://job-boards.greenhouse.io/solar">Openings</a>`
	const index = `<a href="/join-our-team">All roles</a>`
	const more = `<a href="/job-openings">More openings</a>`
	for _, tc := range []struct {
		name, nav, final, expected string
		count                      int
	}{
		{"teams", landing + index + listing, feed + more, "/join-our-team", 1},
		{"nested", landing + `<a href="/careers/open-roles">Openings</a>` + listing, feed, "/careers/open-roles", 1},
		{"provider first", feed + index, "", "", 1},
		{"stop after three", index, more, "/join-our-team", 0},
		{"untrusted", `<a href="https://help.solar.com/open-roles">Other page</a><a href="https://other.example.org/open-roles">Other</a><a href="/join-our-team?submit=1">Join</a><a href="/jobs/register">Register</a><a href="/apply">Apply</a>`, "", "", 0},
		{"loop", landing, "", "", 0},
		{"divisions", index, strings.Join([]string{feed, feed, `<a href="https://jobs.ashbyhq.com/solar-platform/">Platform</a><a href="https://jobs.lever.co/solarpay">Pay</a><a href="https://job-boards.greenhouse.io/solarpower">Power</a><a href="https://job-boards.greenhouse.io/solarretail">Retail</a>`, more}, ""), "/join-our-team", 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c := New("")
				calls := 0
				c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
					calls++
					path := r.URL.Path
					var body string
					switch {
					case calls == 1 && path == "/":
						body = landing
					case calls == 2 && path == "/careers":
						body = tc.nav
					case calls == 3 && path == tc.expected && tc.expected != "":
						body = tc.final
					default:
						t.Errorf("unexpected request %d %v", calls, r.URL)
						return mockPage(404, ""), nil
					}
					if r.Method != "GET" || r.URL.String() != "https://"+host+path {
						t.Error(r.Method, r.URL)
					}
					resp := mockPage(200, body)
					resp.Header = make(http.Header)
					resp.Header.Set("Content-Type", "text/html")
					return resp, nil
				})
				boards, err := c.EmployerBoards(t.Context(), host)
				m := Member{Domain: host, Name: "Solar"}
				m.Attach(boards)
				expected := 2
				if tc.expected != "" {
					expected++
				}
				if err != nil || calls != expected || len(m.Boards) != tc.count || len(boards) != tc.count {
					t.Error(err, calls, boards, m)
				}
			})
		})
	}
}

func TestEmployerCheckLinks(t *testing.T) {
	for _, domain := range []string{"", "localhost", "router.home.arpa", "foo.local", "foo.lan", "foo.internal", "127.0.0.1", "example.org/path", "example.org:9000", "https://example.org", "user@example.org", "example.org?redirect=test", "example.org#other", "example.org\\test"} {
		if link, err := EmployerURL(domain); err == nil || link != "" {
			t.Fatal(domain, link, err)
		}
	}
	if link, err := EmployerURL("careers.example.org"); err != nil || link != "https://careers.example.org/" {
		t.Fatal(link, err)
	}
	for _, test := range []struct {
		err     error
		message string
	}{
		{&statusError{code: 403}, "Website denied access (HTTP 403)."},
		{&statusError{code: 404}, "Website couldn’t find the requested page (HTTP 404)."},
		{&statusError{code: 200}, "Website unavailable on the last check."},
		{feedFailure(context.DeadlineExceeded), "The website check timed out."},
		{&url.Error{Op: "Get", URL: "https://private.example.org/", Err: ErrFeed}, "Website unavailable on the last check."},
	} {
		if s, after := WebsiteFailure(test.err); s != test.message || !after.IsZero() {
			t.Errorf("%v => %s %v", test.err, s, after)
		}
	}
}
