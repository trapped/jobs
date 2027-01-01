package find

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestProspectiveBrandedIndexes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const id = "4025acf1-17b3-468f-8728-65c193ab60e9"
		const total = `<h2 class="ui header jobs-total"><span class="total">1</span> Jobs</h2>`
		const pager = `<div id="pagination"><a href="#">1</a></div>`
		for _, tc := range []struct{ slug, company, title, html string }{
			{"css-ch", "CSS Versicherung", "AI Engineer", total + `<div id="jobs-list"><a class="job-title" href="LINK">AI Engineer 80-100%</a>` + pager + `</div>`},
			{"generali-ch", "Generali Assurances", "AI Engineer - 80 - 100%", total + `<div id="jobs-list"><a class="job" href="LINK"><span class="job-title">AI Engineer</span><span>Genève</span></a>` + pager + `</div>`},
			{"swica", "SWICA Gesundheitsorganisation", "AI Engineer", `<h1>1 Stellen</h1><section id="jobResults"><a href="LINK"><h2>AI Engineer</h2><p>80%</p></a></section>`},
		} {
			site := technologySite(tc.slug)
			b := core.Board{Provider: "tech", Slug: tc.slug}
			link := site.url + "offene-stellen/ai-engineer/" + id
			canonical := strings.Replace(link, "offene-stellen", "emplois-vacantes", 1)
			index := strings.Replace(tc.html, "LINK", link, 1)
			page := strings.NewReplacer("2025-03-07", "1999-02-01", "GB", "Suisse", "London", "Genève").Replace(jobDocument(canonical, tc.company, tc.title))
			pages := map[string]string{site.url + "?lang=de&offset=0&limit=100": index, link: page}
			got := readPages(t, b, pages)
			if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != id || got.Ads[0].Job.Location != "Genève, Suisse" || got.Ads[0].Job.URL != canonical {
				t.Fatal(tc.slug, got)
			}
			if tc.slug == "css-ch" {
				open := strings.NewReplacer(id, "4025acf1-17b3-468f-8728-65c193ab60e8", "AI Engineer 80-100%", "Spontanbewerbung Winterthur").Replace(index)
				open = strings.Replace(open, total, "", 1)
				links, err := insuranceLinks([]byte(strings.Replace(index, ">1<", ">2<", 1)+open), site)
				if err != nil || len(links) != 1 || links[0].id != id {
					t.Fatal("speculative application", links, err)
				}
			}
			for _, bad := range []string{
				index + index, strings.Replace(index, "1", "2", 1), strings.Replace(index, site.url, "https://other.invalid/", 1),
				strings.Replace(index, id, "../apply", 1), strings.Replace(index, link, link+"?apply", 1),
			} {
				if _, err := insuranceLinks([]byte(bad), site); err == nil {
					t.Fatal(tc.slug, bad)
				}
			}
			for _, bad := range []string{strings.Replace(page, "AI Engineer", "AI Engineer Lead", 1), strings.Replace(page, tc.company, "Other", 1), strings.Replace(page, id, "other", 1), page + page} {
				pages[link] = bad
				if got := readPages(t, b, pages); got.Complete || len(got.Ads) != 0 {
					t.Fatal(tc.slug, got)
				}
			}
		}
	})
}
