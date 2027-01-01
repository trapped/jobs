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

// The global jobs page silently ignores country query parameters. The
// dedicated Swiss route has its own page count, cards and full postings.
const epamSwitzerland = "https://careers.epam.com/en/jobs/switzerland"

var epamVacancy = regexp.MustCompile(`^/en/vacancy/[a-z0-9-]{1,250}-(blt[a-z0-9]{16})_en$`)

type epamCountry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type epamJob struct {
	ID      string `json:"uid"`
	Tenant  string `json:"tenant"`
	Name    string `json:"name"`
	Hiring  string `json:"hiring_type"`
	Text    string `json:"text"`
	Work    string `json:"vacancy_type"`
	Date    string `json:"created_at"`
	Hidden  *bool  `json:"is_hidden"`
	Expired *bool  `json:"is_expired"`
	SEO     struct {
		URL string `json:"url"`
	} `json:"seo"`
	Countries []epamCountry `json:"country"`
	Cities    []struct {
		Name    string      `json:"name"`
		Country epamCountry `json:"country"`
	} `json:"city"`
}

func (r epamJob) listing() (core.Listing, bool) {
	m := epamVacancy.FindStringSubmatch(r.SEO.URL)
	if m == nil || m[1] != r.ID || r.Tenant != "epamgdo" || r.Name == "" || r.Hiring != "vacancy" ||
		r.Hidden == nil || *r.Hidden || r.Expired == nil || *r.Expired || len(r.Text) < 100 || datePart(r.Date) == "" {
		return core.Listing{}, false
	}
	j := core.Listing{URL: "https://careers.epam.com" + r.SEO.URL, Company: "EPAM Systems", Title: r.Name, Description: r.Text, Published: datePart(r.Date), Work: status(r.Work)}
	countries := map[string]string{}
	swiss := false
	for _, c := range r.Countries {
		if c.Name == "" || c.ID == "" || countries[c.ID] != "" {
			return core.Listing{}, false
		}
		countries[c.ID] = c.Name
		j.Areas = addArea(j.Areas, c.Name)
		if c.Name == "Switzerland" && c.ID == "4000741400009107797" {
			swiss = true
		}
	}
	for _, c := range r.Cities {
		if c.Name == "" || c.Country.Name == "" || countries[c.Country.ID] != c.Country.Name {
			return core.Listing{}, false
		}
		j.Location = addArea(j.Location, c.Name+", "+c.Country.Name)
	}
	if j.Location == "" {
		j.Location = j.Areas
	}
	return j, swiss
}

func epamPage(data []byte, link string) (int, []epamJob, error) {
	var board struct {
		Props struct {
			Page struct {
				Canonical string `json:"canonicalPath"`
				Jobs      struct {
					Total int       `json:"total"`
					Rows  []epamJob `json:"jobs"`
				} `json:"jobs"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if json.Unmarshal(scriptID(data, "__NEXT_DATA__"), &board) != nil || board.Props.Page.Canonical != link {
		return 0, nil, ErrFeed
	}
	jobs := board.Props.Page.Jobs
	if jobs.Total < 1 || jobs.Total > 200 || len(jobs.Rows) == 0 || len(jobs.Rows) > 10 {
		return 0, nil, ErrFeed
	}
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return 0, nil, ErrFeed
	}
	cards := map[string]string{}
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" {
			continue
		}
		path := attr(n, "href")
		if strings.HasPrefix(path, "/en/vacancy/") {
			if _, exists := cards[path]; exists {
				return 0, nil, ErrFeed
			}
			cards[path] = nodeText(n)
		}
	}
	if len(cards) != len(jobs.Rows) {
		return 0, nil, ErrFeed
	}
	for _, r := range jobs.Rows {
		if r.Name == "" || cards[r.SEO.URL] != r.Name {
			return 0, nil, ErrFeed
		}
		delete(cards, r.SEO.URL)
	}
	return jobs.Total, jobs.Rows, nil
}

func (v *visit) epamCH() error {
	seen := map[string]bool{}
	for page := 1; page <= 20; page++ {
		link := epamSwitzerland
		if page > 1 {
			link += "/page/" + strconv.Itoa(page)
		}
		data, err := v.get(link)
		if err != nil {
			return err
		}
		total, rows, err := epamPage(data, link)
		if err != nil || page > 1 && total != v.batch.Page.Total || len(rows) != min(10, total-len(seen)) {
			return ErrFeed
		}
		v.batch.Page.Total = total
		for _, r := range rows {
			j, ok := r.listing()
			if !ok || seen[r.ID] {
				return ErrFeed
			}
			seen[r.ID] = true
			v.record(r.ID, j)
		}
		if len(seen) == total {
			return nil
		}
	}
	return ErrFeed
}
