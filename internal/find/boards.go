package find

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"

	"github.com/trapped/jobs/internal/core"
)

type location struct {
	City    string `json:"city"`
	Region  string `json:"region"`
	Country string `json:"country"`
	Hidden  bool   `json:"hidden"`
	Remote  bool   `json:"remote"`
	Hybrid  bool   `json:"hybrid"`
}

func (l location) String() string {
	if l.Hidden {
		return ""
	}
	var parts []string
	for _, p := range []string{l.City, l.Region, l.Country} {
		if len(p) == 2 {
			p = strings.ToUpper(p)
		}
		if p != "" && !slices.Contains(parts, p) {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, ", ")
}

type workable struct {
	Name string `json:"name"`
	Jobs []struct {
		Title       string     `json:"title"`
		ID          string     `json:"shortcode"`
		Contract    string     `json:"employment_type"`
		Published   string     `json:"published_on"`
		Description string     `json:"description"`
		Locations   []location `json:"locations"`
		Remote      bool       `json:"telecommuting"`
	} `json:"jobs"`
}

func addWorkable(data []byte, b core.Board, add func(string, core.Listing)) error {
	var result workable
	if json.Unmarshal(data, &result) != nil || result.Jobs == nil {
		return ErrFeed
	}
	// Workable can publish one row per city for the same shortcode.
	// Combine locations only when all other posting fields agree.
	seen := make(map[string]int, len(result.Jobs))
	jobs := result.Jobs[:0]
	for _, j := range result.Jobs {
		if i, ok := seen[j.ID]; ok {
			prev := &jobs[i]
			if prev.Title != j.Title || prev.Contract != j.Contract || prev.Published != j.Published || prev.Remote != j.Remote || prev.Description != j.Description {
				return ErrFeed
			}
			prev.Locations = append(prev.Locations, j.Locations...)
			continue
		}
		seen[j.ID] = len(jobs)
		jobs = append(jobs, j)
	}
	for _, j := range jobs {
		var places []string
		for _, l := range j.Locations {
			if p := l.String(); p != "" && !slices.Contains(places, p) {
				places = append(places, p)
			}
		}
		work := "unknown"
		if j.Remote {
			work = "remote"
		}
		if !slug.MatchString(j.ID) {
			add("", core.Listing{})
			continue
		}
		add(j.ID, core.Listing{Title: j.Title, Company: result.Name, URL: "https://apply.workable.com/" + b.Slug + "/j/" + j.ID + "/", Published: j.Published, Description: text(j.Description), Location: strings.Join(places, " · "), Contract: contract(j.Contract), Work: work})
	}
	return nil
}

type smartField struct {
	FieldID string `json:"fieldId"`
	Label   string `json:"fieldLabel"`
	ID      string `json:"valueId"`
	Value   string `json:"valueLabel"`
}

// Several businesses use Delivery Hero's single board. The verified
// brand field, never the description or location, identifies the employer.
func smartCompany(tenant, company string, fields []smartField) string {
	if !strings.EqualFold(tenant, "deliveryhero") || company != "Delivery Hero" {
		return company
	}
	var brand string
	for _, f := range fields {
		if f.FieldID != "655ce69d695b8c5663cf1f55" || f.Label != "Brands" {
			continue
		}
		if brand != "" || !strings.EqualFold(f.ID, f.Value) || !slug.MatchString(f.Value) {
			return company
		}
		brand = f.Value
	}
	if brand == "" {
		return company
	}
	return brand + " (" + company + ")"
}

const smartLimit = 100

type smartPage struct {
	Total  *int           `json:"totalFound"`
	Offset int            `json:"offset"`
	Jobs   []smartPosting `json:"content"`
}

type smartPosting struct {
	Active     *bool    `json:"active"`
	Visibility string   `json:"visibility"`
	ID         string   `json:"id"`
	Title      string   `json:"name"`
	Published  string   `json:"releasedDate"`
	Location   location `json:"location"`
	Company    struct {
		Name       string `json:"name"`
		Identifier string `json:"identifier"`
	} `json:"company"`
	Fields     []smartField `json:"customField"`
	Employment struct {
		Label string `json:"label"`
	} `json:"typeOfEmployment"`
}

func (c *Client) smartPage(ctx context.Context, b core.Board, offset int) (jobPage, error) {
	raw := fmt.Sprintf("https://api.smartrecruiters.com/v1/companies/%s/postings?limit=%d&offset=%d", b.Slug, smartLimit, offset)
	data, e := read(ctx, c.Public, raw, 4<<20)
	if e != nil {
		return jobPage{}, e
	}
	var page smartPage
	if json.Unmarshal(data, &page) != nil || page.Jobs == nil || page.Total == nil || page.Offset != offset || len(page.Jobs) > smartLimit {
		return jobPage{}, ErrFeed
	}
	p := jobPage{total: *page.Total}
	for _, j := range page.Jobs {
		if !slug.MatchString(j.ID) || (j.Active != nil && !*j.Active) || (j.Visibility != "" && j.Visibility != "PUBLIC") ||
			(j.Company.Identifier != "" && !strings.EqualFold(j.Company.Identifier, b.Slug)) {
			p.rows = append(p.rows, record{})
			continue
		}
		work := "unknown"
		if j.Location.Hybrid {
			work = "hybrid"
		} else if j.Location.Remote {
			work = "remote"
		}
		p.rows = append(p.rows, record{j.ID, core.Listing{Title: j.Title, Company: smartCompany(b.Slug, j.Company.Name, j.Fields), Location: j.Location.String(), Work: work, Published: j.Published, Contract: contract(j.Employment.Label), URL: "https://jobs.smartrecruiters.com/" + b.Slug + "/" + j.ID}})
	}
	return p, nil
}
