package find

import (
	"encoding/json/v2"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
)

const (
	mapTilerJobs  = "https://www.maptiler.com/api/jobs/"
	mapTilerBoard = "https://maptiler.peopleforce.io/careers"
)

// The employer's data contains descriptions and application URLs. Require
// the corresponding public job page in its PeopleForce index. Never read or
// save the application form. Remote roles have no implicit Swiss workplace.
func (v *visit) mapTiler(offset int) error {
	data, err := v.get(mapTilerJobs)
	if err != nil {
		return err
	}
	var feed struct {
		Rows []struct {
			ID          int    `json:"id"`
			Title       string `json:"title"`
			Description string `json:"description"`
			Location    string `json:"location"`
			Type        string `json:"employment_type"`
			Link        string `json:"apply_url"`
		} `json:"data"`
		Meta struct {
			Page  int `json:"page"`
			Pages int `json:"total_pages"`
			Count int `json:"total_count"`
		} `json:"metadata"`
	}
	if json.Unmarshal(data, &feed) != nil || feed.Meta.Page != 1 || feed.Meta.Pages != 1 || feed.Meta.Count != len(feed.Rows) || len(feed.Rows) == 0 || len(feed.Rows) > 250 {
		return ErrFeed
	}
	data, err = v.get(mapTilerBoard)
	if err != nil {
		return err
	}
	var cards []struct {
		ID    int    `json:"id"`
		Title string `json:"title"`
		Link  string `json:"vacancy_url"`
	}
	if json.Unmarshal(data, &cards) != nil || len(cards) != len(feed.Rows) {
		return ErrFeed
	}
	titles := map[string]string{}
	for _, card := range cards {
		link, _, _ := strings.Cut(card.Link, "?")
		key, ok := strings.CutPrefix(link, mapTilerBoard+"/v/")
		if !ok || !companyRole.MatchString(key) || !strings.HasPrefix(key, strconv.Itoa(card.ID)+"-") || titles[link] != "" || card.Title == "" {
			return ErrFeed
		}
		titles[link] = card.Title
	}
	start, end := v.window(offset, len(feed.Rows))
	seen := map[int]bool{}
	for i, r := range feed.Rows {
		id := strconv.Itoa(r.ID)
		link, ok := strings.CutSuffix(r.Link, "/a/new")
		if !ok || r.ID <= 0 || seen[r.ID] || !strings.HasPrefix(link, mapTilerBoard+"/v/"+id+"-") || r.Title == "" || titles[link] != r.Title {
			return ErrFeed
		}
		seen[r.ID] = true
		if i < start || i >= end {
			continue
		}
		j := core.Listing{URL: link, Company: "MapTiler", Title: r.Title, Location: r.Location, Description: text(r.Description), Contract: contract(r.Type)}
		if r.Location == "Home Office" {
			j.Work = "remote"
			for line := range strings.SplitSeq(j.Description, "\n") {
				if line == "Description" {
					break
				}
				if line == "Remote in Europe" {
					j.Location = line
				}
			}
		}
		v.record(id, j)
	}
	return nil
}
