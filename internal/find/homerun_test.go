package find

import (
	"github.com/trapped/jobs/internal/core"
	"strings"
	"testing"
	"testing/synctest"
)

func TestHomerunInventory(t *testing.T) {
	b := core.Board{Provider: "homerun", Slug: "studio"}
	const base = "https://studio.homerun.co"
	const url = base + "/engineer/en"
	for _, link := range []string{base, base + "/", url, base + "/engineer"} {
		if got, ok := discoveredBoard(link); !ok || got != b {
			t.Fatal(link, got)
		}
	}
	for _, raw := range []string{base + "/engineer/en/apply", base + "/../en", "https://www.homerun.co", "https://a.b.homerun.co", "https://api.homerun.co/", base + ".example.org/engineer/en"} {
		if got, ok := discoveredBoard(raw); ok {
			t.Errorf("%s became %+v", raw, got)
		}
	}
	if got, ok := discoveredBoard("https://visoid.homerun.co/account-executive-2/en"); !ok || got.Provider != "careers" || got.Slug != "careers.visoid.com" {
		t.Fatal("duplicate custom domain", got)
	}
	const brand = `<meta name="homerun:company_id" content="com_0123456789abcdefghij"><meta property="og:site_name" content="Studio">`
	const index = brand + `<meta property="og:url" content="https://studio.homerun.co"><meta property="og:type" content="website">
 <job-list v-bind='{"content":{"vacancies":[{"id":18,"title":"Process Engineer","url":"https://studio.homerun.co/engineer/en"}]}}'></job-list>`
	const head = brand + `<meta name="homerun:job_id" content="job_0123456789abcdefghij"><meta property="og:title" content="Process Engineer - Studio"><meta property="og:url" content="https://studio.homerun.co/engineer/en">
 <meta property="og:type" content="homerunhr:job"><link rel="canonical" href="https://studio.homerun.co/engineer"><a class="btn-apply" href="/engineer/en/apply">Apply</a>`
	const ld = `<script type="application/ld+json">{"@type":"JobPosting","identifier":{"value":"job_0123456789abcdefghij","name":"Studio"},"title":"Process Engineer","description":"Chemical process validation, pilot plant commissioning and scale-up.","hiringOrganization":{"name":"Studio"},"jobLocation":{"address":{"addressCountry":"NL","addressLocality":"Amsterdam"}},"datePosted":"1999-01-01"}</script>`
	const native = `<main><section class="job-blocks"><section class="intro block"><h1 id="intro-heading">Process Engineer</h1><div class="about">Full-time · Hybrid · New York</div></section><section class="text block">Design, commission and validate large scale manufacturing equipment.</section><section class="vacancy-text block">Send contact details</section></section></main>`
	const empty = `<script type="application/ld+json">{}</script>`
	synctest.Test(t, func(t *testing.T) {
		read := func(s string) Batch { return readPages(t, b, map[string]string{BoardURL(b): index, url: s}) }
		batch := read(head + ld)
		if !batch.Complete || len(batch.Ads) != 1 || batch.Ads[0].Native != "job_0123456789abcdefghij" || batch.Ads[0].Job.Location != "Amsterdam, NL" {
			t.Fatal(batch)
		}
		batch = read(head + empty + native)
		if !batch.Complete || len(batch.Ads) != 1 || batch.Ads[0].Job.Location != "New York" || batch.Ads[0].Job.Work != "hybrid" || strings.Contains(batch.Ads[0].Job.Description, "contact details") {
			t.Fatal(batch)
		}
		for _, wrong := range []string{
			strings.Replace(head, "com_0", "com_9", 1) + ld,
			strings.Replace(head, "/en/apply", "/en/other", 1) + ld,
			strings.Replace(head, "/engineer/en", "/other/en", 1) + ld,
			head + strings.Replace(ld, "job_0", "job_5", 1) + native,
			head + strings.Replace(ld, "Process Engineer", "Unrelated", 1) + native,
			head + strings.Replace(ld, "1999-01-01", "unknown", 1),
			head + empty + strings.Replace(native, "Process Engineer", "Unrelated", 1),
			head + empty + strings.Replace(native, "Full-time", "", 1),
			head + empty + ld + native, head + native,
		} {
			if got := read(wrong); len(got.Ads) != 0 || got.Complete {
				t.Errorf("accepted a conflicting or unverified posting %+v", got)
			}
		}
	})
	for _, wrong := range []string{strings.Replace(index, "job-list", "list", 1), strings.Replace(index, url, "https://other.example/engineer/en", 1), strings.Replace(index, url, base+"/engineer/en/apply", 1), index + index} {
		if _, _, err := homerunIndex([]byte(wrong), base); err == nil {
			t.Error("accepted a broken index")
		}
	}
}
