package find

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestInfomaniakLiveIndex(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "infomaniak"}
		root := BoardURL(b)
		index := `<link rel="canonical" href="` + root + `"><a href="/en/about/career/internships-and-apprenticeships">Programs</a><a href="/en/about/career/ai-engineer"><h3>AI Engineer</h3></a>`
		feed := `{"data":{"allApiJobsList":{"nodes":[{"alternative_id":71,"title":"AI Engineer","site":"geneva","slug":"ai-engineer","html":"<p>` + sampleDescription + `</p>"}]}}}`
		live := index
		c := indexFixture(t, func(r *http.Request) (int, string) {
			switch r.URL.String() {
			case root:
				return 200, live
			case infomaniakJobs:
				return 200, feed
			}
			t.Fatal(r.URL)
			return 404, ""
		})
		batch, err := c.Board(t.Context(), b)
		if err != nil || !batch.Complete || len(batch.Ads) != 1 {
			t.Fatal(batch, err)
		}
		a := batch.Ads[0]
		if a.Native != "71" || a.Job.Location != "Geneva, Switzerland" || a.Job.URL != root+"/ai-engineer" || a.Job.Description != sampleDescription {
			t.Fatal(a)
		}
		for _, bad := range []string{"", strings.Replace(index, "AI Engineer", "Other", 1), strings.Replace(index, "ai-engineer", "ai-specialist", 1), strings.Replace(index, "/en/about/career/ai-engineer", "https://elsewhere.org/en/about/career/ai-engineer", 1), index + `<a href="/en/about/career/software-engineer"><h3>Engineer</h3></a>`} {
			live = bad
			if batch, e := c.Board(t.Context(), b); e == nil || batch.Complete || len(batch.Ads) != 0 {
				t.Fatal(bad, batch, e)
			}
		}
	})
}

func TestJobCloudPublication(t *testing.T) {
	b := core.Board{Provider: "tech", Slug: "jobcloud"}
	row := `{"id":172,"language":"en","position":"Senior Software Engineer","jobPublicationURL":"https://mycareer.jobcloud.ch/en/jobs/172/senior-software-engineer","startDate":"2025-01-02T03:04Z","jobOpening":{"company":{"internalName":"JOBCLOUD_AG","name":"JobCloud AG"},"locations":[{"name":"Porto","country":{"name":"Portugal"}}]},"tasks":"<p>` + sampleDescription + `</p>","profile":"Software development" }`
	data := "[" + row + "]"
	c := indexFixture(t, func(r *http.Request) (int, string) {
		if r.URL.String() != jobCloudIndex {
			t.Fatal(r.URL)
		}
		return 200, data
	})
	batch, e := c.Board(t.Context(), b)
	if e != nil || !batch.Complete || len(batch.Ads) != 1 {
		t.Fatal(batch, e)
	}
	a := batch.Ads[0]
	if a.Native != "172" || a.Job.Company != "JobCloud AG" || a.Job.Location != "Porto, Portugal" || a.Job.Published != "2025-01-02" {
		t.Fatal(a)
	}
	if board, ok := discoveredBoard(a.Job.URL); !ok || board != b {
		t.Fatal(board, ok)
	}
	for _, bad := range []string{`[]`, "[" + row + "," + row + "]", strings.Replace(row, "/172/", "/123/", 1), strings.Replace(row, "JOBCLOUD_AG", "OTHER", 1), strings.Replace(row, ".ch/", ".ch.invalid/", 1), strings.Replace(row, "/en/", "/de/", 1), strings.Replace(row, "Portugal", "", 1)} {
		data = bad
		if data[0] != '[' {
			data = "[" + data + "]"
		}
		if got, err := c.Board(t.Context(), b); got.Complete || len(got.Ads) != 0 || err == nil && (got.Page == nil || !got.Page.Partial) {
			t.Fatal(data, got, err)
		}
	}
}

func TestSBBGermanResultCounts(t *testing.T) {
	const index = `<span class="paginationLabel">Ergebnisse 1 – 1 von 1</span>
	<table id="searchresults" aria-label="Suchergebnisse für . Seite 1 von 1, Ergebnisse 1 bis 1 von 1">
	<tr class="data-row"><td class="colLocation">Bern, CH</td>
	<td><a class="jobTitle-link" href="/job/Bern-Engineer/1428630433/">Engineer</a></td></tr></table>`
	if got, err := parseSAP([]byte(index), "careers.sbb.ch", 0); err != nil || len(got.rows) != 1 || got.rows[0].job.Location != "Bern, CH" {
		t.Fatal(got, err)
	}
	conflict := strings.Replace(index, "– 1 von 1", "– 1 von 2", 1)
	if _, err := parseSAP([]byte(conflict), "careers.sbb.ch", 0); err == nil {
		t.Fatal("accepted conflicting result counts")
	}
}

func TestSwissRecruitingLocations(t *testing.T) {
	const de = `<table id="searchresults" aria-label="Seite 1 von 1, Ergebnisse 1 bis 1 von 1">
	<tr class="data-row"><td><a class="jobTitle-link" href="/job/Engineer/123/">Engineer</a>
	<span class="jobLocation">Horgen, CH</span></td><td headers="hdrShifttype">Teilzeit</td></tr></table>`
	if got, err := parseSAP([]byte(de), "jobs.swisscard.ch", 0); err != nil || len(got.rows) != 1 || got.rows[0].job.Location != "Horgen, CH" {
		t.Fatal(got, err)
	}
	if _, err := parseSAP([]byte(strings.Replace(de, "bis 1", "bis 2", 1)), "jobs.swisscard.ch", 0); err == nil {
		t.Fatal("accepted a missing Swisscard row")
	}
	for host, medium := range prospectiveHosts {
		if medium == "1008005" {
			continue
		}
		b := core.Board{Provider: "prospective", Slug: medium}
		link := "https://" + host + "/offene-stellen/engineer/0989cee5-2d60-458b-a561-379bdc4e3b82"
		if got, ok := discoveredBoard(link); !ok || got != b {
			t.Fatal(link, got)
		}
		c := indexFixture(t, func(r *http.Request) (int, string) {
			return 200, fmt.Sprintf(`{"medium_id":"%s","offset":0,"total":2,"jobs":[
   {"id":"7654321","title":"Software Engineer","links":{"directlink":"%s"},"szas":{"sza_location.city":"Bern","sza_location.country":"Schweiz","sza_tasks":"Build applications"}},
   {"id":"7654322","title":"Inconsistent","links":{"directlink":"https://other.invalid/job"}}]}`, medium, link)
		})
		got, err := c.Board(t.Context(), b)
		if err != nil || got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.Location != "Bern, Schweiz" {
			t.Fatal(host, got, err)
		}
	}
	const raw = `<table id="searchresults" aria-label="Results 1 to 1 of 1"><tr><th id="hdrShifttype">Location</th></tr>
 <tr class="data-row"><td><a class="jobTitle-link" href="/job/Engineer/123/">Engineer</a></td><td class="colShifttype" headers="hdrShifttype">Lausanne</td></tr></table>`
	for _, tc := range []struct{ host, header, want string }{
		{"careers.epfl.ch", "Location", "Lausanne"}, {"careers.epfl.ch", "Shift", ""}, {"jobs.example.org", "Location", ""},
	} {
		got, err := parseSAP([]byte(strings.Replace(raw, "Location", tc.header, 1)), tc.host, 0)
		if err != nil || len(got.rows) != 1 || got.rows[0].job.Location != tc.want {
			t.Fatal(tc, got, err)
		}
	}
}

func TestLunnoaRemoteCountries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const root = "https://lunnoa.com/careers/"
		const url = root + "ai-platform-engineer/"
		pages := map[string]string{
			root: `<a href="/careers/ai-platform-engineer/">Engineer</a><a href="/careers/open-application/">Open application</a>`,
			url:  `<link rel="canonical" href="` + url + `"><script type="application/ld+json">{"@type":"JobPosting","url":"` + url + `","title":"AI Platform Engineer","hiringOrganization":{"name":"Lunnoa"},"jobLocationType":"TELECOMMUTE","applicantLocationRequirements":[{"@type":"Country","name":"CH"},{"@type":"Country","name":"AT"}],"description":"` + sampleDescription + `","datePosted":"1999-01-02"}</script>`,
		}
		got := readPages(t, core.Board{Provider: "careers", Slug: "lunnoa.com"}, pages)
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.Work != "remote" || got.Ads[0].Job.Areas != "Switzerland · Austria" {
			t.Fatal(got)
		}
	})
}

func TestProspectiveOfficeCountry(t *testing.T) {
	b := core.Board{Provider: "prospective", Slug: "1001861", Name: "NZZ"}
	c := indexFixture(t, func(r *http.Request) (int, string) {
		return 200, `{"medium_id":"1001861","offset":0,"total":2,"jobs":[
			{"id":"1234","title":"Backend Engineer","links":{"directlink":"https://karriere.nzz.ch/job-vacancies/backend/1234"},"szas":{"sza_workplace.city":"Windhoek","sza_workplace.country":"Germany"},"attributes":{"40":["Windhoek"],"50":["Namibia"]}},
			{"id":"1235","title":"Marketing Engineer","links":{"directlink":"https://karriere.nzz.ch/job-vacancies/marketing/1235"},"szas":{"sza_workplace.city":"Paris","sza_location.city":"Bern","sza_location.country":"Switzerland"},"attributes":{"40":["Bern"],"50":["Switzerland"]}}
		]}`
	})
	batch, err := c.Board(t.Context(), b)
	if err != nil || !batch.Complete || len(batch.Ads) != 2 || batch.Ads[0].Job.Location != "Windhoek, Namibia" || batch.Ads[1].Job.Location != "Paris" {
		t.Fatal(batch, err)
	}
}
