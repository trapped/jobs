package find

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Some portfolio companies run a first-party hiring board. Its index
// narrows the allowed posting paths. Neither an investor's cached position
// nor a role page that has disappeared from the board can introduce a job.
var companyRole = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,100}$`)

func jobText(n *html.Node) string {
	var buf bytes.Buffer
	if html.Render(&buf, n) != nil {
		return ""
	}
	return text(buf.String())
}

func boardLinks(data []byte, slug string) ([]jobLink, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFeed
	}
	home := strings.TrimSuffix(technologySite(slug).url, "/")
	var links []jobLink
	seen := map[string]jobLink{}
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" {
			continue
		}
		href := attr(n, "href")
		var r jobLink
		switch slug {
		case "digt-it":
			if !inCollection(n, "class", "jobbox-parent") || href == home+"/talent-pool-application/" {
				continue
			}
			dept := ""
			for child := range n.Descendants() {
				if child.Data == "b" && child.Parent.Data == "h4" {
					dept = nodeText(child)
				}
				if child.Data == "p" && class(child.Parent, "job-box") {
					r.title = nodeText(child)
				}
			}
			if dept == "" {
				return nil, ErrFeed
			}
			if dept != "Information Technology" {
				continue
			}
			path, ok := strings.CutPrefix(href, home+"/")
			if !ok || !strings.HasSuffix(path, "/") {
				return nil, ErrFeed
			}
			r.id = strings.TrimSuffix(path, "/")
		case "disney-research":
			// The Zurich engineering position and an open research
			// application are separate cards with separate forms.
			if href != "https://studios.disneyresearch.com/software-engineer/" || nodeText(n) != "Apply" {
				continue
			}
			for parent := range n.Ancestors() {
				if class(parent, "et_pb_row") {
					for label := range parent.Descendants() {
						if label.Data == "h2" && nodeText(label) == "Software Engineer" {
							r.title, r.id = nodeText(label), "software-engineer"
						}
					}
					break
				}
			}
		case "copebit", "cudos", "mesoneer", "panter":
			var include bool
			r, include = consultingCard(n, slug, href)
			if !include {
				continue
			}
		case "logicstar":
			// Each job also has a blank link and a “read more” link.
			if n.Parent.Data != "h3" || !class(n.Parent, "name") {
				continue
			}
			if !strings.HasPrefix(href, "/careers/") {
				return nil, ErrFeed
			}
			r.id = strings.TrimPrefix(href, "/careers/")
			r.title = nodeText(n)
		case "aldine":
			if !class(n, "role-row") || href == "/careers/talent-pool" {
				continue
			}
			if !strings.HasPrefix(href, "/careers/") {
				return nil, ErrFeed
			}
			r.id = strings.TrimPrefix(href, "/careers/")
			for child := range n.Descendants() {
				if child.Data != "span" {
					continue
				}
				if class(child, "role-title") {
					r.title = nodeText(child)
				} else if class(child.Parent, "role-facts") {
					r.location = nodeText(child)
				}
			}
			if r.location == "" {
				return nil, ErrFeed
			}
		case "scait":
			if !strings.HasPrefix(href, "/karriere/") {
				continue
			}
			r.id = strings.TrimPrefix(href, "/karriere/")
			for child := range n.Descendants() {
				if child.Data == "b" && class(child.Parent, "karolle") {
					r.title = nodeText(child)
				}
			}
		case "dream-machines":
			if !strings.HasPrefix(href, "/careers/") || href == "/careers/wild-card" {
				continue
			}
			if !class(n, "group") {
				return nil, ErrFeed
			}
			r.id = strings.TrimPrefix(href, "/careers/")
			r.title = nodeText(n)
			if strings.ReplaceAll(core.Fold(r.title), " ", "-") != r.id {
				return nil, ErrFeed
			}
		case "saphenia":
			if !strings.HasPrefix(href, "/careers/") && !class(n, "uc-row") {
				continue
			}
			id, ok := strings.CutPrefix(href, "/careers/")
			var fields []string
			for child := range n.ChildNodes() {
				if child.Type == html.ElementNode && child.Data == "span" {
					fields = append(fields, nodeText(child))
				}
			}
			if !ok || !class(n, "uc-row") || len(fields) != 3 {
				return nil, ErrFeed
			}
			r.id, r.title = id, fields[1]
			r.location, _, ok = strings.Cut(fields[2], " · ")
			if !ok || r.location == "" {
				return nil, ErrFeed
			}
		case "adcubum":
			if !strings.Contains(href, "/de/job/detail/") {
				continue
			}
			id, ok := strings.CutPrefix(href, "/de/job/detail/")
			if !ok || !postingUUID.MatchString(id) || n.Parent.Data != "li" {
				return nil, ErrFeed
			}
			r.id = id
			for v := range n.Descendants() {
				if v.Data != "h3" {
					continue
				}
				meta := nextElement(v)
				if meta == nil || meta.Data != "div" || r.title != "" {
					return nil, ErrFeed
				}
				r.title, r.location = nodeText(v), nodeText(meta)
			}
			if r.location == "" {
				return nil, ErrFeed
			}
		case "galadyne":
			if !strings.HasPrefix(href, "/careers/") {
				continue
			}
			r.id = strings.TrimPrefix(href, "/careers/")
			for v := range n.Descendants() {
				if v.Data == "h2" {
					r.title = nodeText(v)
				}
				if v.Data == "span" && r.location == "" {
					r.location = nodeText(v)
				}
			}
			if r.location == "" || !strings.Contains(nodeText(n), "Learn More & Apply") {
				return nil, ErrFeed
			}
		case "untitled":
			if !inCollection(n, "id", "openroles") || !strings.HasPrefix(href, "./") || n.Parent == nil || n.Parent.Data != "h1" {
				continue
			}
			r.id = strings.TrimPrefix(href, "./")
			r.title = nodeText(n)
		case "cygnvs":
			if !class(n, "blk-job-openings__role") {
				continue
			}
			r.id = strings.TrimSuffix(strings.TrimPrefix(href, home+"/"), "/")
			for v := range n.Descendants() {
				if class(v, "blk-job-openings__role-title") {
					r.title = nodeText(v)
				}
			}
		}
		if r.title == "" || !companyRole.MatchString(r.id) {
			return nil, ErrFeed
		}
		r.url = home + "/" + r.id
		if slug == "adcubum" {
			r.url = strings.TrimSuffix(home, "/list") + "/detail/" + r.id
		}
		if slug == "mesoneer" {
			r.url = "https://www.mesoneer.io/de/job/" + r.id
		}
		if slug == "disney-research" {
			r.url = href
		}
		if slug == "cygnvs" || slug == "copebit" || slug == "cudos" || slug == "panter" || slug == "digt-it" {
			r.url += "/"
		}
		if prev, ok := seen[r.id]; ok {
			if prev != r {
				return nil, ErrFeed
			}
			continue
		}
		seen[r.id] = r
		links = append(links, r)
	}
	if len(links) == 0 || len(links) > 1000 {
		return nil, ErrFeed
	}
	return links, nil
}

// Saphenia's job details repeat the card's city and have a separate
// application panel. Keep only the role description, excluding the panel.
func sapheniaJob(root *html.Node, ref jobLink) (core.Listing, bool) {
	j := core.Listing{URL: ref.url, Company: "Saphenia", Title: ref.title, Location: ref.location}
	var title, apply bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "h1":
			row := nextElement(n)
			if title || nodeText(n) != j.Title || row == nil || !class(row, "row") {
				return core.Listing{}, false
			}
			for field := range row.ChildNodes() {
				if field.Type == html.ElementNode && class(field, "chip") {
					title = nodeText(field) == ref.location
					break
				}
			}
			if !title {
				return core.Listing{}, false
			}
		case n.Data == "div" && class(n, "job-md"):
			if j.Description != "" {
				return core.Listing{}, false
			}
			j.Description = jobText(n)
		case n.Data == "a" && inCollection(n, "id", "apply"):
			addr, _, _ := strings.Cut(attr(n, "href"), "?")
			if strings.HasPrefix(addr, "mailto:") && strings.HasSuffix(addr, "@saphenia.com") {
				apply = true
			}
		}
	}
	return j, title && apply && len(j.Description) >= 100
}

// Adcubum has no canonical link. Require the exact application ID inside
// the same section as the title and workplace, without visiting the form.
func adcubumJob(root *html.Node, ref jobLink) (core.Listing, bool) {
	j := core.Listing{Company: "Adcubum", URL: ref.url, Title: ref.title, Location: ref.location}
	var header *html.Node
	var title, apply bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "link" && attr(n, "rel") == "canonical" && attr(n, "href") != j.URL:
			return core.Listing{}, false
		case n.Data == "meta" && attr(n, "property") == "og:title":
			if title || attr(n, "content") != j.Title {
				return core.Listing{}, false
			}
			title = true
		case n.Data == "h1":
			if header != nil || nodeText(n) != j.Title {
				return core.Listing{}, false
			}
			header = n
		}
	}
	if !title || header == nil {
		return core.Listing{}, false
	}
	meta := nextElement(header)
	if meta == nil || meta.Data != "div" {
		return core.Listing{}, false
	}
	var location string
	for part := range meta.ChildNodes() {
		if part.Type == html.ElementNode && part.Data == "div" {
			location = nodeText(part)
			break
		}
	}
	if location != j.Location {
		return core.Listing{}, false
	}
	var parts []string
	for section := nextElement(meta); section != nil; section = nextElement(section) {
		for node := range section.Descendants() {
			if node.Data == "a" && strings.HasPrefix(attr(node, "href"), "/de/job/form/") {
				if attr(node, "href") != "/de/job/form/"+ref.id {
					return core.Listing{}, false
				}
				apply = true
			}
		}
		if apply {
			break
		}
		if body := jobText(section); body != "" {
			parts = append(parts, body)
		}
	}
	j.Description = strings.Join(parts, "\n\n")
	return j, apply && len(parts) >= 2 && len(j.Description) >= 100
}

// Galadyne renders the entire board behind each vacancy dialog. Compare
// the selected requisition to both the page title and the application
// heading, and extract only the adjacent description.
func galadyneJob(root *html.Node, ref jobLink) (core.Listing, bool) {
	j := core.Listing{URL: ref.url, Company: "Galadyne", Title: ref.title, Location: ref.location}
	var title string
	var form, apply bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "title" {
			var ok bool
			title, ok = strings.CutSuffix(nodeText(n), " | Galadyne")
			if !ok {
				return core.Listing{}, false
			}
		}
		if n.Data != "form" || n.Parent == nil {
			continue
		}
		if form {
			return core.Listing{}, false
		}
		form = true
		var heading bool
		for sib := range n.Parent.ChildNodes() {
			if sib == n {
				break
			}
			if sib.Data == "h2" {
				// The card may abbreviate a title. In that case the
				// full title must also reproduce the exact posting ID.
				full := nodeText(sib)
				id := strings.ReplaceAll(core.Fold(strings.ReplaceAll(full, " and ", " ")), " ", "-")
				heading = title == full && (full == ref.title || id == ref.id)
				if !heading {
					return core.Listing{}, false
				}
				j.Title = full
			}
			if heading && sib.Data == "div" {
				if j.Description != "" {
					return core.Listing{}, false
				}
				j.Description = jobText(sib)
			}
		}
		for b := range n.Descendants() {
			if b.Data == "button" && attr(b, "type") == "submit" && nodeText(b) == "Submit Application" {
				apply = true
			}
		}
	}
	return j, title != "" && apply && len(j.Description) >= 100
}

func untitledJob(root *html.Node, ref jobLink) (core.Listing, bool) {
	j := core.Listing{Company: "[untitled]", URL: ref.url}
	var form, apply bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "form" {
			if form {
				return core.Listing{}, false
			}
			form = true
			for b := range n.Descendants() {
				if b.Data == "button" && attr(b, "type") == "submit" && nodeText(b) == "Submit" {
					apply = true
				}
			}
		}
		if attr(n, "data-framer-name") != "Content Wrap" || !inCollection(n, "data-framer-name", "Open Roles") {
			continue
		}
		if j.Title != "" {
			return core.Listing{}, false
		}
		for part := range n.ChildNodes() {
			if part.Type != html.ElementNode {
				continue
			}
			if attr(part, "data-framer-name") == "Wrap" {
				if j.Description != "" {
					return core.Listing{}, false
				}
				j.Description = jobText(part)
				continue
			}
			for v := range part.Descendants() {
				if v.Data != "h1" {
					continue
				}
				if j.Title == "" {
					j.Title = nodeText(v)
					continue
				}
				mode, place, ok := strings.Cut(nodeText(v), " / ")
				if !ok || j.Location != "" {
					return core.Listing{}, false
				}
				j.Work = status(mode)
				j.Location = strings.TrimSuffix(strings.TrimSpace(place), ".")
			}
		}
	}
	return j, apply && strings.EqualFold(j.Title, ref.title) && j.Location != "" && len(j.Description) >= 100
}

// CYGNVS also retains unlinked, stale pages on its domain. Only the
// current job index, a dedicated career post, canonical URL, matching
// title and explicit location together can identify a posting.
func cygnvsJob(root *html.Node, ref jobLink) (core.Listing, bool) {
	j := core.Listing{Company: "CYGNVS", URL: ref.url}
	var post, apply bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "body" && class(n, "single-career") && class(n, "career-template-default") {
			post = true
		}
		if n.Data == "h1" && class(n, "cy-page-intro__title") {
			j.Title = nodeText(n)
		}
		if !class(n, "cy-article__body") {
			continue
		}
		if j.Description != "" {
			return core.Listing{}, false
		}
		j.Description = jobText(n)
		for part := range n.Descendants() {
			if part.Data == "p" && j.Location == "" {
				line, _, _ := strings.Cut(jobText(part), "\n")
				line, _, _ = strings.Cut(line, "Reports to:")
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "Remote, ") {
					j.Location = line
					j.Work = "remote"
				} else if place, ok := strings.CutPrefix(line, "Location:"); ok {
					j.Location = strings.TrimSpace(place)
					if strings.HasSuffix(place, "(Hybrid)") {
						j.Work = "hybrid"
					}
				} else {
					return core.Listing{}, false
				}
			}
			if part.Data == "a" && strings.HasPrefix(attr(part, "href"), "mailto:") && strings.HasSuffix(attr(part, "href"), "@cygnvs.com") {
				apply = true
			}
		}
	}
	return j, post && apply && j.Title == ref.title && j.Location != "" && len(j.Description) >= 100
}

// Aleph puts each role and its public application ID in the same card.
// The email-only invitation has no posting ID and cannot qualify.
func (v *visit) aleph(offset int) error {
	if offset != 0 {
		return ErrFeed
	}
	raw, err := v.get(technologySite("aleph-surgical").url)
	if err != nil {
		return err
	}
	root, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return ErrFeed
	}
	var site string
	for n := range root.Descendants() {
		if n.Data == "p" && strings.Contains(nodeText(n), "our team in San Francisco") {
			site = "San Francisco"
		}
	}
	if site == "" {
		return ErrFeed
	}
	for card := range root.Descendants() {
		if card.Data != "details" {
			continue
		}
		var id string
		j := core.Listing{Company: "Aleph Surgical", Location: site}
		for el := range card.ChildNodes() {
			switch el.Data {
			case "summary":
				for x := range el.Descendants() {
					if x.Data == "span" && class(x, "underline") {
						j.Title = nodeText(x)
					}
				}
			case "div":
				if j.Description != "" {
					return ErrFeed
				}
				j.Description = jobText(el)
			case "a":
				path := attr(el, "href")
				if nodeText(el) == "Apply" && strings.HasPrefix(path, "/jobs/") && strings.HasSuffix(path, "/apply") {
					if id != "" {
						return ErrFeed
					}
					id = strings.TrimSuffix(strings.TrimPrefix(path, "/jobs/"), "/apply")
					j.URL = "https://alephsurgical.com" + path
				}
			}
		}
		if id == "" {
			continue
		}
		if !companyRole.MatchString(id) || j.Title == "" || len(j.Description) < 100 {
			v.batch.Page.Partial = true
			continue
		}
		if strings.HasSuffix(j.Title, " Internship") {
			j.Contract = "internship"
		}
		v.record(id, j)
	}
	v.batch.Page.Total = len(v.batch.Page.IDs)
	if v.batch.Page.Total == 0 {
		return ErrFeed
	}
	return nil
}
