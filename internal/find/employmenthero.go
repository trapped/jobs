package find

import (
	"bytes"
	"encoding/json/v2"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Each hosted career page declares a fixed, public job inventory. Only
// read company inventories. The global search page and recommendations
// on an individual job page cannot contribute postings.
const heroAPI = "https://services.employmenthero.com/ats/api/v1/career_page/organisations/"

var (
	heroPage   = regexp.MustCompile(`^((?:sg|uk|nz|ca|en-ca|my|us)/)?jobs/organisations/([a-z0-9][a-z0-9-]{0,106})$`)
	heroTenant = regexp.MustCompile(`^(au|sg|uk|nz|ca|en-ca|my|us)\.[a-z0-9][a-z0-9-]{0,106}$`)
	heroSlug   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,319}$`)
)

func heroHome(region string) string {
	if region == "au" {
		return "https://employmenthero.com/jobs/"
	}
	return "https://employmenthero.com/" + region + "/jobs/"
}

type heroRow struct {
	ID      string `json:"id"`
	Org     string `json:"organisation_id"`
	Tenant  string `json:"organisation_friendly_id"`
	Name    string `json:"organisation_name"`
	Slug    string `json:"friendly_id"`
	URL     string `json:"jobUrl"`
	Title   string `json:"title"`
	EOI     bool   `json:"eoi"`
	Demo    *bool  `json:"is_careerbeacon_demo_job"`
	Active  *bool  `json:"applicable"`
	Work    string `json:"workplace_type"`
	Kind    string `json:"employment_type_name"`
	Town    string `json:"vendor_location_name"`
	Country string `json:"country_code"`
}

type heroList struct {
	Total *int      `json:"totalJobs"`
	Pages int       `json:"totalPages"`
	Index string    `json:"jobsBaseUrl"`
	Base  string    `json:"jobsPositionBaseUrl"`
	Rows  []heroRow `json:"jobsListRawData"`
}

func (v *visit) heroList() (heroList, error) {
	data, err := v.get(BoardURL(v.board))
	if err != nil {
		return heroList{}, err
	}
	var page struct {
		State struct {
			List heroList `json:"companyJobsList"`
		} `json:"state"`
	}
	if json.Unmarshal(scriptID(data, "wp-script-module-data-@wordpress/interactivity"), &page) != nil {
		return heroList{}, ErrFeed
	}
	l := page.State.List
	region, tenant, _ := strings.Cut(v.board.Slug, ".")
	if l.Index != heroAPI+tenant+"/jobs" || l.Base != heroHome(region)+"position/" || l.Total == nil ||
		*l.Total < 0 || *l.Total > 5000 || l.Pages != (*l.Total+9)/10 || l.Rows == nil || len(l.Rows) != min(*l.Total, 10) {
		return heroList{}, ErrFeed
	}
	return l, nil
}

func (v *visit) heroPage(l heroList, n int) ([]heroRow, error) {
	if n == 1 {
		return l.Rows, nil
	}
	data, err := v.get(l.Index + "?page_index=" + strconv.Itoa(n) + "&item_per_page=10")
	if err != nil {
		return nil, err
	}
	// The service echoes the requested page and size as strings before
	// repeating them as numbers. Drop only the exact matching echo.
	// The independently validated numeric fields must still be present,
	// and duplicate keys anywhere else remain an error.
	prefix := []byte(`{"data":{"page_index":"` + strconv.Itoa(n) + `","item_per_page":"10",`)
	if tail, ok := bytes.CutPrefix(data, prefix); ok {
		data = append([]byte(`{"data":{`), tail...)
	}
	var page struct {
		Data struct {
			Page  int       `json:"page_index"`
			Limit int       `json:"item_per_page"`
			Total int       `json:"total_items"`
			Pages int       `json:"total_pages"`
			Rows  []heroRow `json:"items"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &page) != nil {
		return nil, ErrFeed
	}
	d := page.Data
	if d.Page != n || d.Limit != 10 || d.Total != *l.Total || d.Pages != l.Pages || len(d.Rows) != min(10, d.Total-(n-1)*10) {
		return nil, ErrFeed
	}
	return d.Rows, nil
}

func heroDetail(data []byte, link, site string, r heroRow) (core.Listing, bool) {
	j, ok := officialPosting(data, link, false)
	if !ok || core.Fold(j.Company) != core.Fold(r.Name) || core.Fold(j.Title) != core.Fold(r.Title) {
		return core.Listing{}, false
	}
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return core.Listing{}, false
	}
	var id, board string
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "a" && class(n, "company-link") {
			if board != "" && board != attr(n, "href") {
				return core.Listing{}, false
			}
			board = attr(n, "href")
		}
		if n.Data == "button" && attr(n, "data-career-page-job-id") != "" {
			if id != "" {
				return core.Listing{}, false
			}
			id = attr(n, "data-career-page-job-id")
		}
	}
	// Regional pages link back to the same organization slug under
	// their own region, which can redirect to the original board.
	region, ok := strings.CutSuffix(link, "position/"+r.Slug+"/")
	if !ok || id != r.ID || board != site && board != region+"organisations/"+r.Tenant+"/" {
		return core.Listing{}, false
	}
	if j.Location == "" && r.Town != "" {
		j.Location = strings.TrimSuffix(r.Town, ",  0")
	}
	if r.Country != "" {
		j.Areas = addArea(j.Areas, r.Country)
	}
	if j.Contract == "unknown" {
		j.Contract = contract(r.Kind)
	}
	if j.Work == "unknown" {
		j.Work = status(r.Work)
		if r.Work == "remote_anywhere" {
			j.Work = "remote"
		}
	}
	return j, true
}

// International postings can be published at a regional path even
// when the employer's board is in Australia. Follow at most one such
// redirect and still require the posting's canonical URL and company link.
func (v *visit) heroPosting(link, slug string) ([]byte, string, error) {
	previous := v.client.CheckRedirect
	defer func() { v.client.CheckRedirect = previous }()
	v.client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) == 1 && r.Method == http.MethodGet && r.Response != nil && r.Response.StatusCode == http.StatusMovedPermanently {
			for _, region := range []string{"au", "sg", "uk", "nz", "ca", "en-ca", "my", "us"} {
				target := heroHome(region) + "position/" + slug + "/"
				if r.URL.String() == target && target != link {
					if err := v.pace(); err != nil {
						return err
					}
					link = target
					return nil
				}
			}
		}
		return http.ErrUseLastResponse
	}
	data, err := v.detail(link)
	return data, link, err
}

func (v *visit) employmentHero(offset int) error {
	l, err := v.heroList()
	if err != nil {
		return err
	}
	_, tenant, _ := strings.Cut(v.board.Slug, ".")
	start, end := v.window(offset, *l.Total)
	if start >= end {
		return nil
	}
	first := l.Rows[0]
	if !postingUUID.MatchString(first.Org) || first.Name == "" || first.Tenant != tenant {
		return ErrFeed
	}
	for pos := start; pos < end; {
		rows, e := v.heroPage(l, pos/10+1)
		if e != nil {
			return e
		}
		for _, r := range rows[pos%10:] {
			if pos >= end {
				break
			}
			pos++
			link := l.Base + r.Slug + "/"
			if r.Tenant != tenant || r.Org != first.Org || r.Name != first.Name || !postingUUID.MatchString(r.ID) || !heroSlug.MatchString(r.Slug) || r.Title == "" ||
				((pos <= 10 || r.URL != "") && link != r.URL) || r.Active == nil || r.Demo == nil {
				v.batch.Page.Partial = true
				continue
			}
			if r.EOI || *r.Demo || !*r.Active || !VacancyTitle(core.Fold(r.Title)) {
				v.record(r.ID, core.Listing{})
				continue
			}
			data, link, e := v.heroPosting(link, r.Slug)
			if e != nil {
				return e
			}
			j, ok := heroDetail(data, link, BoardURL(v.board), r)
			if !ok {
				v.batch.Page.Partial = true
				continue
			}
			v.record(r.ID, j)
		}
	}
	return nil
}
