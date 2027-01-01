package find

import (
	"bytes"
	"encoding/json/v2"
	"regexp"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

var sensirionURL = regexp.MustCompile(`^https://jobs\.sensirion\.com/job-vacancies/(?:students|professionals)/[a-z0-9-]{1,180}/([a-f0-9-]{36})$`)

// Only the first ten rows are visible in the initial table. The careers
// page publishes the full list and its unfiltered result count together.
func sensirionLinks(data []byte) ([]jobLink, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFeed
	}
	count := ""
	for n := range root.Descendants() {
		if n.Data == "p" && attr(n, "data-testid") == "results-count" {
			if count != "" {
				return nil, ErrFeed
			}
			count = nodeText(n)
		}
	}
	var rows []struct {
		Title    string `json:"title"`
		URL      string `json:"advertisementUrl"`
		Location struct {
			Label string `json:"label"`
		} `json:"location"`
		Company struct {
			Label string `json:"label"`
		} `json:"company"`
	}
	payload := flightData(data)
	if bytes.Count(payload, []byte(`"jobs":[`)) != 1 || json.Unmarshal(firstArray(payload, "jobs"), &rows) != nil ||
		len(rows) > 1000 || count != strconv.Itoa(len(rows))+" Results" {
		return nil, ErrFeed
	}
	var refs []jobLink
	seen := map[string]bool{}
	for _, r := range rows {
		id := sensirionURL.FindStringSubmatch(r.URL)
		if id == nil || !postingUUID.MatchString(id[1]) || seen[id[1]] || r.Title == "" || r.Location.Label == "" {
			return nil, ErrFeed
		}
		seen[id[1]] = true
		city, ch := strings.CutPrefix(r.Location.Label, "Switzerland, ")
		if !ch {
			continue
		}
		if city == "" || r.Company.Label != "Sensirion" {
			return nil, ErrFeed
		}
		refs = append(refs, jobLink{id: id[1], title: r.Title, url: r.URL, location: city + ", Switzerland"})
	}
	if len(refs) == 0 {
		return nil, ErrFeed
	}
	return refs, nil
}

func sensirionPosting(data []byte, ref jobLink) (core.Listing, bool) {
	j, ok := officialPosting(data, ref.url, false)
	j.Company = strings.Trim(j.Company, " \u200b")
	// The street address puts the country inside the locality as well.
	if !ok || j.Company != "Sensirion AG" || text(j.Title) != ref.title ||
		!(j.Location == ref.location || strings.HasPrefix(j.Location, ref.location+", ") && strings.HasSuffix(j.Location, ", Switzerland")) {
		return core.Listing{}, false
	}
	j.Location, j.Title = ref.location, ref.title
	return j, true
}
