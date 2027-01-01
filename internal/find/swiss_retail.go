package find

import (
	"bytes"
	"encoding/json/v2"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// These are three distinct hiring inventories. Migros also places recommended
// jobs from other subsidiaries at the end of each division's result list.
var (
	galaxusPath  = regexp.MustCompile(`^/(?:en|de|it|fr)/joboffer/[1-9][0-9]{0,15}$`)
	galaxusCount = regexp.MustCompile(`^([0-9]{1,4}) job offers? [–-] ([0-9]{1,4}) displayed$`)
	migrosCount  = regexp.MustCompile(`^([0-9]{1,4}) [-–] ([0-9]{1,4}) von ([0-9]{1,4}) Resultaten$`)
	migrosPath   = regexp.MustCompile(`^/(?:de/unsere-unternehmen|fr/nos-entreprises|en/our-companies|it/le-nostre-imprese)/job/([a-z-]+)/[a-z0-9-]{1,240}/([0-9a-f-]{36})$`)
)

func swissRetailDetail(slug, path string) bool {
	switch slug {
	case "galaxus":
		return galaxusPath.MatchString(path)
	case "migros-online", "migros":
		m := migrosPath.FindStringSubmatch(path)
		if m == nil || !postingUUID.MatchString(m[2]) {
			return false
		}
		switch m[1] {
		case "migros-online":
			return slug == "migros-online"
		case "migros-genossenschafts-bund", "la-federation-des-cooperatives-migros", "federation-migros-cooperatives", "federazione-delle-cooperative-migros":
			return slug == "migros"
		}
	}
	return false
}

func swissRetailPage(data []byte, site techSite, offset int) ([]jobLink, int, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, 0, ErrFeed
	}
	home, _ := url.Parse(site.url)
	var refs []jobLink
	first, last, total := 0, 0, 0
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "link" && attr(n, "rel") == "canonical" && attr(n, "href") != site.url {
			return nil, 0, ErrFeed
		}
		var a *html.Node
		var title string
		if site.slug == "galaxus" {
			if n.Data == "div" && n.FirstChild != nil && n.FirstChild == n.LastChild && n.FirstChild.Type == html.TextNode {
				if m := galaxusCount.FindStringSubmatch(strings.TrimSpace(n.FirstChild.Data)); m != nil {
					if first != 0 {
						return nil, 0, ErrFeed
					}
					first = 1
					total, _ = strconv.Atoi(m[1])
					last, _ = strconv.Atoi(m[2])
				}
			}
			if n.Data != "a" || !strings.Contains(attr(n, "href"), "/joboffer/") {
				continue
			}
			a = n
			title = attr(a, "aria-label")
		} else {
			if n.Data == "p" {
				if m := migrosCount.FindStringSubmatch(nodeText(n)); m != nil {
					if first != 0 {
						return nil, 0, ErrFeed
					}
					first, _ = strconv.Atoi(m[1])
					last, _ = strconv.Atoi(m[2])
					total, _ = strconv.Atoi(m[3])
				}
			}
			if n.Data != "li" || !class(n, "search-layout-list-item") {
				continue
			}
			for child := range n.Descendants() {
				if child.Type != html.ElementNode {
					continue
				}
				if child.Data == "a" {
					if a != nil {
						return nil, 0, ErrFeed
					}
					a = child
				}
				if child.Data == "span" && child.Parent.Data == "h3" && title == "" {
					title = strings.ReplaceAll(nodeText(child), "\u200b", "")
				}
			}
		}
		if a == nil || title == "" {
			return nil, 0, ErrFeed
		}
		u := employerURL(home.Host, attr(a, "href"))
		if u == nil || u.RawPath != "" || !swissRetailDetail(site.slug, u.Path) {
			return nil, 0, ErrFeed
		}
		refs = append(refs, jobLink{id: u.Path[strings.LastIndexByte(u.Path, '/')+1:], url: u.String(), title: title})
	}
	if total > 320 || first != offset+1 || last > total || last-offset != len(refs) || len(refs) == 0 || site.slug == "galaxus" && last != total {
		return nil, 0, ErrFeed
	}
	return refs, total, nil
}

func swissRetailPosting(data []byte, site techSite, ref jobLink) (core.Listing, bool) {
	page, ok := readPostingMarkup(data, false)
	if !ok || page.canonical != ref.url || page.conflictingURL || page.ogURL != "" && page.ogURL != ref.url {
		return core.Listing{}, false
	}
	ld := page.job
	var key struct {
		Value string `json:"value"`
	}
	var link string
	if json.Unmarshal(ld.Identifier, &key) != nil || key.Value != ref.id || core.Fold(ld.Title) != core.Fold(ref.title) ||
		len(ld.Link) > 0 && (json.Unmarshal(ld.Link, &link) != nil || link != ref.url) {
		return core.Listing{}, false
	}
	employer := ld.Employer.Name
	switch site.slug {
	case "galaxus":
		if !strings.EqualFold(employer, "Galaxus") {
			return core.Listing{}, false
		}
	case "migros":
		switch employer {
		case site.name, "La Fédération des coopératives Migros", "Federation of Migros Cooperatives", "Federazione delle cooperative Migros":
		default:
			return core.Listing{}, false
		}
	default:
		if employer != site.name {
			return core.Listing{}, false
		}
	}
	j, ok := ld.datedListing(ref.url)
	j.Company = site.name
	return j, ok
}

func (v *visit) swissRetail(offset int) error {
	site := technologySite(v.board.Slug)
	var refs []jobLink
	seen := map[string]bool{}
	total := 0
	for p := 1; p <= 10; p++ {
		link := site.url
		if p > 1 {
			link += "?page=" + strconv.Itoa(p)
		}
		data, err := v.get(link)
		if err != nil {
			return err
		}
		rows, count, err := swissRetailPage(data, site, len(refs))
		if err != nil || p > 1 && count != total {
			return ErrFeed
		}
		total = count
		for _, ref := range rows {
			if seen[ref.id] {
				return ErrFeed
			}
			seen[ref.id] = true
			refs = append(refs, ref)
		}
		if len(refs) == total {
			break
		}
	}
	if len(refs) != total {
		return ErrFeed
	}
	start, end := v.window(offset, total)
	for _, ref := range refs[start:end] {
		data, err := v.detail(ref.url)
		if err != nil {
			return err
		}
		j, ok := swissRetailPosting(data, site, ref)
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(ref.id, j)
	}
	return nil
}
