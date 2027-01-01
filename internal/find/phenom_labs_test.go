package find

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestPhenomLabFeed(t *testing.T) {
	for _, raw := range []string{
		"https://careers.g42.ai/core42/global/en/search-results",
		"https://careers.g42.ai.inception/global/en/search-results",
		"https://careers.tii.ae.example.com/us/en/search-results",
		"https://example.org/us/en/job/123/Engineer",
	} {
		if _, ok := discoveredBoard(raw); ok {
			t.Fatal("unapproved Phenom brand", raw)
		}
	}
	synctest.Test(t, func(t *testing.T) {
		for _, slug := range []string{inceptionPhenom, "careers.tii.ae.us.en"} {
			site := phenomSites[slug]
			b := core.Board{Provider: "phenom", Slug: slug}
			home := site.root + "search-results"
			if got, ok := discoveredBoard(home); !ok || got != b || BoardURL(b) != home || !ValidBoard(b) {
				t.Fatal(home, got)
			}
			seq, locale, company, details := site.site+"104EXTERNALENUS", "en_US", site.employer, "104"
			if site.brand != "" {
				seq, locale, company = site.site+"104EXTERNALENGLOBAL", "en_GLOBAL", site.brand
				details = seq
			}
			link := site.root + "job/" + details + "/Data-Engineer"
			if got, ok := discoveredBoard(link); !ok || got != b {
				t.Fatal(link, got)
			}
			const title = "Data Engineer"
			row := fmt.Sprintf(`{"jobId":"104","reqId":"104","jobSeqNo":%q,"title":"Data Engineer","brand":%q,"locale":%q,"siteType":"external","visibilityType":"External","jobVisibility":["external","inception"],"postedDate":"1999-02-02","location":"Abu Dhabi, UAE"}`, seq, site.brand, locale)
			body := strings.Replace(jobDocument(link, site.employer, title), `"datePosted":"2025-03-07"`, `"datePosted":"1999-10-10","identifier":{"value":"104","name":"`+site.employer+`"}`, 1)
			body = strings.Replace(body, `"address":{"addressCountry":"GB","addressLocality":"London"}`, `"geo":{}`, 1)
			read := func(data, detail, url string) Batch {
				return readPages(t, b, map[string]string{
					site.root + "sitemap.xml": `<urlset><url><loc>` + url + `</loc></url></urlset>`,
					home + "?from=0&s=1":      `<script>var data={"eagerLoadRefineSearch":{"status":200,"totalHits":1,"data":{"jobs":[` + data + `]}}};</script>`,
					link:                      detail,
				})
			}
			for _, url := range []string{link, site.root + "job/103/Earlier-Role"} {
				out := read(row, body, url)
				if !out.Complete || len(out.Ads) != 1 {
					t.Fatal(slug, out)
				}
				ad := out.Ads[0]
				if ad.Native != "104" || ad.Quality != 3 || ad.Job.URL != link || ad.Job.Company != company || ad.Job.Title != title || ad.Job.Published != "1999-02-02" || ad.Job.Location != "Abu Dhabi, UAE" {
					t.Fatal(ad)
				}
			}
			reject := func(row, body string) {
				t.Helper()
				out := read(row, body, link)
				if out.Complete || out.Page == nil || !out.Page.Partial || len(out.Ads) != 0 {
					t.Fatal(slug, out)
				}
			}
			for _, bad := range []string{
				strings.Replace(row, seq, "104", 1),
				strings.Replace(row, locale, "other", 1),
				strings.Replace(row, `"external"`, `"internal"`, 1),
				strings.Replace(row, `"External"`, `"Internal"`, 1),
				strings.Replace(row, `"brand":"`, `"brand":"Other`, 1),
				strings.Replace(row, "1999-02-02", "not-a-date", 1),
			} {
				reject(bad, body)
			}
			if site.brand != "" {
				reject(strings.Replace(row, `"reqId":"104"`, `"reqId":"105"`, 1), body)
				reject(strings.Replace(row, `"inception"`, `"core42"`, 1), body)
			}
			for _, bad := range []string{
				strings.Replace(body, site.employer, "Other", 1),
				strings.Replace(body, `"value":"104"`, `"value":"105"`, 1),
				strings.Replace(body, link, site.root+"job/105/Other", 1),
				strings.Replace(body, title, "Sales Manager", 1),
				body + body,
			} {
				reject(row, bad)
			}
			if out := read(row, strings.Replace(body, "1999-10-10", "2999-10-10", 1), link); len(out.Ads) != 0 {
				t.Fatal("future posting", out)
			}
		}
	})
}
