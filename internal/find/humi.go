package find

import (
	"bytes"
	"encoding/json/v2"
	"regexp"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

const humiHost = ".applytojobs.ca"

// Humi publishes the department and the posting's numeric ID together.
// A '+' in a department is literal. Only an ampersand may be escaped.
var humiPath = regexp.MustCompile(`^/[A-Za-z0-9](?:[A-Za-z0-9+_-]|%26){0,128}/([1-9][0-9]{0,16})$`)
var humiCount = regexp.MustCompile(`^([1-9][0-9]{0,3}) Job Postings?$`)

func humiIndex(body []byte, base string) (string, []jobLink, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return "", nil, ErrFeed
	}
	var company string
	var canonical, empty bool
	var rows []jobLink
	ids := map[string]bool{}
	total := 0
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "title":
			if n.Parent == nil || n.Parent.Data != "head" {
				continue
			}
			label, ok := strings.CutSuffix(nodeText(n), " Job Board - View Our Current Openings")
			if !ok || company != "" {
				return "", nil, ErrFeed
			}
			company = label
		case "link":
			if attr(n, "rel") == "canonical" {
				if attr(n, "href") != base {
					return "", nil, ErrFeed
				}
				canonical = true
			}
		case "p":
			empty = empty || nodeText(n) == "There are currently no job openings, please check back later."
		case "summary":
			if n.Parent != nil && class(n.Parent, "category-section") {
				m := humiCount.FindStringSubmatch(nodeText(n))
				if m == nil {
					return "", nil, ErrFeed
				}
				count, _ := strconv.Atoi(m[1])
				total += count
			}
		case "article":
			if !class(n, "job-posting") {
				continue
			}
			var row jobLink
			for a := range n.Descendants() {
				if a.Type != html.ElementNode || a.Data != "a" || !class(a, "text-default-button") {
					continue
				}
				href := attr(a, "href")
				path := humiPath.FindStringSubmatch(href)
				if path == nil || row.id != "" || ids[path[1]] {
					return "", nil, ErrFeed
				}
				row = jobLink{id: path[1], url: base + href, title: nodeText(a)}
			}
			if row.title == "" {
				return "", nil, ErrFeed
			}
			ids[row.id] = true
			rows = append(rows, row)
		}
	}
	if !canonical || company == "" || total != len(rows) || total > 5000 || empty != (total == 0) {
		return "", nil, ErrFeed
	}
	return company, rows, nil
}

func humiPosting(body []byte, slug, company string, row jobLink) (string, core.Listing) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return "", core.Listing{}
	}
	path := strings.TrimPrefix(row.url, "https://"+slug+humiHost)
	var canonical, heading, apply bool
	var posts []jobLD
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "link":
			if attr(n, "rel") == "canonical" {
				if attr(n, "href") != row.url {
					return "", core.Listing{}
				}
				canonical = true
			}
		case "h1":
			if class(n, "mt-0") {
				if nodeText(n) != row.title {
					return "", core.Listing{}
				}
				heading = true
			}
		case "a":
			// The action belongs to this job. Never follow it.
			apply = apply || attr(n, "href") == path+"/apply" && nodeText(n) == "Apply Now"
		case "script":
			if attr(n, "type") == "application/ld+json" && n.FirstChild != nil {
				posts = append(posts, extract([]byte(n.FirstChild.Data), 0)...)
			}
		}
	}
	if !canonical || !heading || !apply || len(posts) != 1 {
		return "", core.Listing{}
	}
	ld := posts[0]
	var identity struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	if json.Unmarshal(ld.Identifier, &identity) != nil || identity.Name != company || ld.Employer.Name != company || ld.Title != row.title || datePart(ld.Date) == "" || ld.Until != "" && datePart(ld.Until) == "" {
		return "", core.Listing{}
	}
	// This is the employer's internal reference, distinct from the stable
	// public ID in both the canonical link and the application path.
	suffix, ok := strings.CutPrefix(strings.ToLower(identity.Value), slug+"-")
	if !ok || !postingNumber.MatchString(suffix) {
		return "", core.Listing{}
	}
	j := ld.listing(row.url)
	j.Published, j.Expires = datePart(ld.Date), datePart(ld.Until)
	return row.id, j
}

func (v *visit) humi(offset int) error {
	index := BoardURL(v.board)
	data, err := v.get(index)
	if err != nil {
		return err
	}
	company, rows, err := humiIndex(data, strings.TrimSuffix(index, "/"))
	if err != nil {
		return err
	}
	start, end := v.window(offset, len(rows))
	for _, r := range rows[start:end] {
		if !VacancyTitle(core.Fold(r.title)) {
			v.record(r.id, core.Listing{})
			continue
		}
		data, err = v.detail(r.url)
		if err != nil {
			return err
		}
		v.record(humiPosting(data, v.board.Slug, company, r))
	}
	return nil
}
