package find

import (
	"bytes"
	"net/url"
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// TriNet lists vacancies at the public embed URL. The public parent
// URL returns 404, and the details include a separate application form.
var triNetTenant = regexp.MustCompile(`^[1-9][0-9]{0,14}-[a-z0-9][a-z0-9-]{0,98}$`)
var triNetRole = regexp.MustCompile(`^([1-9][0-9]{0,16})-[a-zA-Z0-9_-]{1,290}$`)

const triNetHost = "https://app.trinethire.com"

func triNetURL(slug string) string {
	return triNetHost + "/companies/" + slug + "/jobs"
}

func triNetIndex(body []byte, slug string) ([]jobLink, string, error) {
	root, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, "", ErrFeed
	}
	prefix := triNetURL(slug) + "/"
	var links []jobLink
	var company string
	var list bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "title" && n.Parent.Data == "head" {
			company, _ = strings.CutPrefix(nodeText(n), "Open Jobs | ")
		}
		if n.Data != "ul" || attr(n, "id") != "jobs-list" {
			continue
		}
		if list {
			return nil, "", ErrFeed
		}
		list = true
		for li := range n.ChildNodes() {
			if li.Data != "li" {
				continue
			}
			var r jobLink
			for a := range li.Descendants() {
				if a.Data != "a" {
					continue
				}
				link := attr(a, "href")
				if strings.HasPrefix(link, "/companies/") {
					link = triNetHost + link
				}
				path, ok := strings.CutPrefix(link, prefix)
				id := triNetRole.FindStringSubmatch(path)
				if !ok || id == nil || r.id != "" {
					return nil, "", ErrFeed
				}
				r = jobLink{url: link, id: id[1], title: nodeText(a)}
			}
			if r.title == "" {
				return nil, "", ErrFeed
			}
			links = append(links, r)
		}
	}
	if company == "" || !list || len(links) > 5000 {
		return nil, "", ErrFeed
	}
	return links, company, nil
}

func triNetPosting(body []byte, company string, r jobLink) (core.Listing, bool) {
	root, e := html.Parse(bytes.NewReader(body))
	if e != nil {
		return core.Listing{}, false
	}
	var j core.Listing
	var meta, link, salary string
	var published bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "meta" && attr(n, "property") == "og:url":
			u, e := url.Parse(attr(n, "content"))
			if e != nil {
				return core.Listing{}, false
			}
			u.RawQuery = ""
			link = u.String()
		case n.Data == "meta" && attr(n, "property") == "og:title":
			meta = attr(n, "content")
		case n.Data == "div" && class(n, "header-links"):
			j.Company = strings.TrimPrefix(nodeText(n), "Jobs at ")
		case n.Data == "h3" && class(n, "job-name"):
			j.Title = nodeText(n)
		case n.Data == "ul" && class(n, "job-meta"):
			j.Location = iconLabel(n, "map-pin-icon")
			for k := range n.Descendants() {
				if k.Data == "span" && class(k, "map-pin-icon") {
					j.Location = strings.ReplaceAll(nodeText(k.Parent), " ,", ",")
				}
				if k.Data != "li" {
					continue
				}
				label := nodeText(k)
				if v, ok := strings.CutPrefix(label, "Type:"); ok {
					j.Contract = contract(v)
				}
				if strings.HasPrefix(label, "Salary:") {
					salary = label
				}
			}
		case n.Data == "div" && class(n, "job-descr") && n.Parent.Data == "article":
			j.Description = nodeText(n)
		case n.Data == "h2" && n.Parent.Data == "aside" && nodeText(n) == "Apply for this job":
			published = true
		}
	}
	if !published || link != r.url || meta != company+" | "+r.title || j.Title != r.title || j.Company != company || len(j.Description) < 30 {
		return core.Listing{}, false
	}
	if salary != "" {
		j.Description = salary + "\n\n" + j.Description
	}
	j.URL = r.url
	return j, true
}

func (v *visit) trinet(offset int) error {
	body, e := v.get(BoardURL(v.board))
	if e != nil {
		return e
	}
	links, name, e := triNetIndex(body, v.board.Slug)
	if e != nil {
		return e
	}
	start, end := v.window(offset, len(links))
	for _, r := range links[start:end] {
		data, e := v.detail(r.url)
		if e != nil {
			return e
		}
		j, ok := triNetPosting(data, name, r)
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(r.id, j)
	}
	return nil
}
