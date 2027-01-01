package find

import (
	"net/http"
	"strings"
	"testing"

	"github.com/trapped/jobs/internal/core"
)

func TestJobviteDescription(t *testing.T) {
	b := core.Board{Provider: "jobvite", Slug: "factory"}
	const link = "https://jobs.jobvite.com/factory/job/o31"
	j := core.Listing{URL: link, Company: "Factory", Title: "Proposal Engineer"}
	const body = "Prepare technical bids for new chemical plants. The salary range is EUR 72,000–95,000 per year."
	const detail = `<title>Factory Careers - Proposal Engineer</title>
 <meta property="og:title" content="Factory is looking for Proposal Engineer.">`
	const offer = `<script type="application/ld+json">{"@context":"http://schema.org","@type":"JobPosting","title":"Proposal Engineer","datePosted":"2025-01-03","identifier":"o31","hiringOrganization":"Factory","description":"` + body + `"}</script>`
	const visible = `<h2 class="jv-header">Proposal Engineer<h4 class="job-id">Job ID 37</h4></h2>
 <div class="jv-job-detail-description"><p>` + body + `</p></div>
 <a class="jv-button" href="/factory/job/o31/apply">Apply now</a><p>Other careers and forms.</p>`
	const page = detail + offer + visible
	const sub = `<script type="application/ld+json">{"@context":"https://schema.org","@type":"JobPosting","title":"Proposal Engineer","datePosted":"2025-01-03","identifier":"o31","hiringOrganization":{"@type":"Organization","name":"South Plant"},"description":"` + body + `"}</script>`
	for _, valid := range []string{page, detail + visible, strings.Replace(detail, "Factory is", "South Plant is", 1) + sub + visible, strings.Replace(page, "/factory/job/o31/apply", "//jobs.jobvite.com/factory/job/o31/apply", 1)} {
		calls := 0
		client := indexFixture(t, func(r *http.Request) (int, string) {
			if r.URL.String() != link || r.Header.Get("Accept") != "text/html" {
				t.Fatal(r.URL)
			}
			calls++
			return 200, valid
		})
		got, e := client.Description(t.Context(), b, "o31", j)
		if e != nil || calls != 1 || got != body || !SupportsDescription("jobvite:factory") {
			t.Fatal(got, e, calls)
		}
	}
	for _, raw := range []string{link + "/apply", link + "?next=1", link + "/other", link + "0", strings.Replace(link, "factory", "other", 1), strings.Replace(link, ".com/", ".com.evil.example/", 1)} {
		x := j
		x.URL = raw
		never := indexFixture(t, func(r *http.Request) (int, string) { t.Fatal(r.URL); return 500, "" })
		if _, err := never.Description(t.Context(), b, "o31", x); err == nil {
			t.Error(raw)
		}
	}
	for _, invalid := range []string{
		detail + offer + offer + visible, detail + sub + visible, detail + offer, offer + visible, detail + visible + visible,
		strings.Replace(page, "Factory Careers", "Different Careers", 1),
		strings.Replace(page, "Factory is", "Different is", 1),
		strings.Replace(page, "/o31/apply", "/o32/apply", 1),
		strings.Replace(page, "/factory/job/", "/other/job/", 1),
		strings.Replace(page, "/factory/job/", "https://evil.example/factory/job/", 1),
		strings.Replace(page, `"identifier":"o31"`, `"identifier":"o32"`, 1),
		strings.Replace(page, `"identifier":"o31"`, `"identifier":"o31","identifier":"o32"`, 1),
		strings.Replace(page, `"identifier":"o31"`, `"identifier":"o31","validThrough":"2020-02-01"`, 1),
		strings.Replace(page, `"identifier":"o31"`, `"identifier":"o31","url":"https://jobs.jobvite.com/other/job/o31"`, 1),
		strings.Replace(page, `"title":"Proposal`, `"title":"Sales`, 1),
		strings.Replace(page, `"jv-header">Proposal`, `"jv-header">Sales`, 1),
		strings.Replace(page, "2025-01-03", "3000-01-03", 1),
		strings.Replace(page, "JobPosting", "Organization", 1),
	} {
		client := indexFixture(t, func(r *http.Request) (int, string) { return 200, invalid })
		if got, err := client.Description(t.Context(), b, "o31", j); err == nil {
			t.Error(got, invalid)
		}
	}
}
