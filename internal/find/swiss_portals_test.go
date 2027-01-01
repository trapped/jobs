package find

import (
	"encoding/json/v2"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestSupercomputingSystemsWidget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "scs"}
		const id = "11b1ec6fcd944918a18e94e1c91a3aca"
		link := "https://my.jobalino.ch/job/" + id + "/supercomputing-systems-ag/software-engineer"
		row := `<div class="framejob-list-element"><a class="reflink" href="https://my.jobalino.ch/job/de/` + id + `/software-engineer?origin=joblist"><span class="title">Engineer</span><span class="workload">80% - 100%</span><span class="company">Supercomputing Systems AG</span><span class="city">Zürich</span><span class="country">Schweiz</span><span class="place_of_work">Hybrid</span></a></div>`
		wrapper := func(html string) string {
			data, err := json.Marshal(map[string]string{"html": html, "error": ""})
			if err != nil {
				t.Fatal(err)
			}
			return "jb_ShowJsonHtml(" + string(data) + ",'jobalino_joblist_elementjobalino-joblist1');"
		}
		index := wrapper(row)
		page := strings.NewReplacer("2025-03-07", "1999-02-01", "London", "Zürich", "GB", "CH", `"@type":"JobPosting"`, `"@type":"JobPosting","url":"`+link+`"`).Replace(jobDocument(link, "Supercomputing Systems AG", "Engineer / 80% - 100%"))
		pages := map[string]string{scsPermanent: index, link: page}
		got := readPages(t, b, pages)
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != id || got.Ads[0].Job.Location != "Zürich, CH" || got.Ads[0].Job.Work != "hybrid" || got.Ads[0].Job.URL != link {
			t.Fatal(got)
		}
		for _, bad := range []string{
			wrapper(row + row),
			wrapper(row + `<div class="framejob-list-element"></div>`),
			wrapper(strings.Replace(row, "my.jobalino.ch", "example.com", 1)),
			wrapper(strings.Replace(row, "?origin=joblist", "/apply", 1)),
			wrapper(strings.Replace(row, "Systems AG", "Else", 1)),
			strings.Replace(index, "joblist1", "joblist2", 1),
			strings.Replace(index, `"error":""`, `"error":"loading"`, 1),
			index + "more()",
		} {
			if _, err := scsLinks([]byte(bad)); err == nil {
				t.Fatal(bad)
			}
		}
		for _, bad := range []string{strings.Replace(page, "Zürich", "Bern", 1), strings.Replace(page, "80%", "60%", 1), strings.Replace(page, "Systems AG", "Other", 1), strings.Replace(page, id, "other", 1)} {
			pages[link] = bad
			if got := readPages(t, b, pages); got.Complete || len(got.Ads) > 0 {
				t.Fatal(got)
			}
		}
	})
}

func TestDeskbirdCardsAndEligibility(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "deskbird"}
		const id = "11b1ec6fcd944918a18e94e1"
		link := deskbirdHome + "/jobs/engineer"
		index := `<h2>Open positions <span>• 1</span></h2><a class="portal-job-card" href="` + link + `"><h4 class="portal-job-card__title">Engineer</h4></a><script id="career-portal-document-data" type="application/json">{"documentType":"careerPortal","kind":"listing","listingHref":"` + deskbirdHome + `","jobHrefs":{"` + id + `":"` + link + `"},"portalData":{"companySlug":"deskbird","postings":[{"_id":"` + id + `","publicSlug":"engineer","externalTitle":"Engineer","locationType":"remote"}]}}</script>`
		page := `<link rel="canonical" href="` + link + `"><script type="application/ld+json">{"@type":"JobPosting","title":"Engineer","datePosted":"1999-02-01","url":"` + link + `","hiringOrganization":{"name":"deskbird"},"identifier":{"name":"leapsome-posting-id","value":"` + id + `"},"jobLocationType":"TELECOMMUTE","applicantLocationRequirements":{"name":"CH"},"description":"` + sampleDescription + `"}</script>`
		pages := map[string]string{deskbirdHome: index, link: page}
		got := readPages(t, b, pages)
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.Areas != "Switzerland" || got.Ads[0].Job.Work != "remote" || got.Ads[0].Native != id {
			t.Fatal(got)
		}
		for _, bad := range []string{
			strings.Replace(index, link, link+"/apply", 1),
			strings.Replace(index, "• 1", "• 2", 1),
			strings.Replace(index, ">Engineer<", ">Manager<", 1),
			strings.Replace(index, `"companySlug":"deskbird"`, `"companySlug":"other"`, 1),
			strings.ReplaceAll(index, "engineer", "../engineer"),
			strings.Replace(index, id, "deadbeefcd944918a18e94e1", 1),
		} {
			if _, err := deskbirdLinks([]byte(bad)); err == nil {
				t.Fatal(bad)
			}
		}
		for _, bad := range []string{strings.Replace(page, id, "different", 1), strings.Replace(page, "TELECOMMUTE", "onsite", 1), strings.Replace(page, "Engineer", "Manager", 1), strings.Replace(page, "1999-02-01", "1999-02-01\",\"validThrough\":\"1999-02-02", 1)} {
			pages[link] = bad
			if got := readPages(t, b, pages); len(got.Ads) > 0 || got.Complete != strings.Contains(bad, "validThrough") {
				t.Fatal(got)
			}
		}
	})
}
