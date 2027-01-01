package find

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
)

const omniHost = ".recruit.omnihr.co"

var omniPosition = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,199}$`)

type omniCard struct {
	Slug     string `json:"slug"`
	Title    string `json:"job_title"`
	Location string `json:"city_country"`
}

type omniPage struct {
	Client  string `json:"client_slug"`
	Company struct {
		ID   int64  `json:"id"`
		Name string `json:"client_name"`
	} `json:"career_page"`
	Total *int       `json:"jobs_count"`
	Next  *int       `json:"next_page"`
	Rows  []omniCard `json:"jobs"`
}

// Only the fixed career page and its "View more jobs" action can
// enumerate candidates for a read. No applicant data is requested.
func (v *visit) omniPage(number int) (omniPage, error) {
	host := v.board.Slug + omniHost
	var page omniPage
	if number == 1 {
		data, e := v.get("https://" + host + "/careers")
		if e != nil {
			return page, e
		}
		var n struct {
			Page  string `json:"page"`
			Props struct {
				Fields struct {
					Code      int      `json:"status_code"`
					Canonical string   `json:"canonicalUrl"`
					Index     omniPage `json:"job_data"`
				} `json:"pageProps"`
			} `json:"props"`
		}
		if json.Unmarshal(scriptID(data, "__NEXT_DATA__"), &n) != nil || n.Page != "/careers" || n.Props.Fields.Code != 200 {
			return page, ErrFeed
		}
		// The server-rendered metadata can describe the same origin as HTTP.
		// Never follow this string. The actual request is always HTTPS.
		canonical := n.Props.Fields.Canonical
		if canonical != "https://"+host+"/careers" && canonical != "http://"+host+"/careers" {
			return page, ErrFeed
		}
		page = n.Props.Fields.Index
	} else {
		if err := v.pace(); err != nil {
			return page, err
		}
		query := fmt.Sprintf(`{"search_text":"","location_text":"","job_type":"","remote":false,"page":%d,"host_name":"%s","isFrame":false}`, number, host)
		c := Client{Public: &v.client}
		data, e := c.index(v.ctx, "https://"+host+"/api/v1/careers", []byte(query))
		if e != nil {
			return page, e
		}
		if json.Unmarshal(data, &page) != nil {
			return page, ErrFeed
		}
	}
	if page.Client != v.board.Slug || page.Company.ID <= 0 || page.Company.Name == "" || page.Total == nil || *page.Total < 0 || *page.Total > 6000 || page.Rows == nil {
		return page, ErrFeed
	}
	left := *page.Total - 6*(number-1)
	if len(page.Rows) != min(6, left) || left > 6 && (page.Next == nil || *page.Next != number+1) || left <= 6 && page.Next != nil {
		return page, ErrFeed
	}
	return page, nil
}

func omniListing(data []byte, link string, page omniPage, row omniCard) (string, core.Listing) {
	var model struct {
		Path  string `json:"page"`
		Query struct {
			Tenant string `json:"client_slug"`
			Slug   string `json:"slug"`
		} `json:"query"`
		Props struct {
			Fields struct {
				Code    int `json:"status_code"`
				Posting struct {
					CompanyID int64 `json:"id"`
					Preview   *bool `json:"preview_advert"`
					Job       struct {
						ID        int64          `json:"id"`
						Tenant    string         `json:"client_slug"`
						Company   string         `json:"client_name"`
						Title     string         `json:"title"`
						Slug      string         `json:"slug"`
						Published bool           `json:"published"`
						Accepting bool           `json:"can_submited_candidate"`
						Work      string         `json:"remote_hyrbid_onsite_text"`
						Contract  string         `json:"employment_type"`
						Schema    jsontext.Value `json:"google_for_job_data"`
					} `json:"job_details"`
				} `json:"advert_job"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if json.Unmarshal(scriptID(data, "__NEXT_DATA__"), &model) != nil || model.Path != "/[client_slug]/[slug]/view-job" || model.Query.Tenant != page.Client || model.Query.Slug != row.Slug || model.Props.Fields.Code != 200 {
		return "", core.Listing{}
	}
	ad := model.Props.Fields.Posting
	r := ad.Job
	if ad.CompanyID != page.Company.ID || ad.Preview == nil || *ad.Preview || !r.Published || !r.Accepting || r.ID <= 0 || r.Company != page.Company.Name || r.Tenant != page.Client || r.Slug != row.Slug || r.Title != row.Title {
		return "", core.Listing{}
	}
	jobs := extract(r.Schema, 0)
	if len(jobs) != 1 {
		return "", core.Listing{}
	}
	ld := jobs[0]
	key := strconv.FormatInt(r.ID, 10)
	var ref struct {
		Value string `json:"value"`
		Name  string `json:"name"`
	}
	if ld.Title != r.Title || ld.Employer.Name != r.Company || json.Unmarshal(ld.Identifier, &ref) != nil || ref.Value != key || ref.Name != r.Company {
		return "", core.Listing{}
	}
	j := ld.listing(link)
	if j.Published == "" || datePart(j.Published) != j.Published || ld.Until != "" && datePart(ld.Until) != ld.Until {
		return "", core.Listing{}
	}
	j.Expires = ld.Until
	j.Work = status(r.Work)
	j.Contract = contract(r.Contract)
	j.Location = row.Location
	if a, b, ok := strings.Cut(j.Location, ", "); ok && a == b {
		j.Location = a
	}
	return key, j
}

func (v *visit) omniHR(offset int) error {
	index, e := v.omniPage(1)
	if e != nil {
		return e
	}
	start, end := v.window(offset, *index.Total)
	for pos := start; pos < end; {
		page := index
		if pos >= 6 {
			page, e = v.omniPage(pos/6 + 1)
			if e != nil {
				return e
			}
			if *page.Total != *index.Total || page.Company != index.Company {
				return ErrFeed
			}
		}
		for _, row := range page.Rows[pos%6:] {
			if pos >= end {
				break
			}
			pos++
			if !omniPosition.MatchString(row.Slug) || row.Title == "" {
				v.batch.Page.Partial = true
				continue
			}
			link := "https://jobs" + omniHost + "/" + index.Client + "/" + row.Slug + "/view-job"
			data, err := v.detail(link)
			if err != nil {
				return err
			}
			id, j := omniListing(data, link, index, row)
			v.record(id, j)
		}
	}
	return nil
}
