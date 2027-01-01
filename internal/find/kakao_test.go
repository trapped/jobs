package find

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestKakaoDepartments(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "kakao"}
		const counts = `[{"jobType":"TECHNOLOGY","jobCount":1},{"jobType":"BUSINESS_SERVICES","jobCount":16},{"jobType":"DESIGN","jobCount":0},{"jobType":"STAFF","jobCount":0}]`
		const job = `{"realId":"P-%[1]d","jobOfferId":%[1]d,"companyCodeId":"dk","companyNameEn":" Kakao Corp","jobPart":"%[2]s","privateFlag":false,"closeFlag":%[3]t,"notApplyFlag":false,"statusCode":"PROGRESS","useFlag":true,"jobOfferTitle":"Foundation Model Research Engineer","workContentDesc":"Train and evaluate a new family of language models.","locationCodeId":"PANGYO","locationNameEn":"Pangyo","locationName":"판교","employeeTypeNameEn":"Full Time"}`
		fixture := map[string]string{}
		for i, group := range kakaoParts {
			total := []int{1, 16, 0, 0}[i]
			pages := (total + 14) / 15
			for n := 1; n <= max(pages, 1); n++ {
				var rows []string
				for slot := 15 * (n - 1); slot < min(15*n, total); slot++ {
					rows = append(rows, fmt.Sprintf(job, 100*(i+1)+slot, group, slot == 0 && i == 1))
				}
				fixture[fmt.Sprintf(kakaoIndex, group, n)] = fmt.Sprintf(`{"jobList":[%s],"jobTypeCountDtoList":%s,"totalJobCount":%d,"totalPage":%d}`, strings.Join(rows, ","), counts, total, pages)
			}
		}
		x := readPages(t, b, fixture)
		if !x.Complete || len(x.Page.IDs) != 17 || len(x.Ads) != 16 || x.Ads[0].Job.Location != "Pangyo (판교), South Korea" || x.Ads[0].Job.Contract != "full-time" || x.Ads[1].Native != "P-201" || x.Ads[15].Native != "P-215" {
			t.Fatal("wrong inventory or a closed posting was included")
		}
		if got, ok := discoveredBoard(x.Ads[0].Job.URL); !ok || got != b {
			t.Fatal(got, ok)
		}
		client := New("")
		client.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			data := fixture[r.URL.String()]
			if r.URL.Query().Get("page") == "2" {
				data = strings.Replace(data, `"jobCount":16`, `"jobCount":15`, 1)
			}
			return mockPage(200, data), nil
		})
		if x, e := client.Board(t.Context(), b); e == nil || x.Complete || len(x.Ads) != 15 {
			t.Fatal("unstable counts invalidated the good rows or certified removals", len(x.Ads), e)
		}
	})
}

func TestKakaoEvidence(t *testing.T) {
	yes, no := true, false
	good := kakaoJob{Code: "P-9", ID: 9, Account: "dk", Company: "Kakao Corp", Group: "DESIGN", Active: &yes, Status: "PROGRESS", Title: "Product Designer", Duties: "Design tools for professional artists and illustrators.", Place: "장소 무관", PlaceID: "ALL", EnglishPlace: "All", Private: &no, Closed: &no, Blocked: &no}
	j, ok := good.posting("DESIGN")
	if !ok || j.URL != kakaoCareers+"/P-9" || j.Location != good.Place || j.Work == "remote" {
		t.Fatal(j, ok)
	}
	for _, change := range []func(*kakaoJob){
		func(x *kakaoJob) { x.Code = "P-19" }, func(x *kakaoJob) { x.Account = "other" }, func(x *kakaoJob) { x.Group = "STAFF" },
		func(x *kakaoJob) { x.Duties = "" }, func(x *kakaoJob) { x.Private = nil }, func(x *kakaoJob) { x.Closed = nil },
		func(x *kakaoJob) { x.End = "invalid" }, func(x *kakaoJob) { x.Active = nil }, func(x *kakaoJob) { x.Status = "UNKNOWN" },
	} {
		r := good
		change(&r)
		if j, ok := r.posting("DESIGN"); ok || j.URL != "" {
			t.Fatal(r.Code, j)
		}
	}
	for _, change := range []func(*kakaoJob){
		func(x *kakaoJob) { x.Closed = &yes }, func(x *kakaoJob) { x.Blocked = &yes }, func(x *kakaoJob) { x.Private = &yes },
		func(x *kakaoJob) { x.Active = &no }, func(x *kakaoJob) { x.End = "2020-05-01T10:00:00" }, func(x *kakaoJob) { x.Title = "인재풀" },
	} {
		r := good
		change(&r)
		if j, ok := r.posting("DESIGN"); !ok || j.URL != "" {
			t.Fatal(r.Code, j)
		}
	}
}
