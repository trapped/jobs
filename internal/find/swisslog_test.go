package find

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestSwisslogCountryAndDates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "swisslog-ch"}
		const id = "11b1ec6f-cd94-4918-a18e-94e1c91a3aca"
		link := "https://www.swisslog.com/de-de/karriere/offene-stellen/engineer-3751"
		row := `{"item_id":"` + id + `","href":"` + link + `","headline":"Engineer","date":"March 4, 1999","facetsTop":["Aarau, Switzerland"],"facetsBottom":["hybrid"],"facets":["` + swisslogCountry + `"]}`
		index := `{"items":[{"href":"https://other.invalid/outside","facetsTop":["London, UK"],"facets":["UK"]},` + row + `],"facets":[{"Value":"` + swisslogCountry + `","Count":1}]}`
		page := strings.NewReplacer("2025-03-07", "1999-12-01", "London", "Aarau", "GB", "Schweiz", `"@type":"JobPosting"`, `"@type":"JobPosting","identifier":{"value":"{`+strings.ToUpper(id)+`}"}`).Replace(jobDocument(link, "Swisslog", "Engineer - Swisslog"))
		pages := map[string]string{swisslogIndex: index, link: page}
		got := readPages(t, b, pages)
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != id {
			t.Fatal(got)
		}
		j := got.Ads[0].Job
		if j.Title != "Engineer" || j.Published != "1999-03-04" || j.Location != "Aarau, Switzerland" || j.Work != "hybrid" {
			t.Fatal(j)
		}
		for _, bad := range []string{
			strings.Replace(index, `"Count":1`, `"Count":2`, 1),
			strings.NewReplacer(`"Count":1`, `"Count":2`, row, row+","+row).Replace(index),
			strings.Replace(index, swisslogCountry, "UK", 1),
			strings.Replace(index, "Switzerland", "Austria", 1),
			strings.Replace(index, "London, UK", "Geneva, Switzerland", 1),
			strings.Replace(index, "March 4", "March 40", 1),
			strings.Replace(index, link, link+"/apply", 1),
			strings.Replace(index, "www.swisslog.com", "example.org", 1),
		} {
			if _, err := swisslogCards([]byte(bad)); err == nil {
				t.Fatal(bad)
			}
		}
		for _, bad := range []string{
			strings.Replace(page, strings.ToUpper(id), "other", 1),
			strings.Replace(page, "Engineer - Swisslog", "Other - Swisslog", 1),
			strings.Replace(page, "Aarau", "Zürich", 1),
			strings.Replace(page, link, link+"1", 1),
			page + page,
		} {
			pages[link] = bad
			if got := readPages(t, b, pages); got.Complete || len(got.Ads) > 0 {
				t.Fatal(got)
			}
		}
	})
}
