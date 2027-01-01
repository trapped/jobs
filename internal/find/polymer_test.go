package find

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestPolymerEvidence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		board := core.Board{Provider: "polymer", Slug: "workshop"}
		const index = polymerBase + "workshop/jobs"
		const raw = `"id":731,"job_id":731,"hash_id":"abCD34efGH56","title":"Safety & Operations","organization_name":"Workshop","job_post_url":"https://jobs.polymer.co/workshop/731","published_at":"1998-02-01T04:17:02.244Z"`
		const detail = `{` + raw + `,"job_application_description_url":"https://jobs.polymer.co/workshop/731","archived_at":null,"kind_pretty":"Full-time","remoteness_pretty":"No remote","country":"US","display_location":"Boston, MA","description":"<p>` + sampleDescription + `</p>"}`
		list := func(page int, ref string) string {
			next := "null"
			if page == 1 {
				next = "2"
			}
			return fmt.Sprintf(`{"items":[{%s,"salary_pretty":"87.5K - 125K USD a year"}],"meta":{"page":%d,"total":2,"is_last":%t,"is_first":%t,"next_page":%s,"count":2,"organization_name":"Workshop"}}`, strings.Replace(ref, "&", "&amp;", 1), page, page == 2, page == 1, next)
		}
		second := func(s string) string { return strings.ReplaceAll(s, "731", "932") }
		pages := map[string]string{index: list(1, raw), index + "?page=2": list(2, second(raw)), index + "/731": detail, index + "/932": second(detail)}
		batch := readPages(t, board, pages)
		if !batch.Complete || len(batch.Ads) != 2 || batch.Ads[0].Native != "731" || batch.Ads[1].Native != "932" {
			t.Fatal(batch)
		}
		j := batch.Ads[0].Job
		if j.Company != "Workshop" || j.Title != "Safety & Operations" || j.Work != "onsite" || j.Location != "Boston, MA · United States" || j.Pay.Low != 87500 || j.Pay.High != 125000 || j.Published != "1998-02-01" || !strings.Contains(j.Description, sampleDescription) {
			t.Fatal(j)
		}
		for _, pair := range [][2]string{{"731", "812"}, {"abCD34efGH56", "aBCD34efGH56"}, {"Safety", "Risk"}, {"Workshop", "Other"}, {"workshop/731", "another/731"}, {`"archived_at":null`, `"archived_at":"2026-03-19"`}, {`"archived_at":null`, `"closed_at":null`}, {sampleDescription, ""}} {
			pages[index+"/731"] = strings.Replace(detail, pair[0], pair[1], 1)
			if b := readPages(t, board, pages); b.Complete || len(b.Ads) != 1 || b.Ads[0].Native != "932" {
				t.Fatal(pair, b)
			}
		}
		for _, pair := range [][2]string{{"workshop/731", "other/731"}, {"jobs.polymer.co", "jobs.polymer.co.example"}, {`"id":731`, `"id":123`}, {`"next_page":2`, `"next_page":1`}} {
			client := New("")
			client.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != index {
					t.Fatalf("unproven target %s", r.URL)
				}
				return mockPage(200, strings.Replace(list(1, raw), pair[0], pair[1], 1)), nil
			})
			if _, e := client.Board(t.Context(), board); e == nil {
				t.Fatal("unproven board", pair)
			}
		}
	})
}
func TestPolymerDiscovery(t *testing.T) {
	b := core.Board{Provider: "polymer", Slug: "valar-labs"}
	for _, link := range []string{"https://jobs.polymer.co/valar-labs/12345", "https://jobs.valarlabs.com/12345", polymerBase + "valar-labs/jobs"} {
		if got, ok := discoveredBoard(link); !ok || got != b {
			t.Fatal(link, got, ok)
		}
	}
	if BoardURL(b) != "https://jobs.valarlabs.com" {
		t.Fatal(BoardURL(b))
	}
	root, _ := url.Parse("https://jobs.example.org/")
	sites, _, _ := employerLinks([]byte(`<script>
   window.APP_JOBBOARD_ROOT_URL = "https://jobs.polymer.co";
   window.CAREERS_PAGE_SLUG = "valar-labs";
 </script>`), root)
	if !slices.Equal(sites, []core.Board{b}) {
		t.Fatal(sites)
	}
	for _, s := range []string{"100K USD", "100K - 120K USD a month", "125K - 100K EUR a year", "100K - 150K a year"} {
		if polymerPay(s).Low != 0 {
			t.Fatal(s)
		}
	}
	for _, domain := range []string{"pascal.trade", "pascalailabs.com"} {
		if (Member{Domain: domain, Name: "Pascal"}).matchesBoard(core.Board{Provider: "polymer", Slug: "pascal"}) {
			t.Fatal(domain)
		}
	}
}
