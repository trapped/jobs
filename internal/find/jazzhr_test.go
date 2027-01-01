package find

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

const jazzURL = "https://tools.applytojob.com/apply"
const jazzPath = "/ABCabc0219/Process-Engineer"
const jazzEmpty = "There are no open positions at this time."

func sampleJazzPage(url, label, body string) string {
	return `<title>` + label + `Tools - Career Page</title><link rel="canonical" href="` + url + `">
 <meta property="og:url" content="` + url + `"><meta property="og:title" content="` + label + `Tools - Career Page">
 <script type="application/ld+json">{"@type":"Organization","name":"Tools"}</script>` + body
}

func TestJazzAdvert(t *testing.T) {
	b := core.Board{Provider: "jazzhr", Slug: "tools"}
	link := jazzURL + jazzPath
	page := sampleJazzPage(jazzURL, "", `<body class="resumator-jobboard-home"><a href="`+jazzURL+`/other123/Consider-Me">Prospective applicant</a>
 <div class="jobs-list"><h2 class="page-title page-title-open">Current Openings</h2>
 <ul><li class="list-group-item"><h3 class="list-group-item-heading"><a href="`+link+`">Process Engineer</a></h3>
 <div><i class="fa fa-map-marker"></i>Remote</div></li></ul></div>`)
	raw := sampleJazzPage(link, "Process Engineer - ", `<body class="resumator-jobboard-page job-ABCabc0219">
 <div class="job-header"><div><h2>Process Engineer</h2>
 <div title="Location"><i class="fa fa-map-marker"></i>Remote</div><div id="resumator-job-employment">Full Time</div></div></div>
 <div class="job-details"><div id="job-description"><p>Design and commission pharmaceutical manufacturing plants.</p></div>
 <form id="form_submit_new_resume" method="POST" action="`+link+`">Never read these fields</form></div>`)
	synctest.Test(t, func(t *testing.T) {
		batch := readPages(t, b, map[string]string{jazzURL: page, link: raw})
		if !batch.Complete || len(batch.Ads) != 1 {
			t.Fatal(batch)
		}
		ad := batch.Ads[0]
		j := ad.Job
		if ad.Native != "ABCabc0219" || ad.Quality != 3 || j.Title != "Process Engineer" || j.Company != "Tools" ||
			j.Description != "Design and commission pharmaceutical manufacturing plants." || j.Location != "Remote" || j.Work != "remote" || j.Contract != "full-time" || j.URL != link || j.Published != "" {
			t.Fatal(ad)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		// A general application also has a provider ID. Count it for
		// pagination, without loading its form or failing a good inventory.
		other := `<li class="list-group-item"><h3><a href="` + jazzURL + `/EFGdef0943/General-Interest">Don’t see your role? General Interest</a></h3></li>`
		batch := readPages(t, b, map[string]string{jazzURL: strings.Replace(page, "</ul>", other+"</ul>", 1), link: raw})
		if !batch.Complete || len(batch.Ads) != 1 || batch.Ads[0].Native != "ABCabc0219" {
			t.Fatal(batch)
		}
	})
	r := jobLink{id: "ABCabc0219", url: link, title: "Process Engineer", location: "Remote"}
	for _, change := range [][2]string{
		{`href="` + link, `href="https://other.example.org` + jazzPath},
		{`property="og:url"`, `property="something"`},
		{`"name":"Tools"`, `"name":"Someone else"`},
		{`</script>`, `</script><script type="application/ld+json">{"@type":"JobPosting"}</script>`},
		{"job-ABCabc0219", "job-ABCabc02190"}, {"<h2>Process", "<h2>Project"},
		{"Remote", "London"}, {"job-description", "other-text"}, {"<form", "<form id='form_submit_new_resume'></form><form"},
		{"POST", "GET"}, {`action="` + link, `action="` + link + `/another`},
	} {
		if _, ok := jazzPosting([]byte(strings.Replace(raw, change[0], change[1], 1)), b, r, "Tools"); ok {
			t.Errorf("accepted mismatch %q", change)
		}
	}
}

func TestJazzEmpty(t *testing.T) {
	b := core.Board{Provider: "jazzhr", Slug: "tools"}
	page := sampleJazzPage(jazzURL, "", `<body class="resumator-jobboard-home"><div class="jobs-list"><h2 class="page-title">`+jazzEmpty+`</h2></div>`)
	batch := readPages(t, b, map[string]string{jazzURL: page})
	if !batch.Complete || len(batch.Ads) != 0 {
		t.Fatal(batch)
	}
	for _, change := range [][2]string{
		{jazzEmpty, "This account is no longer active."}, {jazzEmpty, "Current Openings"}, {"Tools", "Another"},
		{"resumator-jobboard-home", "error-page"}, {"jobs-list", "ads"}, {"page-title", "promotional"},
		{"</h2>", "</h2><li class='list-group-item'>missing link</li>"}, {"</h2>", "</h2><a href='/apply/aa123/Other'>Other</a>"},
		{"</h2>", "</h2><a rel='next' href='?page=2'>Next</a>"},
	} {
		_, _, _, err := hostedLinks([]byte(strings.Replace(page, change[0], change[1], 1)), b)
		if err == nil {
			t.Errorf("empty despite %q", change)
		}
	}
}

func TestJazzBrandedDetail(t *testing.T) {
	b := core.Board{Provider: "jazzhr", Slug: "leap"}
	link := BoardURL(b) + jazzPath
	public := "https://jobs.leapinc.co/apply" + jazzPath
	raw := `<link rel="canonical" href="` + public + `">
 <script type="application/ld+json">{"@type":"JobPosting","title":"Process Engineer","url":"` + public + `",
 "hiringOrganization":{"name":"Leap"},"datePosted":"2026-03-04","validThrough":"2099-01-01",
 "description":"Coordinate process engineering and commissioning activities."}</script>`
	r := jobLink{id: "ABCabc0219", url: link, title: "Process Engineer"}
	j, ok := jazzPosting([]byte(raw), b, r, "Leap")
	if !ok || j.URL != link || j.Published != "2026-03-04" || j.Expires != "2099-01-01" {
		t.Fatal(j, ok)
	}
	medvacon := core.Board{Provider: "jazzhr", Slug: "medvacon"}
	med := r
	med.url = BoardURL(medvacon) + jazzPath
	migrated := strings.NewReplacer("jobs.leapinc.co", "jobs.medvacon.com", "Leap", "Medvacon").Replace(raw)
	if j, ok := jazzPosting([]byte(migrated), medvacon, med, "Medvacon"); !ok || j.URL != med.url {
		t.Fatal(j, ok)
	}
	if _, ok := jazzPosting([]byte(raw), medvacon, med, "Leap"); ok {
		t.Fatal("different tenant")
	}
	for _, change := range [][2]string{
		{"leapinc.co", "leapinc.co.example.org"}, {"ABCabc0219", "otherID"}, {"Leap", "Other"}, {"2026-03-04", "invalid"},
	} {
		if _, ok := jazzPosting([]byte(strings.ReplaceAll(raw, change[0], change[1])), b, r, "Leap"); ok {
			t.Errorf("accepted mismatched detail %q", change)
		}
	}
}
