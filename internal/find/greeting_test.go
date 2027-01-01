package find

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestGreetingBoard(t *testing.T) {
	b := core.Board{Provider: "greeting", Slug: "upstage"}
	const base = "https://careers.upstage.ai"
	for _, path := range []string{"", "/ko/", "/ko/upstage", "/ko/o/215"} {
		if board, ok := discoveredBoard(base + path); !ok || board != b || BoardURL(board) != base+"/ko/upstage" {
			t.Fatal(path, board, ok)
		}
	}
	for _, path := range []string{".example/ko/upstage", "/ko/o/0", "/ko/o/9/apply", "/ko/other", "/ko/o/%31"} {
		if board, ok := discoveredBoard(base + path); ok {
			t.Fatal(board, path)
		}
	}
	if !(Member{Domain: "upstage.ai"}).matchesBoard(b) || (Member{Domain: "upstage.com"}).matchesBoard(b) {
		t.Fatal("employer attribution")
	}
}

func TestGreetingOpening(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "greeting", Slug: "upstage"}
		const title = "Chemical Engineer"
		const ref = `"title":"` + title + `","deploy":true,"openingId":11,"openDate":"1999-12-15T12:00:00Z","dueDate":null`
		const link = "https://careers.upstage.ai/ko/o/11"
		doc := func(route, keys, query, data string) string {
			return fmt.Sprintf(`<script id="__NEXT_DATA__" type="application/json">{"page":"%s","props":{"pageProps":{
 "host":"careers.upstage.ai","careerBootInfo":{"active":true,"customDomain":"careers.upstage.ai"},
 "careerBaseInfo":{"workspace":{"id":17060,"name":"Upstage"}},%s,
 "dehydratedState":{"queries":[{"queryKey":["unrelated"],"state":{"status":"success","data":false}},{"queryKey":%s,"state":{"status":"success","data":%s}}]}}}}</script>`, route, keys, query, data)
		}
		index := `<a href="/ko/o/11"><span>` + title + `</span><span>Upstage</span></a>` + doc("/[locale]/[page]", `"pageId":"4825b3b8-d356-4fb2-a4f5-3b9037a922d7"`, `["openings"]`, `[{`+ref+`,"group":{"name":"Upstage"}}]`)
		detail := doc("/[locale]/o/[openingId]", `"openingId":11`, `["career","getOpeningById",{"openingId":11,"workspaceId":17060}]`, `{"success":true,"data":{"groupInfo":{"name":"Upstage","groupId":17060},"redirect":false,"openingsInfo":{`+ref+`,"useApplicationForm":true,"status":"OPEN","detail":"<p>`+sampleDescription+`</p><p>Anywhere On Earth But Together! ‘어디서든’</p>"},"jobPositionSetting":{"jobPositions":[{"workspacePlace":null,"jobPositionEmployment":{"employmentType":"FULL_TIME_WORKER"}}]}}}`)
		read := func(raw string) Batch { return readPages(t, b, map[string]string{BoardURL(b): index, link: raw}) }
		batch := read(detail)
		if !batch.Complete || len(batch.Ads) != 1 || batch.Ads[0].Native != "11" {
			t.Fatal(batch)
		}
		j := batch.Ads[0].Job
		if j.Work != "remote" || j.Contract != "full-time" || j.Company != "Upstage" || j.Title != title || j.Location != "" || j.URL != link || j.Published != "1999-12-15" || !strings.HasPrefix(j.Description, sampleDescription) {
			t.Fatal(j)
		}
		office := read(strings.Replace(detail, `"workspacePlace":null`, `"workspacePlace":{"place":"일본 도쿄도","location":"Tokyo Office","workFromHome":false}`, 1))
		if len(office.Ads) != 1 || office.Ads[0].Job.Areas != "Tokyo, Japan" || office.Ads[0].Job.Work != "unknown" {
			t.Fatal(office)
		}
		for _, m := range [][2]string{{"OPEN", "CLOSED"}, {"Upstage", "Another firm"}, {title, "Wrong"}, {`"workspaceId":17060`, `"workspaceId":99`}, {`"openingId":11`, `"openingId":8`}, {"1999", "1998"}, {`"redirect":false`, `"redirect":true`}, {`"active":true`, `"active":false`}, {`"deploy":true`, `"deploy":false`}, {"careers.upstage.ai", "other.example"}, {"getOpeningById", "other"}, {"Anywhere On Earth", ""}} {
			bad := read(strings.Replace(detail, m[0], m[1], 1))
			if bad.Complete || !bad.Page.Partial || len(bad.Ads) != 0 {
				t.Fatal(m, bad)
			}
		}
		s := greetingSites[b.Slug]
		for _, m := range [][2]string{{"/ko/o/11", "/ko/o/12"}, {title, "Another role"}, {"4825b3b8", "other"}, {"openings", "past"}, {"17060", "1"}, {`"deploy":true`, `"deploy":false`}} {
			if _, err := s.inventory([]byte(strings.Replace(index, m[0], m[1], 1))); err == nil {
				t.Fatal(m)
			}
		}
	})
}
