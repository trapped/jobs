package find

import (
	"fmt"
	"html"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestTalentioBoards(t *testing.T) {
	const base = "https://open.talentio.com/r/1/c/"
	b := core.Board{Provider: "talentio", Slug: "preferred.4618"}
	for _, link := range []string{"preferred/homes/4618", "preferred/homes/4679", "preferred/pages/123"} {
		if got, ok := discoveredBoard(base + link); !ok || got != b || BoardURL(got) != base+"preferred/homes/4618" {
			t.Fatal(link, got, ok)
		}
	}
	if got, ok := discoveredBoard(base + "example/homes/4"); !ok || got.Slug != "example.4" || BoardURL(got) != base+"example/homes/4" {
		t.Fatal(got, ok)
	}
	for _, link := range []string{"example/pages/9", "preferred/homes/89", "preferred/pages/9/apply", "example/homes/01", "preferred/pages/%31", "example/homes/1/preview"} {
		if got, ok := discoveredBoard(base + link); ok {
			t.Fatal(got, link)
		}
	}
	if (Member{Domain: "preferred.com"}).matchesBoard(b) || !(Member{Domain: "preferred.jp"}).matchesBoard(b) {
		t.Fatal("tenant binding")
	}
}

func TestTalentioInventory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "talentio", Slug: "preferred.4618"}
		s := talentioSites["preferred"]
		link := s.root() + "pages/44"
		doc := func(view, title, canonical, raw string) string {
			return `<meta property="og:url" content="` + canonical + `"><meta property="og:title" content="` + title + " / " + s.label + `"><div data-react-class="` + view + "/index." + view + `" data-react-props="` + html.EscapeString(raw) + `"></div>`
		}
		const title = "Research Engineer"
		ref := `"id":44,"requisitionId":73,"formId":8,"name":"` + title + `","publishedUrl":"` + link + `","publishedApplyUrl":"` + link + `/apply"`
		pages := map[string]string{}
		for _, id := range s.homes {
			u := s.root() + "homes/" + id
			// One posting appears in several languages and sections.
			row := `{` + ref + `,"requisition":{"id":73}}`
			index := fmt.Sprintf(`{"previewMode":false,"recruitmentOpenPageHome":{"id":%s,"name":"Careers","publishedUrl":"%s","recruitmentPageGroups":[{"recruitmentOpenPages":[%s,%s]}]}}`, id, u, row, row)
			pages[u] = doc("RecruitmentOpenPageHomeView", "Careers", u, index)
		}
		detail := `{"companyId":2937,"previewMode":false,"recruitmentOpenPage":{` + ref + `,
  "requisitionDetails":[{"selected":true,"name":"Duties","value":"` + sampleDescription + `"},{"name":"Internal","selected":false,"value":"Hidden"}],
  "jobDescriptionDetails":[{"selected":true,"name":"勤務地","value":["東京都港区","顧客訪問・出張"]},{"selected":true,"name":"Work style","value":"ハイブリッド勤務"},{"selected":true,"name":"Employment status","value":"Full-time regular employment"}]}}`
		read := func(raw string) Batch {
			pages[link] = doc("RecruitmentOpenPageView", title, link, raw)
			return readPages(t, b, pages)
		}
		batch := read(detail)
		if !batch.Complete || len(batch.Ads) != 1 || batch.Page.Total != 1 || batch.Ads[0].Native != "44" {
			t.Fatal(batch)
		}
		j := batch.Ads[0].Job
		if j.Company != s.name || j.Title != title || j.Location != "東京都港区" || j.URL != link || j.Work != "hybrid" || j.Areas != "Tokyo, Japan" || j.Contract != "full-time" || !strings.Contains(j.Description, sampleDescription) || strings.Contains(j.Description, "Hidden") {
			t.Fatal(j)
		}
		noCity := read(strings.Replace(detail, `["東京都港区","顧客訪問・出張"]`, "[]", 1))
		if len(noCity.Ads) != 1 || noCity.Ads[0].Job.Location != "" || noCity.Ads[0].Job.Areas != "" || noCity.Ads[0].Job.Work != "hybrid" {
			t.Fatal(noCity)
		}
		for _, m := range [][2]string{{"2937", "2001"}, {"false", "true"}, {title, "Wrong"}, {"73", "72"}, {`"formId":8`, `"formId":2`}, {"/apply", "/preview"}, {link, link + "1"}, {"requisitionDetails", "inactive"}} {
			bad := read(strings.Replace(detail, m[0], m[1], 1))
			if bad.Complete || !bad.Page.Partial || len(bad.Ads) != 0 {
				t.Fatal(m, bad)
			}
		}
	})
}
