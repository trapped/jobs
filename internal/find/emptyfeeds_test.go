package find

import (
	"github.com/trapped/jobs/internal/core"
	"net/http"
	"strings"
	"testing"
)

func TestVerifiedEmptyFeeds(t *testing.T) {
	for _, fixture := range []struct {
		b     core.Board
		xml   string
		wrong [][2]string
	}{
		{core.Board{Provider: "personio", Slug: "tools"}, `<?xml version="1.0" encoding="UTF-8"?>
  <workzag-jobs>

  </workzag-jobs>`, [][2]string{{"workzag-jobs", "jobs"}, {"<workzag-jobs>", `<workzag-jobs status="error">`}, {"</workzag-jobs>", "error</workzag-jobs>"}, {"</workzag-jobs>", "<error>Unavailable</error></workzag-jobs>"}}},
		{core.Board{Provider: "teamtailor", Slug: "tools.teamtailor.com"}, `<?xml version="1.0" encoding="UTF-8"?>
  <rss version="2.0" xmlns:tt="https://teamtailor.com/locations">
  <channel><title>Tools</title><description>Current job openings</description>
  <link>https://tools.teamtailor.com/jobs</link></channel></rss>`,
			[][2]string{{"Tools", " "}, {"<channel>", `<channel error="unavailable">`}, {"https://teamtailor.com/locations", "https://other.invalid"}, {"tools.teamtailor.com", "other.teamtailor.com"},
				{"</rss>", "<channel/></rss>"}, {"</channel>", "<warning>Busy</warning></channel>"}, {"</channel>", "<item/></channel>"}, {"</title>", "</title><title>Conflict</title>"}, {"2.0", "1.0"}}},
	} {
		check := func(raw string, ok bool) {
			t.Helper()
			client := indexFixture(t, func(r *http.Request) (int, string) { return 200, raw })
			batch, err := client.Board(t.Context(), fixture.b)
			if ok != (err == nil) || ok != batch.Complete || len(batch.Ads) != 0 {
				t.Errorf("%s got %v %v", raw, batch, err)
			}
		}
		check(fixture.xml, true)
		check(fixture.xml+fixture.xml, false)
		for _, change := range fixture.wrong {
			check(strings.ReplaceAll(fixture.xml, change[0], change[1]), false)
		}
	}
}

func TestBrandedTeamtailor(t *testing.T) {
	const site = "https://careers.pharmanovia.com/jobs"
	const opening = site + "/721-development-engineer"
	const canonical = "https://pharmanovia.teamtailor.com/jobs"
	const raw = `<rss version="2.0" xmlns:tt="https://teamtailor.com/locations"><channel>
 <title>Pharmanovia</title><description>Open positions</description><link>` + canonical + `</link>
 <item><title>Development Engineer</title><link>` + opening + `</link>
 <pubDate>Mon, 07 Dec 2026 12:48:41 +0100</pubDate><description>Deliver process engineering improvements.</description>
 <tt:locations><tt:location><tt:name>Madrid</tt:name><tt:country>Spain</tt:country></tt:location></tt:locations></item></channel></rss>`
	b := core.Board{Provider: "teamtailor", Slug: "pharmanovia.teamtailor.com"}
	for _, link := range []string{opening, site, site + ".rss", canonical, canonical + "/721-development-engineer"} {
		if board, ok := discoveredBoard(link); !ok || board != b {
			t.Fatal("split branded tenant", link, board, ok)
		}
	}
	for _, change := range [][2]string{{"", ""}, {"careers.pharmanovia.com", "career.qpharma.com"}, {"careers.pharmanovia.com", "careers.pharmanovia.com.invalid"}, {"pharmanovia.teamtailor.com", "other.teamtailor.com"}, {"/721-", "/apply/721-"}, {"<title>Pharmanovia", "<title>"}} {
		client := indexFixture(t, func(r *http.Request) (int, string) {
			if r.URL.String() != canonical+".rss" {
				t.Fatalf("untrusted request %s", r.URL)
			}
			return 200, strings.ReplaceAll(raw, change[0], change[1])
		})
		batch, err := client.Board(t.Context(), b)
		if change[0] != "" {
			if batch.Complete || len(batch.Ads) > 0 {
				t.Errorf("accepted %q: %v", change, batch)
			}
			continue
		}
		if err != nil || !batch.Complete || len(batch.Ads) != 1 {
			t.Fatal(batch, err)
		}
		ad := batch.Ads[0]
		if ad.Job.Company != "Pharmanovia" || ad.Job.URL != opening || ad.Job.Location != "Madrid" || ad.Native != "721" || ad.Source != "teamtailor:"+b.Slug || ad.Quality != 3 {
			t.Error(ad)
		}
	}
}

func TestEmptyRedirectKeepsExistingListings(t *testing.T) {
	for _, b := range []core.Board{{Provider: "teamtailor", Slug: "tools.teamtailor.com"}, {Provider: "personio", Slug: "tools"}} {
		reads := 0
		client := New("")
		client.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			reads++
			resp := mockPage(http.StatusFound, "")
			resp.Header = http.Header{"Location": {"https://other.example.org/jobs"}}
			return resp, nil
		})
		batch, err := client.Board(t.Context(), b)
		if err == nil || batch.Complete || reads != 1 {
			t.Fatal(b, reads, batch, err)
		}
	}
}
