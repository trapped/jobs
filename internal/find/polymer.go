package find

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// Only the documented public inventory and job endpoints at
// https://developer.polymer.co/ are used. A company can publish the same
// board on its own domain. Do not fetch a URL supplied in a job response.
const polymerBase = "https://api.polymer.co/v1/hire/organizations/"

var polymerHosts = map[string]string{
	"goji-labs":   "careers.gojilabs.com",
	"magnendo":    "jobs.magnendo.com",
	"violet-labs": "jobs.violetlabs.com",
	"valar-labs":  "jobs.valarlabs.com",
	"loopscale":   "careers.loopscale.com",
	"ownhome":     "jobs.ownhome.com",
}

var (
	polymerSalary = regexp.MustCompile(`^([1-9][0-9]{0,5}(?:\.[0-9]{1,3})?)K - ([1-9][0-9]{0,5}(?:\.[0-9]{1,3})?)K ([A-Z]{3}) a year$`)
	polymerHash   = regexp.MustCompile(`^[a-zA-Z0-9]{12}$`)
	polymerSlug   = regexp.MustCompile(`(?m)^[ \t]*window\.CAREERS_PAGE_SLUG = "([a-z0-9-]+)";[ \t]*$`)
)

func polymerPay(s string) core.Pay {
	m := polymerSalary.FindStringSubmatch(s)
	if m == nil {
		return core.Pay{}
	}
	amount := func(s string) float64 {
		whole, part, _ := strings.Cut(s, ".")
		value, _ := strconv.Atoi(whole + (part + "000")[:3])
		return float64(value)
	}
	return band(amount(m[1]), amount(m[2]), m[3], "year")
}

type polymerIdentity struct {
	ID        int64  `json:"id"`
	JobID     int64  `json:"job_id"`
	Key       string `json:"hash_id"`
	Name      string `json:"organization_name"`
	Title     string `json:"title"`
	Link      string `json:"job_post_url"`
	Published string `json:"published_at"`
}

type polymerRow struct {
	polymerIdentity
	Salary string `json:"salary_pretty"`
}

type polymerIndex struct {
	Items []polymerRow `json:"items"`
	Meta  struct {
		Count *int   `json:"count"`
		Pages int    `json:"total"`
		Page  int    `json:"page"`
		First *bool  `json:"is_first"`
		Last  *bool  `json:"is_last"`
		Next  *int   `json:"next_page"`
		Name  string `json:"organization_name"`
	} `json:"meta"`
}

func (v *visit) polymerRows() ([]polymerRow, error) {
	base := polymerBase + v.board.Slug + "/jobs"
	var all []polymerRow
	var first polymerIndex
	for page := 1; page <= 10; page++ {
		target := base
		if page > 1 {
			target += "?page=" + strconv.Itoa(page)
		}
		data, err := v.get(target)
		if err != nil {
			return nil, err
		}
		var index polymerIndex
		if json.Unmarshal(data, &index) != nil || index.Items == nil {
			return nil, ErrFeed
		}
		m := index.Meta
		if m.Count == nil || *m.Count < 0 || *m.Count > 5000 || m.First == nil || m.Last == nil || *m.First != (page == 1) || m.Page != page || m.Pages < 1 || m.Pages > 10 || *m.Last != (page == m.Pages) || strings.TrimSpace(m.Name) == "" {
			return nil, ErrFeed
		}
		if page == 1 {
			first = index
		}
		if m.Name != first.Meta.Name || m.Pages != first.Meta.Pages || *m.Count != *first.Meta.Count || len(all)+len(index.Items) > *m.Count {
			return nil, ErrFeed
		}
		for i := range index.Items {
			r := &index.Items[i]
			// The index HTML-escapes titles. The detail uses plain text.
			r.Title = html.UnescapeString(r.Title)
			id := strconv.FormatInt(r.ID, 10)
			if r.ID < 1 || r.ID != r.JobID || !polymerHash.MatchString(r.Key) || r.Title == "" || r.Name != m.Name || r.Link != BoardURL(v.board)+"/"+id {
				return nil, ErrFeed
			}
		}
		all = append(all, index.Items...)
		if *m.Last {
			if len(all) != *m.Count || m.Next != nil {
				return nil, ErrFeed
			}
			return all, nil
		}
		if len(index.Items) == 0 || m.Next == nil || *m.Next != page+1 {
			return nil, ErrFeed
		}
	}
	return nil, ErrFeed
}

func polymerJob(raw []byte, row polymerRow) (core.Listing, bool) {
	var r struct {
		polymerIdentity
		Description string         `json:"description"`
		Archived    jsontext.Value `json:"archived_at"`
		Closed      jsontext.Value `json:"closed_at"`
		Site        string         `json:"job_application_description_url"`
		Country     string         `json:"country"`
		Place       string         `json:"display_location"`
		Kind        string         `json:"kind_pretty"`
		Work        string         `json:"remoteness_pretty"`
		Required    bool           `json:"remote_restriction_country_residency_is_required"`
		Eligible    []string       `json:"remote_restriction_country_list"`
	}
	if json.Unmarshal(raw, &r) != nil || r.polymerIdentity != row.polymerIdentity || r.Site != r.Link || string(r.Archived) != "null" || len(r.Closed) > 0 && string(r.Closed) != "null" {
		return core.Listing{}, false
	}
	published, err := time.Parse(time.RFC3339, r.Published)
	body := text(r.Description)
	if err != nil || len(body) < 30 {
		return core.Listing{}, false
	}
	j := core.Listing{URL: r.Link, Company: r.Name, Title: r.Title, Contract: contract(r.Kind), Work: status(r.Work), Description: body, Published: published.UTC().Format(time.DateOnly)}
	if r.Work == "No remote" {
		j.Work = "onsite"
	}
	if r.Required && len(r.Eligible) > 0 {
		for _, c := range r.Eligible {
			j.Location = addArea(j.Location, c)
		}
	} else {
		j.Location = addArea("", r.Place)
		if r.Country != r.Place {
			j.Location = addArea(j.Location, r.Country)
		}
	}
	if row.Salary != "" {
		j.Pay = polymerPay(row.Salary)
		j.Description = "Pay · " + row.Salary + "\n\n" + body
	}
	return j, true
}

func (v *visit) polymer(offset int) error {
	rows, err := v.polymerRows()
	if err != nil {
		return err
	}
	start, end := v.window(offset, len(rows))
	for _, r := range rows[start:end] {
		id := strconv.FormatInt(r.ID, 10)
		data, err := v.detail(polymerBase + v.board.Slug + "/jobs/" + id)
		if err != nil {
			return err
		}
		j, ok := polymerJob(data, r)
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(id, j)
	}
	return nil
}
