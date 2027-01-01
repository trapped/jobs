package find

import (
	"encoding/json/v2"
	"net/url"
	"strings"

	"github.com/trapped/jobs/internal/core"
)

// Dover uses three different identifiers. The board URL uses a slug, the
// listing URL uses a display name, and the public index uses a client UUID.
// Resolve those on Dover. Never infer a board from the URL's display name.
const doverPublic = "https://jobs.dover.com/api/v1/"

type doverCompany struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Slug   string `json:"slug"`
	Domain string `json:"primary_domain"`
}

type doverPost struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Sample      *bool  `json:"is_sample"`
	Listed      *bool  `json:"is_published"`
	CompanyID   string `json:"client_id"`
	Company     string `json:"client_name"`
	Active      bool   `json:"active"`
	Private     *bool  `json:"is_private"`
	Published   bool   `json:"is_description_published"`
	OnBoard     bool   `json:"is_on_careers_page"`
	Description string `json:"user_provided_description"`
	Created     string `json:"created"`
	Workplace   string `json:"workplace_type"`
	Locations   []struct {
		Name   string `json:"name"`
		Option struct {
			Display string `json:"display_name"`
		} `json:"location_option"`
	} `json:"locations"`
}

func doverPostingID(raw string) string {
	u, ok := parseBoardURL(raw)
	if !ok || (u.Host != "jobs.dover.com" && u.Host != "app.dover.com") {
		return ""
	}
	path := strings.Trim(u.Path, "/")
	if u.Host == "app.dover.com" {
		var found bool
		path, found = strings.CutPrefix(path, "apply/")
		if !found {
			return ""
		}
	}
	name, id, ok := strings.Cut(path, "/")
	if !ok || name == "" || name == "." || name == ".." || !postingUUID.MatchString(id) {
		return ""
	}
	return id
}

func doverPublicPost(data []byte, id string) (doverPost, bool) {
	var p doverPost
	if json.Unmarshal(data, &p) != nil || p.ID != id || !postingUUID.MatchString(p.CompanyID) ||
		p.Company == "" || p.Title == "" || !p.Active || p.Private == nil || *p.Private ||
		p.Sample == nil || *p.Sample || !p.Published || !p.OnBoard || datePart(p.Created) == "" {
		return doverPost{}, false
	}
	return p, true
}

func (v *visit) resolveDover(m *Member) {
	if !postingUUID.MatchString(m.doverID) {
		return
	}
	raw, e := v.get(doverPublic + "inbound/application-portal-job/" + m.doverID)
	if e != nil {
		return
	}
	p, ok := doverPublicPost(raw, m.doverID)
	if !ok {
		return
	}
	raw, e = v.get(doverPublic + "careers-page/" + p.CompanyID)
	var c doverCompany
	if e != nil || json.Unmarshal(raw, &c) != nil || c.ID != p.CompanyID || c.Name != p.Company {
		return
	}
	b := core.Board{Provider: "dover", Slug: c.Slug}
	if ValidBoard(b) {
		m.addBoard(b, (m.Domain != "" && companyDomain(c.Domain) == m.Domain) || m.matchesCompany(c.Name))
	}
}

func (v *visit) dover(offset int) error {
	raw, e := v.get(doverPublic + "careers-page-slug/" + v.board.Slug)
	if e != nil {
		return e
	}
	var c doverCompany
	if json.Unmarshal(raw, &c) != nil || c.Slug != v.board.Slug || !postingUUID.MatchString(c.ID) || c.Name == "" || c.Name == "." || c.Name == ".." || strings.ContainsAny(c.Name, "/\\") {
		return ErrFeed
	}
	raw, e = v.get(doverPublic + "job-groups/" + c.ID + "/job-groups")
	if e != nil {
		return e
	}
	var groups []struct {
		Jobs []doverPost `json:"jobs"`
	}
	if json.Unmarshal(raw, &groups) != nil || groups == nil {
		return ErrFeed
	}
	var posts []doverPost
	for _, g := range groups {
		if g.Jobs == nil || len(posts)+len(g.Jobs) > 5000 {
			return ErrFeed
		}
		posts = append(posts, g.Jobs...)
	}
	start, end := v.window(offset, len(posts))
	for _, r := range posts[start:end] {
		if !postingUUID.MatchString(r.ID) || r.Title == "" || r.Sample == nil || r.Listed == nil {
			v.batch.Page.Partial = true
			continue
		}
		if *r.Sample || !*r.Listed {
			v.record(r.ID, core.Listing{})
			continue
		}
		data, e := v.detail(doverPublic + "inbound/application-portal-job/" + r.ID)
		if e != nil {
			return e
		}
		p, ok := doverPublicPost(data, r.ID)
		if !ok || p.Title != r.Title || p.CompanyID != c.ID || p.Company != c.Name {
			v.batch.Page.Partial = true
			continue
		}
		places := ""
		for _, loc := range p.Locations {
			name := loc.Option.Display
			if name == "" {
				name = loc.Name
			}
			places = addArea(places, name)
		}
		link := "https://jobs.dover.com/" + url.PathEscape(c.Name) + "/" + r.ID
		v.record(r.ID, core.Listing{URL: link, Company: c.Name, Title: p.Title, Description: text(p.Description), Published: datePart(p.Created), Location: places, Areas: places, Work: status(p.Workplace)})
	}
	return nil
}
