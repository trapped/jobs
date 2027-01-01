package find

import (
	"encoding/json/v2"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// The Abacus widget returns all translations in one public response.
// The tenant, company and publication link must all agree. Only the
// publication ID changes between translations of the same job.
type abacusPortal struct{ id, company, host string }

var abacusPortals = map[string]abacusPortal{
	"abacus":    {"5c949f80-7444-4b46-953f-bca079885de6", "Abacus Research AG", "join.abacus.ch"},
	"deepcloud": {"f627fd95-f606-426b-a1c6-f8bf3383374a", "DeepCloud AG", "careers.deepcloud.swiss"},
}

func (p abacusPortal) prefix() string { return "/job-advertisement/" + p.id + "/" }

type abacusPost struct {
	Portal      string `json:"AbacusJobPortalId"`
	ID          string `json:"JobId"`
	Publication string `json:"PublicationId"`
	Language    string `json:"PublicationLanguage"`
	URL         string `json:"PublicationUrlAbacusJobPortal"`
	Company     string `json:"CompanyName"`
	Title       string `json:"JobTitle"`
	City        string `json:"PlaceOfWorkCity"`
	Country     string `json:"PlaceOfWorkCountry"`
	Start       string `json:"PublicationStartDate"`
	End         string `json:"PublicationEndDate"`
	Intro       string `json:"Introduction"`
	Tasks       string `json:"Tasks"`
	Profile     string `json:"Requirements"`
	Benefits    string `json:"Benefits"`
}

func (r abacusPost) valid(p abacusPortal) bool {
	if r.Portal != p.id || strings.TrimSpace(r.Company) != p.company || !postingUUID.MatchString(r.ID) || !postingUUID.MatchString(r.Publication) ||
		strings.TrimSuffix(r.URL, "?jp=ABACUS") != "https://"+p.host+p.prefix()+r.Publication || r.Language == "" || r.Title == "" || r.City == "" || r.Country == "" || r.Tasks == "" || r.Profile == "" {
		return false
	}
	if _, err := time.Parse(time.DateOnly, r.Start); err != nil {
		return false
	}
	if r.End != "" {
		if _, err := time.Parse(time.DateOnly, r.End); err != nil || r.End < r.Start {
			return false
		}
	}
	return true
}

func (v *visit) abacus(offset int) error {
	portal := abacusPortals[v.board.Slug]
	data, err := v.get("https://api.jobportal.abaservices.ch/api/publication/publications?job-portal-id=" + portal.id)
	if err != nil {
		return err
	}
	var feed []abacusPost
	if json.Unmarshal(data, &feed) != nil || len(feed) == 0 || len(feed) > 500 {
		return ErrFeed
	}
	seen := map[string]bool{}
	byJob := map[string]abacusPost{}
	var ids []string
	today := time.Now().UTC()
	for _, r := range feed {
		if !r.valid(portal) || seen[r.Publication] || seen[r.ID+":"+r.Language] {
			return ErrFeed
		}
		seen[r.Publication], seen[r.ID+":"+r.Language] = true, true
		if postingEnded(r.End, today) || r.Start > today.Format(time.DateOnly) {
			continue
		}
		prev, ok := byJob[r.ID]
		if !ok {
			ids = append(ids, r.ID)
		} else if r.City != prev.City || r.Country != prev.Country {
			return ErrFeed
		}
		if !ok || r.Language == "en" {
			byJob[r.ID] = r
		}
	}
	if len(ids) == 0 {
		return ErrFeed
	}
	start, end := v.window(offset, len(ids))
	for _, id := range ids[start:end] {
		r := byJob[id]
		v.record(id, core.Listing{URL: r.URL, Title: strings.TrimSpace(r.Title), Company: portal.company,
			Location: r.City + ", " + r.Country, Published: r.Start, Expires: r.End, Description: text(strings.Join([]string{r.Intro, r.Tasks, r.Profile, r.Benefits}, "<br>"))})
	}
	return nil
}
