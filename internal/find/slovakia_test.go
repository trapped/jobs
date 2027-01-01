package find

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/trapped/jobs/internal/core"
)

const skTestLink = "https://www.eures.sk/pracovne-ponuky/engineering_123/"
const skTestPage = `<link rel="canonical" href="` + skTestLink + `">
<link rel="shortlink" href="https://www.eures.sk/?p=45639">
<meta property="article:published_time" content="2026-03-01T22:32:10+01:00">
<article class="post-45639 type-pracovne-ponuky status-publish">
<h1>Related role</h1>
<div><h1 class="entry-title">Výrobný inžinier</h1>
<div>Example Works<span>ID:45639</span></div></div>
<div><span>Miesto výkonu</span><span class="justify-center"><img alt="logo"></span><span>Dánsko | Aalborg</span></div>
<div><span>Druh pracovného pomeru</span><span aria-hidden="true"></span><span>plný úväzok</span></div>
<div><span>Ponúkaná mzda</span><span>48 EUR / hod</span></div>
<div><span>Popis pracovnej ponuky:</span></div><div>Design a process for injectable medicines.</div>
<div><span>Dátum platnosti do:</span></div><div>31.01.2099</div>
<div><span>Voľné pracovné miesta:</span></div><div>2</div>
<div><span>Požiadavky:</span></div><div>GMP</div>
<div><span>Kontakt:</span></div><div>recruiter@example.org</div>
<a href="https://outside.test/apply">Apply now</a></article>`

func TestSlovakVacancy(t *testing.T) {
	b, ok := fromURL(skTestLink)
	if !ok || b.Provider != "eures" || b.Slug != "slovakia" || BoardURL(b) != slovakBoardURL {
		t.Fatal(b)
	}
	for _, link := range []string{"https://www.eures.sk/", "https://www.eures.sk/pracovne-ponuky/example/apply/", "https://www.eures.sk.evil.example/pracovne-ponuky/job/", skTestLink + "?q=m", skTestLink + "#other", "https://www.eures.sk/pracovne-ponuky/../"} {
		if _, ok := fromURL(link); ok {
			t.Errorf("accepted %q", link)
		}
	}
	for _, pair := range [][2]string{
		{"post-45639", "post-1"}, {"p=45639", "p=7"}, {"ID:45639", "ID:9"}, {"status-publish", "draft"},
		{skTestLink, skTestLink + "more/"}, {"Dánsko | Aalborg", ""}, {"Example Works", ""}, {"31.01.2099", "31.02.2099"},
		{"31.01.2099", "01.01.2020"}, {">2<", ">0<"}, {"Design a process for injectable medicines.", ""}, {"article:published_time", "article:modified_time"},
	} {
		if _, _, err := slovakOffer([]byte(strings.ReplaceAll(skTestPage, pair[0], pair[1])), skTestLink); err == nil {
			t.Errorf("accepted invalid %q", pair[0])
		}
	}
	j, id, err := slovakOffer([]byte(skTestPage), skTestLink)
	if err != nil || id != "45639" || j.Title != "Výrobný inžinier" || j.Company != "Example Works" || j.Location != "Dánsko (Denmark) | Aalborg" || j.Published != "2026-03-01" || j.Expires != "2099-01-31" || j.Contract != "full-time" || !strings.Contains(j.Description, "GMP") || !strings.Contains(j.Description, "48 EUR") || strings.Contains(j.Description, "@") || strings.Contains(j.Description, "Apply now") || j.Pay.Low != 0 {
		t.Fatal(id, j, err)
	}
	if slovakWorkplace("Švajčiarsko") != "Švajčiarsko (Switzerland)" || slovakWorkplace("Island Street | Dublin") != "Island Street | Dublin" {
		t.Error("wrong country mapping")
	}
}

func TestSlovakSitemapAndRead(t *testing.T) {
	c := New("")
	const row = `<url><loc><![CDATA[%s]]></loc></url>`
	var index strings.Builder
	index.WriteString("<urlset>")
	for i := range jobsPerPage {
		fmt.Fprintf(&index, row, fmt.Sprintf("%spage-%d/", slovakBoardURL, i))
	}
	fmt.Fprintf(&index, row, skTestLink)
	index.WriteString("</urlset>")
	calls := 0
	c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" {
			t.Fatal(r.Method)
		}
		switch r.URL.String() {
		case slovakSitemap:
			return mockPage(200, index.String()), nil
		case skTestLink:
			return mockPage(200, skTestPage), nil
		}
		t.Fatal("unexpected URL", r.URL)
		return nil, ErrURL
	})
	b := core.Board{Provider: "eures", Slug: "slovakia"}
	batch, e := c.BoardFrom(t.Context(), b, Cursor{Offset: 1})
	if e != nil || calls != 2 || batch.Page == nil || batch.Page.Partial || batch.Page.Total != 16 || len(batch.Page.IDs) != 1 || batch.Page.IDs[0] != "45639" || batch.NextOffset != 0 || len(batch.Ads) != 1 || batch.Ads[0].Source != "eures:slovakia" || batch.Ads[0].Quality != 3 || batch.Ads[0].Native != "45639" {
		t.Fatal(e, calls, batch)
	}
	invalid := fmt.Sprintf("<urlset>"+row+row+row+"</urlset>", skTestLink, skTestLink, "https://outside.test/")
	refs, n, e := slovakIndex([]byte(invalid), 0)
	if e != nil || n != 3 || refs[1].link != "" || refs[2].link != "" {
		t.Fatal(refs, n, e)
	}
	if _, _, e = slovakIndex([]byte(invalid), 1); e == nil {
		t.Fatal("missing page")
	}
}
