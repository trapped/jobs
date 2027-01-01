package find

import (
	"bytes"
	"cmp"
	"encoding/json/v2"
	"regexp"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

var zohoHandle = regexp.MustCompile(`^([a-z0-9-]+)\.(com|eu|in)\.([A-Za-z0-9][A-Za-z0-9_-]{0,60})$`)

type zohoRef struct {
	ID     string `json:"id"`
	Title  string `json:"Posting_Title"`
	Public *bool  `json:"Publish"`
	Locked bool   `json:"Is_Locked"`
}

type zohoRole struct {
	zohoRef
	City       string `json:"City"`
	State      string `json:"State"`
	Country    string `json:"Country"`
	CountryAlt string `json:"Country1"`
	Body       string `json:"Job_Description"`
	Kind       string `json:"Job_Type"`
	Remote     bool   `json:"Remote_Job"`
	Date       string `json:"Date_Opened"`
}

type zohoPage struct {
	company, canonical, meta, jobs string
}

// Decode the quoted JSON payload as data. Never execute scripts or follow
// URLs from forms, page metadata or job descriptions.
func zohoLiteral(quoted string) string {
	var b strings.Builder
	for quoted != "" {
		plain, next, escape := strings.Cut(quoted, `\`)
		if strings.ContainsRune(plain, '\'') {
			return ""
		}
		b.WriteString(plain)
		if !escape {
			break
		}
		if len(next) == 0 {
			return ""
		}
		switch next[0] {
		case '-', '/', '\\', '\'':
			b.WriteByte(next[0])
			quoted = next[1:]
		case 'x', 'u':
			r, _, tail, err := strconv.UnquoteChar(quoted[len(plain):], '\'')
			if err != nil {
				return ""
			}
			b.WriteRune(r)
			quoted = tail
		default:
			return ""
		}
	}
	return b.String()
}

func zohoDocument(data []byte, detail bool) zohoPage {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return zohoPage{}
	}
	var out zohoPage
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "meta":
			switch attr(n, "property") {
			case "og:site_name":
				if out.company != "" {
					return zohoPage{}
				}
				out.company = attr(n, "content")
			case "og:url":
				if out.canonical != "" {
					return zohoPage{}
				}
				out.canonical = attr(n, "content")
			}
		case "input":
			if detail || attr(n, "type") != "hidden" {
				continue
			}
			switch attr(n, "id") {
			case "jobs":
				if out.jobs != "" {
					return zohoPage{}
				}
				out.jobs = attr(n, "value")
			case "meta":
				if out.meta != "" {
					return zohoPage{}
				}
				out.meta = attr(n, "value")
			}
		case "script":
			if !detail || attr(n, "src") != "" || n.FirstChild == nil || n.FirstChild.Type != html.TextNode {
				continue
			}
			for line := range strings.SplitSeq(n.FirstChild.Data, "\n") {
				content, ok := strings.CutPrefix(strings.TrimSpace(line), "var jobs = JSON.parse('")
				if !ok {
					continue
				}
				quoted, ok := strings.CutSuffix(content, "');")
				if !ok || out.jobs != "" {
					return zohoPage{}
				}
				out.jobs = zohoLiteral(quoted)
				if out.jobs == "" {
					return zohoPage{}
				}
			}
		}
	}
	return out
}

func (v *visit) zohoIndex(site string) (string, []zohoRef, error) {
	raw, err := v.get(site)
	if err != nil {
		return "", nil, err
	}
	p := zohoDocument(raw, false)
	var meta struct {
		Employee *bool  `json:"employee_portal"`
		Source   string `json:"source"`
		URL      string `json:"list_url"`
		Name     string `json:"page_name"`
		Org      struct {
			Hidden bool   `json:"hide_company_name"`
			Name   string `json:"company_name"`
		} `json:"org_info"`
	}
	var rows []zohoRef
	if json.Unmarshal([]byte(p.meta), &meta) != nil || meta.Source != "CareerSite" || meta.Employee == nil || *meta.Employee || meta.Org.Hidden ||
		p.canonical != site || meta.URL != site || meta.Name != zohoHandle.FindStringSubmatch(v.board.Slug)[3] || strings.TrimSpace(p.company) == "" || p.company != meta.Org.Name ||
		json.Unmarshal([]byte(p.jobs), &rows) != nil || rows == nil || len(rows) > 5000 {
		return "", nil, ErrFeed
	}
	seen := make(map[string]bool, len(rows))
	for _, r := range rows {
		if !postingNumber.MatchString(r.ID) || seen[r.ID] || r.Public == nil {
			return "", nil, ErrFeed
		}
		seen[r.ID] = true
	}
	return p.company, rows, nil
}

func (v *visit) zoho(offset int) error {
	site := BoardURL(v.board)
	company, rows, err := v.zohoIndex(site)
	if err != nil {
		return err
	}
	start, end := v.window(offset, len(rows))
	for _, r := range rows[start:end] {
		// Closed jobs with Keep_on_Career_Site may still be in the index.
		if !*r.Public || r.Locked {
			v.record(r.ID, core.Listing{})
			v.batch.Withdrawn = append(v.batch.Withdrawn, r.ID)
			continue
		}
		link := site + "/" + r.ID
		raw, err := v.detail(link)
		if err != nil {
			return err
		}
		p := zohoDocument(raw, true)
		var jobs []zohoRole
		if p.company != company || !strings.HasPrefix(p.canonical, link+"/") ||
			json.Unmarshal([]byte(p.jobs), &jobs) != nil || len(jobs) != 1 || jobs[0].ID != r.ID || jobs[0].Public == nil ||
			(r.Title != "" && jobs[0].Title != r.Title) {
			v.batch.Page.Partial = true
			continue
		}
		j := jobs[0]
		if !*j.Public || j.Locked {
			v.record(r.ID, core.Listing{})
			v.batch.Withdrawn = append(v.batch.Withdrawn, r.ID)
			continue
		}
		area := location{City: j.City, Region: j.State, Country: cmp.Or(j.Country, j.CountryAlt)}
		job := core.Listing{URL: link, Company: company, Title: j.Title, Location: area.String(), Contract: contract(j.Kind), Published: datePart(j.Date), Description: text(j.Body)}
		if j.Remote {
			job.Work = "remote"
		}
		v.record(r.ID, job)
	}
	return nil
}
