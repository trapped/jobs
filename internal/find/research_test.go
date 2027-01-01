package find

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/trapped/jobs/internal/core"
)

func TestResearchInventory(t *testing.T) {
	const domestic = `{"PostId":"2102933913356910592","RecruitPostId":80882,"RecruitPostName":"混元视频工程师","CountryName":"China","LocationName":"Shanghai","Responsibility":"Research machine learning models with the team.","PostURL":"http://careers.tencent.com/jobdesc.html?postId=2102933913356910592","SourceID":1,"IsValid":true,"LastUpdateTime":"December 24,2026"}`
	const global = `{"PostId":"2136346268312723456","RecruitPostId":1333843829495992320,"RecruitPostName":"Hunyuan Engineer 108551","CountryName":"USA","LocationName":"Bellevue","Responsibility":"Develop production systems for multimodal models.","PostURL":"https:////tencent.wd1.myworkdayjobs.com/Tencent_Careers/job/US-Washington-Bellevue/Hunyuan-Engineer_R108551-2","SourceID":4,"IsValid":true}`
	const tn = `{"Code":200,"Data":{"Count":2,"Posts":[` + domestic + "," + global + `]}}`
	const lg = `{"status":200,"code":"00","data":{"pageSize":10,"page":1,"totalSize":1,"list":[{"seq":268,"greenId":"4623079005","jbrl":"Research Scientist - Chemicals","cont":"<p>Build and evaluate chemical engineering models for researchers.</p>","officeCd":"JDAAAA","prdStrtYmd":"20250131","prdEndYmd":"20991228","expsYn":"Y","langTp":"KR"}]}}`
	board := core.Board{Provider: "tech", Slug: "tencent"}
	tencent := fmt.Sprintf(tencentQuery, 1, 50)
	batch := readPages(t, board, map[string]string{tencent: tn})
	if !batch.Complete || len(batch.Ads) != 2 || batch.Ads[0].Native != "2102933913356910592" || batch.Ads[0].Job.URL != "https://careers.tencent.com/en-us/jobdesc.html?postId=2102933913356910592" || batch.Ads[1].Job.Title != "Hunyuan Engineer" || batch.Ads[1].Job.URL != tencentWorkday+"US-Washington-Bellevue/Hunyuan-Engineer_R108551-2" || batch.Ads[1].Job.Published != "" || batch.Ads[0].Job.Published != "" {
		t.Fatal(batch)
	}
	for _, raw := range []string{"https://careers.tencent.com/jobdesc.html?postId=2102933913356910592", batch.Ads[0].Job.URL} {
		if got, ok := discoveredBoard(raw); !ok || got != board {
			t.Fatal(got, ok)
		}
	}
	b := core.Board{Provider: "tech", Slug: "lgai"}
	lgEndpoint := fmt.Sprintf(lgQuery, 1, 10)
	res := readPages(t, b, map[string]string{lgEndpoint: lg})
	if !res.Complete || len(res.Ads) != 1 || res.Ads[0].Native != "4623079005" {
		t.Fatal(res)
	}
	role := res.Ads[0].Job
	if role.Location != "Magok, Seoul, South Korea" || role.Published != "2025-01-31" || role.Expires != "2099-12-28" || role.URL != lgCareers+"/view?seq=268" || strings.Contains(role.Description, "<p>") {
		t.Fatal(role)
	}
	if got, ok := discoveredBoard(role.URL); !ok || got != b {
		t.Fatal(got, ok)
	}

	for _, change := range [][2]string{{"20250131", "20250230"}, {"20250131", "21000101"}, {"JDAAAA", "unknown"}, {"4623079005", ""}, {"\"KR\"", "\"EN\""}, {"\"Y\"", "\"N\""}} {
		bad := strings.Replace(lg, change[0], change[1], 1)
		if jobs := readPages(t, b, map[string]string{lgEndpoint: bad}); jobs.Complete || len(jobs.Ads) != 0 || !jobs.Page.Partial {
			t.Fatal(change, jobs)
		}
	}
	ended := readPages(t, b, map[string]string{lgEndpoint: strings.Replace(lg, "20991228", "20250228", 1)})
	if !ended.Complete || len(ended.Ads) != 0 || len(ended.Page.IDs) != 1 {
		t.Fatal(ended)
	}
	for _, change := range [][2]string{{"postId=2102933913356910592", "postId=2102933913356910593"}, {"tencent.wd1.", "other.wd1."}, {"_R108551-2", "_R108551-2/submit"}, {"tencent.wd1.", "tencent.wd1.attacker."}, {"IsValid\":true", "IsValid\":false"}, {"SourceID\":1", "SourceID\":3"}, {"jobdesc.html", "search.html"}, {"80882", "0"}, {"Tencent_Careers/job", "Tencent_Careers/job/.."}} {
		bad := strings.Replace(tn, change[0], change[1], 1)
		if jobs := readPages(t, board, map[string]string{tencent: bad}); jobs.Complete || len(jobs.Ads) != 1 || !jobs.Page.Partial {
			t.Fatal(change, jobs)
		}
	}
	for _, tc := range []struct {
		b    core.Board
		body string
	}{{board, strings.Replace(tn, "200", "201", 1)}, {board, strings.Replace(tn, `"Count":2`, `"Count":4`, 1)}, {board, `{"Code":200,"Data":{"Count":0}}`}, {b, strings.Replace(lg, `"page":1`, `"page":2`, 1)}, {b, strings.Replace(lg, `"pageSize":10`, `"pageSize":9`, 1)}} {
		c := New("")
		c.Public.Transport = transport(func(*http.Request) (*http.Response, error) { return mockPage(http.StatusOK, tc.body), nil })
		if jobs, e := c.Board(t.Context(), tc.b); e == nil || jobs.Complete || len(jobs.Ads) > 0 {
			t.Fatal(jobs, e)
		}
	}
}
func TestNumberedPageBoundaries(t *testing.T) {
	for _, tc := range []struct {
		offset, count, total, next int
		partial                    bool
	}{{0, 50, 53, 50, false}, {50, 3, 53, 0, false}, {50, 0, 49, 0, true}, {0, 0, 0, 0, false}} {
		v := visit{batch: Batch{Page: &Page{}}}
		if err := v.numberedPage(tc.offset, 50, tc.count, &tc.total); err != nil || v.batch.NextOffset != tc.next || v.batch.Page.Partial != tc.partial || v.batch.Page.Total != tc.total {
			t.Fatal(tc, v.batch, err)
		}
	}
}
