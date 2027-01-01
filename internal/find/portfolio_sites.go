package find

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Public job data is present on the board itself. Rappi's application links
// point to login, so confirm vacancy IDs against the English job sitemap.
type rappiJob struct {
	Code      string `json:"jobId"`
	ID        string `json:"vacancyId"`
	Private   *bool  `json:"isConfidential"`
	Status    string `json:"status"`
	Title     string `json:"title"`
	Locations []struct {
		Country string   `json:"country"`
		Cities  []string `json:"cities"`
	} `json:"locations"`
	Description  string   `json:"description"`
	Challenge    string   `json:"challenge"`
	Mission      string   `json:"mission"`
	Duties       []string `json:"responsibilities"`
	Skills       []string `json:"requirements"`
	Technical    []string `json:"hardSkills"`
	Expectations string   `json:"whatWeExpect"`
}

func (v *visit) rappi(offset int) error {
	if offset != 0 {
		return ErrFeed
	}
	board := BoardURL(v.board)
	data, err := v.get(board)
	if err != nil {
		return err
	}
	var rows []rappiJob
	if json.Unmarshal(firstArray(flightData(data), "jobs"), &rows) != nil || len(rows) == 0 || len(rows) > 5000 {
		return ErrFeed
	}
	data, err = v.get("https://careers.rappi.com/sitemap.xml")
	if err != nil {
		return err
	}
	public := map[string]bool{}
	if sitemap(data, "jobs", func(link string) {
		if id, ok := strings.CutPrefix(link, board+"/"); ok && postingUUID.MatchString(id) {
			public[id] = true
		}
	}) != nil || len(public) == 0 {
		return ErrFeed
	}

	v.batch.Page.Total = len(public)
	for _, row := range rows {
		if !public[row.ID] || row.Code == "" || row.Status != "open" || row.Private == nil || *row.Private || len(row.Duties)+len(row.Skills) == 0 {
			v.batch.Page.Partial = true
			continue
		}
		delete(public, row.ID)
		var places string
		for _, l := range row.Locations {
			place := location{City: strings.Join(l.Cities, ", "), Country: l.Country}
			places = addArea(places, place.String())
		}
		desc := strings.Join([]string{row.Description, row.Challenge, row.Mission, strings.Join(row.Duties, "\n"), strings.Join(row.Skills, "\n"), strings.Join(row.Technical, "\n"), row.Expectations}, "\n\n")
		v.record(row.ID, core.Listing{Title: row.Title, Company: "Rappi", URL: board + "/" + row.ID, Location: places, Description: desc})
	}
	if len(public) > 0 {
		v.batch.Page.Partial = true
	}
	return nil
}

var netrisPath = regexp.MustCompile(`^/jobs/[a-z0-9][a-z0-9-]{0,180}/$`)

// The Netris public board renders individual job cards and a dedicated
// single-jobs template. Read only the role copy alongside the matching
// heading, excluding the application form and general company content.
func netrisLinks(data []byte) ([]jobLink, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFeed
	}
	var refs []jobLink
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || !class(n, "job-card") {
			continue
		}
		var ref jobLink
		if n.Parent.Data != "li" || !class(n.Parent, "type-jobs") || !class(n.Parent, "status-publish") {
			return nil, ErrFeed
		}
		for _, token := range strings.Fields(attr(n.Parent, "class")) {
			if match := netrisPostID.FindStringSubmatch(token); match != nil && strings.HasPrefix(token, "post-") {
				ref.id = match[1]
			}
		}
		for child := range n.Descendants() {
			if child.Type != html.ElementNode {
				continue
			}
			switch {
			case class(child, "job-card__title"):
				ref.title = nodeText(child)
			case class(child, "job-card__location"):
				ref.location = nodeText(child)
			case child.Data == "a" && class(child, "job-card__btn"):
				u := employerURL("netris.io", attr(child, "href"))
				if ref.url != "" || u == nil || !netrisPath.MatchString(u.Path) {
					return nil, ErrFeed
				}
				ref.url = u.String()
			}
		}
		if ref.id == "" || ref.title == "" || ref.location == "" || ref.url == "" {
			return nil, ErrFeed
		}
		refs = append(refs, ref)
	}
	if len(refs) == 0 || len(refs) > 1000 {
		return nil, ErrFeed
	}
	return refs, nil
}

var netrisPostID = regexp.MustCompile(`^post(?:id)?-([1-9][0-9]{0,11})$`)

func netrisPosting(root *html.Node, ref jobLink) (core.Listing, bool) {
	j := core.Listing{Company: "Netris", URL: ref.url, Title: ref.title, Location: ref.location, Work: status(ref.location)}
	var valid, applying bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "body" && class(n, "single-jobs") {
			for _, token := range strings.Fields(attr(n, "class")) {
				if match := netrisPostID.FindStringSubmatch(token); match != nil && strings.HasPrefix(token, "postid-") && ref.id == match[1] {
					valid = true
				}
			}
		}
		if n.Data == "h2" && nodeText(n) == "Apply for this job" {
			applying = true
		}
		if n.Data == "h2" && nodeText(n) == ref.title {
			for child := range n.Parent.ChildNodes() {
				if child.Type == html.ElementNode && class(child, "fl-rich-text") {
					if j.Description != "" {
						return core.Listing{}, false
					}
					j.Description = nodeText(child)
				}
			}
		}
	}
	return j, valid && applying && len(j.Description) >= 100
}

// Foodology's public ATS publishes all open roles in one response. Retain
// only the vacancy and branch fields. The displayed salary has no reliable
// period. Never fetch the linked applicant form or the recruiter records.
type foodologyJob struct {
	ID       string `json:"id"`
	Title    string `json:"titulo"`
	Body     string `json:"requisitos"`
	Created  string `json:"createdAt"`
	Reopened string `json:"reabiertaAt"`
	Open     *bool  `json:"abierta"`
	Archived *bool  `json:"archivada"`
	Paused   *bool  `json:"pausada"`
	Slots    int    `json:"cupo"`
	OfficeID string `json:"sucursalId"`
	Office   struct {
		ID      string `json:"id"`
		Name    string `json:"nombre"`
		Region  string `json:"estadoMx"`
		Country string `json:"pais"`
	} `json:"sucursal"`
}

const foodologyPublic = "https://ats-foodology-production.up.railway.app/api/vacantes/publica"

func (v *visit) foodology(offset int) error {
	if offset != 0 {
		return ErrFeed
	}
	data, err := v.get(foodologyPublic)
	if err != nil {
		return err
	}
	var rows []foodologyJob
	if json.Unmarshal(data, &rows) != nil || rows == nil || len(rows) > 5000 {
		return ErrFeed
	}
	v.batch.Page.Total = len(rows)
	for _, r := range rows {
		if !postingUUID.MatchString(r.ID) || r.Open == nil || r.Archived == nil || r.Paused == nil {
			v.batch.Page.Partial = true
			continue
		}
		if !*r.Open || *r.Archived || *r.Paused || r.Slots <= 0 {
			v.record(r.ID, core.Listing{})
			continue
		}
		date := datePart(r.Created)
		if r.Reopened != "" {
			date = datePart(r.Reopened)
		}
		office := r.Office
		country := map[string]string{"MX": "México", "PE": "Perú", "CO": "Colombia"}[office.Country]
		if date == "" || r.OfficeID == "" || office.ID != r.OfficeID || office.Name == "" || country == "" {
			v.batch.Page.Partial = true
			continue
		}
		place := office.Name
		if office.Region != "" && office.Region != place {
			place += ", " + office.Region
		}
		v.record(r.ID, core.Listing{URL: BoardURL(v.board) + "postulacion/index.html?vacanteId=" + r.ID, Title: r.Title, Company: "Foodology", Location: place + ", " + country, Description: r.Body, Published: date})
	}
	return nil
}

// LabOS also displays jobs from other teams and third-party directories.
// Only this team's own, open, first-party application listings are eligible.
const (
	labJobs = "https://os.pl.xyz/jobs"
	labID   = "cldvnyxaf01ynu21k62uopjvg"
)

type labJob struct {
	ID        string         `json:"uid"`
	Title     string         `json:"roleTitle"`
	Locations []string       `json:"location"`
	Apply     jsontext.Value `json:"applyUrl"`
}

type labGroup struct {
	Team struct {
		ID     string `json:"uid"`
		Name   string `json:"name"`
		Native bool   `json:"inAppApplyAvailable"`
	} `json:"team"`
	Total int      `json:"totalRoles"`
	Roles []labJob `json:"roles"`
}

func labRoles(data []byte, detail bool) ([]labJob, error) {
	var groups []labGroup
	payload := flightData(data)
	if detail {
		var g labGroup
		if json.Unmarshal(firstValue(payload, "group", "{"), &g) != nil {
			return nil, ErrFeed
		}
		groups = []labGroup{g}
	} else if json.Unmarshal(firstArray(payload, "groups"), &groups) != nil {
		return nil, ErrFeed
	}
	var roles []labJob
	for _, g := range groups {
		if g.Team.ID != labID {
			continue
		}
		if roles != nil || g.Team.Name != "Protocol Labs" || !g.Team.Native || g.Roles == nil || len(g.Roles) != g.Total || g.Total > 5000 {
			return nil, ErrFeed
		}
		roles = g.Roles
	}
	if roles == nil {
		return nil, ErrFeed
	}
	return roles, nil
}

func (v *visit) protocolLabs(offset int) error {
	data, e := v.get(labJobs)
	if e != nil {
		return e
	}
	roles, e := labRoles(data, false)
	if e != nil {
		return e
	}
	start, end := v.window(offset, len(roles))
	for _, r := range roles[start:end] {
		path := "/jobs/openings/" + r.ID
		if !validProfile("", r.ID) || r.Title == "" || !hasAnchor(data, path) || len(r.Apply) == 0 {
			v.batch.Page.Partial = true
			continue
		}
		if string(r.Apply) != "null" {
			v.record(r.ID, core.Listing{})
			continue
		}
		link := labJobs + "/openings/" + r.ID
		d, e := v.detail(link)
		if e != nil {
			return e
		}
		detail, e := labRoles(d, true)
		if e != nil || len(detail) != 1 || detail[0].ID != r.ID || detail[0].Title != r.Title || string(detail[0].Apply) != "null" {
			v.batch.Page.Partial = true
			continue
		}
		j, ok := officialPosting(d, link, false)
		if !ok || j.Company != "Protocol Labs" || j.Title != r.Title {
			v.batch.Page.Partial = true
			continue
		}
		if j.Location == "" {
			j.Location = strings.Join(detail[0].Locations, " · ")
		}
		v.record(r.ID, j)
	}
	return nil
}
