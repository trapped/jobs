package find

import (
	"encoding/json/v2"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// A numbered page cannot resume in the middle. If the inventory shrank
// past the last cursor, restart the next scan without marking omissions.
func (v *visit) numberedPage(offset, limit, rows int, total *int) error {
	if total == nil || *total < 0 || *total > 100000 || offset < 0 || offset%limit != 0 || rows < 0 || rows > limit {
		return ErrFeed
	}
	v.batch.Page.Total = *total
	if offset > 0 && offset >= *total {
		v.batch.Page.Partial = true
		return nil
	}
	if rows != min(limit, *total-offset) {
		return ErrFeed
	}
	if offset+rows < *total {
		v.batch.NextOffset = offset + rows
	}
	return nil
}

const (
	tencentCareers = "https://careers.tencent.com/en-us/search.html"
	tencentQuery   = "https://careers.tencent.com/tencentcareer/api/post/Query?countryId=&cityId=&bgIds=&productId=&categoryId=&parentCategoryId=&attrId=&recruitYear=&keyword=&pageIndex=%d&pageSize=%d&language=en-us&area=us"
	tencentWorkday = "https://tencent.wd1.myworkdayjobs.com/Tencent_Careers/job/"
)

var tencentPath = regexp.MustCompile(`^(?:[A-Za-z0-9_-]+/)?[A-Za-z0-9_-]*_R([0-9]+)(?:-[0-9]+)?$`)

type tencentJob struct {
	ID          string `json:"PostId"`
	Requisition int64  `json:"RecruitPostId"`
	Title       string `json:"RecruitPostName"`
	Country     string `json:"CountryName"`
	City        string `json:"LocationName"`
	Description string `json:"Responsibility"`
	URL         string `json:"PostURL"`
	Source      int    `json:"SourceID"`
	Valid       bool   `json:"IsValid"`
}

// Tencent's global board publishes both native roles and its own
// Workday requisitions. Preserve the job ID and only expose a link to
// the associated tenant. Never use these result URLs as fetch targets.
func (r tencentJob) listing() (core.Listing, bool) {
	if !r.Valid || r.Requisition <= 0 || len(r.ID) != 19 || !jobNumber.MatchString(r.ID) || strings.TrimSpace(r.Country) == "" || strings.TrimSpace(r.City) == "" {
		return core.Listing{}, false
	}
	var link string
	switch r.Source {
	case 1:
		u := "//careers.tencent.com/jobdesc.html?postId=" + r.ID
		if r.URL != "http:"+u && r.URL != "https:"+u {
			return core.Listing{}, false
		}
		link = "https://careers.tencent.com/en-us/jobdesc.html?postId=" + r.ID
	case 4:
		// Some older links contain two extra slashes after the scheme.
		raw := strings.Replace(r.URL, "https:////tencent.wd1.", "https://tencent.wd1.", 1)
		path, ok := strings.CutPrefix(raw, tencentWorkday)
		match := tencentPath.FindStringSubmatch(path)
		if !ok || match == nil {
			return core.Listing{}, false
		}
		link = tencentWorkday + path
		r.Title = strings.TrimSuffix(r.Title, " "+match[1])
	default:
		return core.Listing{}, false
	}
	// LastUpdateTime is not a publication date.
	return core.Listing{URL: link, Company: "Tencent", Title: strings.Trim(r.Title, " \u200b"), Location: r.City + ", " + r.Country, Description: r.Description}, true
}

func (v *visit) tencent(offset int) error {
	const limit = 50
	data, err := v.get(fmt.Sprintf(tencentQuery, offset/limit+1, limit))
	if err != nil {
		return err
	}
	var result struct {
		Code int
		Data struct {
			Count *int
			Posts []tencentJob
		}
	}
	if json.Unmarshal(data, &result) != nil || result.Code != 200 || result.Data.Posts == nil {
		return ErrFeed
	}
	page := result.Data
	if err = v.numberedPage(offset, limit, len(page.Posts), page.Count); err != nil {
		return err
	}
	for _, row := range page.Posts {
		j, ok := row.listing()
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(row.ID, j)
	}
	return nil
}

const lgCareers = "https://www.lgresearch.ai/careers"
const lgQuery = "https://www.lgresearch.ai/api/board/rcrt/list?pg=%d&pgSz=%d&schLangTp=KR&schExpsYn=Y&schJobtypeCd=&schGroupCd=&schRlmCd=&schFld=career&schTxt="

// LG AI Research publishes a stable detail sequence, a Greenhouse
// requisition and an office code. Use its published office dictionary.
var lgOffices = map[string]string{
	"JDAAAA": "Magok, Seoul, South Korea",
	"JDDDDQ": "Yeouido, Seoul, South Korea",
	"JDBBBB": "Ann Arbor, Michigan, USA",
}

type lgJob struct {
	ID       int    `json:"seq"`
	Job      string `json:"greenId"`
	Title    string `json:"jbrl"`
	Body     string `json:"cont"`
	Office   string `json:"officeCd"`
	Start    string `json:"prdStrtYmd"`
	End      string `json:"prdEndYmd"`
	Language string `json:"langTp"`
	Exposed  string `json:"expsYn"`
}

func (v *visit) lgAI(offset int) error {
	const limit = 10
	n := offset/limit + 1
	data, err := v.get(fmt.Sprintf(lgQuery, n, limit))
	if err != nil {
		return err
	}
	var result struct {
		Status int    `json:"status"`
		Code   string `json:"code"`
		Data   struct {
			Total *int    `json:"totalSize"`
			Page  int     `json:"page"`
			Size  int     `json:"pageSize"`
			List  []lgJob `json:"list"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &result) != nil || result.Status != 200 || result.Code != "00" {
		return ErrFeed
	}
	page := result.Data
	if page.Page != n || page.Size != limit || page.List == nil {
		return ErrFeed
	}
	if err = v.numberedPage(offset, limit, len(page.List), page.Total); err != nil {
		return err
	}
	for _, row := range page.List {
		start, e1 := time.Parse("20060102", row.Start)
		end, e2 := time.Parse("20060102", row.End)
		if row.ID <= 0 || row.Exposed != "Y" || row.Language != "KR" || !jobNumber.MatchString(row.Job) || lgOffices[row.Office] == "" || e1 != nil || e2 != nil || end.Before(start) {
			v.batch.Page.Partial = true
			continue
		}
		v.record(row.Job, core.Listing{URL: lgCareers + "/view?seq=" + strconv.Itoa(row.ID), Company: "LG AI Research", Title: row.Title,
			Description: text(row.Body), Location: lgOffices[row.Office], Published: start.Format(time.DateOnly), Expires: end.Format(time.DateOnly)})
	}
	return nil
}
