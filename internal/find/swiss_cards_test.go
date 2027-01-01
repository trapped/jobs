package find

import (
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestSwissCardsRequireMatchingListing(t *testing.T) {
	const id = "c350ab3b-9524-4480-ae26-cf098c38cb56"
	const riverIndex = `<h4>Jobs at Rivero</h4><p class="search-header-right">1 Open Position</p><div id="job-list"><article class="job-card"><a class="job-title-link" href="/jobs/` + id + `" data-job-id="` + id + `" data-job-title="Backend Engineer" data-job-city="Zürich" data-job-country="Switzerland">Backend Engineer</a></article></div>`
	const riverDetail = `<title>Backend Engineer | Rivero</title><script type="application/ld+json">{"@type":"JobPosting","title":"Backend Engineer","datePosted":"1999-04-04","description":"` + sampleDescription + `","hiringOrganization":{"name":"Rivero","sameAs":"https://rivero.tech/"},"jobLocation":{"address":{"addressCountry":"Switzerland","addressLocality":"Zürich"}}}</script><a data-type="apply" data-job-id="` + id + `" data-job-title="Backend Engineer" href="../jobs/` + id + `/apply">Apply</a>`
	const link = "https://www.singularityio.ch/job-opportunities/lead-engineer"
	const singularityIndex = `<div class="job-card"><h3 class="job-card__title">Lead Engineer</h3><span class="job-card__location">Zurich (Hybrid)</span><a class="job-card__btn" href="/job-opportunities/lead-engineer">View</a></div>`
	const singularityDetail = `<link rel="canonical" href="` + link + `"><h1 class="job-detail__title">Lead Engineer</h1><div class="job-detail__badge">Zurich (Hybrid)</div><div class="job-detail__badge">April 23, 1999</div><main class="job-detail__main">` + sampleDescription + sampleDescription + `</main>`
	for _, tc := range []struct {
		slug, url, native, index, detail, location string
		wrongIndex, wrongJob                       []string
	}{
		{"rivero", "https://rivero.careers-page.com/jobs/" + id, id, riverIndex, riverDetail, "Zürich, Switzerland",
			[]string{strings.Replace(riverIndex, "1 Open Position", "2 Open Positions", 1), strings.Replace(riverIndex, `href="/jobs/`, `href="//elsewhere.test/jobs/`, 1)},
			[]string{strings.Replace(riverDetail, "Zürich", "Dublin", 1), strings.Replace(riverDetail, id, "other", 1), strings.Replace(riverDetail, "https://rivero.tech/", "https://elsewhere.test/", 1), riverDetail + riverDetail}},
		{"singularity", link, "lead-engineer", singularityIndex, singularityDetail, "Zurich (Hybrid)",
			[]string{singularityIndex + `<a class="w-pagination-next"></a>`, strings.Replace(singularityIndex, "lead-engineer", "../private", 1)},
			[]string{strings.Replace(singularityDetail, "Zurich", "Paris", 1), strings.Replace(singularityDetail, "Lead Engineer", "Closed", 1), strings.Replace(singularityDetail, link, link+"2", 1)}},
	} {
		t.Run(tc.slug, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := core.Board{Provider: "tech", Slug: tc.slug}
				if got, ok := discoveredBoard(tc.url); !ok || got != b {
					t.Fatal(got)
				}
				for _, wrong := range append(tc.wrongIndex, tc.index+tc.index) {
					if _, err := careersLinks([]byte(wrong), tc.slug); err == nil {
						t.Fatal(wrong)
					}
				}
				pages := map[string]string{BoardURL(b): tc.index, tc.url: tc.detail}
				got := readPages(t, b, pages)
				if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != tc.native || got.Ads[0].Job.Location != tc.location || got.Ads[0].Job.Published == "" {
					t.Fatal(got)
				}
				for _, wrong := range tc.wrongJob {
					pages[tc.url] = wrong
					if got := readPages(t, b, pages); got.Complete || len(got.Ads) > 0 {
						t.Fatal(got)
					}
				}
			})
		})
	}
}

func TestEclectieRequiresSameVisibleRole(t *testing.T) {
	b := core.Board{Provider: "tech", Slug: "eclectie"}
	home := BoardURL(b)
	card := `<section id="open-positions"><details><summary><span>AI Engineer</span></summary><div><p>` + sampleDescription + `</p><p>Python and SQL</p><a href="/en/careers?role=ai-engineer#apply-form">Apply</a></div></details></section>`
	meta := `<link rel="canonical" href="` + home + `"><script type="application/ld+json">[{"@type":"JobPosting","title":"AI Engineer","identifier":{"value":"ai-engineer"},"description":"` + sampleDescription + `","datePosted":"1999-01-03","validThrough":"2099-01-01","hiringOrganization":{"name":"ECLECTIE AG"},"jobLocation":{"address":{"addressCountry":"CH","addressLocality":"Hergiswil"}}}]</script>`
	got := readPages(t, b, map[string]string{home: meta + card})
	if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != "ai-engineer" || got.Ads[0].Job.URL != home+"?role=ai-engineer" || !strings.Contains(got.Ads[0].Job.Description, "Python and SQL") {
		t.Fatal(got)
	}
	for _, invalid := range []string{card, meta, meta + card + card, meta + strings.Replace(card, "ai-engineer", "role-two", 1), meta + strings.Replace(card, "AI Engineer", "Old title", 1), strings.Replace(meta, "ECLECTIE AG", "Different AG", 1) + card} {
		c := indexFixture(t, func(*http.Request) (int, string) { return 200, invalid })
		if got, err := c.Board(t.Context(), b); err == nil || got.Complete {
			t.Fatal(got, err)
		}
	}
}

func TestAdessoStableSwissLinks(t *testing.T) {
	const url = adessoCH + "Software-Engineer-de-j1459.html"
	const card = `<table id="joboffers"><tbody><tr><td class="real_table_col1"><a href="` + url + `?sid=rotate">Software Engineer</a></td></tr></tbody></table>`
	for _, invalid := range []string{card + card, strings.Replace(card, adessoCH, "https://other.example/", 1), strings.Replace(card, "-j1459", "-jfoo", 1), card + `<link rel="next">`} {
		if _, err := adessoLinks([]byte(invalid)); err == nil {
			t.Fatal(invalid)
		}
	}
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "adesso-ch"}
		if got, ok := discoveredBoard(url); !ok || got != b {
			t.Fatal(got)
		}
		page := strings.NewReplacer("2025", "1999", "GB", "CH", "London", "Basel").Replace(jobDocument(url, "adesso Schweiz AG Jobportal", "Software  Engineer"))
		pages := map[string]string{BoardURL(b): card, url: page}
		got := readPages(t, b, pages)
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != "1459" || got.Ads[0].Job.URL != url || got.Ads[0].Job.Company != "adesso Schweiz AG" {
			t.Fatal(got)
		}
		for _, bad := range []string{"Software  Engineer", "Schweiz", "1459"} {
			pages[url] = strings.Replace(page, bad, "different", 1)
			if got := readPages(t, b, pages); got.Complete || len(got.Ads) > 0 {
				t.Fatal(got)
			}
		}
	})
}
