package find

import (
	"encoding/json/v2"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// The Digt board mixes IT and logistics roles. On IT pages the office
// is stated in the introduction. Ignore the site address in the footer.
func digtJob(root *html.Node, ref jobLink, site techSite) (core.Listing, bool) {
	j := core.Listing{URL: ref.url, Company: site.name}
	var parts []string
	var requirements bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || !class(n, "jobin-text") {
			continue
		}
		if len(parts) > 0 {
			return core.Listing{}, false
		}
		for x := range n.ChildNodes() {
			if x.Type != html.ElementNode {
				continue
			}
			if x.Data == "h2" && nodeText(x) == "Our Values" {
				break
			}
			switch x.Data {
			case "h1":
				if j.Title != "" {
					return core.Listing{}, false
				}
				j.Title = nodeText(x)
				title := strings.TrimSpace(strings.ReplaceAll(j.Title, "–", "-"))
				if title != ref.title && title != ref.title+" (100%)" && title != ref.title+" 80-100%" {
					return core.Listing{}, false
				}
			case "h2", "h3", "h4", "p", "ul", "ol":
				if x.Data == "h2" && nodeText(x) == "Your Profile" {
					requirements = true
				}
				parts = append(parts, jobText(x))
			}
		}
	}
	j.Description = strings.Join(parts, "\n\n")
	intro := strings.Join(strings.Fields(j.Description), " ")
	if strings.Contains(intro, "Place of work: Dällikon, Zurich area") || strings.Contains(intro, "Place of work: Dällikon (Zurich area)") || strings.Contains(intro, "Location · Dällikon, Zurich area") {
		j.Location = "Dällikon, Zurich area"
		if strings.Contains(intro, "Zurich area · Hybrid") || strings.Contains(intro, "Zurich area — Hybrid") {
			j.Work = "hybrid"
		}
	}
	return j, j.Title != "" && requirements && j.Location != "" && len(j.Description) > 150
}

// An unrecognized navigation link can be ignored. A malformed job card
// must make the index incomplete, so an earlier opening stays visible.
func consultingCard(n *html.Node, slug, href string) (jobLink, bool) {
	var r jobLink
	switch slug {
	case "panter":
		if !class(n, "full-link") || !class(n.Parent, "nectar-hor-list-item") {
			return r, false
		}
		path, ok := strings.CutPrefix(href, technologySite(slug).url)
		if !ok || !strings.HasSuffix(path, "/") {
			return r, true
		}
		r.id = strings.TrimSuffix(path, "/")
		for x := range n.Parent.Descendants() {
			if x.Data == "h2" && nodeText(x) == attr(n, "aria-label") {
				r.title = nodeText(x)
			}
			if x.Data == "div" && class(x, "nectar-list-item") {
				if city, _, found := strings.Cut(nodeText(x), " / hybrid, "); found {
					r.location = city
				}
			}
		}
		if r.location == "" {
			return jobLink{}, true
		}
	case "copebit":
		if !strings.HasPrefix(href, "/jobs/") || href == "/jobs/" {
			return r, false
		}
		if n.Parent.Parent == nil || !strings.HasSuffix(href, "/") {
			return r, true
		}
		r.id = strings.TrimSuffix(strings.TrimPrefix(href, "/jobs/"), "/")
		for x := range n.Parent.Parent.ChildNodes() {
			if x.Data != "h1" || x.Type != html.ElementNode {
				continue
			}
			sub := nextElement(x)
			if sub == nil || sub.Data != "p" || nodeText(x) == "" || r.title != "" {
				return jobLink{}, true
			}
			focus, _, ok := strings.Cut(nodeText(sub), " – ")
			if ok && focus != "" {
				r.title = nodeText(x) + " – " + focus
			}
		}
	case "cudos":
		if !class(n, "teaser") || !strings.HasPrefix(href, "/de/jobs/") {
			return r, false
		}
		if !strings.HasSuffix(href, "/") {
			return r, true
		}
		r.id = strings.TrimSuffix(strings.TrimPrefix(href, "/de/jobs/"), "/")
		for x := range n.Descendants() {
			if x.Data == "h3" && x.Type == html.ElementNode {
				r.title = nodeText(x)
			}
		}
	case "mesoneer":
		if !class(n, "open_collection-item-link") {
			return r, false
		}
		id, ok := strings.CutPrefix(href, "/de/job/")
		if !ok {
			return r, true
		}
		r.id = id
		for x := range n.Descendants() {
			if x.Data == "h3" && attr(x, "fs-list-field") == "Jobs" {
				r.title = nodeText(x)
			}
			if x.Data == "div" && class(x, "text-size-regular") && r.location == "" {
				r.location = nodeText(x)
			}
		}
		if r.location == "" {
			return jobLink{}, true
		}
	}
	return r, true
}

// Panter groups each section of a job description in a separate text
// column. Collect the role and salary sections but leave out the form.
func panterJob(root *html.Node, ref jobLink, site techSite) (core.Listing, bool) {
	j := core.Listing{URL: ref.url, Title: ref.title, Company: site.name}
	var url, heading bool
	sections := []string{"Wer wir sind", "Deine Aufgaben", "Dein Profil", "Was wir dir bieten", "Unsere Lohnbandbreite"}
	var parts []string
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "meta" && attr(n, "property") == "og:url":
			if url || attr(n, "content") != ref.url {
				return core.Listing{}, false
			}
			url = true
		case n.Data == "link" && attr(n, "rel") == "canonical" && attr(n, "href") != ref.url:
			return core.Listing{}, false
		case n.Data == "h1":
			if heading || nodeText(n) != ref.title {
				return core.Listing{}, false
			}
			heading = true
		case n.Data == "p":
			if _, loc, found := strings.Cut(nodeText(n), "Standort: "); found && loc == ref.location+", hybrid" {
				j.Location, j.Work = ref.location, "hybrid"
			}
		case n.Data == "h3" && len(parts) < len(sections) && nodeText(n) == sections[len(parts)]:
			box := n.Parent.Parent
			if box == nil || !class(box, "wpb_wrapper") || !class(n.Parent, "wpb_text_column") {
				return core.Listing{}, false
			}
			for child := range box.Descendants() {
				if child.Data == "form" || child.Data == "h3" && child != n {
					return core.Listing{}, false
				}
			}
			parts = append(parts, jobText(box))
		}
	}
	j.Description = strings.Join(parts, "\n\n")
	return j, url && heading && j.Location != "" && len(parts) == len(sections) && len(j.Description) > 150
}

func consultingJob(data []byte, main *html.Node, ref jobLink, site techSite) (core.Listing, bool) {
	var heading bool
	for n := range main.Descendants() {
		if n.Type == html.ElementNode && n.Data == "h1" {
			if heading || nodeText(n) != ref.title {
				return core.Listing{}, false
			}
			heading = true
		}
	}
	if !heading {
		return core.Listing{}, false
	}
	j := core.Listing{URL: ref.url, Company: site.name, Title: ref.title}
	switch site.slug {
	case "mesoneer":
		// Webflow uses the unlocalized path in structured data. The card
		// and canonical URL carry the locale. Check both against the same ID.
		page, ok := readPostingMarkup(data, false)
		var link string
		if !ok || page.conflictingURL || json.Unmarshal(page.job.Link, &link) != nil || link != "/job/"+ref.id {
			return core.Listing{}, false
		}
		j, ok = page.job.datedListing(ref.url)
		if !ok || j.Title != ref.title || j.Company != site.name || !strings.HasPrefix(j.Location, ref.location+", ") {
			return core.Listing{}, false
		}
		for x := range main.Descendants() {
			if x.Data == "div" && class(x, "job-body_list-item-v2") && !class(x, "w-condition-invisible") {
				j.Description += "\n\n" + jobText(x)
			}
		}
	case "copebit":
		for n := range main.Descendants() {
			if n.Data == "a" && attr(n, "href") == "mailto:jobs@copebit.ch" {
				j.Description = jobText(main)
			}
		}
		if strings.Contains(j.Description, "Based in Zürich, working hybrid.") {
			j.Location, j.Work = "Zürich, Switzerland", "hybrid"
		}
	case "cudos":
		// The employer lists several offices in its footer. Only use
		// locations attached to a specific Dualoo application for this role.
		applying := false
		for n := range main.Descendants() {
			if n.Data == "div" && !applying && class(n, "content-plugin") && class(n, "text-plugin") {
				if strings.HasPrefix(nodeText(n), "Jetzt bewerben") {
					applying = true
					continue
				}
				j.Description += jobText(n) + "\n\n"
			}
			if n.Data != "a" || !applying {
				continue
			}
			loc, ok := strings.CutPrefix(nodeText(n), "Bewerben für ")
			if !ok {
				continue
			}
			raw, _, _ := strings.Cut(attr(n, "href"), "?")
			u := employerURL("jobs.dualoo.com", raw)
			if u == nil || u.String() != raw || u.RawPath != "" || loc == "" {
				return core.Listing{}, false
			}
			id, ok := strings.CutPrefix(u.Path, "/link/")
			if !ok || !strings.HasSuffix(id, "/apply") || !postingUUID.MatchString(strings.TrimSuffix(id, "/apply")) {
				return core.Listing{}, false
			}
			j.Location = addArea(j.Location, loc)
		}
		j.Description = strings.TrimSpace(j.Description)
	}
	return j, j.Location != "" && len(j.Description) > 150
}
