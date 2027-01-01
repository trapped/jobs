package find

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/trapped/jobs/internal/core"
)

func TestTeamtailorEvidence(t *testing.T) {
	for _, count := range []int{1, 100} {
		c := indexFixture(t, func(r *http.Request) (int, string) {
			switch r.URL.Path {
			case "/jobs.rss":
				item := `<item>
     <title>Process Engineer</title><link>https://acme.teamtailor.com/jobs/72-process-engineer</link>
     <pubDate>Mon, 07 Dec 2026 12:48:41 +0100</pubDate><remoteStatus>hybrid</remoteStatus>
     <l:locations><l:location><l:name>Madrid</l:name><l:country>Spain</l:country></l:location></l:locations>
     <description>&lt;p&gt;Design installations&lt;/p&gt;</description></item>`
				var body strings.Builder
				for i := range count {
					body.WriteString(strings.Replace(item, "/72-", "/"+strconv.Itoa(i+1)+"-", 1))
				}
				return 200, `<rss xmlns:l="https://teamtailor.com/locations"><channel>` + body.String() + "</channel></rss>"
			}
			t.Error(r.URL)
			return 500, ""
		})
		b, e := c.Board(t.Context(), core.Board{Provider: "teamtailor", Slug: "acme.teamtailor.com"})
		if e != nil || b.Complete != (count < 100) || len(b.Ads) != count {
			t.Fatal(b, e)
		}
		j := b.Ads[0].Job
		if j.Areas != "Spain" || j.Location != "Madrid" || j.Work != "hybrid" || j.Description != "Design installations" || j.Published == "" {
			t.Fatal(j)
		}
		if b.Ads[0].Quality != 3 {
			t.Error(b)
		}
	}
}

func TestTeamtailorUnnamedOffice(t *testing.T) {
	c := indexFixture(t, func(r *http.Request) (int, string) {
		return 200, `<rss xmlns:tt="https://teamtailor.com/locations"><channel><item>
			<title>AI Engineer</title><link>https://careers.onlinedoctor.ch/jobs/12-ai-engineer</link>
			<tt:locations>
			  <tt:location><tt:name/><tt:city>St. Gallen</tt:city><tt:country>Switzerland</tt:country></tt:location>
			  <tt:location><tt:name>  </tt:name><tt:city>Zürich</tt:city><tt:country>Switzerland</tt:country></tt:location>
			</tt:locations></item></channel></rss>`
	})
	batch, err := c.Board(t.Context(), core.Board{Provider: "teamtailor", Slug: "careers.onlinedoctor.ch"})
	if err != nil || len(batch.Ads) != 1 || batch.Ads[0].Job.Location != "St. Gallen · Zürich" || batch.Ads[0].Job.Areas != "Switzerland" {
		t.Fatal(batch, err)
	}
}

func TestPhenomEvidence(t *testing.T) {
	for _, name := range []string{"careers.akzonobel.com.gb.en", "jobs.thermofisher.com.global.en"} {
		c := indexFixture(t, func(r *http.Request) (int, string) {
			switch r.URL.Path {
			case "/gb/en/search-results", "/global/en/search-results":
				return 200, `<script>var data={"eagerLoadRefineSearch":{"status":200,"totalHits":1,"data":{"jobs":[{"title":"Site Engineer","jobId":"R-01","jobSeqNo":"A2","location":"Prague","descriptionTeaser":"Automation","applyUrl":"https://thermofisher.wd5.myworkdayjobs.com/ThermoFisherCareers/job/Prague/Job_R-01-1/apply"}]}}};</script>`
			case "/gb/en/sitemap.xml":
				return 200, `<urlset><url><loc>https://careers.akzonobel.com/gb/en/job/A2/Proposal-Engineer</loc></url>
    <url><loc>https://careers.akzonobel.com/gb/en/job/R-01/Proposal-Engineer/apply</loc></url></urlset>`
			}
			t.Error(r.URL)
			return 500, ""
		})
		b, e := c.Board(t.Context(), core.Board{Provider: "phenom", Slug: name})
		if e != nil || !b.Complete || len(b.Ads) != 1 || b.Ads[0].Quality != 3 || b.Ads[0].Job.Title != "Site Engineer" || b.Ads[0].Job.Location != "Prague" || strings.HasSuffix(b.Ads[0].Job.URL, "/apply") {
			t.Fatal(b, e)
		}
	}
	for _, raw := range []string{
		"https://other.example.org/ThermoFisherCareers/job/Site/A_R-01/apply",
		"https://thermofisher.wd5.myworkdayjobs.com/ThermoFisherCareers/job/Site/A_R-010/apply",
		"https://thermofisher.wd5.myworkdayjobs.com/Other/job/Site/A_R-01/apply"} {
		if thermoJob("R-01", raw) != "" {
			t.Error(raw)
		}
	}
}

func TestNonVacancies(t *testing.T) {
	c := indexFixture(t, func(_ *http.Request) (int, string) {
		return 200, `{"jobs":[{"id":"1","title":"General Application","jobUrl":"https://jobs.ashbyhq.com/ac/1"},{"id":"2","title":"Talent Pool – Electrical Engineer","jobUrl":"https://jobs.ashbyhq.com/ac/2"},{"id":"3","title":"Talent Acquisition Specialist","jobUrl":"https://jobs.ashbyhq.com/ac/3"},{"id":"3","title":"Duplicate","jobUrl":"https://jobs.ashbyhq.com/ac/4"}]}`
	})
	b, err := c.Board(t.Context(), core.Board{Provider: "ashby", Slug: "ac"})
	if err != nil || b.Complete || len(b.Ads) != 1 || b.Ads[0].Native != "3" || b.Ads[0].Job.Title != "Talent Acquisition Specialist" {
		t.Fatal(b, err)
	}
}

func TestProspective(t *testing.T) {
	b := core.Board{Provider: "prospective", Slug: "1008005", Name: "Bühler"}
	c := indexFixture(t, func(r *http.Request) (int, string) {
		if r.URL.Host != "ohws.prospective.ch" || r.URL.Path != "/public/v1/medium/1008005/jobs" || r.URL.Query().Get("offset") != "0" {
			t.Fatal(r.URL)
		}
		return 200, `{"medium_id":"1008005","offset":0,"total":3,"jobs":[
 {"id":"id-1","title":"Quotation Engineer","links":{"directlink":"https://jobs.buhlergroup.com/job-vacancies/incorrect/id-1"},"szas":{"sza_workplace.city":"Prague","sza_workplace.country":"CZ","sza_tasks":"Prepare offers"}},
 {"id":"id-2","title":"Expired","end_date":"2000-01-01T10:00:00Z","links":{"directlink":"https://jobs.buhlergroup.com/job-vacancies/expired/id-2"}},
 {"id":"id-3","title":"Wrong site","links":{"directlink":"https://example.org/id-3"}}]}`
	})
	batch, e := c.Board(t.Context(), b)
	if e != nil || batch.Complete || len(batch.Ads) != 1 || batch.Ads[0].Job.Location != "Prague, CZ" || batch.Ads[0].Native != "id-1" || batch.Ads[0].Job.Company != "Bühler" {
		t.Fatal(e, batch)
	}
}
