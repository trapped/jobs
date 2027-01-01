package find

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// The two public career sites share a response format but publish different
// inventories. Use each site's own public tenant, posting ID and detail URL.
type hiringCity struct {
	Name   string      `json:"en_name"`
	Local  string      `json:"name"`
	Parent *hiringCity `json:"parent"`
}

func (city hiringCity) String() string {
	var parts []string
	for p := &city; p != nil && len(parts) < 4; p = p.Parent {
		name := p.Name
		if name == "" {
			name = p.Local
		}
		if name != "" && (len(parts) == 0 || name != parts[len(parts)-1]) {
			parts = append(parts, name)
		}
	}
	return strings.Join(parts, ", ")
}

type bytePosting struct {
	ID           string       `json:"id"`
	Code         string       `json:"code"`
	Title        string       `json:"title"`
	Description  string       `json:"description"`
	Requirements string       `json:"requirement"`
	Online       *int         `json:"channel_online_status"`
	Location     hiringCity   `json:"city_info"`
	Locations    []hiringCity `json:"city_list"`
	Kind         struct {
		Name string `json:"en_name"`
	} `json:"recruit_type"`
	Info struct {
		Expiry    *int64 `json:"expiry_time"`
		Addresses []struct {
			City    hiringCity `json:"city"`
			State   hiringCity `json:"state"`
			Country hiringCity `json:"country"`
		} `json:"address_list"`
	} `json:"job_post_info"`
}

func (row bytePosting) listing(name, link string) core.Listing {
	places := row.Location.String()
	for _, city := range row.Locations {
		places = addArea(places, city.String())
	}
	return core.Listing{URL: link, Company: name, Title: row.Title, Location: places, Contract: contract(row.Kind.Name),
		Description: strings.TrimSpace(row.Description) + "\n\n" + strings.TrimSpace(row.Requirements)}
}

func (v *visit) byteDance(offset int) error {
	site := technologySite(v.board.Slug)
	host, tenant := "jobs.bytedance.com", "en"
	if site.slug == "tiktok" {
		host, tenant = "api.lifeattiktok.com", "tiktok"
	}
	// No keyword, applicant data, credentials or application action.
	const limit = 100
	body := fmt.Sprintf(`{"keyword":"","offset":%d,"limit":%d,"job_category_id_list":[],"location_code_list":[],"recruitment_id_list":[],"subject_id_list":[]}`, offset, limit)
	req, e := http.NewRequestWithContext(v.ctx, http.MethodPost, "https://"+host+"/api/v1/public/supplier/search/job/posts", strings.NewReader(body))
	if e != nil {
		return ErrURL
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Website-Path", tenant)
	client := Client{Public: &v.client}
	data, e := client.readIndex(req, 5<<20)
	if e != nil {
		return e
	}
	var result struct {
		Code *int `json:"code"`
		Data struct {
			Total *int          `json:"count"`
			Rows  []bytePosting `json:"job_post_list"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &result) != nil || result.Code == nil || *result.Code != 0 {
		return ErrFeed
	}
	page := result.Data
	if page.Total == nil || *page.Total < 0 || *page.Total > 50000 || page.Rows == nil || len(page.Rows) > limit || len(page.Rows) > *page.Total || len(page.Rows) == 0 && offset < *page.Total {
		return ErrFeed
	}
	v.batch.Page.Total = *page.Total
	if end := offset + len(page.Rows); end < *page.Total {
		v.batch.NextOffset = end
	} else if end > *page.Total {
		v.batch.Page.Partial = true
	}
	for _, row := range page.Rows {
		if !jobNumber.MatchString(row.ID) || row.Code == "" || strings.TrimSpace(row.Description) == "" || strings.TrimSpace(row.Requirements) == "" {
			v.batch.Page.Partial = true
			continue
		}
		if row.Online != nil && *row.Online != 1 {
			v.record(row.ID, core.Listing{})
			continue
		}
		j := row.listing(site.name, site.url+"/"+row.ID)
		if end := row.Info.Expiry; end != nil && *end > 0 {
			j.Expires = publicEpoch(*end)
			if j.Expires == "" {
				v.batch.Page.Partial = true
				continue
			}
		}
		v.record(row.ID, j)
	}
	return nil
}

func publicEpoch(value int64) string {
	switch {
	case value >= 946684800000 && value < 4102444800000:
		return time.UnixMilli(value).UTC().Format(time.DateOnly)
	case value >= 946684800 && value < 4102444800:
		return time.Unix(value, 0).UTC().Format(time.DateOnly)
	default:
		return ""
	}
}
