package find

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestETHVacancies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "ethz"}
		const id = "MqRhwjrmphD08VOQgx"
		const path = "/job/view/JOPG_ethz_" + id
		const link = "https://jobs.ethz.ch" + path
		const index = `<h2>1&nbsp;offene Stelle</h2><a class="job-ad__item__link" href="` + path + `">
 <h3 class="job-ad__item__title">Software Engineer</h3>
 <div class="job-ad__item__details">80%-100%, Lugano, fixed-term</div>
 <div class="job-ad__item__company">23.12.1999 | CSCS - Swiss National Supercomputing Centre</div></a>`
		const detail = `<section class="description"><h1 id="job-title" class="description__title">Software Engineer</h1>
 <h4>80%-100%, Lugano, fixed-term</h4>
 <div class="paragraph description__paragraph">` + sampleDescription + `</div></section>
 <section class="description"><div class="description__paragraph">University information</div></section>
 <a href="https://emea2.softfactors.com/job-opening/rgum-` + id + `#!/?lang=en" class="application__button--link">Apply</a>`
		batch := readPages(t, b, map[string]string{BoardURL(b): index, link: detail})
		if !batch.Complete || len(batch.Ads) != 1 {
			t.Fatal(batch)
		}
		a := batch.Ads[0]
		if a.Native != id || a.Job.Location != "Lugano" || a.Job.Company != cscsName || a.Job.Description != sampleDescription || a.Job.Published != "1999-12-23" {
			t.Fatal(a)
		}
		if got, ok := discoveredBoard(link); !ok || got != b {
			t.Fatal(got)
		}
		for _, bad := range []string{
			strings.Replace(index, "1&nbsp;", "2&nbsp;", 1), strings.Replace(index, path, "https://other.invalid"+path, 1),
			strings.Replace(index, "23.12.1999", "yesterday", 1),
		} {
			if _, e := ethIndex([]byte(bad)); e == nil {
				t.Fatal(bad)
			}
		}
		rows, e := ethIndex([]byte(index))
		if e != nil || len(rows) != 1 {
			t.Fatal(e)
		}
		for _, edit := range [][2]string{{"Software Engineer", "QA"}, {"Lugano", "London"}, {id, "invalid"}, {"emea2.softfactors.com", "elsewhere.invalid"}} {
			if _, ok := rows[0].posting([]byte(strings.Replace(detail, edit[0], edit[1], 1))); ok {
				t.Fatal(edit)
			}
		}
	})
}
