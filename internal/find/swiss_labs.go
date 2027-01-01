package find

import (
	"bytes"
	"net/url"
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// The lab's form is on the same page. Keep only the description section
// with the explicit Zurich workplace and its matching engineering heading.
func disneyResearchJob(root *html.Node, ref jobLink, site techSite) (core.Listing, bool) {
	j := core.Listing{URL: ref.url, Company: site.name, Title: ref.title}
	var role, application bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || !class(n, "et_pb_text_inner") {
			continue
		}
		for x := range n.ChildNodes() {
			if x.Data == "h2" && nodeText(x) == ref.title {
				role = true
			}
			if x.Data == "h2" && nodeText(x) == "Application information" {
				application = true
			}
		}
		if !strings.HasPrefix(nodeText(n), "As a software engineer at DisneyResearch|Studios in Zurich ") {
			continue
		}
		if !role || application || j.Description != "" {
			return core.Listing{}, false
		}
		for x := range n.Descendants() {
			if x.Data == "form" {
				return core.Listing{}, false
			}
		}
		j.Description = jobText(n)
		j.Location = "Zurich"
	}
	return j, role && application && len(j.Description) > 150
}

// Both employers publish a facts list in the heading, separate from the
// application and the company address in the footer.
func labPosting(root *html.Node, ref jobLink, site techSite) (core.Listing, bool) {
	j := core.Listing{URL: ref.url, Title: ref.title, Company: site.name}
	var main, heading *html.Node
	for n := range root.Descendants() {
		if n.Data == "main" && n.Type == html.ElementNode {
			if main != nil {
				return core.Listing{}, false
			}
			main = n
		}
	}
	if main == nil {
		return core.Listing{}, false
	}
	hiring := false
	for n := range main.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "h1":
			if heading != nil || nodeText(n) != ref.title {
				return core.Listing{}, false
			}
			heading = n
		case "a":
			addr, _, _ := strings.Cut(attr(n, "href"), "?")
			if site.slug == "logicstar" && addr == "mailto:jobs@logicstar.ai" {
				hiring = true
			}
		case "section":
			if site.slug == "aldine" && attr(n, "id") == "apply" && class(n, "apply-box") {
				hiring = true
				continue
			}
			if n.Parent == main && (site.slug == "aldine" || class(n, "body")) {
				if j.Description != "" {
					return core.Listing{}, false
				}
				j.Description = jobText(n)
			}
		}
	}
	if !hiring || heading == nil || len(j.Description) < 150 {
		return core.Listing{}, false
	}
	var facts []string
	for n := range heading.Parent.Descendants() {
		if !class(n, "facts") || class(n, "pay") {
			continue
		}
		if len(facts) != 0 {
			return core.Listing{}, false
		}
		for li := range n.ChildNodes() {
			if li.Data == "li" && site.slug == "logicstar" || li.Data == "span" && site.slug == "aldine" {
				facts = append(facts, nodeText(li))
			}
		}
	}
	if len(facts) < 3 || facts[0] == "" || ref.location != "" && facts[0] != ref.location {
		return core.Listing{}, false
	}
	j.Location = facts[0]
	if site.slug == "logicstar" {
		j.Contract = contract(facts[1])
		if facts[2] == "Primarily in office" {
			j.Work = "onsite"
		}
	} else {
		j.Work, j.Contract = status(facts[1]), contract(facts[2])
	}
	j.Description = strings.Join(facts, "\n") + "\n\n" + j.Description
	return j, j.Contract != "unknown" && j.Work != "unknown" && j.Work != ""
}

// Dream Machines also links a general expression of interest. Only
// current vacancies have a matching role card and a named workplace.
func dreamMachinesJob(root *html.Node, ref jobLink) (core.Listing, bool) {
	j := core.Listing{URL: ref.url, Company: "Dream Machines", Title: ref.title}
	var header *html.Node
	apply := false
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "h1" {
			if header != nil || nodeText(n) != j.Title {
				return core.Listing{}, false
			}
			header = n
		}
		if n.Data == "a" && nodeText(n) == "Apply via email" {
			addr, _, _ := strings.Cut(attr(n, "href"), "?")
			apply = strings.HasPrefix(addr, "mailto:") && strings.HasSuffix(addr, "@dream-machines.eu")
		}
	}
	if !apply || header == nil {
		return core.Listing{}, false
	}
	hiring := false
	for n := range header.Parent.ChildNodes() {
		if n == header {
			break
		}
		if n.Data == "p" && nodeText(n) == "Currently hiring" {
			hiring = true
		}
	}
	meta := nextElement(header)
	if !hiring || meta == nil || meta.Data != "div" {
		return core.Listing{}, false
	}
	for label := range meta.ChildNodes() {
		if label.Data == "p" && nodeText(label) == "ZURICH / IN-PERSON" {
			j.Location, j.Work = "Zurich, Switzerland", "onsite"
		}
	}
	var section *html.Node
	for n := range header.Ancestors() {
		if n.Data == "section" {
			section = n
			break
		}
	}
	if j.Location == "" || section == nil {
		return core.Listing{}, false
	}
	j.Description = jobText(section)
	if strings.HasSuffix(j.Title, " Intern") {
		j.Contract = "internship"
	}
	return j, len(j.Description) > 150
}

// Tufa publishes multiple roles on one canonical page, without anchors.
// A text fragment points to the exact hiring heading and keeps the two
// listings distinct. The entire inventory uses one network request.
var tufaTitle = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 ]{2,90}$`)

func (v *visit) tufa(offset int) error {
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
	var body *html.Node
	canonical := false
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "link" && attr(n, "rel") == "canonical" {
			if canonical || attr(n, "href") != home {
				return ErrFeed
			}
			canonical = true
		}
		if n.Data == "div" && class(n, "page-content") && inCollection(n, "id", "content") {
			if body != nil {
				return ErrFeed
			}
			body = n
		}
	}
	if body == nil || !canonical {
		return ErrFeed
	}
	seen := map[string]bool{}
	for h := range body.ChildNodes() {
		if h.Data != "h2" {
			continue
		}
		title := nodeText(h)
		id := strings.ReplaceAll(core.Fold(title), " ", "-")
		if !tufaTitle.MatchString(title) || seen[id] || len(seen) >= 20 {
			return ErrFeed
		}
		seen[id] = true
		j := core.Listing{Company: "Tufa Labs", Title: title, URL: home + "#:~:text=" + url.PathEscape(title)}
		role, apply := false, false
		var parts []string
		for n := nextElement(h); n != nil && n.Data != "h2"; n = nextElement(n) {
			s := jobText(n)
			if n.Data == "h3" {
				if s == "The Role" {
					role = true
				}
				if s == "How to apply" {
					apply = true
				}
			}
			if n.Data == "p" && !role {
				for line := range strings.SplitSeq(s, "\n") {
					if place, ok := strings.CutPrefix(line, "Location: "); ok {
						if j.Location != "" {
							return ErrFeed
						}
						j.Location = place
					}
					if strings.HasPrefix(line, "Full-time (100%)") {
						j.Contract = "full-time"
					}
				}
			}
			if s != "" {
				parts = append(parts, s)
			}
		}
		j.Description = strings.Join(parts, "\n\n")
		if !role || !apply || j.Location == "" || len(j.Description) < 250 {
			return ErrFeed
		}
		v.record(id, j)
	}
	if len(seen) == 0 {
		return ErrFeed
	}
	v.batch.Page.Total = len(seen)
	return nil
}
