package find

import (
	"encoding/json/v2"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// HiringThing publishes a board under a tenant ID and can use a partner's
// hostname for its canonical posting links. The tenant stays the same.
func hiringThingTenant(host string) string {
	slug, domain, _ := strings.Cut(host, ".")
	switch domain {
	case "hiringthing.com", "prismhr-hire.com", "primepay-recruit.com", "viewpointhr-ats.com":
		if slug != "www" && slug != "api" && slug != "app" && providerTenant.MatchString(slug) {
			return slug
		}
	}
	return ""
}

// Always read the ordinary board. The company stylesheet in its head
// identifies the published hostname, never a request target. A different
// hostname must also agree with both URLs in the job document.
func hiringThingLinks(root *html.Node, b core.Board) ([]jobLink, int, string, error) {
	board := BoardURL(b)
	var name, published string
	var links []jobLink
	var empty, list bool
	cards := map[string]bool{}
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Parent != nil && n.Parent.Data == "head" {
			switch n.Data {
			case "title":
				var ok bool
				if name != "" {
					return nil, 0, "", ErrFeed
				}
				name, ok = strings.CutSuffix(nodeText(n), " Career Opportunities")
				if !ok || name == "" {
					return nil, 0, "", ErrFeed
				}
			case "link":
				base, ok := strings.CutSuffix(attr(n, "href"), "/companies/company.css")
				if !ok || attr(n, "rel") != "stylesheet" {
					continue
				}
				host, https := strings.CutPrefix(base, "https://")
				if (published != "" && published != base) || (base != board && (b.Provider != "hiringthing" || !https || hiringThingTenant(host) != b.Slug)) {
					return nil, 0, "", ErrFeed
				}
				published = base
			}
		}
		marker := attr(n, "data-testid")
		switch {
		case n.Data == "p" && marker == "careers-no-open-positions":
			if empty || nodeText(n) != "No open positions at this time" {
				return nil, 0, "", ErrFeed
			}
			empty = true
		case n.Data == "div" && marker == "careers-job-list":
			if list || len(links) > 0 {
				return nil, 0, "", ErrFeed
			}
			list = true
		case n.Data == "div" && strings.HasPrefix(marker, "careers-job-"):
			id := strings.TrimPrefix(marker, "careers-job-")
			if _, exists := cards[id]; !list || exists || !postingNumber.MatchString(id) {
				return nil, 0, "", ErrFeed
			}
			if key := attr(n, "data-job-id"); key != "" && key != id {
				return nil, 0, "", ErrFeed
			}
			cards[id] = false
		}
		if n.Data != "a" || !class(n, "mobile-apply-link") {
			continue
		}
		path := strings.TrimPrefix(attr(n, "href"), board)
		suffix, ok := strings.CutPrefix(path, "/")
		m := hiringThingPath.FindStringSubmatch(suffix)
		title := nodeText(n)
		if !ok || m == nil || title == "" || cards[m[1]] || len(links) >= 5000 {
			return nil, 0, "", ErrFeed
		}
		id := m[1]
		if list {
			if _, found := cards[id]; !found {
				return nil, 0, "", ErrFeed
			}
			parent := n.Parent
			for parent != nil && attr(parent, "data-testid") != "careers-job-"+id {
				parent = parent.Parent
			}
			if parent == nil {
				return nil, 0, "", ErrFeed
			}
		}
		cards[id] = true
		ref := jobLink{id: id, title: title, url: board + path}
		if published != "" && published != board {
			ref.canonical = published + path
		}
		links = append(links, ref)
	}
	// The desktop and mobile controls link to the same jobs. Require
	// exactly one mobile link per advertised card, or an explicit empty page.
	if name == "" || len(cards) != len(links) {
		return nil, 0, "", ErrFeed
	}
	if empty {
		if list || len(links) > 0 || published == "" {
			return nil, 0, "", ErrFeed
		}
		return nil, 0, name, nil
	}
	if len(links) == 0 || (!list && published != "" && published != board) {
		return nil, 0, "", ErrFeed
	}
	return links, len(links), name, nil
}

// OneroRx lists jobs from its pharmacy group on its own board. Each public
// subsidiary board independently lists the same IDs and employer. Keep
// that employer and never follow a link to another tenant to parse a job.
var oneroPharmacies = map[string]string{
	"berts-pharmacy":                   "Bert's Pharmacy",
	"bristol-pharmacy":                 "Bristol Pharmacy",
	"grx-holdings-llc":                 "GRX Holdings, LLC dba Medicap Pharmacy",
	"hammer-inc":                       "Hammer, Inc.",
	"hometown-pharmacy":                "Hometown Pharmacy",
	"local-health-pharmacy":            "Local Health Pharmacy",
	"local-health-specialty":           "Local Health Specialty",
	"local-health-wisconsin":           "Wood River Pharmacy",
	"medley-pharmacy":                  "Sinks Pharmacy",
	"pharma340-dba-community-pharmacy": "Pharma340 dba Community Pharmacy",
}

func hiringThingJob(data []byte, r jobLink, name string) (core.Listing, bool) {
	if r.canonical == "" {
		j, ok := officialPosting(data, r.url, false)
		return j, ok && core.Fold(name) == core.Fold(j.Company)
	}
	page, ok := readPostingMarkup(data, true)
	var link string
	ld := page.job
	if !ok || page.conflictingURL || page.title != r.title+" @ "+name || ld.Title != r.title ||
		json.Unmarshal(ld.Link, &link) != nil || link != page.ogURL || link != page.canonical {
		return core.Listing{}, false
	}
	if link == r.canonical && ld.Employer.Name == name {
		return ld.datedListing(link)
	}
	const group = "https://onerorx.primepay-recruit.com"
	path, ok := strings.CutPrefix(r.canonical, group+"/")
	target, https := strings.CutPrefix(link, "https://")
	tenant, rest, found := strings.Cut(target, ".")
	var site string
	if !ok || name != "OneroRx" || !https || !found || rest != "primepay-recruit.com/"+path ||
		oneroPharmacies[tenant] == "" || oneroPharmacies[tenant] != ld.Employer.Name ||
		json.Unmarshal(ld.Employer.SameAs, &site) != nil || site != "https://onerorx.com" {
		return core.Listing{}, false
	}
	return ld.datedListing(link)
}
