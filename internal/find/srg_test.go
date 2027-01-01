package find

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestSRGWorkplaceAndLocalisedPosting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "srgssr"}
		const id = "7225e36c-7b53-4f16-b089-1e130b60a987"
		link := BoardURL(b) + "rts/offene-stellen/engineer/" + id
		canonical := strings.Replace(link, "offene-stellen", "emplois-vacantes", 1)
		row := `<div class="jobContent countJobRecords"><a href="` + link + `"><h1>Data Engineer</h1></a><small>80-100%, Genève</small><a class="readMore" href="` + link + `">Details</a></div>`
		index := `<section id="jobResults">` + row + `</section><section id="jobResultsInLine">` + row + `</section>`
		page := strings.NewReplacer("2025-03-07", "1999-02-01", "London", "Bern", "GB", "Suisse").Replace(jobDocument(canonical, "RTS - Radio Télévision Suisse", "Data<br/>Engineer"))
		pages := map[string]string{BoardURL(b): index, link: page}
		got := readPages(t, b, pages)
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != id || got.Ads[0].Job.Location != "Genève, Suisse" || got.Ads[0].Job.URL != canonical || got.Ads[0].Job.Title != "Data Engineer" {
			t.Fatal(got)
		}
		for _, bad := range []string{
			row,
			strings.Replace(index, row, row+row, 1),
			strings.ReplaceAll(index, "jobs.srgssr.ch", "other.example"),
			strings.Replace(index, "engineer", "wrong", 1),
			strings.ReplaceAll(index, "/rts/", "/bad/"),
			strings.ReplaceAll(index, id, id+"?extra"),
			strings.Replace(index, "80-100%, ", "", 1),
		} {
			if _, err := srgLinks([]byte(bad)); err == nil {
				t.Fatal(bad)
			}
		}
		for _, bad := range []string{
			strings.Replace(page, id, "wrong", 1),
			strings.Replace(page, "/rts/", "/rsi/", 1),
			strings.Replace(page, "Data", "Senior", 1),
			strings.Replace(page, "Suisse", "France", 1),
			strings.Replace(page, "RTS - Radio Télévision Suisse", "SRG SSR", 1),
			page + page,
		} {
			pages[link] = bad
			if got := readPages(t, b, pages); got.Complete || len(got.Ads) != 0 {
				t.Fatal(got)
			}
		}
	})
}
