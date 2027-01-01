package find

import (
	"bytes"
	"cmp"
	"encoding/json/v2"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// Keka's legacy career portal lists the active jobs directly. Embedded
// boards bind the public feed to the ID in the employer's hosted page.
var (
	kekaPortal = regexp.MustCompile(`fetch\('(/ats/documents/([a-f0-9-]{36})/careerportal/[a-f0-9]{32}\.html)'\)`)
	kekaLegacy = regexp.MustCompile(`<script[^>]+src=["']https://cdn\.keka\.com/careers/v/[0-9]+/scripts/app/app\.min\.js["']`)
)

func (v *visit) kekaIndex(site string) (string, error) {
	page, err := v.get(site)
	if err != nil {
		return "", err
	}
	matches := kekaPortal.FindAllSubmatch(page, 2)
	if len(matches) == 0 && kekaLegacy.Match(page) {
		return site + "api/jobs/default/active", nil
	}
	if len(matches) != 1 || !postingUUID.Match(matches[0][2]) {
		return "", ErrFeed
	}
	id := string(matches[0][2])
	page, err = v.get(strings.TrimSuffix(site, "/careers/") + string(matches[0][1]))
	if err != nil {
		return "", err
	}
	if !bytes.Contains(page, []byte(site+"api/embedjobs/js/"+id)) {
		return "", ErrFeed
	}
	return site + "api/embedjobs/default/active/" + id, nil
}

type kekaRole struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Body   string `json:"description"`
	Date   string `json:"publishedOn"`
	Pay    string `json:"salaryRangeFormat"`
	Places []struct {
		Name    string `json:"name"`
		City    string `json:"city"`
		State   string `json:"state"`
		Country string `json:"countryName"`
		Code    string `json:"countryCode"`
	} `json:"jobLocations"`
}

func (v *visit) keka() error {
	site := BoardURL(v.board)
	index, err := v.kekaIndex(site)
	if err != nil {
		return err
	}
	raw, err := v.get(site + "api/organization/default/careerportalinfo")
	if err != nil {
		return err
	}
	var org struct {
		Name   string `json:"name"`
		Domain string `json:"careersPortalDomain"`
	}
	if json.Unmarshal(raw, &org) != nil || strings.TrimSpace(org.Name) == "" || org.Domain != v.board.Slug+".keka.com" {
		return ErrFeed
	}
	raw, err = v.get(index)
	if err != nil {
		return err
	}
	var roles []kekaRole
	if json.Unmarshal(raw, &roles) != nil || roles == nil || len(roles) > 5000 {
		return ErrFeed
	}
	v.batch.Page.Total = len(roles)
	for _, r := range roles {
		posted, err := time.Parse(time.RFC3339, r.Date)
		if r.ID < 1 || err != nil {
			v.batch.Page.Partial = true
			continue
		}
		id := strconv.FormatInt(r.ID, 10)
		j := core.Listing{URL: site + "jobdetails/" + id, Company: org.Name, Title: r.Title, Description: text(r.Body), Published: posted.UTC().Format(time.DateOnly)}
		for _, p := range r.Places {
			area := location{City: cmp.Or(p.City, p.Name), Region: p.State, Country: cmp.Or(p.Country, p.Code)}
			j.Location = addArea(j.Location, area.String())
			if status(p.Name) == "remote" && len(r.Places) == 1 {
				j.Work = "remote"
			}
		}
		if r.Pay != "" && len(j.Description) >= 30 {
			// The board does not always publish the pay period.
			j.Description = "Pay · " + r.Pay + "\n\n" + j.Description
		}
		j.Areas = j.Location
		v.record(id, j)
	}
	return nil
}
