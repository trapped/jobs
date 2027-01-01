package find

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func retailDocument(link, name, title, id string) string {
	raw := jobDocument(link, name, title)
	raw = strings.Replace(raw, `"title":`, `"identifier":{"value":"`+id+`"},"title":`, 1)
	// Use a posting date before the synctest clock starts.
	return strings.NewReplacer("2025-03-07", "1999-03-07", "London", "Zürich", `"GB"`, `"CH"`).Replace(raw)
}

func TestGalaxusInventory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "galaxus"}
		link := BoardURL(b) + "/4524"
		title := "Senior Software Engineer"
		index := `<div>1 job offer – 1 displayed</div><a href="/en/joboffer/4524" aria-label="Senior Software Engineer">View</a>`
		detail := retailDocument(link, "Galaxus", title, "4524")
		client := indexFixture(t, func(r *http.Request) (int, string) {
			if r.Header.Get("Accept-Language") == "" {
				t.Fatal("missing language")
			}
			switch r.URL.String() {
			case BoardURL(b):
				return 200, index
			case link:
				return 200, detail
			default:
				t.Fatal("unexpected link", r.URL)
				return 404, ""
			}
		})
		batch, err := client.Board(t.Context(), b)
		if err != nil || !batch.Complete || len(batch.Ads) != 1 {
			t.Fatal(batch, err)
		}
		ad := batch.Ads[0]
		if ad.Native != "4524" || ad.Job.URL != link || ad.Job.Company != "Digitec Galaxus" || !strings.Contains(ad.Job.Location, "Zürich") {
			t.Fatal(ad)
		}

		// An incomplete index or a changed employer, ID or title is never a clean withdrawal.
		for _, edit := range [][2]string{{"1 job offer", "2 job offers"}, {`href="/en`, `href="https://other.invalid/en`}, {"4524", "4524/apply"}, {"aria-label", "data-label"}} {
			bad := strings.Replace(index, edit[0], edit[1], 1)
			if _, _, err := swissRetailPage([]byte(bad), technologySite(b.Slug), 0); err == nil {
				t.Error(bad)
			}
		}
		good := detail
		for _, edit := range [][2]string{{"4524", "4525"}, {`"4524"`, `"4525"`}, {`"Galaxus"`, `"Store"`}, {title, "Analyst"}} {
			detail = strings.Replace(good, edit[0], edit[1], 1)
			if batch, err = client.Board(t.Context(), b); err != nil || batch.Complete || len(batch.Ads) != 0 || batch.Page == nil || !batch.Page.Partial {
				t.Error(edit, batch, err)
			}
		}
	})
}

func TestMigrosDivisionInventory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, test := range []struct{ slug, division, employer string }{
			{"migros-online", "en/our-companies/job/migros-online", "Migros Online"},
			{"migros", "fr/nos-entreprises/job/la-federation-des-cooperatives-migros", "La Fédération des coopératives Migros"},
		} {
			b := core.Board{Provider: "tech", Slug: test.slug}
			site := technologySite(b.Slug)
			pages := map[string]string{}
			for n := 1; n <= 2; n++ {
				id := fmt.Sprintf("0ea55b20-a065-4630-a006-6599bc98c20%d", n)
				link := "https://jobs.migros.ch/" + test.division + "/software-developer/" + id
				if got, ok := discoveredBoard(link); !ok || got != b {
					t.Fatal(link, got)
				}
				home := site.url
				if n > 1 {
					home += "?page=2"
				}
				pages[home] = fmt.Sprintf(`<p>%d - %d von 2 Resultaten</p>
  <ul><li class="search-layout-list-item"><a href="%s"><h3><span>Soft&#8203;ware Developer</span></h3></a></li></ul>
  <a href="https://jobs.migros.ch/other-company">Suggested role</a>`, n, n, link)
				pages[link] = retailDocument(link, test.employer, "Software Developer", id)
			}
			batch := readPages(t, b, pages)
			if !batch.Complete || len(batch.Ads) != 2 || batch.Ads[0].Job.Company != site.name {
				t.Fatal(batch)
			}
			index := pages[site.url]
			for _, bad := range []string{
				strings.Replace(index, test.division, "de/unsere-unternehmen/job/other", 1),
				strings.Replace(index, "1 - 1", "2 - 2", 1),
				strings.Replace(index, "jobs.migros.ch", "jobs.migros.ch.invalid", 1),
				strings.Replace(index, "0ea55b20", "bad", 1),
			} {
				if _, _, err := swissRetailPage([]byte(bad), site, 0); err == nil {
					t.Fatal(bad)
				}
			}
			// A shifting result set can repeat an earlier page under a new number.
			pages[site.url+"?page=2"] = strings.Replace(index, "1 - 1", "2 - 2", 1)
			c := indexFixture(t, func(r *http.Request) (int, string) { return 200, pages[r.URL.String()] })
			if batch, err := c.Board(t.Context(), b); err == nil || batch.Complete || len(batch.Ads) != 0 {
				t.Fatal(batch, err)
			}
		}
	})
}
