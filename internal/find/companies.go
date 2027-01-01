package find

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// The API always lives on Recruitee. Some employers publish their
// vacancy links under a branded host. Only pair origins with matching
// published IDs, titles and employer names. Never fetch a host from a row.
var recruiteeDomains = map[string]string{
	"allinq":            "werkenbij.allinq.nl",
	"bexioag":           "careers.bexio.com",
	"crazygames":        "jobs.crazygames.com",
	"distribusion":      "careers.distribusion.com",
	"ergoninformatikag": "apply.ergon.ch",
	"greenpeacecee":     "cee.jobs.greenpeace.org",
	"hertek":            "werkenbijhertek.nl",
	"heuschenschrouff":  "jobs.heuschenschrouff.com",
	"hotelwesterbroek":  "vacatures.hotelgroningenwesterbroek.nl",
	"instagrid":         "careers.instagrid.co",
	"patsnap":           "careers.patsnap.com",
	"proptech":          "careers.neho.ch",
	"reinaerde":         "werkenbij.reinaerde.nl",
	"soundboks":         "careers.soundboks.com",
	"twint":             "careers.twint.ch",
}

// Momo Medical renamed its tenant. Both names identify the same crawl
// record and existing saved searches keep their original source key.
func recruiteeOrigin(tenant string) string {
	if tenant == "momomedicalbv" {
		tenant = "momomedical"
	}
	return tenant + ".recruitee.com"
}

func recruiteeSite(tenant string) string {
	if host := recruiteeDomains[tenant]; host != "" {
		return host
	}
	return recruiteeOrigin(tenant)
}

// Public Recruitee and Breezy boards use the employer's subdomain. Read
// the published listing URL, never the application or a guessed title.
type offer struct {
	ID         int64          `json:"id"`
	State      string         `json:"status"`
	Slug       string         `json:"slug"`
	Title      string         `json:"title"`
	URL        string         `json:"careers_url"`
	Company    string         `json:"company_name"`
	Department jsontext.Value `json:"department"`
	Location   string         `json:"location"`
	Places     []struct {
		City    string `json:"city"`
		Country string `json:"country"`
		Code    string `json:"country_code"`
	} `json:"locations"`
	Published    string         `json:"published_at"`
	Closes       string         `json:"close_at"`
	Description  string         `json:"description"`
	Requirements string         `json:"requirements"`
	Salary       jsontext.Value `json:"salary"`
	Kind         string         `json:"employment_type_code"`
	Remote       bool           `json:"remote"`
	Hybrid       bool           `json:"hybrid"`
	Office       bool           `json:"on_site"`
}

// Only this tenant's published department identifies the laboratory.
// Titles and LLM keywords occur in several other Huawei departments.
const (
	huaweiCanada = "Huawei Technologies Canada Co., Ltd."
	noahLab      = "Noah's Ark Laboratory"
	huaweiNoah   = huaweiCanada + " · " + noahLab
)

func (r *offer) employer(tenant string) string {
	if tenant == "huaweicanada" && r.Company == huaweiCanada {
		var department string
		if json.Unmarshal(r.Department, &department) == nil && department == noahLab {
			return huaweiNoah
		}
	}
	return r.Company
}

func offerPay(data jsontext.Value) core.Pay {
	var r struct {
		Min      string `json:"min"`
		Max      string `json:"max"`
		Currency string `json:"currency"`
		Period   string `json:"period"`
	}
	if len(data) == 0 || json.Unmarshal(data, &r) != nil {
		return core.Pay{}
	}
	lo, e := strconv.ParseFloat(r.Min, 64)
	hi, f := strconv.ParseFloat(r.Max, 64)
	if e != nil || f != nil {
		return core.Pay{}
	}
	return band(lo, hi, r.Currency, interval("per-"+r.Period))
}
func offerDate(raw string) time.Time {
	for _, format := range []string{"2006-01-02 15:04:05 UTC", time.RFC3339, time.DateOnly} {
		if d, e := time.Parse(format, raw); e == nil {
			return d
		}
	}
	return time.Time{}
}

func (c *Client) recruitee(ctx context.Context, b core.Board) (Batch, error) {
	client := *c.Public
	client.Timeout = 60 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := openFeed(ctx, &client, "https://"+recruiteeOrigin(b.Slug)+"/api/offers/", "application/json")
	if err != nil {
		return Batch{}, err
	}
	defer resp.Body.Close()
	return streamRecruitee(resp.Body, b)
}

func streamRecruitee(body io.Reader, b core.Board) (Batch, error) {
	c := collect(b)
	now := time.Now()
	counts, err := streamRecords(body, "offers", 4000, func(r offer) int {
		switch r.State {
		case "published":
		case "draft", "closed", "archived", "unpublished":
			return 0
		default:
			c.batch.Complete = false
			return 0
		}
		if r.Closes != "" {
			end := offerDate(r.Closes)
			if end.IsZero() {
				c.batch.Complete = false
				return 0
			}
			if len(r.Closes) == len(time.DateOnly) {
				end = end.AddDate(0, 0, 1)
			}
			if !now.Before(end) {
				return 0
			}
		}
		u := employerURL(recruiteeSite(c.board.Slug), r.URL)
		if r.ID <= 0 || u == nil || u.RawPath != "" || !pagePath.MatchString(r.Slug) || u.Path != "/o/"+r.Slug {
			c.batch.Complete = false
			return 0
		}
		kind, _, _ := strings.Cut(r.Kind, "_")
		j := core.Listing{Title: r.Title, Company: r.employer(b.Slug), URL: u.String(), Location: r.Location, Contract: contract(kind), Pay: offerPay(r.Salary), Description: text(r.Description + "<br>" + r.Requirements)}
		if d := offerDate(r.Published); !d.IsZero() {
			if d.After(now) {
				return 0
			}
			j.Published = d.UTC().Format(time.RFC3339)
		}
		switch {
		case r.Remote && !r.Hybrid && !r.Office:
			j.Work = "remote"
		case r.Hybrid && !r.Remote && !r.Office:
			j.Work = "hybrid"
		case r.Office && !r.Remote && !r.Hybrid:
			j.Work = "onsite"
		}
		for _, p := range r.Places {
			if len(j.Areas) > 2500 {
				break
			}
			j.Areas = addArea(addArea(addArea(j.Areas, p.City), p.Country), p.Code)
		}
		c.add(strconv.FormatInt(r.ID, 10), j)
		return len(j.Title) + len(j.URL) + len(j.Description) + len(j.Company) + len(j.Areas) + len(j.Location)
	})
	if err != nil {
		return Batch{}, err
	}
	if counts.expected != nil && *counts.expected != counts.records {
		c.batch.Complete = false
	}
	return c.finish()
}

type breezyPlace struct {
	Name    string `json:"name"`
	Remote  bool   `json:"is_remote"`
	Country struct {
		Name string `json:"name"`
	} `json:"country"`
}

func (c *collection) breezy(data []byte) {
	var jobs []struct {
		ID        string `json:"id"`
		Slug      string `json:"friendly_id"`
		Name      string `json:"name"`
		URL       string `json:"url"`
		Published string `json:"published_date"`
		Company   struct {
			Name string `json:"name"`
			Slug string `json:"friendly_id"`
		} `json:"company"`
		Location breezyPlace   `json:"location"`
		Places   []breezyPlace `json:"locations"`
		Kind     struct {
			Name string `json:"name"`
		} `json:"type"`
	}
	if json.Unmarshal(data, &jobs) != nil || jobs == nil {
		c.batch.Complete = false
		return
	}
	for _, r := range jobs {
		u := employerURL(c.board.Slug+".breezy.hr", r.URL)
		if !slug.MatchString(r.ID) || !strings.HasPrefix(r.Slug, r.ID+"-") || !pagePath.MatchString(r.Slug) ||
			u == nil || u.Path != "/p/"+r.Slug || (r.Company.Slug != "" && r.Company.Slug != c.board.Slug) {
			c.batch.Complete = false
			continue
		}
		j := core.Listing{Title: r.Name, Company: r.Company.Name, URL: u.String(), Location: r.Location.Name, Areas: r.Location.Country.Name, Contract: contract(r.Kind.Name), Published: r.Published}
		remote := r.Location.Remote
		for _, p := range r.Places {
			j.Areas = addArea(addArea(j.Areas, p.Name), p.Country.Name)
			remote = remote && p.Remote
		}
		if remote {
			j.Work = "remote"
		}
		c.add(r.ID, j)
	}
}
