package find

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

const talentioHost = "open.talentio.com"

var talentioPath = regexp.MustCompile(`^/r/1/c/([a-z0-9-]+)/(homes|pages)/([1-9][0-9]{0,8})/?$`)
var talentioNumber = regexp.MustCompile(`^[1-9][0-9]{0,8}$`)

// The same employer can group a posting under several headings, campuses
// and languages. Aggregate only indexes confirmed by its own career site.
type talentioSite struct {
	tenant              string
	homes               []string
	company             int
	label, name, domain string
}

var talentioSites = map[string]talentioSite{
	"preferred": {"preferred", []string{"4618", "4619", "4678", "4679"}, 2937, "株式会社Preferred Networks", "Preferred Networks", "preferred.jp"},
	"sb-oai":    {"sb-oai", []string{"4709"}, 3456, "SB OAI Japan合同会社", "SB OAI Japan", "sb-oai.co.jp"},
}

func talentioLookup(slug string) (talentioSite, bool) {
	tenant, n, _ := strings.Cut(slug, ".")
	if !providerTenant.MatchString(tenant) || !talentioNumber.MatchString(n) {
		return talentioSite{}, false
	}
	if site, ok := talentioSites[tenant]; ok {
		return site, site.homes[0] == n
	}
	return talentioSite{tenant: tenant, homes: []string{n}}, true
}
func talentioBoard(u *url.URL) (core.Board, bool) {
	m := talentioPath.FindStringSubmatch(u.Path)
	if m == nil || u.RawPath != "" || u.Host != talentioHost || !providerTenant.MatchString(m[1]) {
		return core.Board{}, false
	}
	home := m[3]
	if site, ok := talentioSites[m[1]]; ok {
		if m[2] == "homes" && !slices.Contains(site.homes, home) {
			return core.Board{}, false
		}
		home = site.homes[0]
	} else if m[2] != "homes" {
		return core.Board{}, false
	}
	return core.Board{Provider: "talentio", Slug: m[1] + "." + home}, true
}
func (s talentioSite) root() string { return "https://" + talentioHost + "/r/1/c/" + s.tenant + "/" }

type talentioRef struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	RequisitionID int    `json:"requisitionId"`
	FormID        int    `json:"formId"`
	URL           string `json:"publishedUrl"`
	Apply         string `json:"publishedApplyUrl"`
}

type talentioIndexRef struct {
	talentioRef
	Requisition struct {
		ID int `json:"id"`
	} `json:"requisition"`
}

type talentioField struct {
	Name     string         `json:"name"`
	Value    jsontext.Value `json:"value"`
	Selected bool           `json:"selected"`
}

// Bind the public page model to its canonical job or home. Never resolve
// an application link, a URL from a search result or a model redirect.
func talentioModel(data []byte, link, view string, dst any) (string, error) {
	root, e := html.Parse(bytes.NewReader(data))
	if e != nil {
		return "", ErrFeed
	}
	var title, canonical, props string
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "meta" {
			switch attr(n, "property") {
			case "og:title":
				if title != "" {
					return "", ErrFeed
				}
				title = attr(n, "content")
			case "og:url":
				if canonical != "" {
					return "", ErrFeed
				}
				canonical = attr(n, "content")
			}
		}
		if attr(n, "data-react-class") == view+"/index."+view {
			if props != "" {
				return "", ErrFeed
			}
			props = attr(n, "data-react-props")
		}
	}
	if title == "" || canonical != link || props == "" || json.Unmarshal([]byte(props), dst) != nil {
		return "", ErrFeed
	}
	return title, nil
}

func (v *visit) talentio(offset int) error {
	site, ok := talentioLookup(v.board.Slug)
	if !ok {
		return ErrURL
	}
	owner := site.label
	var refs []talentioRef
	seen := map[int]talentioRef{}
	for _, id := range site.homes {
		link := site.root() + "homes/" + id
		raw, e := v.get(link)
		if e != nil {
			return e
		}
		var index struct {
			Preview *bool `json:"previewMode"`
			Home    struct {
				ID     int    `json:"id"`
				Name   string `json:"name"`
				URL    string `json:"publishedUrl"`
				Groups []struct {
					Rows []talentioIndexRef `json:"recruitmentOpenPages"`
				} `json:"recruitmentPageGroups"`
			} `json:"recruitmentOpenPageHome"`
		}
		title, e := talentioModel(raw, link, "RecruitmentOpenPageHomeView", &index)
		home := index.Home
		company, named := strings.CutPrefix(title, home.Name+" / ")
		if e != nil || index.Preview == nil || *index.Preview || home.Name == "" || home.URL != link || strconv.Itoa(home.ID) != id || !named || strings.TrimSpace(company) == "" || owner != "" && company != owner || home.Groups == nil {
			return ErrFeed
		}
		owner = company
		for _, group := range home.Groups {
			if group.Rows == nil {
				return ErrFeed
			}
			for _, row := range group.Rows {
				r := row.talentioRef
				if r.ID <= 0 || r.RequisitionID <= 0 || r.FormID <= 0 || row.Requisition.ID != r.RequisitionID || r.Name == "" || r.URL != site.root()+"pages/"+strconv.Itoa(r.ID) || r.Apply != r.URL+"/apply" {
					return ErrFeed
				}
				if old, found := seen[r.ID]; found {
					if old != r {
						return ErrFeed
					}
					continue
				}
				seen[r.ID] = r
				refs = append(refs, r)
				if len(refs) > 5000 {
					return ErrFeed
				}
			}
		}
	}
	start, end := v.window(offset, len(refs))
	for _, r := range refs[start:end] {
		raw, e := v.detail(site.root() + "pages/" + strconv.Itoa(r.ID))
		if e != nil {
			return e
		}
		j, ok := site.talentioJob(raw, r, owner)
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(strconv.Itoa(r.ID), j)
	}
	return nil
}

func (s talentioSite) talentioJob(raw []byte, r talentioRef, owner string) (core.Listing, bool) {
	var info struct {
		Company int   `json:"companyId"`
		Preview *bool `json:"previewMode"`
		Page    struct {
			talentioRef
			Duties []talentioField `json:"requisitionDetails"`
			Terms  []talentioField `json:"jobDescriptionDetails"`
		} `json:"recruitmentOpenPage"`
	}
	title, e := talentioModel(raw, r.URL, "RecruitmentOpenPageView", &info)
	if e != nil || title != r.Name+" / "+owner || info.Company <= 0 || s.company != 0 && s.company != info.Company || info.Preview == nil || *info.Preview || info.Page.talentioRef != r {
		return core.Listing{}, false
	}
	if s.name != "" {
		owner = s.name
	}
	job := core.Listing{URL: r.URL, Title: r.Name, Company: owner}
	var body []string
	for i, fields := range [][]talentioField{info.Page.Duties, info.Page.Terms} {
		for _, f := range fields {
			if !f.Selected || strings.TrimSpace(f.Name) == "" {
				continue
			}
			var vals []string
			var single string
			if json.Unmarshal(f.Value, &single) == nil {
				vals = []string{single}
			} else if json.Unmarshal(f.Value, &vals) != nil {
				continue
			}
			detail := strings.TrimSpace(strings.Join(vals, " · "))
			if detail == "" {
				continue
			}
			label := strings.ToLower(f.Name)
			switch {
			case strings.Contains(label, "勤務地") || strings.Contains(label, "就業場所") || label == "location" || label == "work place":
				for _, place := range vals {
					place = strings.TrimSpace(place)
					switch {
					case strings.HasPrefix(place, "ハイブリッド勤務"):
						job.Work = "hybrid"
					case strings.HasPrefix(place, "顧客訪問"):
						// Travel to customers or headquarters isn't a work location.
					default:
						job.Location = addArea(job.Location, place)
						if strings.HasPrefix(place, "東京都") {
							job.Areas = addArea(job.Areas, "Tokyo, Japan")
						}
						if strings.HasPrefix(place, "リモート勤務 (日本国内に限る)") {
							job.Work = "remote"
							job.Areas = addArea(job.Areas, "Japan")
						}
					}
				}
			case strings.Contains(label, "雇用形態") || strings.Contains(label, "employment status"):
				switch {
				case strings.Contains(strings.ToLower(detail), "full-time regular employment"):
					job.Contract = "full-time"
				case strings.Contains(strings.ToLower(detail), "fixed term part-time employment"):
					job.Contract = "part-time"
				}
			case strings.Contains(label, "勤務形態") || strings.Contains(label, "work style"):
				if strings.Contains(detail, "ハイブリッド勤務") {
					job.Work = "hybrid"
				}
			}
			body = append(body, strings.TrimSpace(f.Name)+"\n"+detail)
		}
		if i == 0 && len(body) == 0 {
			return core.Listing{}, false
		}
	}
	job.Description = strings.Join(body, "\n\n")
	return job, true
}
