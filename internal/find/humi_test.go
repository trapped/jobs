package find

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

const humiBase = "https://studio.applytojobs.ca"
const humiHeader = `<title>Studio Job Board - View Our Current Openings</title><link rel="canonical" href="https://studio.applytojobs.ca">`
const humiRow = `<article class="job-posting"><a class="text-default-button" href="/field+operations/581">Process Engineer</a><a href="/field+operations/581">Learn More</a></article>`
const humiPage = humiHeader + `<details class="category-section"><summary>1 Job Posting</summary>` + humiRow + `</details>`
const humiDetail = `<link rel="canonical" href="https://studio.applytojobs.ca/field+operations/581">
<script type="application/ld+json">{"@type":"JobPosting","identifier":{"name":"Studio","value":"Studio-125"},"title":"Process Engineer","description":"&lt;p&gt;Lead chemical process design and commissioning.&lt;/p&gt;","datePosted":"1999-12-07T18:51:37+00:00","hiringOrganization":{"name":"Studio"},"jobLocation":{"address":{"addressCountry":"Canada","addressLocality":"Vancouver"}},"employmentType":"full-time","baseSalary":{"unitText":"YEAR","minValue":150000}}</script>
<h1 class="mt-0">Process Engineer</h1><a href="/field+operations/581/apply">Apply Now</a>`

func TestHumiBoard(t *testing.T) {
	b := core.Board{Provider: "humi", Slug: "studio"}
	const job = humiBase + "/field+operations/581"
	for _, link := range []string{humiBase, humiBase + "/", job} {
		if got, ok := discoveredBoard(link); !ok || got != b || BoardURL(got) != humiBase+"/" {
			t.Fatal(link, got, ok)
		}
	}
	for _, link := range []string{"https://www.applytojobs.ca/", "https://studio.test.applytojobs.ca/", job + "/apply", humiBase + "/field/abc", humiBase + "/apply/1/submit", humiBase + "/../1"} {
		if _, ok := discoveredBoard(link); ok {
			t.Error(link)
		}
	}
	synctest.Test(t, func(t *testing.T) {
		read := func(detail string) Batch {
			return readPages(t, b, map[string]string{humiBase + "/": humiPage, job: detail})
		}
		batch := read(humiDetail)
		if !batch.Complete || len(batch.Ads) != 1 || batch.Ads[0].Native != "581" {
			t.Fatal(batch)
		}
		j := batch.Ads[0].Job
		if j.URL != job || j.Company != "Studio" || j.Title != "Process Engineer" || j.Published != "1999-12-07" || j.Contract != "full-time" || j.Location != "Vancouver, Canada" || j.Description != "Lead chemical process design and commissioning." || j.Pay.Low != 0 {
			t.Fatal(j)
		}
		for _, wrong := range []string{
			strings.Replace(humiDetail, "/581", "/582", 1),
			strings.Replace(humiDetail, "581/apply", "582/apply", 1),
			strings.Replace(humiDetail, "Studio-125", "Other-125", 1),
			strings.Replace(humiDetail, "Process Engineer", "Another", 1),
			strings.Replace(humiDetail, "1999-12-07", "unknown", 1),
			strings.Replace(humiDetail, `"name":"Studio"`, `"name":"Buyer"`, 1),
			humiDetail + humiDetail,
		} {
			if bad := read(wrong); bad.Complete || len(bad.Ads) != 0 {
				t.Errorf("accepted conflicting detail %+v", bad)
			}
		}
		rows := strings.Replace(humiPage, "Process Engineer", "Talent Pool", 1)
		if empty := readPages(t, b, map[string]string{humiBase + "/": rows}); !empty.Complete || len(empty.Ads) != 0 {
			t.Fatal(empty)
		}
	})
}

func TestHumiSnapshot(t *testing.T) {
	const none = `<p>There are currently no job openings, please check back later.</p>`
	if name, rows, err := humiIndex([]byte(humiHeader+none), humiBase); err != nil || name != "Studio" || len(rows) != 0 {
		t.Fatal(name, rows, err)
	}
	for _, broken := range []string{
		humiHeader, humiPage + none, humiPage + humiRow,
		strings.Replace(humiPage, "1 Job Posting", "2 Job Postings", 1),
		strings.Replace(humiPage, "studio.", "other.", 1),
		strings.Replace(humiPage, "/field+operations/581", "//other.example.com/jobs/581", 1),
		strings.Replace(humiPage, "/field+operations/581", "/field%2fother/581", 1),
		strings.Replace(humiPage, "/581", "/581/apply", 1),
	} {
		if _, _, err := humiIndex([]byte(broken), humiBase); err == nil {
			t.Error("accepted incomplete inventory", broken)
		}
	}
}
