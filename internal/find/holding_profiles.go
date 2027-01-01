package find

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// Some investment directories publish one profile per company, but no
// website in the index. Bind each reference to an origin, path and, when
// the profile lacks a canonical URL, the employer label on that card.
func holdingProfiles(id string, data []byte) (PortfolioFeed, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return PortfolioFeed{}, ErrFeed
	}
	return profileCards(id, doc)
}

func profileCards(id string, doc *html.Node) (PortfolioFeed, error) {
	var out PortfolioFeed
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch id {
		case "bivfund":
			if n.Data != "h3" || attr(n, "class") != "" {
				continue
			}
			switch nodeText(n) {
			case "Anti-Infectives (AMR)", "Auto-Immunity", "CNS / Neurodegeneration", "Digital Health", "Oncology (IO & targeted)", "Other Technologies and Indications", "Regenerative Medicine":
			default:
				continue
			}
			grid := nextElement(n)
			if grid == nil || !class(grid, "views-view-grid") {
				continue
			}
			for c := range grid.Descendants() {
				if !class(c, "views-field-field-portfolio-link") {
					continue
				}
				for a := range c.Descendants() {
					if a.Data == "a" {
						out.pathRef(id, attr(a, "href"), "/portfolio/")
					}
				}
			}
		case "mventures":
			if n.Data != "figure" || !class(n, "card--company") {
				continue
			}
			var href string
			for c := range n.Descendants() {
				if class(c, "card__exit") {
					href = ""
					break
				}
				if c.Data == "a" {
					href = attr(c, "href")
				}
			}
			out.pathRef(id, href, investorURL(id)+"/")
		case "blume":
			if n.Data == "a" && class(n, "self-start") {
				for c := range n.Parent.Descendants() {
					if attr(c, "data-highlight-term") != "" {
						out.pathRef(id, attr(n, "href"), "https://blume.vc/")
						break
					}
				}
			}
		case "kalaari":
			if class(n, "portfolio-grid-item") {
				for a := range n.Descendants() {
					if a.Data == "a" {
						out.namedProfile(id, attr(a, "href"), "/portfolio/", attr(a, "aria-label"))
					}
				}
			}
		case "stellaris", "nexusvp":
			if id == "stellaris" && !class(n, "portfolio_company-wrap") || id == "nexusvp" && !class(n, "companies_item") {
				continue
			}
			var name, status, href string
			for c := range n.Descendants() {
				field := attr(c, "fs-cmsfilter-field")
				if id == "nexusvp" {
					field = attr(c, "fs-list-field")
				}
				switch field {
				case "name":
					name = nodeText(c)
				case "status", "outcome":
					status = nodeText(c)
				}
				if c.Data == "a" && (class(c, "portfolio-list") || class(c, "companies_link")) {
					href = attr(c, "href")
				}
			}
			if id == "stellaris" && status == "Active" {
				out.namedProfile(id, href, "/portfolio/", name)
			}
			if id == "nexusvp" && (status == "Active" || status == "IPO") {
				out.namedProfile(id, href, "/companies/", name)
			}
		}
	}
	return out.normalized()
}

func (out *PortfolioFeed) namedProfile(id, href, prefix, name string) {
	slug, ok := strings.CutPrefix(href, prefix)
	if ok && validProfile(id, slug) && len(name) <= 150 && flatten(name) != "" {
		out.Profiles = append(out.Profiles, InvestorRef{Slug: slug, Sample: name})
	}
}

var nexusMore = regexp.MustCompile(`^\?[a-z0-9]{8}_page=[1-9][0-9]?$`)

func (v *visit) nexusPortfolio(base string) (PortfolioFeed, error) {
	var out PortfolioFeed
	var pages int
	next := ""
	for page := 1; page <= 20; page++ {
		data, err := v.get(base + next)
		if err != nil {
			return PortfolioFeed{}, err
		}
		doc, err := html.Parse(bytes.NewReader(data))
		if err != nil {
			return PortfolioFeed{}, ErrFeed
		}
		feed, err := profileCards("nexusvp", doc)
		if err != nil {
			return PortfolioFeed{}, err
		}
		out.Profiles = append(out.Profiles, feed.Profiles...)
		var marker string
		next = ""
		for n := range doc.Descendants() {
			if class(n, "w-page-count") {
				marker = nodeText(n)
			}
			if n.Data == "a" && class(n, "w-pagination-next") {
				next = attr(n, "href")
			}
		}
		current, total, _ := strings.Cut(marker, " / ")
		count, e := strconv.Atoi(total)
		if e != nil || current != strconv.Itoa(page) || count < page || count > 20 || page > 1 && count != pages {
			return PortfolioFeed{}, ErrFeed
		}
		pages = count
		if page == pages && next == "" {
			norm, err := out.normalized()
			if len(norm.Profiles) != len(out.Profiles) {
				return PortfolioFeed{}, ErrFeed
			}
			return norm, err
		}
		if page == pages || !nexusMore.MatchString(next) || !strings.HasSuffix(next, "="+strconv.Itoa(page+1)) {
			return PortfolioFeed{}, ErrFeed
		}
	}
	return PortfolioFeed{}, ErrFeed
}

// The website link belongs to the employer panel. Related news, founder
// profiles, newsletter buttons and the fund's own careers links are ignored.
func holdingCompany(id string, r InvestorRef, data []byte) (Member, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	expected := investorProfileLink(id, r)
	if err != nil || expected == "" {
		return Member{}, ErrFeed
	}
	var title, name, site, status string
	var canonical bool
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "link" && attr(n, "rel") == "canonical" {
			if attr(n, "href") != expected {
				return Member{}, ErrFeed
			}
			canonical = true
		}
		if n.Data == "title" {
			title = nodeText(n)
		}
		var link bool
		switch id {
		case "mventures":
			link = n.Data == "a" && class(n, "button") && strings.HasPrefix(nodeText(n), "Visit ")
		case "bivfund":
			if n.Data == "a" && class(n.Parent, "gds-paragraph") && companyDomain(nodeText(n)) == companyDomain(attr(n, "href")) {
				for p := range n.Ancestors() {
					if p.Data == "article" {
						link = true
						break
					}
				}
			}
		case "blume":
			link = n.Data == "a" && nodeText(n) == "Website"
		case "stellaris":
			link = n.Data == "a" && class(n, "company_website-link")
		case "nexusvp":
			link = n.Data == "a" && class(n, "button") && class(n, "is-secondary") && companyDomain(attr(n, "href")) == companyDomain(nodeText(n))
		case "kalaari":
			if n.Data == "img" && class(n, "image-91") {
				name = attr(n, "alt")
			}
			if class(n, "text-block-140") && nodeText(n) == "Status" {
				if next := nextElement(n); next != nil {
					status = nodeText(next)
				}
			}
			link = n.Data == "a" && class(n, "link-block-55") && nodeText(n) == "Website"
		}
		if link {
			if d := companyDomain(attr(n, "href")); d != "" {
				if site != "" && d != site || d == companyDomain(expected) {
					return Member{}, ErrFeed
				}
				site = d
			}
		}
	}
	if id == "kalaari" {
		if title != "Portfolio Details" {
			return Member{}, ErrFeed
		}
		if status != "Active" && status != "Partial Exit" && status != "Partially Exited" {
			site = ""
		}
	} else {
		suffix := map[string]string{
			"mventures": " - M Ventures", "bivfund": " | Venture Fund | Boehringer Ingelheim",
			"blume": " - Blume", "stellaris": " - Stellaris Venture Partners", "nexusvp": " | Portfolio | Nexus Venture Partners",
		}[id]
		var ok bool
		if name, ok = strings.CutSuffix(title, suffix); !ok || suffix == "" {
			return Member{}, ErrFeed
		}
	}
	if id == "kalaari" || id == "stellaris" || id == "nexusvp" {
		if flatten(r.Sample) == "" || flatten(name) != flatten(r.Sample) {
			return Member{}, ErrFeed
		}
	} else if !canonical {
		return Member{}, ErrFeed
	}
	return investmentCompany(id, r.Slug, name, site)
}
