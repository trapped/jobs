package find

import (
	"encoding/json/v2"
	"fmt"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// iCIMS Career Sites (Jibe) publish complete postings on branded origins.
// The classic iCIMS portal is a separate system. An application URL only
// corroborates a requisition and is never fetched, stored or shown.
type icimsSite struct {
	name, domain, path, client, organization string
}

var icimsSites = map[string]icimsSite{
	"careers.amd.com":      {"AMD", "amd.com", "/careers-home/jobs", "amd", "Advanced Micro Devices, Inc"},
	"www.github.careers":   {"GitHub", "github.com", "/careers-home/jobs", "githubinc", "GitHub, Inc."},
	"jobs.booking.com":     {"Booking.com", "booking.com", "/booking/jobs", "workingatbooking", "Booking.com"},
	"careers.docusign.com": {"DocuSign", "docusign.com", "/careers-home/jobs", "docusign", "DocuSign, Inc."},
	"careers.garmin.com":   {"Garmin", "garmin.com", "/jobs", "garmin", "Garmin International, Inc."},
	"careers.sig.com":      {"Susquehanna", "sig.com", "/jobs", "sig", "Susquehanna International Group, LLP"},
	"careers.paychex.com":  {"Paychex", "paychex.com", "/careers/jobs", "paychex", "Paychex"},
	"jobs.statefarm.com":   {"State Farm", "statefarm.com", "/main/jobs", "statefarm", "State Farm"},
}

func (site icimsSite) match(path string) bool {
	path = strings.TrimSuffix(path, "/")
	if path == site.path {
		return true
	}
	id, ok := strings.CutPrefix(path, site.path+"/")
	return ok && postingNumber.MatchString(id)
}

type icimsJob struct {
	ID          string `json:"req_id"`
	Slug        string `json:"slug"`
	ATS         string `json:"ats_code"`
	Client      string `json:"client_code"`
	Company     string `json:"hiring_organization"`
	Apply       string `json:"apply_url"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Published   string `json:"posted_date"`
	Expires     string `json:"posting_expiry_date"`
	Location    string `json:"full_location"`
	Country     string `json:"country"`
	Multiple    bool   `json:"multipleLocations"`
	Type        string `json:"employment_type"`
	Searchable  *bool  `json:"searchable"`
	Open        *bool  `json:"applyable"`
	Internal    *bool  `json:"internal"`
}

func icimsTime(s string) (time.Time, error) {
	t, e := time.Parse("2006-01-02T15:04:05-0700", s)
	if e != nil {
		return time.Parse(time.RFC3339, s)
	}
	return t, e
}

func (site icimsSite) published(r icimsJob, base string, now time.Time) (core.Listing, bool) {
	if r.ATS != "icims" || r.Client != "" && r.Client != site.client || !postingNumber.MatchString(r.ID) || r.ID != r.Slug || r.Searchable == nil || r.Open == nil || r.Internal == nil || *r.Internal || !*r.Searchable || !*r.Open {
		return core.Listing{}, false
	}
	if name := flatten(r.Company); name != flatten(site.organization) && name != flatten(site.name) {
		return core.Listing{}, false
	}
	u, ok := parseBoardURL(r.Apply)
	if !ok || u.Path != "/jobs/"+r.ID+"/login" {
		return core.Listing{}, false
	}
	tenant, ok := strings.CutSuffix(u.Host, ".icims.com")
	if !ok || !providerTenant.MatchString(tenant) || !strings.HasSuffix(tenant, "-"+site.client) {
		return core.Listing{}, false
	}
	posted, e := icimsTime(r.Published)
	if e != nil || posted.After(now) {
		return core.Listing{}, false
	}
	var until string
	if r.Expires != "" {
		expiry, e := icimsTime(r.Expires)
		if e != nil || !expiry.After(posted) {
			return core.Listing{}, false
		}
		if !expiry.After(now) {
			return core.Listing{}, true
		}
		until = expiry.UTC().Format(time.DateOnly)
	}
	loc, description := strings.TrimSpace(r.Location), text(r.Description)
	if loc == "" || strings.TrimSpace(r.Title) == "" || len(description) < 30 {
		return core.Listing{}, false
	}
	// A primary country on a multi-location posting is not evidence that
	// every listed city is in that country. ANY is not a remote work flag.
	if !r.Multiple && r.Country != "" && !strings.HasSuffix(core.Fold("location "+loc), " "+core.Fold(r.Country)) {
		loc = addArea(loc, r.Country)
	}
	return core.Listing{
		Company: site.name, URL: base + "/" + r.ID, Title: r.Title, Location: loc,
		Published: posted.UTC().Format(time.DateOnly), Expires: until,
		Description: description, Contract: contract(r.Type), Work: workFromLocation(loc),
	}, true
}

const icimsPageSize = 100

func (v *visit) icims(offset int) error {
	site, ok := icimsSites[v.board.Slug]
	if !ok || offset < 0 || offset%icimsPageSize != 0 || offset >= 100000 {
		return ErrFeed
	}
	// One list request per visit. Its continuation is scheduled minutes
	// later. Sorting by requisition avoids shifts as new jobs are posted.
	target := fmt.Sprintf("https://%s/api/jobs?limit=%d&page=%d&sortBy=req_id", v.board.Slug, icimsPageSize, offset/icimsPageSize+1)
	data, err := read(v.ctx, &v.client, target, 12<<20)
	if err != nil {
		return err
	}
	var page struct {
		Total *int `json:"totalCount"`
		Count *int `json:"count"`
		Rows  []struct {
			Job icimsJob `json:"data"`
		} `json:"jobs"`
	}
	if json.Unmarshal(data, &page) != nil || page.Total == nil || *page.Total < 0 || *page.Total > 100000 || page.Rows == nil || len(page.Rows) > icimsPageSize || page.Count != nil && *page.Count != *page.Total && *page.Count != len(page.Rows) {
		return ErrFeed
	}
	total := *page.Total
	if len(page.Rows) == 0 {
		if page.Count != nil && total <= offset {
			// A shrinking inventory can remove the last page between
			// visits. Discard its cursor without inferring any closures.
			p := v.batch.Page
			p.Total, p.RowOffset, p.Partial = total, offset, offset > 0
			return nil
		}
		return ErrFeed
	}
	if total == 0 {
		return ErrFeed
	}
	p := v.batch.Page
	p.Total, p.RowOffset = total, offset
	next := offset + len(page.Rows)
	if next > total || next < total && len(page.Rows) != icimsPageSize {
		p.Partial = true
	}
	seen := make(map[string]bool, len(page.Rows))
	base := BoardURL(v.board)
	now := time.Now()
	for _, row := range page.Rows {
		id := row.Job.ID
		j, valid := site.published(row.Job, base, now)
		if !valid || seen[id] {
			p.Partial = true
			continue
		}
		seen[id] = true
		if j.URL == "" {
			v.batch.Withdrawn = append(v.batch.Withdrawn, id)
		}
		v.record(id, j)
	}
	if next < total && len(page.Rows) == icimsPageSize && len(seen) > 0 {
		v.batch.NextOffset = next
	}
	return nil
}
