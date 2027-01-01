package find

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

const kakaoCareers = "https://careers.kakao.com/jobs"
const kakaoIndex = "https://careers.kakao.com/public/api/job-list?skillSet=&part=%s&company=KAKAO&keyword=&employeeType=&page=%d"

var kakaoParts = [...]string{"TECHNOLOGY", "BUSINESS_SERVICES", "DESIGN", "STAFF"}

type kakaoPage struct {
	Counts []struct {
		Group string `json:"jobType"`
		Count *int   `json:"jobCount"`
	} `json:"jobTypeCountDtoList"`
	Jobs  []kakaoJob `json:"jobList"`
	Count *int       `json:"totalJobCount"`
	Pages *int       `json:"totalPage"`
}

type kakaoJob struct {
	Code           string `json:"realId"`
	ID             int    `json:"jobOfferId"`
	Company        string `json:"companyNameEn"`
	Account        string `json:"companyCodeId"`
	Group          string `json:"jobPart"`
	Active         *bool  `json:"useFlag"`
	Private        *bool  `json:"privateFlag"`
	Closed         *bool  `json:"closeFlag"`
	Blocked        *bool  `json:"notApplyFlag"`
	Status         string `json:"statusCode"`
	Title          string `json:"jobOfferTitle"`
	Place          string `json:"locationName"`
	EnglishPlace   string `json:"locationNameEn"`
	PlaceID        string `json:"locationCodeId"`
	Contract       string `json:"employeeTypeNameEn"`
	Introduction   string `json:"introduction"`
	Duties         string `json:"workContentDesc"`
	Qualifications string `json:"qualification"`
	End            string `json:"resumeSubmissionEndDatetime"`
}

func (r kakaoJob) posting(group string) (core.Listing, bool) {
	if r.ID < 1 || r.Code != "P-"+strconv.Itoa(r.ID) || r.Account != "dk" || strings.TrimSpace(r.Company) != "Kakao Corp" || r.Group != group ||
		r.Active == nil || r.Private == nil || r.Closed == nil || r.Blocked == nil {
		return core.Listing{}, false
	}
	// A closing flag can be true even while the public index says PROGRESS.
	if !*r.Active || *r.Private || *r.Closed || *r.Blocked || strings.Contains(r.Title, "인재풀") {
		return core.Listing{}, true
	}
	if r.Status != "PROGRESS" {
		return core.Listing{}, false
	}
	var expires string
	if r.End != "" {
		end, e := time.ParseInLocation("2006-01-02T15:04:05", r.End, koreaStandard)
		if e != nil {
			return core.Listing{}, false
		}
		if !time.Now().Before(end) {
			return core.Listing{}, true
		}
		expires = end.UTC().Format(time.DateOnly)
	}
	j := core.Listing{Title: r.Title, Company: "Kakao", URL: kakaoCareers + "/" + r.Code, Location: strings.TrimSpace(r.Place), Contract: contract(r.Contract), Expires: expires}
	if r.Contract == "Seasonal" {
		j.Contract = "contract"
	}
	if r.PlaceID == "PANGYO" && r.EnglishPlace == "Pangyo" && j.Location == "판교" {
		j.Location = "Pangyo (판교), South Korea"
	}
	// The ALL location means the employer did not require a place. Keep
	// the original wording, without inferring an office or remote work.
	if strings.TrimSpace(text(r.Duties)) == "" {
		return core.Listing{}, false
	}
	j.Description = text(strings.Join([]string{r.Introduction, r.Duties, r.Qualifications}, "<br>"))
	return j, true
}

// The default public page contains only technology jobs. Each department
// publishes both its own total and counts for all tabs. Require the totals
// to agree across pages before treating omissions as evidence of closure.
func (v *visit) kakao() error {
	const size = 15
	counts := map[string]int{}
	seen := map[string]bool{}
	for _, group := range kakaoParts {
		for page := 1; ; page++ {
			if page > 12 {
				return ErrFeed
			}
			data, err := v.get(fmt.Sprintf(kakaoIndex, group, page))
			if err != nil {
				return err
			}
			var p kakaoPage
			if json.Unmarshal(data, &p) != nil || p.Count == nil || p.Pages == nil || p.Jobs == nil || len(p.Counts) != len(kakaoParts) {
				return ErrFeed
			}
			first := len(counts) == 0
			current := map[string]bool{}
			for _, c := range p.Counts {
				if c.Count == nil || *c.Count < 0 || *c.Count > 12*size || !slices.Contains(kakaoParts[:], c.Group) || current[c.Group] {
					return ErrFeed
				}
				current[c.Group] = true
				if first {
					counts[c.Group] = *c.Count
					v.batch.Page.Total += *c.Count
				} else if counts[c.Group] != *c.Count {
					return ErrFeed
				}
			}
			total := counts[group]
			pages := (total + size - 1) / size
			if *p.Count != total || (*p.Pages != pages && !(total == 0 && *p.Pages == 1)) || len(p.Jobs) != min(size, total-(page-1)*size) {
				return ErrFeed
			}
			for _, row := range p.Jobs {
				if seen[row.Code] {
					return ErrFeed
				}
				seen[row.Code] = true
				j, ok := row.posting(group)
				if !ok {
					v.batch.Page.Partial = true
					continue
				}
				v.record(row.Code, j)
			}
			if page >= pages {
				break
			}
		}
	}
	return nil
}
