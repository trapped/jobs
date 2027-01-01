package find

import (
	"encoding/json/v2"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// Intel Capital publishes an ID and a title per holding. A new holding or
// a renamed company is visible immediately, with no board inferred by name.
func (out *PortfolioFeed) intelInvestment(n *html.Node) {
	if n.Data != "li" || !class(n, "company") || !postingNumber.MatchString(attr(n, "data-post-id")) {
		return
	}
	var portfolio bool
	for a := range n.Ancestors() {
		if a.Data == "article" && class(a, "all-companies") {
			portfolio = true
			break
		}
	}
	if !portfolio {
		return
	}
	var name string
	for child := range n.ChildNodes() {
		if child.Data == "span" && class(child, "company-title") {
			if name != "" {
				return
			}
			name = nodeText(child)
		}
	}
	if m, e := investmentCompany("intelcapital", attr(n, "data-post-id"), name, ""); e == nil {
		out.Members = append(out.Members, m)
	}
}

// The featured cards omit most investments and View All repeats companies
// in each sector. The public CMS collection used for company profiles has
// one row per investment, with the published status and detail panel.
const qualcommPortfolio = "https://www.qualcommventures.com/wp-json/wp/v2/companies?per_page=100&orderby=id&order=asc&_fields=id,slug,type,status,link,title,content,class_list&page="

type qualcommCompany struct {
	ID      int      `json:"id"`
	Slug    string   `json:"slug"`
	Link    string   `json:"link"`
	Type    string   `json:"type"`
	Status  string   `json:"status"`
	Classes []string `json:"class_list"`
	Title   struct {
		Text string `json:"rendered"`
	} `json:"title"`
	Body struct {
		Protected *bool  `json:"protected"`
		Text      string `json:"rendered"`
	} `json:"content"`
}

func (c qualcommCompany) holding() (Member, bool) {
	if c.ID <= 0 || c.Type != "companies" || c.Status != "publish" || c.Body.Protected == nil || *c.Body.Protected ||
		!slices.Contains(c.Classes, "company-status-active") || slices.Contains(c.Classes, "company-status-acquired") ||
		!validProfile("qualcommventures", c.Slug) || c.Link != investorURL("qualcommventures")+c.Slug+"/" {
		return Member{}, false
	}
	doc, e := html.Parse(strings.NewReader(c.Body.Text))
	if e != nil {
		return Member{}, false
	}
	name := text(c.Title.Text)
	var heading, domain string
	for section := range doc.Descendants() {
		if section.Data != "section" || !class(section, "bs-section--company-slide-in-meta") {
			continue
		}
		for n := range section.Descendants() {
			if n.Data == "h2" {
				if heading != "" {
					return Member{}, false
				}
				heading = nodeText(n)
			}
			if n.Data != "a" || n.Parent == nil || !class(n.Parent, "wp-block-paragraph") {
				continue
			}
			// Several labels link to unrelated domains, including Zoom. Only a
			// link that agrees with its own visible address can identify a firm.
			site := companyDomain(attr(n, "href"))
			if site == "" || site != companyDomain(nodeText(n)) {
				continue
			}
			if domain != "" && domain != site {
				return Member{}, false
			}
			domain = site
		}
	}
	if name == "" || name != heading {
		return Member{}, false
	}
	m, e := investmentCompany("qualcommventures", strconv.Itoa(c.ID), name, domain)
	return m, e == nil
}

// Use WordPress's published totals. A short middle page, a changing
// collection or a full final page must not be mistaken for another page.
func (v *visit) portfolioPage(url string, page int) ([]byte, int, error) {
	if err := v.pace(); err != nil {
		return nil, 0, err
	}
	resp, err := openFeed(v.ctx, &v.client, url+strconv.Itoa(page), "application/json")
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	total, e1 := strconv.Atoi(resp.Header.Get("X-WP-Total"))
	pages, e2 := strconv.Atoi(resp.Header.Get("X-WP-TotalPages"))
	if e1 != nil || e2 != nil || total < 1 || total > 3000 || pages != (total+99)/100 || page > pages {
		return nil, 0, ErrFeed
	}
	data, err := limited(resp.Body, 5<<20)
	return data, total, err
}

func (v *visit) qualcommVentures() (PortfolioFeed, error) {
	var out PortfolioFeed
	seen := map[int]bool{}
	var count int
	for i := 1; i <= 30; i++ {
		data, total, e := v.portfolioPage(qualcommPortfolio, i)
		if e != nil {
			return PortfolioFeed{}, e
		}
		if i == 1 {
			count = total
		}
		var page []qualcommCompany
		if total != count || json.Unmarshal(data, &page) != nil || len(page) != min(100, total-len(seen)) {
			return PortfolioFeed{}, ErrFeed
		}
		for _, c := range page {
			if c.ID <= 0 || seen[c.ID] {
				return PortfolioFeed{}, ErrFeed
			}
			seen[c.ID] = true
			if m, ok := c.holding(); ok {
				out.Members = append(out.Members, m)
			}
		}
		if len(seen) == total {
			return out.normalized()
		}
	}
	return PortfolioFeed{}, ErrFeed
}
