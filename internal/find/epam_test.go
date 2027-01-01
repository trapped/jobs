package find

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func epamFixture(url string, total, start, end int) string {
	const country = `{"id":"4000741400009107797","name":"Switzerland"}`
	var cards, rows []string
	for i := start; i < end; i++ {
		id := fmt.Sprintf("blt%016d", i)
		path := "/en/vacancy/software-engineer-" + id + "_en"
		cards = append(cards, `<a href="`+path+`">Engineer</a>`)
		rows = append(rows, `{"uid":"`+id+`","tenant":"epamgdo","name":"Engineer","hiring_type":"vacancy","is_expired":false,"is_hidden":false,"text":"`+strings.Repeat(sampleDescription, 2)+`","vacancy_type":"Hybrid","created_at":"1999-02-01T12:00:00Z","seo":{"url":"`+path+`"},"country":[`+country+`],"city":[{"name":"Lausanne","country":`+country+`}]}`)
	}
	return fmt.Sprintf(`%s<script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"canonicalPath":"%s","jobs":{"total":%d,"jobs":[%s]}}}}</script>`, strings.Join(cards, ""), url, total, strings.Join(rows, ","))
}

func TestEPAMSwitzerland(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "epam-ch"}
		second := epamSwitzerland + "/page/2"
		firstPage := epamFixture(epamSwitzerland, 11, 0, 10)
		pages := map[string]string{epamSwitzerland: firstPage, second: epamFixture(second, 11, 10, 11)}
		got := readPages(t, b, pages)
		if !got.Complete || len(got.Ads) != 11 || got.Ads[10].Job.Location != "Lausanne, Switzerland" || got.Ads[0].Job.Work != "hybrid" || got.Ads[10].Native != "blt0000000000000010" || got.Ads[0].Job.Areas != "Switzerland" {
			t.Fatal(got)
		}
		if board, ok := discoveredBoard("https://careers.epam.com/en/jobs?country=Switzerland"); ok && board == b {
			t.Fatal("Global index ignored the country parameter")
		}
		for _, page := range []string{epamFixture(second, 12, 10, 12), epamFixture(second, 11, 1, 2), epamFixture(epamSwitzerland, 11, 10, 11)} {
			c := indexFixture(t, func(r *http.Request) (int, string) {
				if r.URL.String() == epamSwitzerland {
					return 200, firstPage
				}
				return 200, page
			})
			if got, err := c.Board(t.Context(), b); err == nil || got.Complete {
				t.Fatal(err, got)
			}
		}
	})
}

func TestEPAMRejectsMismatchedVacancies(t *testing.T) {
	page := epamFixture(epamSwitzerland, 1, 0, 1)
	for _, other := range []string{
		strings.Replace(page, `"is_hidden":false`, `"is_hidden":true`, 1),
		strings.Replace(page, `"is_expired":false`, `"is_expired":true`, 1),
		strings.ReplaceAll(page, "Switzerland", "Austria"),
		strings.ReplaceAll(page, "4000741400009107797", "000"),
		strings.Replace(page, "Switzerland", "France", 1),
		strings.Replace(page, "epamgdo", "other", 1),
		strings.Replace(page, `"uid":"blt`, `"uid":"old`, 1),
		strings.Replace(page, ">Engineer<", ">Other<", 1),
		strings.ReplaceAll(page, "/en/vacancy/", "https://elsewhere.test/en/vacancy/"),
	} {
		c := indexFixture(t, func(*http.Request) (int, string) { return 200, other })
		if got, err := c.Board(t.Context(), core.Board{Provider: "tech", Slug: "epam-ch"}); err == nil || got.Complete || len(got.Ads) > 0 {
			t.Fatal(err, got)
		}
	}
}
