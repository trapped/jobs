package find

import (
	"bytes"
	"encoding/json/v2"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// Samsung Next links to versioned assets. Read only the pinned repository,
// the published footer filename and its data file. No JavaScript runs.
const samsungAssets = "https://cdn.jsdelivr.net/gh/adelaseo-afk/snext-site-assets@"

var (
	samsungFooter = regexp.MustCompile("^" + regexp.QuoteMeta(samsungAssets) + `[0-9a-f]{40}/site-footer\.js$`)
	samsungData   = regexp.MustCompile(`fetch\(['"](` + regexp.QuoteMeta(samsungAssets) + `[0-9a-f]{40}/data/pf-companies-v[0-9]{1,3}\.json)['"]\)`)
)

func (v *visit) samsungNext(page []byte) (PortfolioFeed, error) {
	doc, err := html.Parse(bytes.NewReader(page))
	if err != nil {
		return PortfolioFeed{}, ErrFeed
	}
	var script string
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "script" {
			continue
		}
		src := attr(n, "src")
		if samsungFooter.MatchString(src) {
			if script != "" && script != src {
				return PortfolioFeed{}, ErrFeed
			}
			script = src
		}
	}
	if script == "" {
		return PortfolioFeed{}, ErrFeed
	}
	raw, err := v.get(script)
	if err != nil {
		return PortfolioFeed{}, err
	}
	urls := samsungData.FindAllSubmatch(raw, 2)
	if len(urls) != 1 {
		return PortfolioFeed{}, ErrFeed
	}
	data, err := v.get(string(urls[0][1]))
	if err != nil {
		return PortfolioFeed{}, err
	}
	return directoryPage("samsungnext", data)
}

func corporateInvestmentList(id string, data []byte) (PortfolioFeed, error) {
	var out PortfolioFeed
	switch id {
	case "nventures":
		var rows []struct {
			Name    string `json:"companyName"`
			Website string `json:"websiteUrl"`
		}
		if json.Unmarshal(data, &rows) != nil {
			return out, ErrFeed
		}
		for _, row := range rows {
			out.add(id, row.Name, row.Website, true)
		}
	case "samsungnext":
		var rows []struct {
			Name    string `json:"n"`
			Website string `json:"w"`
			Sector  string `json:"s"`
		}
		if json.Unmarshal(data, &rows) != nil {
			return out, ErrFeed
		}
		for _, row := range rows {
			if row.Name == "" || row.Sector == "" {
				continue
			}
			m, err := investmentCompany(id, Hash(row.Name+"\t"+row.Sector), row.Name, row.Website)
			if err != nil {
				return PortfolioFeed{}, err
			}
			out.Members = append(out.Members, m)
		}
	}
	return out.normalized()
}

func (out *PortfolioFeed) capitalOne(data []byte) error {
	var rows []struct {
		Company struct {
			Model string `json:"model"`
			ID    string `json:"id"`
			Value struct {
				ID     string `json:"id"`
				Status string `json:"published"`
				Data   struct {
					Name    string `json:"name"`
					Website string `json:"websiteUrl"`
				} `json:"data"`
			} `json:"value"`
		} `json:"company"`
	}
	if json.Unmarshal(firstArray(data, "companies"), &rows) != nil {
		return ErrFeed
	}
	for _, r := range rows {
		c := r.Company
		if c.Model == "company" && c.ID != "" && c.ID == c.Value.ID && c.Value.Status == "published" {
			// Acquired companies often point to a press release or to a
			// product at a new owner. Keep the name, never the owner's jobs.
			site := c.Value.Data.Website
			u, err := url.Parse(site)
			if err != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/" && u.Path != "/en/") {
				site = ""
			}
			member, err := investmentCompany("capone", c.ID, c.Value.Data.Name, site)
			if err == nil {
				out.Members = append(out.Members, member)
			}
		}
	}
	return nil
}

// The startup fund names the initial investments in individual sections.
// Only the company's own heading and first paragraph can agree on the link.
func (out *PortfolioFeed) startupFund(n *html.Node) {
	if n.Data != "h2" || n.Parent == nil || !class(n.Parent, "rich-text") {
		return
	}
	name := nodeText(n)
	if name == "" || strings.ToLower(name) != attr(n, "id") {
		return
	}
	p := nextElement(n)
	if p == nil || p.Data != "p" {
		return
	}
	for a := range p.Descendants() {
		if a.Type == html.ElementNode && a.Data == "a" {
			if nodeText(a) == name {
				out.add("openaifund", name, attr(a, "href"), true)
			}
			return
		}
	}
}

func nextElement(n *html.Node) *html.Node {
	for s := n.NextSibling; s != nil; s = s.NextSibling {
		if s.Type == html.ElementNode {
			return s
		}
	}
	return nil
}

func (out *PortfolioFeed) corporateProfileRef(id string, n *html.Node) {
	if n.Data != "a" {
		return
	}
	href := attr(n, "href")
	switch id {
	case "canaan":
		if class(n, "list-item") && class(n, "company-status--current") {
			out.pathRef(id, href, "/companies/")
		}
	case "ciscoinvest":
		if !class(n, "portfolio-card-link") {
			return
		}
		for s := range n.Descendants() {
			if s.Type == html.ElementNode && class(s, "status-badge") && class(s, "status-active") && nodeText(s) == "Active" {
				out.pathRef(id, href, "/portfolio/")
				return
			}
		}
	case "workdayventures":
		if n.Parent != nil && class(n.Parent, "resource-card") && strings.HasSuffix(href, ".html") {
			out.pathRef(id, strings.TrimSuffix(href, ".html"), "/en-us/partner-companies/")
		}
	}
}

// A profile must be the one requested. Navigation and news links never
// identify the employer, even if an acquisition is mentioned on the page.
func corporateInvestmentProfile(id string, ref InvestorRef, data []byte) (Member, error) {
	expected := investorProfileLink(id, ref)
	doc, err := html.Parse(bytes.NewReader(data))
	if expected == "" || err != nil {
		return Member{}, ErrFeed
	}
	var canonical bool
	var name, link string
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "link" && attr(n, "rel") == "canonical" {
			href := attr(n, "href")
			if href != expected && !(id == "ciscoinvest" && href == "portfolio/"+ref.Slug) {
				return Member{}, ErrFeed
			}
			canonical = true
		}
		var label, site string
		switch id {
		case "workdayventures":
			if n.Data == "h1" {
				label = nodeText(n)
			}
			if n.Data == "a" && class(n, "cmp-link") && nodeText(n) == "Website" {
				site = attr(n, "href")
			}
		case "canaan":
			if n.Parent == nil || !class(n.Parent, "content") {
				continue
			}
			if n.Data == "h1" {
				label = nodeText(n)
			}
			if n.Data == "h2" && nodeText(n) == "Website" {
				if a := nextElement(n); a != nil && a.Data == "a" {
					site = attr(a, "href")
				}
			}
		case "ciscoinvest":
			if n.Data == "title" {
				var signed bool
				label, signed = strings.CutSuffix(nodeText(n), " | Cisco Investments")
				if !signed {
					return Member{}, ErrFeed
				}
			}
			if n.Data == "a" && n.Parent != nil && class(n.Parent, "social-links") && attr(n, "aria-label") == "Website" {
				site = attr(n, "href")
			}
		}
		if label != "" {
			if name != "" && label != name {
				return Member{}, ErrFeed
			}
			name = label
		}
		if site != "" {
			if link != "" && site != link {
				return Member{}, ErrFeed
			}
			link = site
		}
	}
	if !canonical {
		return Member{}, ErrFeed
	}
	if id == "workdayventures" {
		link = strings.TrimSuffix(link, "%20")
	}
	if id == "ciscoinvest" && companyDomain(link) == "" {
		switch ref.Slug + "/" + name {
		case "edge-delta/Edge Delta":
			link = "edgedelta.com"
		case "4paradigm/4paradigm":
			link = "4paradigm.com"
		case "qunnect/Qunnect":
			link = "qunnect.inc"
		case "kumu-networks/Kumu Networks":
			link = "kumunetworks.com"
		case "theta-lake/Theta Lake":
			link = "thetalake.com"
		case "blind/Blind":
			link = "teamblind.com"
		case "hunters/Hunters":
			link = "hunters.security"
		case "wabbi/Wabbi":
			link = "wabbisoft.com"
		case "jungle-ventures/Jungle Ventures":
			link = "jungle.vc"
		case "monashees/Monashees":
			link = "monashees.com"
		case "acrew/Acrew Capital":
			link = "acrewcapital.com"
		case "aspect-ventures/Aspect Ventures":
			link = "aspectventures.com"
		}
	}
	return investmentCompany(id, ref.Slug, name, link)
}

// The company details are published as individual records on the directory
// page. Tie each record to its own profile and require a positive status.
func (out *PortfolioFeed) inveready(n *html.Node) {
	if n.Data != "a" || !class(n, "portfolio__item") {
		return
	}
	var row struct {
		Name    string `json:"title"`
		Site    string `json:"url"`
		Profile string `json:"permalink"`
		Fields  []struct {
			Label string `json:"label"`
			Value string `json:"value"`
		} `json:"fields"`
	}
	if json.Unmarshal([]byte(attr(n, "data-portfolio-detail")), &row) != nil || row.Profile != attr(n, "href") || !strings.HasPrefix(row.Profile, investorURL("inveready")) {
		return
	}
	var active bool
	for _, f := range row.Fields {
		if f.Label == "Status" {
			if f.Value != "Active" {
				return
			}
			active = true
		}
	}
	if active {
		slug := strings.TrimSuffix(strings.TrimPrefix(row.Profile, investorURL("inveready")), "/")
		if m, err := investmentCompany("inveready", slug, row.Name, row.Site); err == nil {
			out.Members = append(out.Members, m)
		}
	}
}

type waldenPage struct {
	Route string `json:"page"`
	Query struct {
		Slug string `json:"slug"`
	} `json:"query"`
	Props struct {
		Page struct {
			Data struct {
				Companies []struct {
					Slug   string `json:"slug"`
					Active bool   `json:"active"`
					Stage  string `json:"currentStage"`
				} `json:"portfolioItems"`
				Company struct {
					Slug  string `json:"slug"`
					Title string `json:"title"`
					URL   string `json:"link"`
				} `json:"portfolioItem"`
			} `json:"initialData"`
		} `json:"pageProps"`
	} `json:"props"`
}

func waldenCompanies(raw []byte) (PortfolioFeed, error) {
	var p waldenPage
	var out PortfolioFeed
	if json.Unmarshal(scriptID(raw, "__NEXT_DATA__"), &p) != nil || p.Route != "/portfolio" {
		return out, ErrFeed
	}
	for _, co := range p.Props.Page.Data.Companies {
		if co.Active && (co.Stage == "" || co.Stage == "Growth") && validProfile("walden", co.Slug) {
			out.Profiles = append(out.Profiles, InvestorRef{Slug: co.Slug})
		}
	}
	return out.normalized()
}

func waldenCompany(ref InvestorRef, raw []byte) (Member, error) {
	var p waldenPage
	if json.Unmarshal(scriptID(raw, "__NEXT_DATA__"), &p) != nil || p.Route != "/portfolio/[slug]" || p.Query.Slug != ref.Slug {
		return Member{}, ErrFeed
	}
	co := p.Props.Page.Data.Company
	if co.Slug != ref.Slug {
		return Member{}, ErrFeed
	}
	if co.Slug == "peptone" && co.Title == "PEPTONE" && co.URL == "https://www.linkedin.com/company/peptone-inc./" {
		co.URL = "peptone.io"
	}
	return investmentCompany("walden", co.Slug, co.Title, co.URL)
}
