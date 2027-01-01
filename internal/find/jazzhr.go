package find

import (
	"bytes"
	"encoding/json/v2"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// These tenants identify a vanity URL in both the index and individual
// postings. Always request and publish the working JazzHR address.
func jazzCanonical(b core.Board, raw string) string {
	switch b.Slug {
	case "medvacon":
		return strings.Replace(raw, BoardURL(b), "https://jobs.medvacon.com/apply", 1)
	case "leap":
		return strings.Replace(raw, BoardURL(b), "https://jobs.leapinc.co/apply", 1)
	}
	return raw
}

// Only the Organization-only template can substitute for JobPosting.
// A malformed, conflicting or expired posting never falls back to HTML.
func jazzEmployer(root *html.Node, link, title string) string {
	var org struct {
		Kind string `json:"@type"`
		Name string `json:"name"`
	}
	var docTitle, metaTitle, canonical, metaURL string
	var scripts int
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "script" && strings.EqualFold(attr(n, "type"), "application/ld+json"):
			scripts++
			if scripts > 1 || n.FirstChild == nil || json.Unmarshal([]byte(n.FirstChild.Data), &org) != nil || org.Kind != "Organization" {
				return ""
			}
		case n.Data == "title" && n.Parent.Data == "head":
			if docTitle != "" {
				return ""
			}
			docTitle = nodeText(n)
		case n.Data == "link" && attr(n, "rel") == "canonical":
			if canonical != "" {
				return ""
			}
			canonical = attr(n, "href")
		case n.Data == "meta" && attr(n, "property") == "og:url":
			if metaURL != "" {
				return ""
			}
			metaURL = attr(n, "content")
		case n.Data == "meta" && attr(n, "property") == "og:title":
			if metaTitle != "" {
				return ""
			}
			metaTitle = attr(n, "content")
		}
	}
	want := org.Name + " - Career Page"
	if title != "" {
		want = title + " - " + want
	}
	if canonical != link || metaURL != link || docTitle != want || metaTitle != want {
		return ""
	}
	return org.Name
}

// The welcome message may itself link to a general application. Only
// use the positions in the jobs list when this template is present.
func jazzIndex(root *html.Node, b core.Board) (*html.Node, int, string, error) {
	var list *html.Node
	var home bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "body" {
			home = class(n, "resumator-jobboard-home")
		}
		if n.Data == "div" && class(n, "jobs-list") {
			if list != nil {
				return nil, 0, "", ErrFeed
			}
			list = n
		}
		if attr(n, "rel") == "next" || class(n, "pagination") {
			return nil, 0, "", ErrFeed
		}
	}
	if list == nil {
		return root, -1, "", nil
	}
	name := jazzEmployer(root, jazzCanonical(b, BoardURL(b)), "")
	var rows, anchors int
	var empty bool
	for n := range list.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "li" && class(n, "list-group-item") {
			rows++
		}
		if n.Data == "a" {
			anchors++
		}
		if n.Data == "h2" && class(n, "page-title") && nodeText(n) == "There are no open positions at this time." {
			empty = true
		}
	}
	if anchors != rows || (rows == 0 && (!empty || name == "" || !home)) || (rows > 0 && empty) {
		return nil, 0, "", ErrFeed
	}
	return list, rows, name, nil
}

func jazzPosting(data []byte, b core.Board, r jobLink, name string) (core.Listing, bool) {
	link := jazzCanonical(b, r.url)
	if j, ok := officialPosting(data, link, false); ok {
		j.URL = r.url
		return j, link == r.url || name != "" && name == j.Company
	}
	if name == "" || r.title == "" {
		return core.Listing{}, false
	}
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil || jazzEmployer(root, link, r.title) != name {
		return core.Listing{}, false
	}

	var page, form bool
	var header, body *html.Node
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "body":
			page = class(n, "resumator-jobboard-page") && class(n, "job-"+r.id)
		case n.Data == "div" && class(n, "job-header"):
			if header != nil {
				return core.Listing{}, false
			}
			header = n
		case n.Data == "div" && attr(n, "id") == "job-description":
			if body != nil {
				return core.Listing{}, false
			}
			body = n
		case n.Data == "form" && attr(n, "id") == "form_submit_new_resume":
			// Check the target as evidence only. Never visit or submit a form.
			if form || !strings.EqualFold(attr(n, "method"), "POST") || attr(n, "action") != r.url {
				return core.Listing{}, false
			}
			form = true
		}
	}
	if !page || !form || header == nil || body == nil {
		return core.Listing{}, false
	}
	j := core.Listing{URL: r.url, Company: name, Location: iconLabel(header, "fa-map-marker"), Description: jobText(body)}
	for n := range header.Descendants() {
		if n.Data == "h2" {
			if j.Title != "" {
				return core.Listing{}, false
			}
			j.Title = nodeText(n)
		}
		if attr(n, "id") == "resumator-job-employment" {
			j.Contract = contract(nodeText(n))
		}
	}
	j.Work = workFromLocation(j.Location)
	return j, j.Title == r.title && j.Location != "" && (r.location == "" || r.location == j.Location) && len(j.Description) >= 30
}
