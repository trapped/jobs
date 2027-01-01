package find

import (
	"bytes"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// Keep the company website within its own investment card. A news article,
// acquisition or "Discover more" panel can refer to a different employer.
func holdingCards(id string, data []byte) (PortfolioFeed, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return PortfolioFeed{}, ErrFeed
	}
	var out PortfolioFeed
	var selected string
	exits := map[string]bool{}
	if id == "rocheventures" || id == "z47" {
		for n := range doc.Descendants() {
			if n.Type != html.ElementNode {
				continue
			}
			if id == "rocheventures" && attr(n, "role") == "tab" && nodeText(n) == "Current Investment Portfolio" {
				selected = attr(n, "aria-controls")
			}
			// Several Z47 companies occur on more than one sector tab.
			if id == "z47" && class(n, "port-tag") && nodeText(n) == "Acquired" {
				for p := range n.Ancestors() {
					if class(p, "portfolio_inner-item") {
						for a := range p.Descendants() {
							if a.Data == "a" && class(a, "portfolio_link") {
								exits[attr(a, "href")] = true
							}
						}
						break
					}
				}
			}
		}
	}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch id {
		case "rocheventures":
			if selected == "" || attr(n, "id") != selected || !class(n, "tabs__panel") {
				continue
			}
			for a := range n.Descendants() {
				if a.Data != "a" || !class(a, "teaser__link-wrapper") || a.Parent.Data != "h3" {
					continue
				}
				name, site := nodeText(a), ""
				if u, err := url.Parse(attr(a, "href")); err == nil && (u.Path == "" || u.Path == "/") {
					site = companyDomain(u.String())
				}
				out.holding(id, Hash(name)[:14], name, site)
			}
		case "z47":
			if n.Data != "a" || !class(n, "portfolio_link") || exits[attr(n, "href")] || !class(n.Parent, "portfolio_inner-item") {
				continue
			}
			if slug, ok := strings.CutPrefix(attr(n, "href"), "/portfolio/"); ok {
				for img := range n.Parent.Descendants() {
					if img.Data == "img" && class(img, "portfolio-img") {
						out.holding(id, slug, attr(img, "alt"), "")
						break
					}
				}
			}
		case "sanofiventures":
			if !class(n, "modal--company") {
				continue
			}
			var status, name, site, label string
			for c := range n.Descendants() {
				switch {
				case c.Data == "img" && class(c, "image-style-company-modal"):
					name = attr(c, "alt")
				case class(c, "field--name-field-company-type"):
					status = nodeText(c)
				case c.Data == "a" && class(c.Parent, "field--name-field-company-website"):
					site, label = companyDomain(attr(c, "href")), nodeText(c)
				}
			}
			if status == "Private" || status == "Public" {
				if label != "Website" && companyDomain(label) != site && flatten(label) != flatten(name) {
					site = ""
				}
				out.holding(id, attr(n, "id"), name, site)
			}
		}
	}
	return out.normalized()
}

func (out *PortfolioFeed) holding(id, slug, name, site string) {
	if m, err := investmentCompany(id, slug, name, site); err == nil {
		out.Members = append(out.Members, m)
	}
}
