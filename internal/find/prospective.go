package find

import (
	"context"
	"encoding/json/v2"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

var mediumID = regexp.MustCompile(`^[1-9][0-9]{3,11}$`)

// A public medium identifies the recruiting site, including its local
// language variants. The numeric posting ID and URL UUID are different.
var prospectiveHosts = map[string]string{
	"jobs.buhlergroup.com": "1008005",
	"jobs.helvetia.com":    "1002532",
	"jobs.helsana.ch":      "1002787",
	"career.ti8m.com":      "1004220",
	"karriere.nzz.ch":      "1001861",
	"jobs.raiffeisen.ch":   "1950",
	"jobs.finnova.com":     "1006093",
	"jobs.swisslife.ch":    "1005584",
	"jobs.concordia.ch":    "1000725",
	"jobs.sanitas.com":     "1002048",
}

type prospectiveFeed struct {
	Medium string `json:"medium_id"`
	Offset *int   `json:"offset"`
	Total  *int   `json:"total"`
	Jobs   []struct {
		ID     string `json:"id"`
		Title  string `json:"title"`
		Start  string `json:"start_date"`
		End    string `json:"end_date"`
		Fields struct {
			City            string `json:"sza_workplace.city"`
			Country         string `json:"sza_workplace.country"`
			LocationCity    string `json:"sza_location.city"`
			LocationCountry string `json:"sza_location.country"`
			Intro           string `json:"sza_introduction"`
			Tasks           string `json:"sza_tasks"`
			Requirements    string `json:"sza_requirements"`
		} `json:"szas"`
		Links struct {
			URL string `json:"directlink"`
		} `json:"links"`
		Attributes map[string][]string `json:"attributes"`
	} `json:"jobs"`
}

func (c *Client) prospectivePage(ctx context.Context, b core.Board, offset int) (jobPage, error) {
	raw := "https://ohws.prospective.ch/public/v1/medium/" + b.Slug + "/jobs?lang=en&offset=" + strconv.Itoa(offset) + "&limit=100"
	data, e := read(ctx, c.Public, raw, 8<<20)
	if e != nil {
		return jobPage{}, e
	}
	var d prospectiveFeed
	if json.Unmarshal(data, &d) != nil || d.Medium != b.Slug || d.Offset == nil || *d.Offset != offset || d.Total == nil || d.Jobs == nil || len(d.Jobs) > 100 {
		return jobPage{}, ErrFeed
	}
	p := jobPage{total: *d.Total}
	var origin string
	for host, id := range prospectiveHosts {
		if id == b.Slug {
			origin = host
			break
		}
	}
	for _, r := range d.Jobs {
		if !slug.MatchString(r.ID) || origin != "" && employerURL(origin, r.Links.URL) == nil {
			p.rows = append(p.rows, record{})
			continue
		}
		if postingEnded(r.End, time.Now()) {
			p.expired++
			continue
		}
		f := r.Fields
		// Some sites only expose the structured location, others
		// provide a more specific office together with a country.
		if f.City == "" {
			f.City = f.LocationCity
		}
		if f.Country == "" && f.City == f.LocationCity {
			f.Country = f.LocationCountry
		}
		// NZZ's workplace address can carry a different country's
		// default. Trust its city and country filters when the city
		// agrees with the workplace, including for non-Swiss offices.
		if cities, countries := r.Attributes["40"], r.Attributes["50"]; b.Slug == "1001861" &&
			len(cities) == 1 && cities[0] == f.City && f.City != "" && len(countries) == 1 && countries[0] != "" {
			f.Country = countries[0]
		}
		j := core.Listing{Title: r.Title, URL: r.Links.URL, Location: strings.Trim(f.City+", "+f.Country, ", "), Published: r.Start, Description: text(strings.Join([]string{f.Intro, f.Tasks, f.Requirements}, "<br>"))}
		// The attribute keys are specific to this published medium.
		if b.Slug == "1008005" {
			j.Areas = strings.Join(r.Attributes["20"], " · ")
			j.Work = status(strings.Join(r.Attributes["60"], " "))
		}
		p.rows = append(p.rows, record{r.ID, j})
	}
	return p, nil
}
