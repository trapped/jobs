package find

import (
	"bytes"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// Each card pairs one firm name and one website inside the same element.
// Never inherit the next card's link or use a fund's navigation links.
type cardPattern struct {
	tag, container, heading, site string
}

var investmentCards = map[string]cardPattern{
	"jungle":         {"div", "c-portfolio_item", "", "w-inline-block"},
	"acrew":          {"a", "w-inline-block", "", ""},
	"theventurecity": {"div", "our-companies-cms-item", "microhead-large", "button-red"},
	"mubadala":       {"a", "collection_list_item", "u-text-h3", ""},
	"comcast":        {"div", "portfolio-item", "h5", ""},
	"lift":           {"div", "card", "h5", ""},
	"dellcapital":    {"div", "companies_collection-item", "company_name", "link-absolute"},
	"prosus":         {"div", "portfolio-content", "h4", "cta-secondary"},
	"orbimed":        {"div", "portfolio-modal", "h2", ""},
	"frazier":        {"div", "fixed-container-content", "fixed-container-header", ""},
	"lightstone":     {"div", "popup-holder", "link-site", "link-site"},
	"valorcapital":   {"div", "companies-list__item", "h3", "read-more"},
	"norwest":        {"li", "nwco-tile", "nwco-tile__name", "nwco-tile__inner"},
	"point72":        {"div", "c-portfolio__accordion", "h3", "o-button--external"},
	"matrix":         {"div", "collection-item", "text-size-large", "text-size-large"},
	"notable":        {"a", "c-logo_list_wrap", "", ""},
	"m12":            {"div", "back", "h2", ""},
	"ysios":          {"div", "top_brand_logo", "", ""},
	"contrary":       {"div", "group", "text-h3-mobile", ""},
	"atlasventure":   {"article", "company-tile", "title", ""},
	"pear":           {"div", "companies-all-box", "h5", "stretched-link"},
	"spark":          {"div", "company-detail-wrapper", "h3", "company-link"},
	"kfund":          {"a", "group", "span", ""},
	"seedrocket":     {"details", "", "summary", ""},
	"lafamiglia":     {"div", "dropdownwrapper", "headlinesmall", "link"},
	"jme":            {"div", "companies_item-component", "companies-info", "companies_link"},
	"nauta":          {"div", "portfolio_collection-item", "portfolio_hover-heading", "portfolio_item-wrapper"},
}

func (out *PortfolioFeed) card(id string, n *html.Node) {
	selector := investmentCards[id]
	if n.Data != selector.tag || selector.container != "" && !class(n, selector.container) {
		return
	}
	// Only active holdings from these lists link to a portfolio
	// company. An exit may lead to a news story or an acquirer's site.
	switch id {
	case "acrew":
		if n.Parent == nil || n.Parent.Parent == nil || !class(n.Parent, "w-dyn-item") || !class(n.Parent.Parent, "collection-companies_list") {
			return
		}
	case "mubadala":
		if !class(n, "is--portfolio") || attr(n, "aria-label") != "Go to company website" {
			return
		}
	case "comcast":
		if !class(n, "active_alt") || class(n, "exits") || strings.Contains(strings.ToLower(nodeText(n)), "acquired") {
			return
		}
	case "lightstone":
		if !class(n, "active") || strings.TrimSpace(attr(n, "data-company")) != "active" {
			return
		}
	case "valorcapital":
		if !class(n, "companies-list__item--list") {
			return
		}
	case "norwest":
		if attr(n, "data-status") != "active" {
			return
		}
	case "point72":
		if attr(n, "data-active") != "1" {
			return
		}
	case "matrix":
		if attr(n, "data-item") != "all" || !inCollection(n, "data-list", "all") {
			return
		}
	case "notable":
		if !inCollection(n, "data-w-tab", "Tab 2") {
			return
		}
	}
	var name, link string
	var columns []string
	var year bool
	active := true
	for v := range n.Descendants() {
		if v.Type != html.ElementNode {
			continue
		}
		if id == "jungle" {
			if class(v, "c-exited") && class(v, "cc-modal") {
				if !class(v, "w-condition-invisible") {
					return
				}
				columns = append(columns, "Active")
			}
			if v.Data == "div" && v.Parent != nil && class(v.Parent, "c-data") {
				for _, a := range v.Attr {
					if a.Key == "portfolioname" {
						if name != "" {
							return
						}
						name = nodeText(v)
					}
				}
			}
		}
		if id == "acrew" && v.Data == "img" && v.Parent == n {
			if name != "" {
				return
			}
			name = attr(v, "alt")
		}
		if id == "lift" && class(v, "acquired") && nodeText(v) != "" {
			return
		}
		if id == "dellcapital" && len(columns) == 0 && class(v, "company-details-text") {
			if class(v, "w-condition-invisible") || nodeText(v) != "Active" {
				return
			}
			columns = append(columns, "Active")
		}
		if id == "valorcapital" && class(v, "companies-list__item-tag") || id == "frazier" && class(v, "fixed-container-small-header") && nodeText(v) == "Status" {
			return
		}
		if id == "matrix" && attr(v, "fs-list-field") == "category" {
			switch nodeText(v) {
			case "IPO", "Acquired":
				return
			}
		}
		if id == "notable" && v.Data == "img" && class(v, "c-company_logo_list") {
			if name != "" {
				return
			}
			name = attr(v, "alt")
		}
		if id == "kfund" && v.Data == "sup" {
			year = true
		}
		if v.Data == "img" && v.Parent != nil && v.Parent.Data == "a" && (id == "ysios" || id == "contrary" && attr(v, "alt") == "Website") {
			if link != "" && link != attr(v.Parent, "href") {
				return
			}
			link = attr(v.Parent, "href")
			if id == "ysios" {
				name = attr(v, "alt")
			}
		}
		if v.Data == "a" && cardSite(id, selector.site, v) {
			if link != "" && link != attr(v, "href") {
				return
			}
			link = attr(v, "href")
		}
		if name == "" && selector.heading != "" && (v.Data == selector.heading || class(v, selector.heading)) {
			name = nodeText(v)
		}
		if id == "nauta" && class(v, "portfolio_text-detail") || id == "jme" && class(v, "companies-info") {
			columns = append(columns, nodeText(v))
		}
	}
	switch id {
	case "acrew", "mubadala":
		link = attr(n, "href")
	case "comcast":
		// Use the original employer for a specific App Store listing.
		if link == "https://apps.apple.com/us/app/intro-talk-with-experts/id1512633498" && name == "Intro" {
			link = "intro.co"
		}
		// The fund omits some URLs and still links Remy's old domain.
		if link == "" && name == "Drata" {
			link = "drata.com"
		}
		if link == "https://nomadhomes.co/" && name == "RemyAI" {
			link = "getremy.ai"
		}
	case "dellcapital", "jungle":
		if len(columns) != 1 {
			return
		}
	case "notable":
		label := strings.ToUpper(name + " " + nodeText(n))
		if strings.Contains(label, "ACQ. BY") || strings.Contains(label, "ACQUIRED BY") {
			return
		}
		link = attr(n, "href")
	case "norwest":
		if companyDomain(link) == "norwest.com" {
			return
		}
	case "kfund":
		if !year {
			return
		}
		link = attr(n, "href")
	case "jme":
		if len(columns) < 3 {
			return
		}
		name = columns[1]
		switch strings.ToLower(columns[2]) {
		case "exited", "closed", "failed":
			active = false
		}
	case "nauta":
		active = len(columns) >= 2 && columns[1] == "Active"
	}
	if id == "theventurecity" || id == "comcast" {
		if name == "Tansley" && link == "https://www.linkedin.com/company/tansleygroup/" && id == "theventurecity" {
			link = "tansley.eu"
		}
		if m, err := investmentCompany(id, Hash(name), name, link); err == nil {
			out.Members = append(out.Members, m)
		}
		return
	}
	out.add(id, name, link, active)
}

func cardSite(id, site string, n *html.Node) bool {
	if id == "jungle" {
		if n.Parent == nil || n.Parent.Parent == nil || !class(n.Parent.Parent, "c-modal_item") || !class(n, site) {
			return false
		}
		for label := n.PrevSibling; label != nil; label = label.PrevSibling {
			if label.Type == html.ElementNode {
				domain := companyDomain(attr(n, "href"))
				return nodeText(label) == "Website" && domain != "" && companyDomain(nodeText(n)) == domain
			}
		}
		return false
	}
	if site != "" {
		return class(n, site)
	}
	var label string
	switch id {
	case "comcast":
		return n.Parent != nil && class(n.Parent, "portfolio-item") && attr(n, "target") == "_blank"
	case "lift":
		label = "View Website"
	case "seedrocket":
		label = "Visitar Web"
	case "orbimed":
		if n.Parent == nil || !class(n.Parent, "social-link-modal") {
			return false
		}
		for child := range n.ChildNodes() {
			if child.Type == html.ElementNode && child.Data == "img" && attr(child, "alt") == "world" {
				return true
			}
		}
		return false
	case "frazier":
		return n.Parent != nil && class(n.Parent, "fixed-container-sm") && companyDomain(attr(n, "href")) != ""
	case "m12":
		label = "Visit website"
	case "atlasventure":
		label = "Visit Site"
	default:
		return false
	}
	return strings.EqualFold(strings.Join(strings.Fields(nodeText(n)), " "), label)
}

// These portfolios expose numbered links. Only a link for the exact
// next page of this collection can extend the fixed-origin inventory.
func (v *visit) pagedCompanies(id, base string, data []byte) (PortfolioFeed, error) {
	field := "?60540154_page="
	switch id {
	case "theventurecity":
		field = "?bf2ad195_page="
	case "dellcapital":
		field = "?819642f6_page="
	case "notable":
		field = "?7c8e1c9f_page="
	case "matrix":
		field = "?910b868d_page="
	case "nauta":
		field = "?785a2d0f_page="
	case "m12":
		field = base + "?jsf=jet-engine:portfolio_grid&pagenum="
	}
	var out PortfolioFeed
	for page := 1; page <= 12; page++ {
		records, e := directoryPage(id, data)
		if e != nil {
			return PortfolioFeed{}, e
		}
		out.Members = append(out.Members, records.Members...)
		next := field + strconv.Itoa(page+1)
		if !hasAnchor(data, next) {
			return out.normalized()
		}
		if page >= 12 {
			break
		}
		data, e = v.get(base + strings.TrimPrefix(next, base))
		if e != nil {
			return PortfolioFeed{}, e
		}
	}
	return PortfolioFeed{}, ErrFeed
}

func hasAnchor(data []byte, target string) bool {
	z := html.NewTokenizer(bytes.NewReader(data))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return false
		case html.StartTagToken, html.SelfClosingTagToken:
			tok := z.Token()
			if tok.Data != "a" {
				continue
			}
			for _, a := range tok.Attr {
				if a.Key == "href" && a.Val == target {
					return true
				}
			}
		}
	}
}

func inCollection(n *html.Node, key, value string) bool {
	for p := range n.Ancestors() {
		if attr(p, key) == value {
			return true
		}
	}
	return false
}

// Meritech publishes company websites without labels. Silver Lake
// publishes labels and local profile links without company websites.
// Only exact, reviewed profile and label pairs can supply a domain.
// New/unresolved firms remain visible without borrowing a job board.
func (out *PortfolioFeed) investmentLink(id string, n *html.Node) {
	if n.Data != "a" {
		return
	}
	href := attr(n, "href")
	if id == "meritech" {
		if attr(n, "data-framer-name") != "Dark Large" || !inCollection(n, "data-framer-name", "Dark Desktop Companies") {
			return
		}
		switch href {
		case "https://about.facebook.com/", "https://about.facebook.com", "https://about.facebook.com/meta/":
			href = "meta.com"
		case "https://www.snapchat.com/", "https://www.snapchat.com":
			href = "snap.com"
		}
		site := companyDomain(href)
		if site != "meritechcapital.com" {
			out.add(id, site, site, true)
		}
		return
	}
	if !class(n, "camo-link") {
		return
	}
	profile, ok := strings.CutPrefix(strings.TrimSuffix(href, "/"), "/portfolio/")
	if !ok || !validProfile(id, profile) {
		return
	}
	name := Short(nodeText(n), 110)
	if name == "" {
		return
	}
	// Only the former Twitter investment resolves to X itself. A link
	// to an ordinary social account never becomes a company domain.
	if profile == "twitter" && name == "Twitter" {
		out.Members = append(out.Members, Member{Key: "x.com", Domain: "x.com", Name: name, Funds: []string{id}})
		return
	}
	if site := silverLakeSites[profile+"\t"+name]; site != "" {
		out.add(id, name, site, true)
	} else {
		out.Members = append(out.Members, Member{Key: "@silverlake:" + Hash(profile)[:14], Name: name, Funds: []string{id}})
	}
}
