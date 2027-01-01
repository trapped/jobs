package find

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/trapped/jobs/internal/core"
)

const bobID = "320e8ed1-8c76-4972-8854-6481df3e3a18"

func TestHiBobRegistry(t *testing.T) {
	catalog := newCatalog()
	catalog.addAdapters(true)
	seeds := catalog.seeds
	for slug, site := range hiBobSites {
		b := core.Board{Provider: "hibob", Slug: slug}
		home := "https://" + slug + ".careers.hibob.com/jobs"
		if BoardURL(b) != home || BoardName(b) != site.name || !(Member{Domain: site.domain}).matchesBoard(b) || (Member{Domain: "zivver.com", Name: site.name}).matchesBoard(b) {
			t.Fatal("wrong employer", slug)
		}
		found := false
		for _, s := range seeds {
			if s.Provider == "hibob" && s.Slug == slug {
				found = true
				break
			}
		}
		if !found {
			t.Fatal("missing from opted-in adapter list", slug)
		}
		for _, url := range []string{home, home + "/", home + "/" + bobID + "?ref=portfolio"} {
			if got, ok := discoveredBoard(url); !ok || got != b {
				t.Fatal("undiscovered", url, got)
			}
		}
	}
	for _, raw := range []string{
		"https://unknown.careers.hibob.com/jobs",
		"https://xanadu.careers.hibob.com.example/jobs",
		"https://xanadu.careers.hibob.com/api/job-ad",
		"https://xanadu.careers.hibob.com/jobs/search",
		"https://xanadu.careers.hibob.com/jobs/" + bobID + "/apply",
		"https://xanadu.careers.hibob.com/jobs/" + bobID + "%2fother",
		"https://xanadu.careers.hibob.com@other.careers.hibob.com/jobs",
	} {
		if _, ok := discoveredBoard(raw); ok {
			t.Fatal(raw)
		}
	}
	for _, b := range []core.Board{{Provider: "hibob", Slug: "xanadu.example"}, {Provider: "ashby", Slug: "xanadu"}} {
		if HiBobHome(b) != "" {
			t.Fatal("arbitrary navigation", b)
		}
	}
}

func bobScreen() HiBobPage {
	return HiBobPage{
		Site: []byte(`{"companyName":"Xanadu ","isPublished":true}`),
		Inventory: []byte(`{"jobAdDetails":[
 {"id":"` + bobID + `","title":"Metrology Engineer","publishedAt":"2025-03-01T10:50:15.193046Z",
  "description":"<p>Build and calibrate optical test equipment.</p>","requirements":"<p>Experience with photonics.</p>",
  "responsibilities":"<p>Measure light.</p>","benefits":"<p>Health coverage</p>",
  "site":"Remote","country":"United States","workspaceType":"On site","employmentType":"Full Time",
  "postingLocations":[{"displayValue":"Toronto","country":"Canada"}],
  "payTransparencyMinSalary":110000,"payTransparencyMaxSalary":140000,"payTransparencySalaryCurrency":"CAD","payTransparencySalaryPayPeriod":"Annual"},
 {"id":"ddf103a2-537b-407e-aa3b-644a62ccacf6","title":"Lab Technician","publishedAt":"2025-12-01T11:00:00Z",
  "site":"Secret lab","country":"Netherlands","hideLocationInformation":true,"employmentType":"Fixed Term",
  "description":"Support the hardware team and manage lab equipment.","payTransparencySalaryPayPeriod":"Monthly","payTransparencySalaryCurrency":"EUR","payTransparencyMinSalary":3000,"payTransparencyMaxSalary":4200},
 {"id":"ddf103a2-537b-407e-aa3b-644a62ccacf7","title":"Data Engineer","employmentType":"Internal"}
 ]}`),
		Titles: []string{"Metrology Engineer", "Lab Technician"}, Heading: "Metrology Engineer", Total: []string{"Total: 3"}, Apply: true, Share: true}
}

func TestHiBobInventory(t *testing.T) {
	b := core.Board{Provider: "hibob", Slug: "xanadu"}
	ctx := t.Context()
	client := New("")
	if _, err := client.Board(ctx, b); !errors.Is(err, ErrFeed) {
		t.Fatal(err)
	}
	p := bobScreen()
	client.HiBob = func(_ context.Context, board core.Board) (HiBobPage, error) {
		if board != b {
			t.Fatal(board)
		}
		return p, nil
	}
	batch, err := client.Board(ctx, b)
	if err != nil || !batch.Complete || len(batch.Ads) != 2 {
		t.Fatal(batch, err)
	}
	a := batch.Ads[0]
	j := a.Job
	if a.Native != bobID || a.Source != "hibob:xanadu" || a.Quality != 3 || j.Company != "Xanadu" || j.Title != "Metrology Engineer" || j.URL != BoardURL(b)+"/"+bobID || j.Contract != "full-time" || j.Work != "onsite" || j.Location != "Toronto" || j.Areas != "Canada" || j.Pay != (core.Pay{Low: 110000, High: 140000, Currency: "CAD", Period: "year"}) || j.Published != "2025-03-01T10:50:15Z" || j.Description != "Build and calibrate optical test equipment.\nMeasure light.\nExperience with photonics.\nHealth coverage" {
		t.Fatal(a)
	}
	j = batch.Ads[1].Job
	if j.Contract != "temporary" || j.Location != "" || j.Areas != "" || j.Pay.Period != "month" {
		t.Fatal(j)
	}
	for _, change := range []func(*HiBobPage){
		func(p *HiBobPage) { p.Site = []byte(`{"companyName":"Xanadu","isPublished":false}`) },
		func(p *HiBobPage) { p.Site = []byte(`{"companyName":"Xanadu Research","isPublished":true}`) },
		func(p *HiBobPage) { p.Site = []byte(`{"companyName":"Xanadu"}`) },
		func(p *HiBobPage) { p.Inventory = []byte(`{"jobAdDetails":[]}`); p.Total = []string{"Total: 0"} },
		func(p *HiBobPage) {
			p.Inventory = []byte(strings.Replace(string(p.Inventory), bobID, "ddf103a2-537b-407e-aa3b-644a62ccacf6", 1))
		},
		func(p *HiBobPage) { p.Inventory = []byte(strings.Replace(string(p.Inventory), bobID, "../apply", 1)) },
		func(p *HiBobPage) { p.Inventory = []byte("{") },
		func(p *HiBobPage) { p.Total = []string{"Total: 4"} },
		func(p *HiBobPage) { p.Total = append(p.Total, "Total: 3") },
		func(p *HiBobPage) { p.Titles[1] = p.Titles[0] },
		func(p *HiBobPage) { p.Titles[0] = "Another role" },
		func(p *HiBobPage) { p.Heading = "Unlisted" },
		func(p *HiBobPage) { p.Apply = false },
		func(p *HiBobPage) { p.Share = false },
	} {
		p = bobScreen()
		change(&p)
		if batch, err = client.Board(ctx, b); !errors.Is(err, ErrFeed) || len(batch.Ads) > 0 || batch.Complete {
			t.Fatal(batch, err)
		}
	}
	for _, v := range [][2]string{{"2025-12-01", "2199-12-01"}, {"2025-12-01", "invalid"}, {"Support the hardware team and manage lab equipment.", "Empty"}} {
		p = bobScreen()
		p.Inventory = []byte(strings.Replace(string(p.Inventory), v[0], v[1], 1))
		if batch, err = client.Board(ctx, b); err != nil || batch.Complete || len(batch.Ads) != 1 || batch.Ads[0].Native != bobID {
			t.Fatal(batch, err)
		}
	}
	client.HiBob = func(context.Context, core.Board) (HiBobPage, error) { return p, BrowserStatus(429, "9000") }
	batch, err = client.Board(ctx, b)
	if err == nil || batch.Complete || len(batch.Ads) > 0 {
		t.Fatal(batch, err)
	}
	batch.Failed(err)
	if batch.RetryAfter.IsZero() {
		t.Fatal("lost rate limit")
	}
}
