package find

import (
	"github.com/trapped/jobs/internal/core"
	"strings"
	"testing"
	"testing/synctest"
)

func TestWeRecruitDiscovery(t *testing.T) {
	base := "https://careers.werecruit.io/"
	for _, path := range []string{"en/naver-labs-europe", "en/naver-labs-europe/site-map", "fr/naver-labs-europe/offres/scientist-a233fd", "en-gb/naver-labs-europe"} {
		b, ok := discoveredBoard(base + path)
		if !ok || b.Provider != "werecruit" || b.Slug != "naver-labs-europe.en" || BoardURL(b) != base+"en/naver-labs-europe/site-map" {
			t.Fatal(path, b, ok)
		}
		if !(Member{Domain: "europe.naverlabs.com"}).matchesBoard(b) || (Member{Domain: "naverlabs.com"}).matchesBoard(b) {
			t.Fatal("wrong regional employer")
		}
	}
	for _, path := range []string{"fr/Home/Error", "en/example/offers/job", "en/example/other", "fr/redirectToPage/325", "fr/acme/offres/role-0abc99/apply", "fr/a.b/site-map", "en/acme/offers/role-f%30abc9"} {
		if b, ok := discoveredBoard(base + path); ok {
			t.Fatal(b, path)
		}
	}
}

func TestWeRecruitPosting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "werecruit", Slug: "example.fr"}
		const root = "https://careers.werecruit.io/fr/example"
		const link = root + "/offres/ingenieur-devis-1b522a"
		const title = "Ingénieur devis F/H"
		const owner = `<script type="application/ld+json">{"@type":"Organization","name":"Example Group","url":"https://example.org"}</script>`
		const index = owner + `<a href="/fr/example/site-map">Plan du site</a><h2>Offres</h2><ul>
 <li><a href="/fr/redirectToPage/22222">Toutes les offres</a></li>
 <li><a href="` + link + `">` + title + `</a></li>
 <li><a href="` + root + `/offres/candidature-spontanee-111222">Candidature spontanée F/H</a></li>
 </ul><h2>Liens utiles</h2><ul><li><a href="/">Notre site</a></li></ul>`
		detail := owner + `<link rel="canonical" href="` + link + `"><script type="application/ld+json">{"@type":"JobPosting","title":"` + title + `","hiringOrganization":{"name":"Example Manufacturing"},"datePosted":"1999-12-01T10:13:23Z","jobLocation":{"address":{"addressCountry":"FR","addressRegion":"Grand Est","addressLocality":"Metz"}},"description":"` + sampleDescription + `"}</script>
 <h1>` + title + `</h1><form id="form" method="POST" action="` + link + `"><button type="submit" id="submit-button">Je postule</button></form>`
		read := func(data string) Batch {
			return readPages(t, b, map[string]string{root + "/site-map": index, link: data})
		}
		batch := read(detail)
		if !batch.Complete || batch.Page.Total != 2 || len(batch.Ads) != 1 || batch.Ads[0].Native != "1b522a" {
			t.Fatal(batch)
		}
		j := batch.Ads[0].Job
		if j.Title != title || j.Company != "Example Manufacturing" || j.URL != link || j.Location != "Metz, Grand Est, FR" || j.Areas != "France" || j.Description != sampleDescription {
			t.Fatal(j)
		}
		for _, m := range [][2]string{{"Example Group", "Other Co"}, {title, "Wrong role"}, {link, link + "1"}, {"JobPosting", "Organization"}, {`method="POST"`, `method="GET"`}, {"<button ", "<button disabled "}, {"submit-button", "other"}} {
			bad := read(strings.Replace(detail, m[0], m[1], 1))
			if bad.Complete || len(bad.Ads) != 0 || !bad.Page.Partial {
				t.Fatal(m, bad)
			}
		}
		s, _ := werecruitLookup(b.Slug)
		for _, m := range [][2]string{{"/site-map", "/login"}, {"Offres", "Other"}, {link, "https://example.org/offres/job-a33711"}, {"111222", "1b522a"}, {"<li>", "<li></li><li>"}} {
			if _, _, e := s.index([]byte(strings.Replace(index, m[0], m[1], 1))); e == nil {
				t.Fatal(m)
			}
		}
	})
}
