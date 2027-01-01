package find

import (
	"bytes"
	"encoding/json/v2"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// These sites publish a card for every current opening. An
// incomplete card or an unhandled next page cannot prove other jobs closed.
func swissCards(data []byte, site techSite) ([]jobLink, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFeed
	}
	var refs []jobLink
	seen := map[string]bool{}
	count, company := "", false
	card := "job-card"
	if site.slug == "ringier" {
		card = "careers-row-item"
	}
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if site.slug == "rivero" {
			if n.Data == "h4" && nodeText(n) == "Jobs at Rivero" {
				company = true
			}
			if class(n, "search-header-right") {
				if count != "" {
					return nil, ErrFeed
				}
				count = nodeText(n)
			}
		} else if class(n, "w-pagination-next") || n.Data == "link" && attr(n, "rel") == "canonical" && attr(n, "href") != site.url {
			return nil, ErrFeed
		}
		if site.slug == "ringier" && class(n, "careers-results-count") {
			if count != "" {
				return nil, ErrFeed
			}
			count = nodeText(n)
		}
		if !class(n, card) {
			continue
		}
		var r jobLink
		var ok bool
		switch site.slug {
		case "rivero":
			r, ok = riveroCard(n)
		case "ringier":
			r, ok = ringierCard(n)
		case "singularity":
			r, ok = singularityCard(n)
		}
		if !ok || seen[r.id] || r.title == "" || r.location == "" {
			return nil, ErrFeed
		}
		seen[r.id] = true
		refs = append(refs, r)
	}
	if len(refs) == 0 || len(refs) > 250 {
		return nil, ErrFeed
	}
	if site.slug == "rivero" && !company {
		return nil, ErrFeed
	}
	if site.slug == "rivero" || site.slug == "ringier" {
		want := strconv.Itoa(len(refs)) + " open positions"
		if len(refs) == 1 {
			want = "1 open position"
		}
		if !strings.EqualFold(count, want) {
			return nil, ErrFeed
		}
	}
	return refs, nil
}

// The group lists several subsidiaries on one board. Follow only the
// permanent vacancy links, never the application forms on the detail pages.
func ringierID(link string) string {
	path, ok := strings.CutPrefix(link, "https://jobs.ringier.ch/offene-stellen/")
	name, id, _ := strings.Cut(path, "/")
	if !ok || !companyRole.MatchString(name) || !postingUUID.MatchString(id) {
		return ""
	}
	return id
}

func ringierCard(card *html.Node) (jobLink, bool) {
	var r jobLink
	if card.Data != "li" || !class(card.Parent, "careers-positions-list") {
		return r, false
	}
	for n := range card.Descendants() {
		if n.Data != "a" || !class(n, "careers-row") {
			continue
		}
		if r.url != "" {
			return jobLink{}, false
		}
		r.url = attr(n, "href")
		r.id = ringierID(r.url)
		for p := range n.Descendants() {
			switch {
			case p.Data == "h3" && class(p, "careers-row-title"):
				if r.title != "" {
					return jobLink{}, false
				}
				r.title = nodeText(p)
			case p.Data == "span" && class(p, "careers-row-location"):
				if r.location != "" {
					return jobLink{}, false
				}
				r.location = nodeText(p)
			}
		}
	}
	return r, r.id != ""
}

func riveroCard(card *html.Node) (jobLink, bool) {
	var r jobLink
	if card.Data != "article" || !inCollection(card, "id", "job-list") {
		return r, false
	}
	for n := range card.Descendants() {
		if n.Data != "a" || !class(n, "job-title-link") {
			continue
		}
		id := attr(n, "data-job-id")
		city, country := attr(n, "data-job-city"), attr(n, "data-job-country")
		if r.id != "" || !postingUUID.MatchString(id) || attr(n, "href") != "/jobs/"+id || nodeText(n) != attr(n, "data-job-title") || city == "" || country == "" {
			return jobLink{}, false
		}
		r = jobLink{id: id, title: nodeText(n), location: city + ", " + country, url: "https://rivero.careers-page.com/jobs/" + id}
	}
	return r, r.id != ""
}

// This branded Manatal layout lacks a canonical link. Require the exact
// application ID and title plus an independent matching structured ad.
func riveroJob(data []byte, root *html.Node, ref jobLink) (core.Listing, bool) {
	page, ok := readPostingMarkup(data, true)
	if !ok || page.title != ref.title+" | Rivero" || page.conflictingURL || page.canonical != "" && page.canonical != ref.url || page.ogURL != "" && page.ogURL != ref.url {
		return core.Listing{}, false
	}
	ld := page.job
	var org, link string
	if json.Unmarshal(ld.Employer.SameAs, &org) != nil || org != "https://rivero.tech/" || len(ld.Link) > 0 && (json.Unmarshal(ld.Link, &link) != nil || link != ref.url) {
		return core.Listing{}, false
	}
	j, ok := ld.datedListing(ref.url)
	if !ok || j.Title != ref.title || j.Location != ref.location || j.Company != "Rivero" {
		return core.Listing{}, false
	}
	hasApplyLink := false
	for n := range root.Descendants() {
		if n.Data == "a" && attr(n, "data-type") == "apply" {
			if attr(n, "data-job-id") != ref.id || attr(n, "data-job-title") != j.Title || attr(n, "href") != "../jobs/"+ref.id+"/apply" {
				return core.Listing{}, false
			}
			hasApplyLink = true
		}
	}
	return j, hasApplyLink
}

func singularityCard(card *html.Node) (jobLink, bool) {
	var r jobLink
	for n := range card.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "h3" && class(n, "job-card__title"):
			if r.title != "" {
				return jobLink{}, false
			}
			r.title = nodeText(n)
		case class(n, "job-card__location"):
			if r.location != "" {
				return jobLink{}, false
			}
			r.location = nodeText(n)
		case n.Data == "a" && class(n, "job-card__btn"):
			path := attr(n, "href")
			id, ok := strings.CutPrefix(path, "/job-opportunities/")
			if !ok || r.id != "" || !companyRole.MatchString(id) {
				return jobLink{}, false
			}
			r.id, r.url = id, "https://www.singularityio.ch"+path
		}
	}
	return r, r.id != ""
}

func singularityJob(root *html.Node, ref jobLink) (core.Listing, bool) {
	j := core.Listing{Title: ref.title, Company: "Singularity IO", URL: ref.url, Location: ref.location}
	title, place := false, false
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "h1":
			if title || !class(n, "job-detail__title") || nodeText(n) != j.Title {
				return core.Listing{}, false
			}
			title = true
		case class(n, "job-detail__badge"):
			label := nodeText(n)
			if label == ref.location {
				place = true
				if _, mode, ok := strings.Cut(label, " ("); ok {
					j.Work = status(strings.TrimSuffix(mode, ")"))
				}
			}
			if d, e := time.Parse("January 2, 2006", label); e == nil {
				j.Published = d.Format(time.DateOnly)
			}
		case n.Data == "main" && class(n, "job-detail__main"):
			if j.Description != "" {
				return core.Listing{}, false
			}
			j.Description = jobText(n)
		}
	}
	return j, title && place && j.Published != "" && len(j.Description) >= 100
}

// Each accordion on this site selects a role with ?role=<id>. Match it
// to the corresponding JSON-LD ad without fetching the application form.
func (v *visit) eclectie(offset int) error {
	if offset != 0 {
		return ErrFeed
	}
	home := BoardURL(v.board)
	data, err := v.get(home)
	if err != nil {
		return err
	}
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return ErrFeed
	}
	cards := map[string]string{}
	var jobs []jobLD
	canonical := false
	for n := range root.Descendants() {
		switch n.Data {
		case "link":
			if attr(n, "rel") == "canonical" {
				if canonical || attr(n, "href") != home {
					return ErrFeed
				}
				canonical = true
			}
		case "script":
			if attr(n, "type") == "application/ld+json" && n.FirstChild != nil {
				jobs = append(jobs, extract([]byte(n.FirstChild.Data), 0)...)
			}
		case "details":
			if !inCollection(n, "id", "open-positions") {
				continue
			}
			var id string
			for el := range n.Descendants() {
				if el.Data == "a" && nodeText(el) == "Apply" {
					role, ok := strings.CutPrefix(attr(el, "href"), "/en/careers?role=")
					if !ok || id != "" || !strings.HasSuffix(role, "#apply-form") {
						return ErrFeed
					}
					id = strings.TrimSuffix(role, "#apply-form")
				}
			}
			if !companyRole.MatchString(id) || cards[id] != "" {
				return ErrFeed
			}
			cards[id] = jobText(n)
		}
	}
	if !canonical || len(jobs) == 0 || len(jobs) > 20 || len(jobs) != len(cards) {
		return ErrFeed
	}
	for _, ld := range jobs {
		var key struct {
			Value string `json:"value"`
		}
		if json.Unmarshal(ld.Identifier, &key) != nil || ld.Employer.Name != "ECLECTIE AG" {
			return ErrFeed
		}
		body := cards[key.Value]
		j := ld.listing(home + "?role=" + key.Value)
		j.Published, j.Expires = datePart(ld.Date), datePart(ld.Until)
		if !strings.HasPrefix(body, j.Title) || !strings.Contains(body, j.Description) || j.Description == "" || j.Location == "" || j.Published == "" || j.Expires == "" {
			return ErrFeed
		}
		j.Description = strings.TrimSpace(strings.TrimSuffix(body, "Apply"))
		delete(cards, key.Value)
		v.record(key.Value, j)
	}
	v.batch.Page.Total = len(jobs)
	return nil
}

const adessoCH = "https://www.adesso.ch/de_ch/jobs-karriere/unsere-stellenangebote/"

var adessoID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,220}-(de|eng|it|fr)-j([1-9][0-9]{0,12})\.html$`)

// The Swiss rexx board appends a different session ID to each visit.
// Only retain its published job path and the numeric requisition ID.
func adessoLinks(data []byte) ([]jobLink, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFeed
	}
	var refs []jobLink
	seen := map[string]bool{}
	for n := range root.Descendants() {
		if n.Data == "link" && attr(n, "rel") == "next" {
			return nil, ErrFeed
		}
		if n.Data != "tr" || n.Parent.Data != "tbody" || !inCollection(n, "id", "joboffers") {
			continue
		}
		var ref jobLink
		for a := range n.Descendants() {
			if a.Data != "a" || !class(a.Parent, "real_table_col1") {
				continue
			}
			link, _, _ := strings.Cut(attr(a, "href"), "?")
			slug, ok := strings.CutPrefix(link, adessoCH)
			m := adessoID.FindStringSubmatch(slug)
			if !ok || m == nil || seen[m[2]] || ref.id != "" {
				return nil, ErrFeed
			}
			ref = jobLink{id: m[2], url: link, title: nodeText(a)}
		}
		if ref.title == "" || len(refs) >= 500 {
			return nil, ErrFeed
		}
		seen[ref.id] = true
		refs = append(refs, ref)
	}
	if len(refs) == 0 {
		return nil, ErrFeed
	}
	return refs, nil
}
