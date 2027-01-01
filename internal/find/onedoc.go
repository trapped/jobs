package find

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

var oneDocPath = regexp.MustCompile(`^/jobs/[a-z0-9-]{2,130}-([1-9][0-9]{0,9})$`)

func oneDocCity(card *html.Node) string {
	var city, country string
	for n := range card.Descendants() {
		switch attr(n, "itemprop") {
		case "addressLocality":
			if city != "" {
				return ""
			}
			city = nodeText(n)
		case "addressCountry":
			if country != "" {
				return ""
			}
			country = nodeText(n)
		}
	}
	if city == "" || country == "" {
		return ""
	}
	return city + ", " + country
}

func oneDocLinks(data []byte) ([]jobLink, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFeed
	}
	var refs []jobLink
	seen := map[string]bool{}
	for a := range root.Descendants() {
		if a.Data != "a" {
			continue
		}
		path := attr(a, "href")
		if strings.HasPrefix(path, "/jobs/page/") {
			return nil, ErrFeed
		}
		if !inCollection(a, "id", "jobs_grid") {
			continue
		}
		m := oneDocPath.FindStringSubmatch(path)
		if m == nil || seen[m[1]] || len(refs) >= 1000 {
			return nil, ErrFeed
		}
		ref := jobLink{id: m[1], url: "https://career.onedoc.ch" + path, location: oneDocCity(a)}
		for n := range a.Descendants() {
			if n.Data == "h3" {
				if ref.title != "" {
					return nil, ErrFeed
				}
				ref.title = nodeText(n)
			}
		}
		if ref.title == "" || ref.location == "" {
			return nil, ErrFeed
		}
		refs = append(refs, ref)
		seen[ref.id] = true
	}
	if len(refs) == 0 {
		return nil, ErrFeed
	}
	return refs, nil
}

// OneDoc's Odoo board uses microdata on the vacancy page. The numeric
// application path confirms the record ID without following that link.
func oneDocPosting(root *html.Node, ref jobLink) (core.Listing, bool) {
	var post *html.Node
	for n := range root.Descendants() {
		if attr(n, "itemtype") == "https://schema.org/JobPosting" {
			if post != nil {
				return core.Listing{}, false
			}
			post = n
		}
	}
	if post == nil {
		return core.Listing{}, false
	}
	j := core.Listing{URL: ref.url, Location: oneDocCity(post)}
	apply := false
	for n := range post.Descendants() {
		switch {
		case n.Data == "h1":
			if j.Title != "" {
				return core.Listing{}, false
			}
			j.Title = nodeText(n)
		case n.Data == "meta" && attr(n, "itemprop") == "name" && inCollection(n, "itemprop", "hiringOrganization"):
			if j.Company != "" {
				return core.Listing{}, false
			}
			j.Company = attr(n, "content")
		case n.Data == "meta" && attr(n, "itemprop") == "datePosted":
			j.Published = datePart(attr(n, "content"))
		case n.Data == "a" && strings.HasPrefix(attr(n, "href"), "/jobs/apply/"):
			if attr(n, "href") != "/jobs/apply/"+ref.id {
				return core.Listing{}, false
			}
			apply = true
		case n.Data == "div" && class(n, "s_table_of_content_main"):
			if j.Description != "" {
				return core.Listing{}, false
			}
			j.Description = jobText(n)
		}
	}
	return j, apply && j.Title == ref.title && j.Location == ref.location && j.Company == "OneDoc SA" && j.Published != "" && len(j.Description) > 150
}
