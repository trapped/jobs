package find

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

const ycSite = "https://www.ycombinator.com"

var (
	ycSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,89}$`)
	ycJob  = regexp.MustCompile(`^/companies/([a-z0-9][a-z0-9_-]{0,89})/jobs/[A-Za-z0-9]+-[A-Za-z0-9_-]+$`)
)

// The YC directory includes companies that have stopped hiring. Its
// separate jobs sitemap supplies active board handles, never ad content.
func (c *Client) YCBoards(ctx context.Context) ([]core.Board, error) {
	client := *c.Public
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	data, err := read(ctx, &client, ycSite+"/jobs/sitemap", 12<<20)
	if err != nil {
		return nil, err
	}
	return ycBoards(data)
}

func ycBoards(data []byte) ([]core.Board, error) {
	seen := map[string]bool{}
	var boards []core.Board
	err := sitemap(data, "", func(link string) {
		if path, ok := strings.CutPrefix(link, ycSite); ok {
			if m := ycJob.FindStringSubmatch(path); m != nil && !seen[m[1]] {
				seen[m[1]] = true
				boards = append(boards, core.Board{Provider: "yc", Slug: m[1]})
			}
		}
	})
	if err != nil || len(boards) == 0 || len(boards) > 15000 {
		return nil, ErrFeed
	}
	return boards, nil
}

type ycVacancy struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	Link       string `json:"url"`
	Company    string `json:"companyName"`
	Home       string `json:"companyUrl"`
	Incomplete bool   `json:"isIncomplete"`
	Body       string `json:"description"`
	Place      string `json:"location"`
	Type       string `json:"type"`
	Salary     string `json:"salaryRange"`
	Equity     string `json:"equityRange"`
	Experience string `json:"minExperience"`
	Visa       string `json:"visa"`
}

type ycView struct {
	Props struct {
		Company struct {
			Name    string `json:"name"`
			Slug    string `json:"slug"`
			Website string `json:"website"`
			Status  string `json:"ycdc_status"`
		} `json:"company"`
		Job  ycVacancy   `json:"job"`
		Jobs []ycVacancy `json:"jobPostings"`
	} `json:"props"`
}

func ycPage(raw []byte, slug string) (ycView, error) {
	z := html.NewTokenizer(bytes.NewReader(raw))
	z.SetMaxBuf(4 << 20)
	for {
		t := z.Next()
		if t == html.ErrorToken {
			return ycView{}, ErrFeed
		}
		if t != html.StartTagToken {
			continue
		}
		for _, a := range z.Token().Attr {
			if a.Key == "data-page" {
				var model ycView
				if json.Unmarshal([]byte(a.Val), &model) != nil || model.Props.Company.Slug != slug || model.Props.Company.Name == "" {
					return ycView{}, ErrFeed
				}
				return model, nil
			}
		}
	}
}

func (r ycVacancy) matches(slug, name string) bool {
	path := ycJob.FindStringSubmatch(r.Link)
	return r.ID > 0 && !r.Incomplete && r.Title != "" && path != nil && path[1] == slug &&
		r.Home == "/companies/"+slug && r.Company == name
}

var ycPayRange = regexp.MustCompile(`^([$€£])([1-9][0-9]{0,5}(?:\.[0-9]{1,3})?)K - ([$€£])([1-9][0-9]{0,5}(?:\.[0-9]{1,3})?)K(?: (GBP|EUR|USD|CAD|AUD))?$`)

func ycSalary(pay core.Pay, shown string) core.Pay {
	m := ycPayRange.FindStringSubmatch(shown)
	if m == nil || m[1] != m[3] || pay.Period != "year" {
		return core.Pay{}
	}
	amount := func(s string) int {
		whole, part, _ := strings.Cut(s, ".")
		n, _ := strconv.Atoi(whole + (part + "000")[:3])
		return n
	}
	if pay.Low <= 0 || pay.High < pay.Low || amount(m[2]) != pay.Low || amount(m[4]) != pay.High {
		return core.Pay{}
	}
	code := m[5]
	switch m[1] {
	case "$":
		if code == "" && pay.Currency == "USD" {
			code = "USD"
		}
		if code != "USD" && code != "CAD" && code != "AUD" {
			return core.Pay{}
		}
	case "€":
		if code != "" && code != "EUR" {
			return core.Pay{}
		}
		code = "EUR"
	case "£":
		if code != "" && code != "GBP" {
			return core.Pay{}
		}
		code = "GBP"
	}
	// The displayed range controls currency only when both annual amounts
	// agree exactly. Do not convert pay or extrapolate from a monthly amount.
	pay.Currency = code
	return pay
}

func ycListing(data []byte, slug string, row ycVacancy) (core.Listing, bool) {
	page, err := ycPage(data, slug)
	r := page.Props.Job
	if err != nil || !r.matches(slug, page.Props.Company.Name) || r.ID != row.ID || r.Title != row.Title || r.Link != row.Link || r.Company != row.Company {
		return core.Listing{}, false
	}
	j, ok := officialPosting(data, ycSite+r.Link, false)
	if !ok || core.Fold(j.Company) != core.Fold(r.Company) || core.Fold(j.Title) != core.Fold(r.Title) {
		return core.Listing{}, false
	}
	j.Location = r.Place
	j.Contract = contract(r.Type)
	if strings.Contains(core.Fold(r.Place), "remote") {
		j.Work = "remote"
	}
	// YC's structured data sometimes denominates a pound range in USD.
	// Prefer an unambiguous currency displayed to applicants. Keep the
	// verbatim range even if it cannot be used for annual salary filtering.
	j.Pay = ycSalary(j.Pay, r.Salary)
	var facts []string
	for _, f := range []struct{ name, value string }{{"Pay", r.Salary}, {"Equity", r.Equity}, {"Experience", r.Experience}, {"Work authorization", r.Visa}} {
		if f.value != "" {
			facts = append(facts, f.name+" · "+f.value)
		}
	}
	if len(facts) > 0 {
		j.Description = strings.Join(facts, "\n") + "\n\n" + j.Description
	}
	return j, true
}

func (v *visit) yc(offset int) error {
	slug := v.board.Slug
	data, err := v.get(ycSite + "/companies/" + slug + "/jobs")
	if err != nil {
		return err
	}
	page, err := ycPage(data, slug)
	rows := page.Props.Jobs
	if err != nil || rows == nil || len(rows) > 5000 {
		return ErrFeed
	}
	v.rowCursor = true
	v.batch.Page.Total = len(rows)
	if offset >= len(rows) {
		v.batch.Page.Partial = offset != 0
		return nil
	}
	// The per-host spacing also applies to detail pages. Reserve time
	// for a slow response while keeping the entire visit under its deadline.
	end := min(offset+12, len(rows))
	for _, r := range rows[offset:end] {
		if !r.matches(slug, page.Props.Company.Name) {
			v.batch.Page.Partial = true
			continue
		}
		data, err := v.detail(ycSite + r.Link)
		if err != nil {
			return err
		}
		j, ok := ycListing(data, slug, r)
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(strconv.FormatInt(r.ID, 10), j)
	}
	if end < len(rows) {
		v.batch.NextOffset = end
	}
	return nil
}
