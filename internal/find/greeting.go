package find

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Greeting serves a branded jobs index at a tenant's custom domain.
// Keep the workspace, page and hostname together. An opening ID alone
// cannot establish who published the job.
type greetingSite struct {
	host, domain, name, locale, path, pageID string
	workspace                                int
}

var greetingSites = map[string]greetingSite{
	"upstage": {"careers.upstage.ai", "upstage.ai", "Upstage", "ko", "upstage", "4825b3b8-d356-4fb2-a4f5-3b9037a922d7", 17060},
}

func (s greetingSite) index() string   { return "https://" + s.host + "/" + s.locale + "/" + s.path }
func (s greetingSite) opening() string { return "/" + s.locale + "/o/" }
func (s greetingSite) accept(u *url.URL) bool {
	if u.RawPath != "" {
		return false
	}
	path := strings.TrimSuffix(u.Path, "/")
	if path == "" || path == "/"+s.locale || path == "/"+s.locale+"/"+s.path {
		return true
	}
	tail, ok := strings.CutPrefix(path, s.opening())
	return ok && postingNumber.MatchString(tail) && !strings.HasPrefix(tail, "0")
}

type greetingRef struct {
	ID     int    `json:"openingId"`
	Title  string `json:"title"`
	Open   string `json:"openDate"`
	Due    string `json:"dueDate"`
	Deploy bool   `json:"deploy"`
}

// Only the public inventory and the corresponding published job are
// relevant. Ignore application settings and unrelated cached requests.
func (s greetingSite) model(body []byte, id int, dst any) bool {
	var page struct {
		Route string `json:"page"`
		Props struct {
			Data struct {
				Host    string `json:"host"`
				Page    string `json:"pageId"`
				Opening int    `json:"openingId"`
				Base    struct {
					Workspace struct {
						ID   int    `json:"id"`
						Name string `json:"name"`
					} `json:"workspace"`
				} `json:"careerBaseInfo"`
				Boot struct {
					Active bool   `json:"active"`
					Host   string `json:"customDomain"`
				} `json:"careerBootInfo"`
				Cache struct {
					Queries []struct {
						Key   []jsontext.Value `json:"queryKey"`
						State struct {
							Status string         `json:"status"`
							Data   jsontext.Value `json:"data"`
						} `json:"state"`
					} `json:"queries"`
				} `json:"dehydratedState"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if json.Unmarshal(scriptID(body, "__NEXT_DATA__"), &page) != nil {
		return false
	}
	p := page.Props.Data
	if !p.Boot.Active || p.Host != s.host || p.Boot.Host != s.host || p.Base.Workspace.ID != s.workspace || p.Base.Workspace.Name != s.name || p.Opening != id {
		return false
	}
	if id == 0 {
		if page.Route != "/[locale]/[page]" || p.Page != s.pageID {
			return false
		}
	} else if page.Route != "/[locale]/o/[openingId]" {
		return false
	}
	found := false
	for _, q := range p.Cache.Queries {
		if id == 0 {
			if len(q.Key) != 1 || string(q.Key[0]) != `"openings"` {
				continue
			}
		} else {
			if len(q.Key) != 3 || string(q.Key[0]) != `"career"` || string(q.Key[1]) != `"getOpeningById"` {
				continue
			}
			var key struct {
				ID        int `json:"openingId"`
				Workspace int `json:"workspaceId"`
			}
			if json.Unmarshal(q.Key[2], &key) != nil || key.ID != id || key.Workspace != s.workspace {
				return false
			}
		}
		if found || q.State.Status != "success" || json.Unmarshal(q.State.Data, dst) != nil {
			return false
		}
		found = true
	}
	return found
}

func (s greetingSite) inventory(body []byte) ([]greetingRef, error) {
	var rows []struct {
		greetingRef
		Group struct {
			Name string `json:"name"`
		} `json:"group"`
	}
	if !s.model(body, 0, &rows) || rows == nil || len(rows) > 5000 {
		return nil, ErrFeed
	}
	root, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, ErrFeed
	}
	links := map[string]string{}
	for a := range root.Descendants() {
		if a.Type != html.ElementNode || a.Data != "a" {
			continue
		}
		if id, ok := strings.CutPrefix(attr(a, "href"), s.opening()); ok {
			if _, duplicate := links[id]; duplicate {
				return nil, ErrFeed
			}
			links[id] = nodeText(a)
		}
	}
	if len(rows) != len(links) {
		return nil, ErrFeed
	}
	out := make([]greetingRef, 0, len(rows))
	for _, r := range rows {
		id := strconv.Itoa(r.ID)
		title := strings.Join(strings.Fields(r.Title), " ")
		if r.ID <= 0 || !r.Deploy || title == "" || r.Group.Name != s.name || !strings.HasPrefix(links[id], title) {
			return nil, ErrFeed
		}
		delete(links, id)
		out = append(out, r.greetingRef)
	}
	return out, nil
}

type greetingPosition struct {
	Place *struct {
		Address string `json:"place"`
		Name    string `json:"location"`
		Remote  bool   `json:"workFromHome"`
	} `json:"workspacePlace"`
	Employment struct {
		Type string `json:"employmentType"`
	} `json:"jobPositionEmployment"`
}

var upstageSeoul = regexp.MustCompile(`근무지\s*[:：]\s*(?:교육 기간 중\s*)?서울`)

func (s greetingSite) location(j *core.Listing, pos greetingPosition) {
	if p := pos.Place; p != nil {
		j.Location = addArea(p.Name, p.Address)
		if p.Remote {
			j.Work = "remote"
		}
		switch {
		case strings.HasPrefix(p.Address, "일본 도쿄도"):
			j.Areas = "Tokyo, Japan"
		case strings.HasPrefix(p.Address, "서울특별시"):
			j.Areas = "Seoul, South Korea"
		case strings.HasPrefix(p.Address, "대구광역시"):
			j.Areas = "Daegu, South Korea"
		}
		return
	}
	if s.domain != "upstage.ai" {
		return
	}
	body := strings.Join(strings.Fields(j.Description), " ")
	// The company's general remote policy never overrides a named office
	// or an explicit requirement to be on site.
	if upstageSeoul.MatchString(body) {
		j.Location = "Seoul, South Korea"
		if strings.Contains(body, "상주 근무") {
			j.Work = "onsite"
		}
	} else if strings.Contains(body, "Anywhere On Earth But Together!") && strings.Contains(body, "어디서든") {
		j.Work = "remote"
		if strings.Contains(body, "출근") || strings.Contains(body, "고객사 파견") || strings.Contains(body, "상주") || strings.Contains(body, "고객사에 출장") {
			j.Work = "hybrid"
		}
	}
}

func (s greetingSite) job(body []byte, ref greetingRef) (core.Listing, bool) {
	var res struct {
		OK   bool `json:"success"`
		Data struct {
			Group struct {
				ID   int    `json:"groupId"`
				Name string `json:"name"`
			} `json:"groupInfo"`
			Redirect *bool `json:"redirect"`
			Opening  struct {
				greetingRef
				Status      string `json:"status"`
				Description string `json:"detail"`
				Form        bool   `json:"useApplicationForm"`
			} `json:"openingsInfo"`
			Setting struct {
				Positions []greetingPosition `json:"jobPositions"`
			} `json:"jobPositionSetting"`
		} `json:"data"`
	}
	if !s.model(body, ref.ID, &res) || !res.OK {
		return core.Listing{}, false
	}
	d := res.Data
	if d.Group.ID != s.workspace || d.Group.Name != s.name || d.Redirect == nil || *d.Redirect || d.Opening.greetingRef != ref || d.Opening.Status != "OPEN" || !d.Opening.Form || len(d.Setting.Positions) != 1 {
		return core.Listing{}, false
	}
	published, err := time.Parse(time.RFC3339, ref.Open)
	if err != nil {
		return core.Listing{}, false
	}
	j := core.Listing{URL: "https://" + s.host + s.opening() + strconv.Itoa(ref.ID), Title: ref.Title, Company: s.name, Description: strings.ReplaceAll(text(d.Opening.Description), "\u200b", ""), Published: published.UTC().Format(time.DateOnly)}
	if ref.Due != "" {
		deadline, err := time.Parse(time.RFC3339, ref.Due)
		if err != nil || deadline.Before(published) {
			return core.Listing{}, false
		}
		j.Expires = deadline.UTC().Format(time.DateOnly)
		if !time.Now().Before(deadline) {
			return core.Listing{}, true
		}
	}
	if time.Now().Before(published) {
		return core.Listing{}, true
	}
	p := d.Setting.Positions[0]
	s.location(&j, p)
	switch p.Employment.Type {
	case "FULL_TIME_WORKER":
		j.Contract = "full-time"
	case "CONTRACT_WORKER":
		j.Contract = "contract"
	case "INTERN_WORKER":
		j.Contract = "internship"
	}
	return j, true
}

func (v *visit) greeting(offset int) error {
	s, ok := greetingSites[v.board.Slug]
	if !ok {
		return ErrURL
	}
	body, e := v.get(s.index())
	if e != nil {
		return e
	}
	refs, e := s.inventory(body)
	if e != nil {
		return e
	}
	start, end := v.window(offset, len(refs))
	for _, ref := range refs[start:end] {
		id := strconv.Itoa(ref.ID)
		raw, e := v.detail("https://" + s.host + s.opening() + id)
		if e != nil {
			return e
		}
		j, valid := s.job(raw, ref)
		if !valid {
			v.batch.Page.Partial = true
			continue
		}
		v.record(id, j)
	}
	return nil
}
