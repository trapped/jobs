package find

import (
	"encoding/json/v2"
	"regexp"
	"strconv"

	"github.com/trapped/jobs/internal/core"
)

const (
	pyjamaBase = "https://jobs.pyjamahr.com/"
	pyjamaAPI  = "https://api.pyjamahr.com/api/career/jobs/?company_slug="
)

var pyjamaSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,299}$`)

type pyjamaCompany struct {
	ID   int64  `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}
type pyjamaRef struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Internal *bool  `json:"published_internally"`
}
type pyjamaRow struct {
	pyjamaRef
	Slug string `json:"slug"`
}
type pyjamaPage struct {
	Props struct {
		Page struct {
			Company pyjamaCompany `json:"companyDetails"`
			Slug    string        `json:"companySlug"`
			Role    struct {
				pyjamaRef
				Place string `json:"location"`
				Type  string `json:"job_type"`
				Work  string `json:"workplace_type"`
			} `json:"jobDetails"`
		} `json:"pageProps"`
	} `json:"props"`
}

func (v *visit) pyjamaIndex() (pyjamaCompany, []pyjamaRow, error) {
	var empty pyjamaCompany
	raw, err := v.get(BoardURL(v.board))
	if err != nil {
		return empty, nil, err
	}
	var board pyjamaPage
	if json.Unmarshal(scriptID(raw, "__NEXT_DATA__"), &board) != nil {
		return empty, nil, ErrFeed
	}
	p := board.Props.Page
	if p.Company.Name == "" || p.Company.ID < 1 || p.Slug != v.board.Slug || p.Company.Slug != p.Slug || p.Role.ID != 0 {
		return empty, nil, ErrFeed
	}
	var rows []pyjamaRow
	seen := map[int64]bool{}
	total := -1
	// Never follow a next link. Independently request bounded numbered
	// pages and require the tenant's count and identities to agree.
	for n := 1; n <= 40; n++ {
		raw, err = v.get(pyjamaAPI + p.Slug + "&page=" + strconv.Itoa(n))
		if err != nil {
			return empty, nil, err
		}
		var page struct {
			Total *int        `json:"count"`
			Rows  []pyjamaRow `json:"results"`
			Next  string      `json:"next"`
		}
		if json.Unmarshal(raw, &page) != nil || page.Rows == nil || page.Total == nil || *page.Total < 0 || *page.Total > 5000 || total >= 0 && *page.Total != total {
			return empty, nil, ErrFeed
		}
		total = *page.Total
		for _, r := range page.Rows {
			if r.ID < 1 || r.Title == "" || !pyjamaSlug.MatchString(r.Slug) || r.Internal == nil || seen[r.ID] {
				return empty, nil, ErrFeed
			}
			seen[r.ID] = true
			rows = append(rows, r)
		}
		if len(rows) == total && page.Next == "" {
			return p.Company, rows, nil
		}
		if len(page.Rows) == 0 || len(rows) >= total || page.Next == "" {
			break
		}
	}
	return empty, nil, ErrFeed
}

func pyjamaPosting(data []byte, link string, company pyjamaCompany, r pyjamaRow) (core.Listing, bool) {
	var detail pyjamaPage
	if json.Unmarshal(scriptID(data, "__NEXT_DATA__"), &detail) != nil {
		return core.Listing{}, false
	}
	p := detail.Props.Page
	if p.Company != company || p.Slug != company.Slug || p.Role.ID != r.ID || p.Role.Title != r.Title || p.Role.Internal == nil || *p.Role.Internal {
		return core.Listing{}, false
	}
	j, ok := postingDocument(data, link, false, strconv.FormatInt(r.ID, 10))
	if !ok || core.Fold(j.Title) != core.Fold(r.Title) || core.Fold(j.Company) != core.Fold(company.Name) {
		return core.Listing{}, false
	}
	if p.Role.Place != "" {
		j.Location = p.Role.Place
	}
	if j.Work == "unknown" {
		j.Work = status(p.Role.Work)
	}
	if j.Contract == "unknown" {
		j.Contract = contract(p.Role.Type)
	}
	return j, true
}

func (v *visit) pyjama(offset int) error {
	company, rows, err := v.pyjamaIndex()
	if err != nil {
		return err
	}
	start, end := v.window(offset, len(rows))
	for _, r := range rows[start:end] {
		id := strconv.FormatInt(r.ID, 10)
		if *r.Internal {
			v.record(id, core.Listing{})
			continue
		}
		link := BoardURL(v.board) + "/" + r.Slug
		data, err := v.detail(link)
		if err != nil {
			return err
		}
		j, ok := pyjamaPosting(data, link, company, r)
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(id, j)
	}
	return nil
}
