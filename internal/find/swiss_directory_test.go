package find

import (
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestMapTilerPublishedRoles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "maptiler"}
		const key = "234521-engineer"
		link := mapTilerBoard + "/v/" + key
		index := `[{"id":234521,"vacancy_url":"` + link + `?source=dou","title":"Engineer"}]`
		feed := `{"metadata":{"total_count":1,"total_pages":1,"page":1},"data":[{"id":234521,"title":"Engineer","description":"<ul><li>Remote in Europe</li></ul><b>Description</b><br>` + sampleDescription + `","location":"Home Office","employment_type":"Full-time","apply_url":"` + link + `/a/new"}]}`
		got := readPages(t, b, map[string]string{mapTilerJobs: feed, mapTilerBoard: index})
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != "234521" || got.Ads[0].Job.URL != link || got.Ads[0].Job.Work != "remote" || got.Ads[0].Job.Location != "Remote in Europe" {
			t.Fatal(got)
		}
		for _, bad := range []string{
			strings.Replace(feed, "maptiler.peopleforce.io", "example.net", 1),
			strings.Replace(feed, `"total_pages":1`, `"total_pages":2`, 1),
			strings.Replace(feed, "234521", "234522", 1),
			strings.Replace(feed, "Engineer", "Wrong", 1),
			strings.Replace(feed, "/a/new", "/apply", 1),
		} {
			c := indexFixture(t, func(r *http.Request) (int, string) {
				switch r.URL.String() {
				case mapTilerJobs:
					return 200, bad
				case mapTilerBoard:
					return 200, index
				}
				t.Fatal(r.URL)
				return 404, ""
			})
			if batch, err := c.Board(t.Context(), b); err == nil || len(batch.Ads) > 0 {
				t.Fatal(batch, err)
			}
		}
	})
}

func TestSensirionCountryAndCanonical(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "sensirion-ch"}
		const id = "acab0fba-9d54-45de-bd55-02111ab292a8"
		link := "https://jobs.sensirion.com/job-vacancies/professionals/engineer/" + id
		row := `{"title":"Engineer","advertisementUrl":"` + link + `","company":{"label":"Sensirion"},"location":{"label":"Switzerland, Stäfa"}}`
		abroad := strings.NewReplacer("Switzerland, Stäfa", "USA, Chicago, IL", "acab0fba", "acab0fbb").Replace(row)
		const header = `<p data-testid="results-count">2 Results</p>`
		index := header + segmentScript(`"jobs":[`+abroad+","+row+"]")
		detail := strings.NewReplacer("2025-03-07", "1999-02-01", "GB", "Switzerland", "London", "Stäfa, Switzerland").Replace(jobDocument(link, "\u200bSensirion AG", "Engineer"))
		pages := map[string]string{BoardURL(b): index, link: detail}
		got := readPages(t, b, pages)
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != id || got.Ads[0].Job.Location != "Stäfa, Switzerland" || got.Ads[0].Job.Company != "Sensirion AG" {
			t.Fatal(got)
		}
		for _, bad := range []string{
			strings.Replace(index, "2 Results", "3 Results", 1),
			strings.Replace(index, "jobs.sensirion.com", "example.org", 1),
			strings.Replace(index, "acab0fbb", "acab0fba", 1),
			index + index,
		} {
			if _, err := sensirionLinks([]byte(bad)); err == nil {
				t.Fatal(bad)
			}
		}
		for _, bad := range []string{strings.Replace(detail, "Stäfa", "Baar", 1), strings.Replace(detail, "Sensirion AG", "Other", 1), strings.Replace(detail, id, "different", 1), strings.Replace(detail, "Engineer", "Different", 1)} {
			pages[link] = bad
			if got := readPages(t, b, pages); got.Complete || len(got.Ads) != 0 {
				t.Fatal(got)
			}
		}
	})
}

func TestIPTWorksites(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "ipt"}
		root := BoardURL(b) + "/"
		url := root + "cloud-engineering"
		data := `<urlset><url><loc>` + root + `spontan-bewerbung</loc></url><url><loc>` + url + `</loc></url></urlset>`
		page := `<link rel="canonical" href="https://ipt.ch/api"><link rel="alternate" href="` + url + `" hreflang="de-ch"><h1>Cloud Engineer</h1><main><div class="ckedit">` + strings.Repeat(sampleDescription, 3) + `<ul><li>Dein Arbeitsort ist vor Ort beim Kunden in Bern</li></ul></div></main><footer>Zürich</footer>`
		pages := map[string]string{iptSitemap: data, url: page}
		got := readPages(t, b, pages)
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.Location != "Bern" || got.Ads[0].Job.Title != "Cloud Engineer" || strings.Contains(got.Ads[0].Job.Description, "Zürich") {
			t.Fatal(got)
		}
		for _, other := range []string{"https://example.org/jobs/test", root + "../wrong", root + "spontan-bewerbung", root + "cloud?ref=ad", root + "cloud#test"} {
			if _, err := iptLinks([]byte(strings.Replace(data, url, other, 1))); err == nil {
				t.Fatal(other)
			}
		}
		for _, replacement := range []string{strings.Replace(page, "Arbeitsort", "Hauptsitz", 1), strings.Replace(page, url, url+"-2", 1), page + page} {
			pages[url] = replacement
			if got := readPages(t, b, pages); got.Complete || len(got.Ads) > 0 {
				t.Fatal(got)
			}
		}
	})
}

func TestCembraFeed(t *testing.T) {
	b := core.Board{Provider: "tech", Slug: "cembra"}
	link := cembraHome + "jobs/1234567/AI-%7C-Engineer/"
	item := `{"@type":"DataFeedItem","item":{"@type":"JobPosting","@id":"` + link + `#jobposting","url":"` + link + `","title":"AI Engineer","identifier":{"name":"Cembra Money Bank AG","value":1234567},"hiringOrganization":{"name":"Cembra Money Bank AG"},"datePosted":"1999-02-01","description":"` + sampleDescription + `","jobLocation":{"address":{"addressCountry":"CH","addressLocality":"Zürich","addressRegion":"Zürich"}}}}`
	feed := `{"@type":"DataFeed","meta":{"source":"https://careers.cembra.ch/","schema":"https://schema.org/JobPosting"},"numberOfItems":1,"dataFeedElement":[` + item + `]}`
	got := readPages(t, b, map[string]string{cembraHome + "jobs.feed.json": feed})
	if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != "1234567" || got.Ads[0].Job.Location != "Zürich, CH" {
		t.Fatal(got)
	}
	if board, ok := discoveredBoard(link); !ok || board != b {
		t.Fatal(board, ok)
	}
	for _, invalid := range []string{
		strings.ReplaceAll(feed, "/jobs/1234567/", "/jobs/7654321/"),
		strings.ReplaceAll(feed, link, "https://other.invalid/jobs/1234567/engineer/"),
		strings.Replace(feed, "#jobposting", "#other", 1),
		strings.ReplaceAll(feed, "Cembra Money Bank AG", "Other"),
		strings.Replace(feed, `"numberOfItems":1`, `"numberOfItems":3`, 1),
		strings.NewReplacer(`"numberOfItems":1`, `"numberOfItems":2`, item, item+","+item).Replace(feed),
	} {
		c := indexFixture(t, func(*http.Request) (int, string) { return 200, invalid })
		if got, err := c.Board(t.Context(), b); err == nil || got.Complete || len(got.Ads) > 0 {
			t.Fatal(got, err)
		}
	}
}

func TestRingierGroupCards(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "ringier"}
		const id = "11b1ec6f-cd94-4918-a18e-94e1c91a3aca"
		link := "https://jobs.ringier.ch/offene-stellen/engineer/" + id
		row := `<li class="careers-row-item"><a class="careers-row" href="` + link + `"><h3 class="careers-row-title">Engineer &amp; Lead</h3><span class="careers-row-location">Lausanne</span></a></li>`
		index := `<p class="careers-results-count">1 open position</p><ul class="careers-positions-list">` + row + `</ul>`
		page := strings.NewReplacer("2025-03-07", "1999-02-01", "London", "Lausanne", "GB", "CH").Replace(jobDocument(link, "Ticketcorner AG", "Engineer &amp; Lead - Lieu de travail: Lausanne"))
		pages := map[string]string{BoardURL(b): index, link: page}
		got := readPages(t, b, pages)
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.Company != "Ticketcorner AG" || got.Ads[0].Native != id || got.Ads[0].Job.Location != "Lausanne, CH" {
			t.Fatal(got)
		}
		if board, ok := discoveredBoard(link); !ok || board != b {
			t.Fatal(board, ok)
		}
		for _, bad := range []string{
			strings.Replace(index, "1 open position", "2 open positions", 1),
			strings.Replace(index, row, row+row, 1),
			strings.Replace(index, link, link+"/apply", 1),
			strings.Replace(index, link, link+"?id=1", 1),
			strings.Replace(index, "jobs.ringier.ch/", "example.test/", 1),
			strings.Replace(index, id, "../other", 1),
		} {
			if _, err := careersLinks([]byte(bad), b.Slug); err == nil {
				t.Fatal(bad)
			}
		}
		for _, bad := range []string{
			strings.Replace(page, "Ticketcorner AG", "Another AG", 1),
			strings.Replace(page, "Engineer", "Manager", 1),
			strings.ReplaceAll(page, "Lausanne", "Bern"),
			strings.Replace(page, link, link+"-other", 1),
			page + page,
		} {
			pages[link] = bad
			if got := readPages(t, b, pages); got.Complete || len(got.Ads) != 0 {
				t.Fatal(got)
			}
		}
	})
}

func TestPanterWorkplaceAndSections(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "panter"}
		link := BoardURL(b) + "ai-engineer/"
		index := `<div class="nectar-hor-list-item"><div><h2>AI Engineer</h2></div><div class="nectar-list-item">Zürich / hybrid, 60-100%</div><a class="full-link" aria-label="AI Engineer" href="` + link + `"></a></div>`
		page := `<meta property="og:url" content="` + link + `"><h1>AI<br>Engineer</h1><p>Level: Senior<br><strong>Standort:</strong> Zürich, hybrid</p>`
		for _, heading := range []string{"Wer wir sind", "Deine Aufgaben", "Dein Profil", "Was wir dir bieten", "Unsere Lohnbandbreite"} {
			page += `<div class="wpb_wrapper"><div class="wpb_text_column"><h3>` + heading + `</h3></div><p>` + sampleDescription + `</p></div>`
		}
		page += `<h3>Überzeugt?</h3><form>Upload your CV</form>`
		pages := map[string]string{BoardURL(b): index, link: page}
		got := readPages(t, b, pages)
		if !got.Complete || len(got.Ads) != 1 {
			t.Fatal(got)
		}
		j := got.Ads[0].Job
		if j.Work != "hybrid" || j.Location != "Zürich" || j.Title != "AI Engineer" || !strings.Contains(j.Description, "Lohnbandbreite") || strings.Contains(j.Description, "Upload") {
			t.Fatal(j)
		}
		for _, bad := range []string{
			strings.Replace(page, link, link+"extra/", 1),
			strings.Replace(page, "Zürich", "Bern", 1),
			strings.Replace(page, "Profil", "Team", 1),
			strings.Replace(page, "AI<br>", "Lead<br>", 1),
			strings.Replace(page, sampleDescription, "<form>Upload</form>", 1),
		} {
			pages[link] = bad
			if got := readPages(t, b, pages); got.Complete || len(got.Ads) != 0 {
				t.Fatal(got)
			}
		}
		for _, other := range []string{link + "apply/", link + "?id=42", "https://example.com/job/", BoardURL(b) + "../extra/"} {
			if _, err := careersLinks([]byte(strings.Replace(index, link, other, 1)), b.Slug); err == nil {
				t.Fatal(other)
			}
		}
	})
}

func TestDigtTechnologyDepartment(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "digt-it"}
		root := BoardURL(b)
		url := root + "solution-engineer-fullstack/"
		role := `<a href="` + url + `"><div class="job-box"><h4><b>Information Technology</b><br>80-100%</h4><p>Solution Engineer - Fullstack</p></div></a>`
		index := `<div class="jobbox-parent">` + role + `<a href="` + root + `logistics/"><div class="job-box"><h4><b>Logistik</b></h4><p>Teamlead</p></div></a><a href="` + root + `talent-pool-application/">Talent pool</a></div>`
		page := `<link rel="canonical" href="` + url + `"><div class="jobin-text"><h1>Solution Engineer – Fullstack 80-100%</h1><p>Place of work: Dällikon, Zurich area or Remote</p><h2>Your Profile</h2><ul><li>` + strings.Repeat(sampleDescription, 3) + `</li></ul><h2>Our Values</h2><p>Apply now</p></div><footer>Location · Dällikon, Zurich area · Hybrid</footer>`
		pages := map[string]string{root: index, url: page}
		got := readPages(t, b, pages)
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.Location != "Dällikon, Zurich area" || got.Ads[0].Job.Work != "unknown" || strings.Contains(got.Ads[0].Job.Description, "Apply now") {
			t.Fatal(got)
		}
		for _, bad := range []string{strings.Replace(page, "Dällikon", "Geneva", 1), strings.Replace(page, "Fullstack", "Backend", 1), strings.Replace(page, url, url+"apply/", 1), strings.Replace(page, "Your Profile", "About", 1)} {
			pages[url] = bad
			if got := readPages(t, b, pages); got.Complete || len(got.Ads) > 0 {
				t.Fatal(got)
			}
		}
		for _, href := range []string{root + "../other/", url + "apply/", url + "?id=1", "https://example.test/role/"} {
			if _, err := careersLinks([]byte(strings.Replace(index, url, href, 1)), b.Slug); err == nil {
				t.Fatal(href)
			}
		}
	})
}

func TestDisneyResearchEngineering(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "disney-research"}
		link := "https://studios.disneyresearch.com/software-engineer/"
		index := `<div class="et_pb_row"><h2>Research Scientist</h2><a href="/research-scientist/">Apply</a></div><div class="et_pb_row"><h2>Software Engineer</h2><a href="` + link + `">Apply</a></div>`
		page := `<link rel="canonical" href="` + link + `"><div class="et_pb_text_inner"><h2>Software Engineer</h2></div><div class="et_pb_text_inner"><p>As a software engineer at DisneyResearch|Studios in Zurich you work on ML.</p><ul><li>` + strings.Repeat(sampleDescription, 3) + `</li></ul></div><div class="et_pb_text_inner"><h2>Application information</h2><form>Upload a CV</form></div>`
		pages := map[string]string{BoardURL(b): index, link: page}
		got := readPages(t, b, pages)
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.Location != "Zurich" || got.Ads[0].Job.Title != "Software Engineer" || strings.Contains(got.Ads[0].Job.Description, "Upload") {
			t.Fatal(got)
		}
		for _, bad := range []string{strings.Replace(page, "Zurich", "Paris", 1), strings.Replace(page, "Software Engineer", "Designer", 1), strings.Replace(page, "Application information", "Applications closed", 1), strings.Replace(page, "<li>", "<form></form><li>", 1)} {
			pages[link] = bad
			if got := readPages(t, b, pages); got.Complete || len(got.Ads) > 0 {
				t.Fatal(got)
			}
		}
		if _, err := careersLinks([]byte(strings.Replace(index, "Software Engineer", "Other", 1)), b.Slug); err == nil {
			t.Fatal("accepted a different role")
		}
	})
}
