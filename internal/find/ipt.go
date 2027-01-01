package find

import (
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// The general careers page renders the jobs in JavaScript. The jobs-only
// section of the public sitemap lists the individual German-language ads.
const iptSitemap = "https://karriere.ipt.ch/sitemaps-1-section-jobs-2-sitemap.xml"

var iptRole = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{2,100}$`)

func iptLinks(data []byte) ([]jobLink, error) {
	var refs []jobLink
	seen := map[string]bool{}
	invalid := false
	prefix := technologySite("ipt").url + "/"
	err := sitemap(data, "", func(link string) {
		id, ok := strings.CutPrefix(link, prefix)
		if !ok || !iptRole.MatchString(id) || seen[id] || len(refs) >= 1000 {
			invalid = true
			return
		}
		seen[id] = true
		if id != "spontan-bewerbung" {
			refs = append(refs, jobLink{id: id, url: link})
		}
	})
	if err != nil || invalid || len(refs) == 0 {
		return nil, ErrFeed
	}
	return refs, nil
}

// ipt uses the generic CMS URL as its canonical. The localized alternate
// identifies the actual job. Count only the places in the worksite clause
// of the job, excluding contacts and the list of offices in the footer.
func iptPosting(root *html.Node, ref jobLink, site techSite) (core.Listing, bool) {
	j := core.Listing{URL: ref.url, Company: site.name}
	var main *html.Node
	matched := false
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "link":
			if attr(n, "rel") == "alternate" && attr(n, "hreflang") == "de-ch" && strings.HasPrefix(attr(n, "href"), site.url+"/") {
				if matched || attr(n, "href") != ref.url {
					return core.Listing{}, false
				}
				matched = true
			}
		case "h1":
			if j.Title != "" {
				return core.Listing{}, false
			}
			j.Title = nodeText(n)
		case "main":
			if main != nil {
				return core.Listing{}, false
			}
			main = n
		}
	}
	if !matched || main == nil || j.Title == "" {
		return core.Listing{}, false
	}
	for block := range main.Descendants() {
		if block.Data != "div" || !class(block, "ckedit") {
			continue
		}
		for n := range block.Descendants() {
			if n.Type != html.ElementNode || n.Data != "li" {
				continue
			}
			s := nodeText(n)
			if !strings.Contains(s, "Arbeitsort") && !strings.Contains(s, "vor Ort beim Kunden zu arbeiten") {
				continue
			}
			if j.Description != "" {
				return core.Listing{}, false
			}
			j.Description = jobText(block)
			if strings.Contains(s, "in Bärn") {
				j.Location = "Bern"
			}
			for _, city := range []string{"Zürich", "Luzern", "Basel", "Bern", "St. Gallen"} {
				if strings.Contains(s, city) {
					j.Location = addArea(j.Location, city)
				}
			}
			if j.Location == "" && strings.Contains(s, "Deutschschweiz") {
				j.Location = "Deutschschweiz, Schweiz"
			}
		}
	}
	return j, j.Location != "" && len(j.Description) > 150
}
