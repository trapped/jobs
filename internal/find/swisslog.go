package find

import (
	"encoding/json/v2"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// Swisslog's public search index names each city and country as well as a
// stable country facet. Count just the Swiss rows before following details.
const (
	swisslogIndex   = "https://www.swisslog.com/en-us/api/job/getjobs?searchrootpath=24F53394AB4E44F1A28C930664FDC228"
	swisslogCountry = "566D20CC38E347DCB896F0D8EA6A5F0D|0D9F9F986C73431F85E2468ADAFB52C1"
)

var swisslogURL = regexp.MustCompile(`^https://www\.swisslog\.com/(en-us/careers/openings|de-de/karriere/offene-stellen)/[a-z0-9-]{2,170}-[0-9]{3,8}$`)

type swisslogCard struct {
	ID        string   `json:"item_id"`
	Link      string   `json:"href"`
	Date      string   `json:"date"`
	Title     string   `json:"headline"`
	Locations []string `json:"facetsTop"`
	Tags      []string `json:"facetsBottom"`
	Facets    []string `json:"facets"`
}

func swisslogCards(data []byte) ([]swisslogCard, error) {
	var index struct {
		Items  []swisslogCard `json:"items"`
		Facets []struct {
			Value string `json:"Value"`
			Count int    `json:"Count"`
		} `json:"facets"`
	}
	if json.Unmarshal(data, &index) != nil || len(index.Items) == 0 || len(index.Items) > 2000 {
		return nil, ErrFeed
	}
	count := -1
	for _, f := range index.Facets {
		if f.Value == swisslogCountry {
			if count != -1 || f.Count < 1 || f.Count > 250 {
				return nil, ErrFeed
			}
			count = f.Count
		}
	}
	var rows []swisslogCard
	seen := map[string]bool{}
	for _, x := range index.Items {
		if len(x.Facets) == 0 || len(x.Locations) == 0 {
			return nil, ErrFeed
		}
		swiss := slices.Contains(x.Facets, swisslogCountry)
		for _, loc := range x.Locations {
			if strings.HasSuffix(loc, ", Switzerland") != swiss {
				return nil, ErrFeed
			}
		}
		if !swiss {
			continue
		}
		d, err := time.Parse("January 2, 2006", x.Date)
		if err != nil || len(x.Locations) != 1 || x.Title == "" || !postingUUID.MatchString(x.ID) || !swisslogURL.MatchString(x.Link) || seen[x.ID] || seen[x.Link] {
			return nil, ErrFeed
		}
		x.Date = d.Format(time.DateOnly)
		seen[x.ID], seen[x.Link] = true, true
		rows = append(rows, x)
	}
	if count != len(rows) {
		return nil, ErrFeed
	}
	return rows, nil
}

func (x swisslogCard) listing(data []byte) (core.Listing, bool) {
	page, ok := readPostingMarkup(data, false)
	ld := page.job
	var key struct {
		Value string `json:"value"`
	}
	var link string
	if !ok || page.canonical != x.Link || page.conflictingURL || page.ogURL != "" && page.ogURL != x.Link ||
		len(ld.Link) > 0 && (json.Unmarshal(ld.Link, &link) != nil || link != x.Link) ||
		json.Unmarshal(ld.Identifier, &key) != nil || !strings.EqualFold(key.Value, "{"+x.ID+"}") ||
		ld.Employer.Name != "Swisslog" || ld.Title != x.Title+" - Swisslog" {
		return core.Listing{}, false
	}
	// The markup's datePosted changes when the CMS refreshes. The index
	// retains the actual posting date, even for roles several months old.
	ld.Date, ld.Title = x.Date, x.Title
	j, ok := ld.datedListing(x.Link)
	city := strings.TrimSuffix(x.Locations[0], ", Switzerland")
	if !ok || city == "" || j.Location != city+", Schweiz" && j.Location != city+", CH" && j.Location != x.Locations[0] {
		return core.Listing{}, false
	}
	j.Location = x.Locations[0]
	for _, tag := range x.Tags {
		if tag == "Onsite - Company Location" {
			tag = "onsite"
		}
		if work := status(tag); work != "unknown" && work != "" {
			j.Work = work
		}
	}
	return j, true
}

func (v *visit) swisslogCH(offset int) error {
	data, err := v.get(swisslogIndex)
	if err != nil {
		return err
	}
	jobs, err := swisslogCards(data)
	if err != nil {
		return err
	}
	start, end := v.window(offset, len(jobs))
	for _, card := range jobs[start:end] {
		data, err := v.detail(card.Link)
		if err != nil {
			return err
		}
		j, ok := card.listing(data)
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(card.ID, j)
	}
	return nil
}
