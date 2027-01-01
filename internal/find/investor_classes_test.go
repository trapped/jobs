package find

import (
	"slices"
	"strings"
	"testing"
)

func TestSupplementalInvestmentDirectories(t *testing.T) {
	if !isGetro("efstartup") || isGetro("a16z-jobs") || InvestorFund("a16z-jobs") != "a16z" || considerFunds["a16z-jobs"] != "andreessen-horowitz" {
		t.Fatal("incorrect portfolio mapping")
	}
	for _, row := range []struct{ id, content string }{
		{"orbimed", `<div class="portfolio-modal"><h2>Studio</h2><div class="social-link-modal"><a href="https://studio.example.com"><img alt="world"></a><a href="https://other.example.com"><img alt="social"></a></div></div>`},
		{"prosus", `<div class="portfolio-content"><p class="h4">Studio</p><a class="cta-secondary" href="https://studio.example.com">Website</a></div>`},
		{"frazier", `<div class="fixed-container-content"><div class="fixed-container-header">Studio</div><div class="fixed-container-sm"><a href="https://studio.example.com"></a><a href="https://www.linkedin.com/company/other"></a></div><a href="https://other.example.com">News</a></div><div class="fixed-container-content"><div class="fixed-container-header">Acquired</div><div class="fixed-container-sm"><a href="https://other.example.com"></a></div><div class="fixed-container-small-header">Status</div><p>Acquired by Another</p></div>`},
		{"lightstone", `<div class="popup-holder active" data-company="active "><a class="link-site" href="https://studio.example.com">Studio</a></div><div class="popup-holder" data-company="legacy-deals"><a class="link-site" href="https://other.example.com">Other</a></div>`},
		{"valorcapital", `<div class="companies-list__item companies-list__item--list"><h3>Studio</h3><a class="read-more" href="https://studio.example.com"></a></div><div class="companies-list__item companies-list__item--list"><h3>Former</h3><span class="companies-list__item-tag">Exit</span><a class="read-more" href="https://other.example.com"></a></div>`},
		{"passion", `<div class="portfolio-item" data-status="Active"><a class="portfolio-link" data-status="active" data-title="Studio" data-website-link="https://studio.example.com"></a></div><div class="portfolio-item" data-status="Alumni"><a class="portfolio-link" data-status="Alumni" data-title="Former" data-website-link="https://other.example.com"></a></div>`},
	} {
		const nav = `<a class="link-site" href="https://other.example.com">Incidental</a>`
		feed, err := directoryPage(row.id, []byte(nav+row.content+nav))
		if err != nil || len(feed.Members) != 1 || feed.Members[0].Name != "Studio" || feed.Members[0].Domain != "studio.example.com" || !slices.Equal(feed.Members[0].Funds, []string{row.id}) || len(feed.Members[0].Boards) != 0 {
			t.Errorf("%s %+v %v", row.id, feed, err)
		}
	}
}

func TestCSXAnnouncedCompaniesOnly(t *testing.T) {
	cohort := csxClass{Lead: "Participating teams", Size: 1}
	const data = `<p>Participating teams</p>
  <ul><li><a href="https://studio.example.com">Studio</a> builds industrial software.</li></ul>
  <ul><li><a href="https://other.example.com">Press</a></li></ul>`
	var out PortfolioFeed
	if err := out.csxMembers(cohort, []byte(data)); err != nil || len(out.Members) != 1 || out.Members[0].Domain != "studio.example.com" || !slices.Equal(out.Members[0].Funds, []string{"csx", "a16z"}) {
		t.Fatal(err, out)
	}
	for _, bad := range []string{strings.Replace(data, "Participating", "Unknown", 1), strings.Replace(data, "studio.example.com", "linkedin.com", 1), strings.Replace(data, "</li>", "</li><li>missing link</li>", 1)} {
		var broken PortfolioFeed
		if broken.csxMembers(cohort, []byte(bad)) == nil {
			t.Error("accepted a malformed announcement")
		}
	}
}

func TestSofinnovaCurrentInvestments(t *testing.T) {
	const script = `<script id="__NEXT_DATA__">{"props":{"pageProps":`
	const end = `}}</script>`
	index := script + `{"_type":"pageCompanies","slug":{"current":"portfolio"},"preview":false,"filters":{"status":[{"name":"Live","value":"current"}]},"companies":[{"slug":"alpha","status":{"_id":"current"}},{"slug":"beta","status":{"_id":"former"}}]}` + end
	feed, e := directoryPage("sofinnova", []byte(index))
	if e != nil || len(feed.Profiles) != 1 || feed.Profiles[0].Slug != "alpha" {
		t.Fatal(e, feed)
	}
	ref := feed.Profiles[0]
	if investorProfileLink("sofinnova", ref) != "https://sofinnovapartners.com/portfolio/alpha" {
		t.Fatal(ref)
	}
	good := script + `{"_type":"company","slug":{"current":"alpha"},"preview":false,"title":"Studio","status":{"title":"Live"},"website":{"url":"https://studio.example.com"}}` + end
	m, e := investorProfile("sofinnova", ref, []byte(good))
	if e != nil || m.Domain != "studio.example.com" || len(m.Boards) != 0 {
		t.Fatal(e, m)
	}
	for _, bad := range []string{strings.Replace(good, "alpha", "beta", 1), strings.Replace(good, "false", "true", 1), strings.Replace(good, "Live", "Exit", 1)} {
		if _, e := investorProfile("sofinnova", ref, []byte(bad)); e == nil {
			t.Error("unverified company")
		}
	}
	blank, e := investorProfile("sofinnova", ref, []byte(strings.Replace(good, "studio.example.com", "www.linkedin.com", 1)))
	if e != nil || blank.Probe || blank.Domain != "" || !strings.HasPrefix(blank.Key, "@sofinnova:") {
		t.Fatal(e, blank)
	}
}

func TestKaszekCanonicalCompany(t *testing.T) {
	const page = `<div class="c-company-list__item"><a class="js-ajax-content" href="https://kaszek.com/company/alpha/"></a><a href="https://kaszek.com/company/beta/"></a></div>`
	feed, e := directoryPage("kaszek", []byte(page))
	if e != nil || len(feed.Profiles) != 1 || feed.Profiles[0].Slug != "alpha" {
		t.Fatal(e, feed)
	}
	ref := feed.Profiles[0]
	const data = `<title>Alpha - Kaszek</title><link rel="canonical" href="https://www.kaszek.com/company/alpha/"><div class="single-company__links"><a class="o-link" href="https://studio.example.com">WEBSITE</a></div>`
	m, e := investorProfile("kaszek", ref, []byte(data))
	if e != nil || m.Domain != "studio.example.com" || m.Name != "Alpha" || len(m.Boards) != 0 {
		t.Fatal(e, m)
	}
	for _, bad := range []string{strings.Replace(data, "alpha", "beta", 1), strings.Replace(data, " - Kaszek", "", 1), strings.Replace(data, "www.kaszek.com", "other.example.com", 1)} {
		if _, e := investorProfile("kaszek", ref, []byte(bad)); e == nil {
			t.Error("unverified company")
		}
	}
}
