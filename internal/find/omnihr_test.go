package find

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestOmniOriginsAndPuckAliases(t *testing.T) {
	b := core.Board{Provider: "omnihr", Slug: "studio"}
	const puck = "https://app.careerpuck.com/job-board/"
	for raw, want := range map[string]core.Board{
		"https://studio.recruit.omnihr.co/careers":                        b,
		"https://studio.recruit.omnihr.co/careers/process-engineer":       b,
		"https://studio.recruit.omnihr.co/job-openings":                   b,
		"https://jobs.recruit.omnihr.co/studio/process-engineer/view-job": b,
		puck + "academia/job/" + sampleUUID:                               {Provider: "ashby", Slug: "academia"},
		puck + "color-health":                                             {Provider: "ashby", Slug: "color-health"},
		puck + "healthsherpa/job/" + sampleUUID:                           {Provider: "ashby", Slug: "healthsherpa"},
		puck + "SKIMS/job/632134":                                         {Provider: "pinpoint", Slug: "skims"},
		puck + "lyft/job/8971712002":                                      {Provider: "greenhouse", Slug: "lyft"},
	} {
		got, ok := discoveredBoard(raw)
		again, back := discoveredBoard(BoardURL(want))
		if !ok || got != want || !back || again != want {
			t.Errorf("%s became %+v then %+v", raw, got, again)
		}
	}
	for _, raw := range []string{"https://jobs.recruit.omnihr.co/careers", "https://api.recruit.omnihr.co/careers", "https://a.b.recruit.omnihr.co/careers", "https://studio.recruit.omnihr.co.example.com/careers", "https://jobs.recruit.omnihr.co/studio/careers/apply", "https://jobs.recruit.omnihr.co/studio/../view-job", "https://studio.recruit.omnihr.co/api/v1/careers", puck + "unconfirmed", puck + "SKIMS/job/apply", puck + "academia/job/" + sampleUUID + "/apply"} {
		if b, ok := discoveredBoard(raw); ok {
			t.Errorf("accepted %s as %+v", raw, b)
		}
	}
}

const omniIndex = `<script id="__NEXT_DATA__" type="application/json">{"page":"/careers","props":{"pageProps":{"status_code":200,"canonicalUrl":"https://studio.recruit.omnihr.co/careers","job_data":%s}}}</script>`
const omniList = `{"client_slug":"studio","career_page":{"id":12,"client_name":"Studio"},"jobs_count":%d,"next_page":%s,"jobs":[%s]}`

func omniRow(i int) string {
	return fmt.Sprintf(`{"slug":"process-%d","job_title":"Process Engineer","city_country":"Singapore, Singapore"}`, i)
}
func omniJob(i int) string {
	return fmt.Sprintf(`<script id="__NEXT_DATA__" type="application/json">{"page":"/[client_slug]/[slug]/view-job","query":{"client_slug":"studio","slug":"process-%[1]d"},"props":{"pageProps":{"status_code":200,"advert_job":{"id":12,"preview_advert":false,"job_details":{
 "id":%[1]d,"client_slug":"studio","client_name":"Studio","title":"Process Engineer","slug":"process-%[1]d","published":true,"can_submited_candidate":true,
 "google_for_job_data":{"@type":"JobPosting","identifier":{"value":"%[1]d","name":"Studio"},"title":"Process Engineer","description":"Manage process manufacturing equipment and chemical development projects.","hiringOrganization":{"name":"Studio"},"datePosted":"1999-02-20","validThrough":"2050-08-03"}
 }}}}}</script>`, i)
}
func TestOmniPublishedDetails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "omnihr", Slug: "studio"}
		const url = "https://jobs.recruit.omnihr.co/studio/process-1/view-job"
		index := fmt.Sprintf(omniIndex, fmt.Sprintf(omniList, 1, "null", omniRow(1)))
		good := omniJob(1)
		read := func(s string) Batch { return readPages(t, b, map[string]string{BoardURL(b): index, url: s}) }
		batch := read(good)
		if !batch.Complete || len(batch.Ads) != 1 || batch.Ads[0].Native != "1" || batch.Ads[0].Job.Location != "Singapore" || batch.Ads[0].Job.Expires != "2050-08-03" || batch.Ads[0].Job.URL != url {
			t.Fatal(batch)
		}
		expired := read(strings.Replace(good, "2050-08-03", "1999-04-04", 1))
		if !expired.Complete || len(expired.Ads) != 0 || len(expired.Page.IDs) != 1 {
			t.Fatal(expired)
		}
		for _, pair := range [][2]string{
			{`"id":12`, `"id":19`},
			{`"value":"1"`, `"value":"8"`},
			{`"published":true`, `"published":false`},
			{`"can_submited_candidate":true`, `"can_submited_candidate":false`},
			{`"preview_advert":false`, `"preview_advert":true`},
			{"process-1", "another-job"}, {"studio", "foreign"}, {"Studio", "Foreign"}, {"Process Engineer", "Other title"}, {"JobPosting", "ItemList"}, {"2050-08-03", "unknown"},
		} {
			bad := read(strings.Replace(good, pair[0], pair[1], 1))
			if bad.Complete || len(bad.Ads) != 0 || !bad.Page.Partial {
				t.Errorf("%s was accepted", pair[1])
			}
		}
	})
}
func TestOmniViewMoreJobs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "omnihr", Slug: "studio"}
		var rows []string
		pages := map[string]string{}
		for i := 1; i <= 7; i++ {
			if i <= 6 {
				rows = append(rows, omniRow(i))
			}
			pages[fmt.Sprintf("https://jobs.recruit.omnihr.co/studio/process-%d/view-job", i)] = omniJob(i)
		}
		pages[BoardURL(b)] = fmt.Sprintf(omniIndex, fmt.Sprintf(omniList, 7, "2", strings.Join(rows, ",")))
		c := New("")
		second := fmt.Sprintf(omniList, 7, "null", omniRow(7))
		more := 0
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			if r.Method == "POST" && r.URL.String() == "https://studio.recruit.omnihr.co/api/v1/careers" {
				raw, err := io.ReadAll(r.Body)
				if err != nil || string(raw) != `{"search_text":"","location_text":"","job_type":"","remote":false,"page":2,"host_name":"studio.recruit.omnihr.co","isFrame":false}` {
					t.Fatal("unexpected pagination request")
				}
				more++
				return mockPage(200, second), nil
			}
			if r.Method != "GET" || pages[r.URL.String()] == "" {
				t.Fatal(r.Method, r.URL)
			}
			return mockPage(200, pages[r.URL.String()]), nil
		})
		all, err := c.Board(t.Context(), b)
		if err != nil || !all.Complete || len(all.Ads) != 7 || more != 1 {
			t.Fatal(err, all)
		}
		second = strings.Replace(second, `"id":12`, `"id":55`, 1)
		partial, err := c.Board(t.Context(), b)
		if err == nil || partial.Complete || len(partial.Ads) != 6 || partial.NextOffset != 6 {
			t.Fatal(err, partial)
		}
	})
}
