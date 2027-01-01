package find

import (
	"bytes"
	"encoding/json/v2"
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

const cursorHome = "https://cursor.com/careers"

var cursorPath = regexp.MustCompile(`^/careers/([a-z0-9][a-z0-9-]{0,159})$`)

// Investor directories can retain many stale URLs after Cursor withdraws
// its vacancies. Require the current, company-published list. An empty
// inventory needs both the explicit message and the empty jobs array.
func cursorLinks(data []byte) ([]jobLink, error) {
	doc, e := html.Parse(bytes.NewReader(data))
	if e != nil {
		return nil, ErrFeed
	}
	var canonical, open, empty bool
	type occurrence struct{ slug, title string }
	var links []occurrence
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "link" && attr(n, "rel") == "canonical" {
			if canonical || attr(n, "href") != cursorHome {
				return nil, ErrFeed
			}
			canonical = true
		}
		if n.Data == "h2" && attr(n, "id") == "open" && nodeText(n) == "Open roles" {
			open = true
		}
		if n.Data == "p" && nodeText(n) == "No open positions at this time." {
			empty = true
		}
		if n.Data != "a" {
			continue
		}
		dest := strings.TrimPrefix(attr(n, "href"), "https://cursor.com")
		if m := cursorPath.FindStringSubmatch(dest); m != nil {
			links = append(links, occurrence{m[1], nodeText(n)})
		}
	}
	payload := flightData(data)
	var rows []struct {
		Slug  string `json:"slug"`
		Title string `json:"title"`
	}
	if !canonical || !open || bytes.Count(payload, []byte(`"jobs":[`)) != 1 || json.Unmarshal(firstArray(payload, "jobs"), &rows) != nil || rows == nil {
		return nil, ErrFeed
	}
	if len(rows) == 0 {
		if empty && len(links) == 0 {
			return nil, nil
		}
		return nil, ErrFeed
	}
	if empty {
		return nil, ErrFeed
	}
	// Match each rendered link to a single structured item before requesting
	// a detail. Keep the link path fixed even if the data contains other URLs.
	inventory := make(map[string]string, len(rows))
	for _, item := range rows {
		if !cursorPath.MatchString("/careers/"+item.Slug) || strings.TrimSpace(item.Title) == "" || inventory[item.Slug] != "" {
			return nil, ErrFeed
		}
		inventory[item.Slug] = item.Title
	}
	refs := make([]jobLink, 0, len(rows))
	for _, link := range links {
		title, ok := inventory[link.slug]
		if !ok {
			continue
		}
		if !strings.Contains(core.Fold(link.title), core.Fold(title)) {
			return nil, ErrFeed
		}
		refs = append(refs, jobLink{id: link.slug, title: title, url: cursorHome + "/" + link.slug})
		delete(inventory, link.slug)
	}
	if len(inventory) != 0 {
		return nil, ErrFeed
	}
	return refs, nil
}

func cursorPosting(data []byte, doc *html.Node, r jobLink) (core.Listing, bool) {
	j, ok := officialPosting(data, r.url, false)
	if !ok || core.Fold(j.Title) != core.Fold(r.title) {
		return core.Listing{}, false
	}
	switch flatten(j.Company) {
	case "cursor", "anysphere", "anysphereinc", "spacexsi":
	default:
		return core.Listing{}, false
	}
	heading, apply := false, false
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "h1" && core.Fold(nodeText(n)) == core.Fold(j.Title) {
			heading = true
		}
		if n.Data != "button" && n.Data != "a" {
			continue
		}
		disabled := attr(n, "aria-disabled") == "true"
		for _, a := range n.Attr {
			disabled = disabled || a.Key == "disabled"
		}
		dest := attr(n, "href")
		if !disabled && (n.Data == "button" || dest == "#apply" || dest == "#application" || dest == "/careers/"+r.id+"/apply" || dest == r.url+"/apply" || strings.HasPrefix(dest, "https://jobs.ashbyhq.com/anysphere/")) {
			switch core.Fold(nodeText(n)) {
			case "apply", "apply now", "apply for this role", "apply for this job":
				apply = true
			}
		}
	}
	return j, heading && apply
}
