package find

import (
	"bytes"
	"encoding/json/v2"
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

const homerunHost = ".homerun.co"

var (
	homerunPath    = regexp.MustCompile(`^([a-z0-9][a-z0-9-]{0,199})(?:/[a-z]{2}(?:-[a-zA-Z]{2})?)?$`)
	homerunCompany = regexp.MustCompile(`^com_[a-zA-Z0-9]{20}$`)
	homerunJob     = regexp.MustCompile(`^job_[a-zA-Z0-9]{20}$`)
)

type homerunCard struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
}
type homerunBrand struct{ ID, Name string }

func homerunMeta(root *html.Node) map[string]string {
	out := map[string]string{}
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || n.Data != "meta" {
			continue
		}
		for _, k := range []string{attr(n, "name"), attr(n, "property")} {
			switch k {
			case "homerun:company_id", "homerun:job_id", "og:site_name", "og:type", "og:url", "og:title":
				val := attr(n, "content")
				if old, ok := out[k]; ok && old != val {
					return nil
				}
				out[k] = val
			}
		}
	}
	return out
}

// The public job-list element contains the employer's current inventory.
// Only request its own HTTPS paths. A missing widget cannot close jobs.
func homerunIndex(data []byte, base string) (homerunBrand, []homerunCard, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return homerunBrand{}, nil, ErrFeed
	}
	meta := homerunMeta(root)
	company := homerunBrand{meta["homerun:company_id"], meta["og:site_name"]}
	if !homerunCompany.MatchString(company.ID) || company.Name == "" || meta["og:type"] != "website" || strings.TrimSuffix(meta["og:url"], "/") != base {
		return homerunBrand{}, nil, ErrFeed
	}
	var rows []homerunCard
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || n.Data != "job-list" {
			continue
		}
		var widget struct {
			Content struct {
				Jobs []homerunCard `json:"vacancies"`
			} `json:"content"`
		}
		if rows != nil || json.Unmarshal([]byte(attr(n, "v-bind")), &widget) != nil || widget.Content.Jobs == nil || len(widget.Content.Jobs) > 5000 {
			return homerunBrand{}, nil, ErrFeed
		}
		rows = widget.Content.Jobs
	}
	if rows == nil {
		return homerunBrand{}, nil, ErrFeed
	}
	ids := map[int64]bool{}
	links := map[string]bool{}
	for _, r := range rows {
		path, ok := strings.CutPrefix(r.URL, base+"/")
		if !ok || !homerunPath.MatchString(path) || r.Title == "" || r.ID <= 0 || ids[r.ID] || links[path] {
			return homerunBrand{}, nil, ErrFeed
		}
		ids[r.ID], links[path] = true, true
	}
	return company, rows, nil
}

func homerunListing(data []byte, base string, company homerunBrand, r homerunCard) (string, core.Listing) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return "", core.Listing{}
	}
	meta := homerunMeta(root)
	key := meta["homerun:job_id"]
	if !homerunJob.MatchString(key) || meta["homerun:company_id"] != company.ID || meta["og:site_name"] != company.Name || meta["og:type"] != "homerunhr:job" || meta["og:url"] != r.URL || meta["og:title"] != r.Title+" - "+company.Name {
		return "", core.Listing{}
	}
	slug, ok := strings.CutPrefix(r.URL, base+"/")
	if !ok || !homerunPath.MatchString(slug) {
		return "", core.Listing{}
	}
	path := "/" + slug
	short, _, _ := strings.Cut(slug, "/")
	var canonical, apply bool
	var ads []jobLD
	var schema []byte
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "link":
			if attr(n, "rel") == "canonical" {
				if u := attr(n, "href"); u != base+"/"+short && u != r.URL {
					return "", core.Listing{}
				}
				canonical = true
			}
		case "a":
			// Check for the current posting's action without opening a form.
			if href := attr(n, "href"); class(n, "btn-apply") && (href == path+"/apply" || href == r.URL+"/apply") {
				apply = true
			}
		case "script":
			if attr(n, "type") == "application/ld+json" && n.FirstChild != nil {
				if schema != nil {
					return "", core.Listing{}
				}
				schema = bytes.TrimSpace([]byte(n.FirstChild.Data))
				ads = extract(schema, 0)
			}
		}
	}
	if !canonical || !apply {
		return "", core.Listing{}
	}
	if string(schema) == "{}" {
		if j, ok := homerunNative(root, company, r); ok {
			return key, j
		}
	}
	if len(ads) != 1 {
		return "", core.Listing{}
	}
	ld := ads[0]
	var identity struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	if json.Unmarshal(ld.Identifier, &identity) != nil || identity.Value != key || identity.Name != company.Name || ld.Employer.Name != company.Name || ld.Title != r.Title || datePart(ld.Date) == "" || ld.Until != "" && datePart(ld.Until) == "" {
		return "", core.Listing{}
	}
	j := ld.listing(r.URL)
	j.Published, j.Expires = datePart(ld.Date), datePart(ld.Until)
	return key, j
}

func (v *visit) homerun(offset int) error {
	url := BoardURL(v.board)
	data, e := v.get(url)
	if e != nil {
		return e
	}
	base := strings.TrimSuffix(url, "/")
	brand, rows, e := homerunIndex(data, base)
	if e != nil {
		return e
	}
	start, end := v.window(offset, len(rows))
	for _, r := range rows[start:end] {
		data, e := v.detail(r.URL)
		if e != nil {
			return e
		}
		v.record(homerunListing(data, base, brand, r))
	}
	return nil
}

// Some Homerun jobs opt out of search-engine syndication. An explicit
// empty schema can use the native ad under the same company, posting,
// canonical URL and action checks. Never fall back on a schema conflict.
func homerunNative(root *html.Node, company homerunBrand, r homerunCard) (core.Listing, bool) {
	var heading, info string
	var body []string
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || n.Data != "section" || !class(n, "job-blocks") || n.Parent == nil || n.Parent.Data != "main" {
			continue
		}
		for child := range n.ChildNodes() {
			if child.Type != html.ElementNode || child.Data != "section" || !class(child, "block") {
				continue
			}
			if class(child, "intro") {
				for c := range child.Descendants() {
					if c.Data == "h1" && attr(c, "id") == "intro-heading" {
						if heading != "" {
							return core.Listing{}, false
						}
						heading = nodeText(c)
					}
					if c.Data == "div" && class(c, "about") {
						if info != "" {
							return core.Listing{}, false
						}
						info = nodeText(c)
					}
				}
			} else if class(child, "text") {
				body = append(body, jobText(child))
			}
		}
	}
	fields := strings.Split(info, " · ")
	if heading == "" || heading != r.Title && !strings.HasPrefix(r.Title, heading+", ") || len(fields) != 3 || len(body) == 0 || contract(fields[0]) == "unknown" || status(fields[1]) == "unknown" || fields[2] == "" {
		return core.Listing{}, false
	}
	return core.Listing{URL: r.URL, Company: company.Name, Title: r.Title, Location: fields[2], Contract: contract(fields[0]), Work: status(fields[1]), Description: strings.Join(body, "\n\n")}, true
}
