package find

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Deel publishes the employer and an ordered ItemList in separate schema.org
// records. Job links must point to overview pages on that exact tenant.
func deelLinks(data []byte, board string) (string, []jobLink, error) {
	var name string
	var links []jobLink
	var found bool
	z := html.NewTokenizer(bytes.NewReader(data))
	for {
		t := z.Next()
		if t == html.ErrorToken {
			break
		}
		if t != html.StartTagToken {
			continue
		}
		tag := z.Token()
		if tag.Data != "script" {
			continue
		}
		for _, a := range tag.Attr {
			if a.Key != "type" || a.Val != "application/ld+json" || z.Next() != html.TextToken {
				continue
			}
			var node struct {
				Type  string `json:"@type"`
				Name  string `json:"name"`
				URL   string `json:"url"`
				Items []struct {
					URL      string `json:"url"`
					Position int    `json:"position"`
				} `json:"itemListElement"`
			}
			if json.Unmarshal(z.Text(), &node) != nil {
				return "", nil, ErrFeed
			}
			switch node.Type {
			case "Organization":
				if name != "" || node.URL != board {
					return "", nil, ErrFeed
				}
				name = node.Name
			case "ItemList":
				if found || node.Items == nil || len(node.Items) > 5000 {
					return "", nil, ErrFeed
				}
				found = true
				for i, item := range node.Items {
					id := strings.TrimSuffix(strings.TrimPrefix(item.URL, board+"/job-details/"), "/overview")
					if !postingUUID.MatchString(id) || item.Position != i+1 || item.URL != board+"/job-details/"+id+"/overview" {
						return "", nil, ErrFeed
					}
					links = append(links, jobLink{id: id, url: item.URL})
				}
			}
		}
	}
	if name == "" || !found {
		return "", nil, ErrFeed
	}
	return name, links, nil
}

func recruiterflowLinks(data []byte, tenant string) ([]jobLink, error) {
	var departments struct {
		Groups [][]jsontext.Value `json:"department"`
	}
	if json.Unmarshal(literal(data, "window.jobsList = "), &departments) != nil || departments.Groups == nil {
		return nil, ErrFeed
	}
	var refs []jobLink
	seen := map[int64]bool{}
	for _, group := range departments.Groups {
		var jobs []struct {
			Name     string `json:"job_name"`
			ID       int64  `json:"job_id"`
			Path     string `json:"apply_link"`
			Location string `json:"details"`
			Work     string `json:"remote_type"`
		}
		if len(group) != 2 || json.Unmarshal(group[1], &jobs) != nil || jobs == nil {
			return nil, ErrFeed
		}
		for _, row := range jobs {
			id := strconv.FormatInt(row.ID, 10)
			if seen[row.ID] || row.ID < 1 || row.Path != tenant+"/jobs/"+id || row.Name == "" || len(refs) >= 5000 {
				return nil, ErrFeed
			}
			seen[row.ID] = true
			refs = append(refs, jobLink{id: id, url: "https://recruiterflow.com/" + row.Path, title: row.Name, location: row.Location, work: status(row.Work)})
		}
	}
	return refs, nil
}

func (v *visit) structuredHiring(offset int) error {
	board := BoardURL(v.board)
	data, err := v.get(board)
	if err != nil {
		return err
	}
	var refs []jobLink
	var name string
	if v.board.Provider == "deel" {
		name, refs, err = deelLinks(data, board)
	} else {
		refs, err = recruiterflowLinks(data, v.board.Slug)
	}
	if err != nil {
		return err
	}
	start, end := v.window(offset, len(refs))
	for _, r := range refs[start:end] {
		raw, e := v.detail(r.url)
		if e != nil {
			return e
		}
		j, ok := officialPosting(raw, r.url, false)
		if !ok || r.title != "" && core.Fold(r.title) != core.Fold(j.Title) || name != "" && core.Fold(j.Company) != core.Fold(name) {
			v.batch.Page.Partial = true
			continue
		}
		if v.board.Provider == "recruiterflow" {
			if j.Work == "" || j.Work == "unknown" {
				j.Work = r.work
			}
			mode := status(r.location)
			if mode == "unknown" && j.Location == "" {
				j.Location = r.location
			} else if mode != "unknown" && (j.Work == "" || j.Work == "unknown") {
				j.Work = mode
			}
		}
		v.record(r.id, j)
	}
	return nil
}

const paylocitySite = "https://recruiting.paylocity.com"
const paylocityList = paylocitySite + "/Recruiting/Jobs/All/"

var paylocityBoard = regexp.MustCompile(`(?i)^/recruiting/jobs/all/([a-f0-9-]{36})(?:/[^/]+)?/?$`)
var paylocityDetails = regexp.MustCompile(`(?i)^/recruiting/jobs/details/([1-9][0-9]{2,14})(?:/[^/]+){0,2}/?$`)

func paylocityTenant(raw string) string {
	u, e := url.Parse(raw)
	if e != nil || u.Host != "" && (u.Scheme != "https" || !strings.EqualFold(u.Host, "recruiting.paylocity.com")) || u.User != nil || u.RawPath != "" {
		return ""
	}
	if m := paylocityBoard.FindStringSubmatch(u.Path); m != nil && postingUUID.MatchString(strings.ToLower(m[1])) {
		return strings.ToLower(m[1])
	}
	return ""
}

type paylocityJob struct {
	ID       int64  `json:"JobId"`
	Title    string `json:"JobTitle"`
	Date     string `json:"PublishedDate"`
	Internal *bool  `json:"IsInternal"`
	Remote   bool   `json:"IsRemote"`
}

func paylocityDetailID(raw string) string {
	if len(raw) > 2048 {
		return ""
	}
	u, ok := parseBoardURL(raw)
	if !ok || u.Scheme != "https" || u.Host != "recruiting.paylocity.com" || u.RawPath != "" {
		return ""
	}
	if m := paylocityDetails.FindStringSubmatch(u.Path); m != nil {
		return m[1]
	}
	return ""
}

func paylocityDetailURL(id string) string { return paylocitySite + "/Recruiting/Jobs/Details/" + id }

func (m *Member) resolvePaylocity(data []byte) {
	if m.paylocityID == "" {
		return
	}
	tenant, j, ok := paylocityPosting(data, m.paylocityID)
	if ok {
		m.addBoard(core.Board{Provider: "paylocity", Slug: tenant}, m.matchesCompany(j.Company))
	}
}

func paylocityPosting(data []byte, id string) (string, core.Listing, bool) {
	root, e := html.Parse(bytes.NewReader(data))
	if e != nil {
		return "", core.Listing{}, false
	}
	j := core.Listing{URL: paylocityDetailURL(id)}
	var tenant, general string
	var labels []string
	var action bool
	var detail *html.Node
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case class(n, "job-preview-title"):
			j.Title = nodeText(n)
		case class(n, "header-title"):
			j.Company = nodeText(n)
		case class(n, "preview-location"):
			j.Location = nodeText(n)
		case class(n, "job-preview-details"):
			detail = n
		case n.Data == "a":
			href := attr(n, "href")
			if h := paylocityTenant(href); h != "" {
				text := nodeText(n)
				if text == "View All Jobs" || text == "All Jobs" {
					if general != "" && general != h {
						return "", core.Listing{}, false
					}
					general = h
					continue
				}
				if tenant != "" && tenant != h {
					return "", core.Listing{}, false
				}
				tenant = h
				labels = append(labels, text)
			}
			if href == "/Recruiting/Jobs/Apply/"+id {
				action = true
			}
		}
	}
	// A branded career page may also link to a general company directory.
	// In that case the named link must independently match the heading.
	if tenant == "" {
		tenant = general
	} else if general != "" && general != tenant {
		if !strings.HasSuffix(j.Company, " Career Page") {
			return "", core.Listing{}, false
		}
		for _, label := range labels {
			if label != j.Company && label != j.Company+" Jobs" {
				return "", core.Listing{}, false
			}
		}
		j.Company = strings.TrimSuffix(j.Company, " Career Page")
	}
	if tenant == "" || !action || detail == nil || j.Title == "" || j.Company == "" {
		return "", core.Listing{}, false
	}
	var sections []string
	for n := range detail.ChildNodes() {
		if n.Type == html.ElementNode && n.Data == "div" && !class(n, "mobile-apply-btn") && !class(n, "preview-bottom-apply-btn") {
			if s := nodeText(n); s != "" {
				sections = append(sections, s)
			}
		}
	}
	j.Description = strings.Join(sections, "\n\n")
	return tenant, j, true
}

// The public job list contains its external positions in window.pageData.
// Do not use the separately credentialed integration feed. A detail page
// must link back to the same board and identify the same open job.
func (v *visit) paylocity(offset int) error {
	data, e := v.get(BoardURL(v.board))
	if e != nil {
		return e
	}
	var page struct {
		Jobs     []paylocityJob `json:"Jobs"`
		Internal *bool          `json:"ShowInternal"`
		Module   int64          `json:"ModuleId,string"`
	}
	if json.Unmarshal(literal(data, "window.pageData = "), &page) != nil || page.Jobs == nil || page.Internal == nil || *page.Internal || page.Module <= 0 || len(page.Jobs) > 5000 {
		return ErrFeed
	}
	start, end := v.window(offset, len(page.Jobs))
	for _, r := range page.Jobs[start:end] {
		id := strconv.FormatInt(r.ID, 10)
		if r.ID < 1 || r.Title == "" || r.Internal == nil {
			v.batch.Page.Partial = true
			continue
		}
		if *r.Internal {
			v.record(id, core.Listing{})
			continue
		}
		link := paylocityDetailURL(id)
		raw, e := v.detail(link)
		if e != nil {
			return e
		}
		tenant, j, ok := paylocityPosting(raw, id)
		j.Published = datePart(r.Date)
		if r.Remote {
			j.Work = "remote"
		}
		if !ok || tenant != v.board.Slug || core.Fold(j.Title) != core.Fold(r.Title) || j.Published == "" {
			v.batch.Page.Partial = true
			continue
		}
		v.record(id, j)
	}
	return nil
}
