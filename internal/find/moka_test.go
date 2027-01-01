package find

import (
	"fmt"
	"html"
	"net/http"
	"strings"
	"testing"

	"github.com/trapped/jobs/internal/core"
)

const mokaCard = `{"id":"` + sampleUUID + `","orgId":"example","mjCode":"MJ12345","title":"Process Engineer","status":"open","openedAt":"2026-03-05T05:30:00+08:00","closedAt":"2025-11-18T16:00:00Z","locations":[{"country":"中国","address":"Street name"}],"department":{"name":"Manufacturing"},"zhineng":{"name":"Engineering"},"customFields":{"111":{"name":"工作地所在城市","value":"上海市"}}}`

func mokaFixture(card string) string {
	raw := fmt.Sprintf(`{"org":{"id":"example","displayName":"Example Ltd","name":"示例","siteId":99,"type":"social"},"jobStats":{"orgId":"example","total":67},"jobs":[%s]}`, card)
	return `<input type="hidden" id="init-data" value="` + html.EscapeString(raw) + `">`
}

func TestMokaBoard(t *testing.T) {
	b := core.Board{Provider: "moka", Slug: "example.social.99"}
	const site = "https://app.mokahr.com/social-recruitment/example/99"
	for _, link := range []string{site, site + "#/job/" + sampleUUID, site + "?hash=%23%2Fjobs"} {
		if got, ok := discoveredBoard(link); !ok || got != b || BoardURL(got) != site {
			t.Fatal(got, ok)
		}
	}
	for _, raw := range []string{site + "/apply", "https://app.mokahr.com/social-recruitment/example/099", "https://app.mokahr.com/internal-recruitment/example/99", "https://app.mokahr.com.example.org/social-recruitment/example/99", "https://app.mokahr.com/social-recruitment/example%2Fbad/99"} {
		if got, ok := discoveredBoard(raw); ok {
			t.Fatal(got, raw)
		}
	}
	read := func(card string) Batch { return readPages(t, b, map[string]string{site: mokaFixture(card)}) }
	batch := read(mokaCard)
	if batch.Complete || batch.Page.Partial || !batch.Page.Sample || batch.Page.Total != 67 || len(batch.Ads) != 1 || batch.Ads[0].Native != sampleUUID {
		t.Fatal(batch)
	}
	j := batch.Ads[0].Job
	if j.Title != "Process Engineer" || j.Company != "Example Ltd" || j.URL != site+"#/job/"+sampleUUID || j.Location != "上海市, China" ||
		!strings.Contains(j.Description, "MJ12345") || strings.Contains(j.Description, "Street name") || j.Published != "2026-03-04T21:30:00Z" {
		t.Fatal(j)
	}
	if Identity(j.URL) != Identity("https://app.mokahr.com/campus-recruitment/example/8#/job/"+sampleUUID) || Identity(j.URL) == Identity("https://app.mokahr.com/social-recruitment/other/99#/job/"+sampleUUID) {
		t.Fatal("job identity requires the organization and posting UUID")
	}
	if Identity(j.URL) == Identity(site+"#/job/12345678-9abc-4def-be99-123456789012") {
		t.Fatal("merged two roles on the same board")
	}
	for _, p := range [][2]string{{`"open"`, `"closed"`}, {"2026-03-05", "2199-03-05"}, {"2025-11-18", "2026-03-08"}, {"2025-11-18", "missing"}, {"中国", ""}, {"MJ12345", ""}, {"Process Engineer", "Job Posting Template"}} {
		bad := read(strings.Replace(mokaCard, p[0], p[1], 1))
		if len(bad.Ads) != 0 || bad.Complete {
			t.Fatal(p, bad)
		}
	}
}

func TestMokaIdentityAndRedirects(t *testing.T) {
	b := core.Board{Provider: "moka", Slug: "example.social.99"}
	site := BoardURL(b)
	c := New("")
	page := mokaFixture(mokaCard)
	redirect := ""
	count := 0
	c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.String() != site || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" && count == 0 {
			t.Fatal("unexpected request")
		}
		count++
		if count == 1 && redirect != "" {
			resp := mockPage(http.StatusFound, "")
			resp.Header.Set("Location", redirect)
			resp.Header.Add("Set-Cookie", "visit=public; Secure; HttpOnly; Path=/")
			return resp, nil
		}
		if count == 2 && r.Header.Get("Cookie") != "visit=public" {
			t.Fatal("missing visitor session")
		}
		return mockPage(200, page), nil
	})
	for _, p := range [][2]string{{"social", "camp"}, {"example", "other"}, {"99", "44"}, {"init-data", "other-data"}} {
		count = 0
		page = strings.Replace(mokaFixture(mokaCard), p[0], p[1], 1)
		if batch, e := c.Board(t.Context(), b); e == nil || len(batch.Ads) > 0 {
			t.Fatal(p, batch)
		}
	}
	for _, raw := range []string{mokaFixture(strings.Replace(mokaCard, sampleUUID, "bad", 1)), mokaFixture(strings.Replace(mokaCard, "example", "unrelated", 1)), mokaFixture(mokaCard + "," + mokaCard), mokaFixture("")} {
		count = 0
		page = raw
		if batch, e := c.Board(t.Context(), b); e == nil || len(batch.Ads) > 0 {
			t.Fatal("accepted invalid inventory")
		}
	}
	page = mokaFixture(mokaCard)
	for _, dest := range []string{site, site, "https://outside.example.com", site + "?next=1", "https://app.mokahr.com/social-recruitment/other/99"} {
		redirect = dest
		count = 0
		batch, e := c.Board(t.Context(), b)
		if dest == site {
			if e != nil || len(batch.Ads) != 1 || count != 2 {
				t.Fatal(e, batch, count)
			}
		} else if e == nil || len(batch.Ads) > 0 || count != 1 {
			t.Fatal("followed a different location", dest)
		}
	}
}
