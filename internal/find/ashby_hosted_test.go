package find

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/trapped/jobs/internal/core"
)

const (
	hostedAPI    = "https://api.ashbyhq.com/posting-api/job-board/Sample?includeCompensation=true"
	hostedHome   = "https://jobs.ashbyhq.com/Sample"
	hostedJob    = hostedHome + "/" + examplePosition
	hostedOrg    = `"organization":{"organizationId":"cbda8c78-3751-4efb-9727-0bcda45e77de","name":"Sample Labs","hostedJobsPageSlug":"Sample","isDemoOrg":false,"allowJobPostIndexing":true}`
	hostedRef    = `"id":"` + examplePosition + `","title":"Research Engineer","locationName":"Spain","workplaceType":"Remote","employmentType":"FullTime"`
	hostedRow    = `{` + hostedRef + `,"secondaryLocations":[{"locationName":"Portugal"}]}`
	hostedList   = `<meta property="og:url" content="` + hostedHome + `"><script>window.__appData = {` + hostedOrg + `,"jobBoard":{"stealthAccess":false,"jobPostings":[` + hostedRow + `]}}; other();</script>`
	hostedDetail = `<meta property="og:url" content="` + hostedJob + `">
<script>window.__appData = {` + hostedOrg + `,"posting":{` + hostedRef + `,"isListed":true,"isConfidential":false,"descriptionHtml":"` + sampleDescription + `","applicationDeadline":"2099-01-02T00:00:00Z","secondaryLocationNames":["Portugal"]}};</script>
<script type="application/ld+json">{"@type":"JobPosting","identifier":{"value":"` + examplePosition + `"},"title":"Research Engineer","description":"` + sampleDescription + `","datePosted":"1999-08-03","hiringOrganization":{"name":"Sample Labs"},"baseSalary":{"currency":"EUR","value":{"minValue":91000,"maxValue":130000,"unitText":"YEAR"}}}</script>`
)

func readHosted(t *testing.T, status int, api, index, detail string, cursor int) (Batch, error) {
	t.Helper()
	client := New("")
	reads := 0
	last := time.Time{}
	client.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || time.Since(last) < time.Second {
			t.Fatal("unexpected request", r.URL)
		}
		last = time.Now()
		switch r.URL.String() {
		case hostedAPI:
			if cursor != 0 || reads != 0 {
				t.Fatal("repeat feed")
			}
			reads++
			return mockPage(status, api), nil
		case hostedHome:
			if index == "" || (cursor == 0 && reads != 1) {
				t.Fatal("unexpected fallback")
			}
			reads++
			return mockPage(200, index), nil
		case hostedJob:
			if detail == "" {
				t.Fatal("unexpected detail")
			}
			return mockPage(200, detail), nil
		}
		t.Fatal("untrusted request", r.URL)
		return nil, nil
	})
	return client.BoardFrom(t.Context(), core.Board{Provider: "ashby", Slug: "Sample"}, Cursor{Offset: cursor})
}

func TestAshbyHosted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		got, e := readHosted(t, 404, "", hostedList, hostedDetail, 0)
		if e != nil || !got.Complete || len(got.Ads) != 1 || got.Ads[0].Source != "ashby:Sample" || got.Ads[0].Native != examplePosition {
			t.Fatal(e, got)
		}
		j := got.Ads[0].Job
		if j.Company != "Sample Labs" || j.URL != hostedJob || j.Work != "remote" || j.Contract != "full-time" || j.Location != "Spain" || j.Areas != "Portugal" || j.Expires != "2099-01-01" || j.Pay != (core.Pay{Low: 91000, High: 130000, Currency: "EUR", Period: "year"}) {
			t.Fatal(j)
		}
		expired := strings.Replace(hostedDetail, "2099-01-02", "1999-09-10", 1)
		if x, e := readHosted(t, 404, "", hostedList, expired, 0); e != nil || !x.Complete || len(x.Ads) != 0 || len(x.Page.IDs) != 1 {
			t.Fatal("expired", e)
		}
		var rows []string
		for i := range 20 {
			rows = append(rows, strings.Replace(hostedRow, examplePosition, fmt.Sprintf("b91893b5-9541-4c87-82a4-%012d", i), 1))
		}
		index := strings.Replace(hostedList, hostedRow, strings.Join(append(rows, hostedRow), ","), 1)
		x, e := readHosted(t, 404, "", index, hostedDetail, 20)
		if e != nil || x.Page == nil || x.Page.Total != 21 || x.Page.Partial || x.Complete || len(x.Ads) != 1 || x.Ads[0].Native != examplePosition {
			t.Fatal("continuation", e)
		}
	})
}

func TestAshbyHostedTrust(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, status := range []int{200, 301, 400, 401, 403, 410, 429, 500, 503} {
			if x, e := readHosted(t, status, "{}", "", "", 0); e == nil || x.Complete {
				t.Fatal(status)
			}
		}
		if x, e := readHosted(t, 200, `{"jobs":[]}`, "", "", 0); e != nil || !x.Complete {
			t.Fatal("feed empty", e)
		}
		for _, bad := range [][2]string{
			{hostedHome, "https://other.example"}, {`"isDemoOrg":false`, `"isDemoOrg":true`}, {`"stealthAccess":false`, `"stealthAccess":true`},
			{`"allowJobPostIndexing":true`, `"allowJobPostIndexing":false`}, {`"hostedJobsPageSlug":"Sample"`, `"hostedJobsPageSlug":"Other"`},
			{hostedRow, hostedRow + "," + hostedRow}, {examplePosition, "../x"}, {hostedRow, "null"},
		} {
			if x, e := readHosted(t, 404, "", strings.Replace(hostedList, bad[0], bad[1], 1), "", 0); e == nil || x.Complete {
				t.Fatal("invalid index", bad)
			}
		}
		for _, bad := range [][2]string{
			{hostedJob, hostedHome}, {"cbda8c78", "bbeaa126"}, {`"isListed":true`, `"isListed":false`}, {`"isConfidential":false`, `"isConfidential":true`},
			{"Research Engineer", "Different Title"}, {"Portugal", "Germany"}, {"2099-01-02", "bad date"}, {`"value":"` + examplePosition + `"`, `"value":"wrong"`},
			{sampleDescription, "Different description"}, {`"hiringOrganization":{"name":"Sample Labs"`, `"hiringOrganization":{"name":"Other"`},
			{`"@type":"JobPosting"`, `"@type":"Article"`},
		} {
			if x, e := readHosted(t, 404, "", hostedList, strings.Replace(hostedDetail, bad[0], bad[1], 1), 0); e != nil || x.Page == nil || !x.Page.Partial || x.Complete || len(x.Ads) > 0 {
				t.Fatal("unverified detail", bad, e)
			}
		}
	})
}
