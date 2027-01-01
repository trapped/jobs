package find

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestNaverCrossposts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "naver"}
		const root = "https://recruit.navercorp.com/rcrt/"
		const title = "[NAVER] Research Engineer"
		const start = "1999.12.28 10:00:00"
		const end = "2000.01.01 10:00:00"
		const link = root + "view.do?annoId=30005740"
		row := func(n int, code, name, role, hidden string) string {
			return fmt.Sprintf(`{"annoId":%d,"sysCompanyCd":"%s","sysCompanyCdNm":"%s","annoSubject":"%s","stateCd":"0040","hideApplyBtnYn":"%s","staYmdTime":"%s","endYmdTime":"%s","jobDetailLink":"%sview.do?annoId=%d"}`, n, code, name, role, hidden, start, end, root, n)
		}
		list := `{"result":"Y","totalSize":4,"list":[` + strings.Join([]string{
			row(30005740, "KR", "NAVER", title, "N"),
			row(30005741, "NL", "NAVER LABS", "Frontend Engineer", "N"),
			row(30005742, "KR", "NAVER", "상시 인재풀", "N"),
			row(30005743, "KR", "NAVER", "Engineering Open Day", "Y"),
		}, ",") + `]}`
		page := `<meta property="og:title" content="NAVER Careers">
 <script type="application/ld+json">{"@type":"WebSite"}</script>
 <script type="application/ld+json">{"@type":"JobPosting","title":"` + title + `","description":"","hiringOrganization":{"name":"NAVER"},"datePosted":"` + start + `","validThrough":"` + end + `","employmentType":["FULL_TIME"],"jobLocation":{"address":{"streetAddress":"경기도 성남시 분당구"}}}</script>
 <input type="hidden" name="annoId" value="30005740">
 <h4 class="card_title">` + title + `</h4>
 <div class="detail_wrap"><div class="detail_box"><h4>Duties</h4><p>` + sampleDescription + `</p></div></div>
 <a class="full_link active" onclick="apply();">Apply</a>`
		read := func(data string) Batch {
			return readPages(t, b, map[string]string{root + "loadJobList.do?firstIndex=0": list, link + "&lang=ko": data})
		}
		if got, ok := discoveredBoard(link); !ok || got != b || BoardURL(b) != root+"list.do" {
			t.Fatal(got, ok)
		}
		batch := read(page)
		if !batch.Complete || len(batch.Ads) != 1 || len(batch.Page.IDs) != 4 || batch.Ads[0].Native != "30005740" {
			t.Fatal(batch)
		}
		j := batch.Ads[0].Job
		if j.Title != title || j.Company != "NAVER" || j.Contract != "full-time" || !strings.Contains(j.Description, sampleDescription) || j.Areas != "Seongnam, Gyeonggi, South Korea" || j.Published != "1999-12-28" || j.Expires != "2000-01-01" {
			t.Fatal(j)
		}
		for _, m := range [][2]string{{"30005740", "30005850"}, {"active", "disabled"}, {title, "Wrong role"}, {`"name":"NAVER"`, `"name":"NAVER LABS"`}, {"detail_wrap", "other"}, {end, start}, {"JobPosting", "WebSite"}} {
			bad := read(strings.Replace(page, m[0], m[1], 1))
			if bad.Complete || len(bad.Ads) != 0 || !bad.Page.Partial {
				t.Fatal(m, bad)
			}
		}
		// The Korean deadline is 01:00 UTC. An expired job is accounted for
		// without reading it again or treating adjacent roles as missing.
		list = strings.ReplaceAll(list, end, "2000.01.01 08:59:59")
		ended := read(page)
		if !ended.Complete || len(ended.Ads) != 0 {
			t.Fatal(ended)
		}
	})
}

func TestNaverEmpty(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "naverfinancial"}
		s, _ := naverCompany(b.Slug)
		body := `<meta property="og:title" content="NAVER FINANCIAL Careers"><p class="result_text">진행 중인 공고가 없습니다.</p>`
		got := readPages(t, b, map[string]string{s.root() + "loadJobList.do?firstIndex=0": `{"result":"N","list":[],"totalSize":0}`, BoardURL(b): body})
		if len(got.Ads) != 0 || !got.Complete {
			t.Fatal(got)
		}
		for _, bad := range []string{"", body + `<a class="card_link"></a>`, strings.Replace(body, "NAVER FINANCIAL", "NAVER", 1)} {
			if s.empty([]byte(bad)) {
				t.Fatal("unconfirmed empty board")
			}
		}
	})
}
