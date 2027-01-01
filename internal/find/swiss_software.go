package find

import (
	"bytes"
	"encoding/json/v2"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// The Gatsby build publishes a static query containing the full descriptions.
// Its hash alone is insufficient evidence of an opening. Compare every slug
// and title with the current English careers page before recording the list.
const infomaniakJobs = "https://www.infomaniak.com/g/page-data/sq/d/3972400263.json"

var infomaniakSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,180}$`)

func infomaniakIndex(data []byte, home string) (map[string]string, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFeed
	}
	refs := map[string]string{}
	canonical := false
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "link" && attr(n, "rel") == "canonical" {
			if canonical || attr(n, "href") != home {
				return nil, ErrFeed
			}
			canonical = true
		}
		if n.Data != "a" {
			continue
		}
		href := attr(n, "href")
		if !strings.Contains(href, "/en/about/career/") || href == "/en/about/career/internships-and-apprenticeships" {
			continue
		}
		u := employerURL("www.infomaniak.com", href)
		if u == nil || u.RawPath != "" {
			return nil, ErrFeed
		}
		slug, ok := strings.CutPrefix(u.String(), home+"/")
		if !ok || !infomaniakSlug.MatchString(slug) || refs[slug] != "" {
			return nil, ErrFeed
		}
		for child := range n.Descendants() {
			if child.Type == html.ElementNode && child.Data == "h3" {
				refs[slug] = nodeText(child)
				break
			}
		}
		if refs[slug] == "" {
			return nil, ErrFeed
		}
	}
	if !canonical || len(refs) == 0 || len(refs) > 250 {
		return nil, ErrFeed
	}
	return refs, nil
}

func (v *visit) infomaniak(offset int) error {
	site := technologySite(v.board.Slug)
	data, err := v.get(site.url)
	if err != nil {
		return err
	}
	refs, err := infomaniakIndex(data, site.url)
	if err != nil {
		return err
	}
	data, err = v.get(infomaniakJobs)
	if err != nil {
		return err
	}
	var feed struct {
		Data struct {
			List struct {
				Jobs []struct {
					ID    int    `json:"alternative_id"`
					Title string `json:"title"`
					Slug  string `json:"slug"`
					Site  string `json:"site"`
					HTML  string `json:"html"`
				} `json:"nodes"`
			} `json:"allApiJobsList"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &feed) != nil || len(feed.Data.List.Jobs) != len(refs) {
		return ErrFeed
	}
	rows := feed.Data.List.Jobs
	seen := map[int]bool{}
	for _, r := range rows {
		if r.ID < 1 || seen[r.ID] || r.Title == "" || refs[r.Slug] != r.Title || r.Site == "" {
			return ErrFeed
		}
		delete(refs, r.Slug)
		seen[r.ID] = true
	}
	start, end := v.window(offset, len(rows))
	for _, r := range rows[start:end] {
		location := r.Site
		if location == "geneva" {
			location = "Geneva, Switzerland"
		}
		v.record(strconv.Itoa(r.ID), core.Listing{Title: r.Title, Company: site.name, URL: site.url + "/" + r.Slug, Location: location, Description: text(r.HTML)})
	}
	return nil
}

// JobCloud embeds its own d.vinci vacancy list. This feed is separate from
// its marketplace of third-party adverts. Use the publication ID and each
// office's explicit country, even when the employer is Swiss.
const jobCloudIndex = "https://mycareer.jobcloud.ch/jobPublication/list.json"

var jobCloudPath = regexp.MustCompile(`^/(de|en|fr|it)/jobs/([1-9][0-9]{0,15})/[a-z0-9-]{1,250}$`)

type jobCloudPost struct {
	ID       int    `json:"id"`
	Language string `json:"language"`
	Title    string `json:"position"`
	URL      string `json:"jobPublicationURL"`
	Start    string `json:"startDate"`
	End      string `json:"endDate"`
	Intro    string `json:"introduction"`
	Tasks    string `json:"tasks"`
	Profile  string `json:"profile"`
	Offer    string `json:"weOffer"`
	Opening  struct {
		Company struct {
			Key  string `json:"internalName"`
			Name string `json:"name"`
		} `json:"company"`
		Locations []struct {
			Name    string `json:"name"`
			Country struct {
				Name string `json:"name"`
			} `json:"country"`
		} `json:"locations"`
	} `json:"jobOpening"`
}

func (r jobCloudPost) listing() (core.Listing, bool) {
	u := employerURL("mycareer.jobcloud.ch", r.URL)
	if u == nil || u.String() != r.URL || u.RawPath != "" || r.Opening.Company.Key != "JOBCLOUD_AG" || r.Opening.Company.Name != "JobCloud AG" || r.Title == "" {
		return core.Listing{}, false
	}
	m := jobCloudPath.FindStringSubmatch(u.Path)
	if m == nil || m[1] != r.Language || m[2] != strconv.Itoa(r.ID) || len(r.Opening.Locations) == 0 || r.Tasks == "" || r.Profile == "" {
		return core.Listing{}, false
	}
	j := core.Listing{URL: r.URL, Title: r.Title, Company: r.Opening.Company.Name, Description: text(strings.Join([]string{r.Intro, r.Tasks, r.Profile, r.Offer}, "<br>"))}
	for _, loc := range r.Opening.Locations {
		if loc.Name == "" || loc.Country.Name == "" {
			return core.Listing{}, false
		}
		j.Location = addArea(j.Location, loc.Name+", "+loc.Country.Name)
	}
	for i, raw := range []string{r.Start, r.End} {
		if raw == "" {
			continue
		}
		t, e := time.Parse("2006-01-02T15:04Z07:00", raw)
		if e != nil {
			t, e = time.Parse(time.RFC3339, raw)
		}
		if e != nil {
			return core.Listing{}, false
		}
		if i == 0 {
			j.Published = t.UTC().Format(time.DateOnly)
		} else {
			j.Expires = t.UTC().Format(time.RFC3339)
		}
	}
	return j, true
}

func (v *visit) jobCloud(offset int) error {
	data, err := v.get(jobCloudIndex)
	if err != nil {
		return err
	}
	var rows []jobCloudPost
	if json.Unmarshal(data, &rows) != nil || len(rows) == 0 || len(rows) > 250 {
		return ErrFeed
	}
	ids := map[int]bool{}
	for _, row := range rows {
		if row.ID < 1 || ids[row.ID] {
			return ErrFeed
		}
		ids[row.ID] = true
	}
	start, end := v.window(offset, len(rows))
	for _, r := range rows[start:end] {
		j, ok := r.listing()
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(strconv.Itoa(r.ID), j)
	}
	return nil
}
