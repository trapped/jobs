package find

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestOctbrCareers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const host = "lab-works.octbr.ai"
		const home = "https://" + host
		const path = "/jobs/systems-engineer-Y7dk01"
		const url = home + path
		b := core.Board{Provider: "careers", Slug: host}
		for _, u := range []string{home, home + "/", url, url + "?source=listing"} {
			if got, ok := discoveredBoard(u); !ok || got != b || BoardURL(got) != home+"/" {
				t.Fatal(u, got, ok)
			}
		}
		for _, u := range []string{home + ".example" + path, "https://outside." + host + path, "https://www.octbr.ai/", "https://octbr.ai/", home + "/login", url + "/apply", home + "/jobs/123456", home + "/careers", home + "//jobs/systems-engineer-Y7dk01", home + "/jobs/systems-engineer%2DY7dk01"} {
			if got, ok := discoveredBoard(u); ok {
				t.Fatal(u, got)
			}
		}
		const header = `<title>Careers - Lab Works</title><link rel="canonical" href="` + home + `"><meta property="og:url" content="` + home + `"><h1>Careers - Lab Works</h1>`
		const item = `<li><a href="` + url + `">Systems Engineer</a><span>Woodinville, WA · Full Time</span></li>`
		const count = `<p>We have 1 open position</p>`
		const index = header + count + `<ul>` + item + `</ul>`
		const detail = `<title>Systems Engineer - Lab Works</title><link rel="canonical" href="` + url + `"><meta property="og:url" content="` + url + `">
<script type="application/ld+json">{"@type":"JobPosting","title":"Systems Engineer","url":"` + url + `",
"identifier":{"@type":"PropertyValue","name":"Lab Works","value":"job-712"},
"hiringOrganization":{"name":"Lab Works","sameAs":"` + home + `"},
"datePosted":"1999-02-11","jobLocation":{"address":{"addressCountry":"US","addressRegion":"WA","addressLocality":"Woodinville, WA"}},
"baseSalary":{"currency":"USD","value":{"minValue":100000,"maxValue":200000,"unitText":"YEAR"}},
"description":"` + sampleDescription + `"}</script><a href="` + url + `/apply">Apply</a>`
		check := func(body string) Batch { return readPages(t, b, map[string]string{home + "/": index, url: body}) }
		good := check(detail)
		if !good.Complete || len(good.Ads) != 1 {
			t.Fatal(good)
		}
		ad := good.Ads[0]
		if ad.Source != "careers:"+host || ad.Native != "job-712" || ad.Job.URL != url || ad.Job.Location != "Woodinville, WA, US" || ad.Job.Pay.Low != 100000 || ad.Job.Pay.High != 200000 || ad.Job.Pay.Period != "year" {
			t.Fatal(ad)
		}
		expired := strings.Replace(detail, `"datePosted":`, `"validThrough":"1999-02-13","datePosted":`, 1)
		if got := check(expired); !got.Complete || len(got.Ads) != 0 || len(got.Page.IDs) != 1 {
			t.Fatal(got)
		}
		other := strings.Replace(url, "Y7dk01", "Y7dk02", 1)
		two := header + "<p>We have 2 open positions</p>" + item + strings.Replace(item, url, other, 1)
		duplicate := readPages(t, b, map[string]string{home + "/": two, url: detail, other: strings.ReplaceAll(detail, url, other)})
		if duplicate.Complete || !duplicate.Page.Partial || len(duplicate.Ads) != 1 {
			t.Fatal("duplicate native ID", duplicate)
		}
		for _, bad := range []string{
			strings.Replace(index, count, "", 1), strings.Replace(index, home, home+".example", 1),
			strings.Replace(index, item, item+item, 1), strings.Replace(index, "1 open position", "2 open positions", 1),
			strings.Replace(index, url, url+"/apply", 1), strings.Replace(index, url, home+".example"+path, 1),
			strings.Replace(index, url, url+"?apply=1", 1), strings.Replace(index, item, "", 1),
			header + `<p>We have 2 open positions</p>` + item + strings.Replace(item, "systems-engineer", "power", 1),
		} {
			if _, _, _, err := hostedLinks([]byte(bad), b); err == nil {
				t.Fatal(bad)
			}
		}
		for _, bad := range []string{
			detail + detail, strings.Replace(detail, url, url+"a", 1), strings.Replace(detail, `"url":"`+url, `"url":"`+url+"b", 1),
			strings.Replace(detail, `"sameAs":"`+home, `"sameAs":"`+home+".example", 1),
			strings.Replace(detail, `"value":"job-712"`, `"value":"job-0"`, 1),
			strings.Replace(detail, `"name":"Lab Works"`, `"name":"Other"`, 1),
			strings.ReplaceAll(detail, "Systems Engineer", "Analyst"), strings.ReplaceAll(detail, "Lab Works", "Another"),
			strings.Replace(detail, "1999-02-11", "", 1), strings.Replace(detail, `content="`+url, `content="`+url+"c", 1),
		} {
			if got := check(bad); got.Complete || len(got.Ads) != 0 || !got.Page.Partial {
				t.Fatal(got)
			}
		}
	})
}
