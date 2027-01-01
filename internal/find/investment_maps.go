package find

import (
	"bytes"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// Each fund publishes an index containing many kinds of pages. Only the
// fund's own numbered company maps can supply profile slugs. Reports,
// press coverage, portfolio job links and translation links are ignored.
type investmentMap struct {
	origin, collection, profile string
}

var investmentMaps = map[string]investmentMap{
	"htgf":            {"https://www.htgf.de", "portfolio", "/en/portfolio/htgffamily/"},
	"generalatlantic": {"https://www.generalatlantic.com", "investment", "/investment/"},
}

var mapSuffix = regexp.MustCompile(`^(?:[1-9][0-9]?)?\.xml$`)

func (v *visit) investmentProfiles(id string, source investmentMap) (PortfolioFeed, error) {
	var out PortfolioFeed
	index, err := v.get(source.origin + "/sitemap_index.xml")
	if err != nil {
		return out, err
	}
	var parts []string
	if sitemap(index, "index", func(link string) {
		if suffix, ok := strings.CutPrefix(link, source.origin+"/"+source.collection+"-sitemap"); ok && mapSuffix.MatchString(suffix) {
			parts = append(parts, link)
		}
	}) != nil || len(parts) == 0 || len(parts) > 12 {
		return out, ErrFeed
	}
	for _, part := range parts {
		data, err := v.get(part)
		if err != nil {
			return PortfolioFeed{}, err
		}
		if sitemap(data, "", func(link string) {
			slug, ok := strings.CutPrefix(link, source.origin+source.profile)
			if !ok {
				return
			}
			slug, ok = strings.CutSuffix(slug, "/")
			if ok && validProfile(id, slug) {
				out.Profiles = append(out.Profiles, InvestorRef{Slug: slug})
			}
		}) != nil {
			return PortfolioFeed{}, ErrFeed
		}
	}
	return out.normalized()
}

func investmentProfile(id string, ref InvestorRef, data []byte) (Member, error) {
	doc, e := html.Parse(bytes.NewReader(data))
	if e != nil {
		return Member{}, ErrFeed
	}
	expected := investorProfileLink(id, ref)
	var name, domain string
	var canonical, exited bool
	for a := range doc.Descendants() {
		if a.Type != html.ElementNode {
			continue
		}
		if a.Data == "link" && attr(a, "rel") == "canonical" {
			if expected == "" || attr(a, "href") != expected {
				return Member{}, ErrFeed
			}
			canonical = true
		}
		if id == "generalatlantic" && a.Data == "title" && a.Parent != nil && a.Parent.Data == "head" {
			name, _ = strings.CutSuffix(nodeText(a), " | General Atlantic")
		}
		if id == "htgf" {
			if a.Data == "h1" && class(a, "wp-block-heading") && name == "" {
				name = nodeText(a)
			}
			exited = exited || class(a, "htgf-portfolio-card__tag--exit")
		}
		if a.Data != "a" {
			continue
		}
		href := attr(a, "href")
		site := companyDomain(href)
		if site == "" || site == "htgf.de" || site == "generalatlantic.com" || site == "htgf.getro.com" || site == "family-day-htgf.de" {
			continue
		}
		matched := id == "generalatlantic" && class(a, "view-site")
		if id == "htgf" && class(a, "wp-block-button__link") {
			for p := range a.Ancestors() {
				if class(p, "is-style-narrow-content") {
					for container := range p.Ancestors() {
						if container.Data == "main" {
							matched = true
							break
						}
					}
					break
				}
			}
		}
		if matched {
			if domain != "" && domain != site {
				return Member{}, ErrFeed
			}
			domain = site
		}
	}
	if !canonical || strings.TrimSpace(name) == "" {
		return Member{}, ErrFeed
	}
	// The public Alignment profile links back to the investment itself.
	// Never assign the fund's own careers board to a portfolio company.
	if id == "generalatlantic" && ref.Slug == "alignment-healthcare" && name == "Alignment Healthcare" && domain == "" {
		domain = "alignmenthealth.com"
	}
	var feed PortfolioFeed
	if member := feed.add(id, name, domain, !exited); member != nil {
		return *member, nil
	}
	return Member{Key: "@" + id + ":" + Hash(ref.Slug)[:14], Name: Short(name, 110), Funds: []string{id}}, nil
}
