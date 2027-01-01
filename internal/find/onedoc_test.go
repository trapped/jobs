package find

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestOneDocPostingIdentity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "onedoc"}
		home := BoardURL(b)
		link := home + "/scala-engineer-68"
		const city = `<span itemprop="addressLocality">Genève</span><span itemprop="addressCountry">Switzerland</span>`
		row := `<a href="/jobs/scala-engineer-68"><h3>Scala&nbsp;Engineer</h3>` + city + `</a>`
		index := `<div id="jobs_grid">` + row + `</div>`
		page := `<link rel="canonical" href="` + link + `">
 <div itemtype="https://schema.org/JobPosting">
 <meta itemprop="datePosted" content="1999-02-01">
 <span itemprop="hiringOrganization"><meta itemprop="name" content="OneDoc SA"></span>
 <h1>Scala Engineer</h1>` + city + `
 <a href="/jobs/apply/68">Apply</a>
 <div class="s_table_of_content_main">` + strings.Repeat(sampleDescription, 4) + `</div></div>`
		pages := map[string]string{home: index, link: page}
		got := readPages(t, b, pages)
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != "68" || got.Ads[0].Job.Location != "Genève, Switzerland" ||
			got.Ads[0].Job.Published != "1999-02-01" || strings.Contains(got.Ads[0].Job.Description, "Apply") {
			t.Fatal(got)
		}
		for _, bad := range []string{row, index + index, index + `<a href="/jobs/page/2">Next</a>`, strings.Replace(index, "/jobs", "https://other.invalid/jobs", 1), strings.Replace(index, "-68", "-other", 1), strings.Replace(index, city, "", 1)} {
			if _, err := oneDocLinks([]byte(bad)); err == nil {
				t.Fatal(bad)
			}
		}
		for _, bad := range []string{strings.Replace(page, "68", "69", 1), strings.Replace(page, "apply/68", "apply/69", 1), strings.Replace(page, "Genève", "Zürich", 1), strings.Replace(page, "Scala", "Go", 1), strings.Replace(page, "OneDoc SA", "Other", 1), strings.Replace(page, "JobPosting", "Organization", 1), page + page} {
			pages[link] = bad
			if got := readPages(t, b, pages); got.Complete || len(got.Ads) != 0 {
				t.Fatal(got)
			}
		}
	})
}
