package find

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/trapped/jobs/internal/core"
)

func TestICIMSSites(t *testing.T) {
	for host, site := range icimsSites {
		b := core.Board{Provider: "icims", Slug: host}
		base := "https://" + host + site.path
		if !ValidBoard(b) || BoardURL(b) != base || BoardName(b) != site.name {
			t.Fatal(b, BoardName(b))
		}
		for _, link := range []string{base, base + "/", base + "/81943?lang=en-us"} {
			if got, ok := discoveredBoard(link); !ok || got != b {
				t.Fatal(link, ok, got)
			}
		}
		if Identity(base+"/81943?lang=en-us") != Identity(base+"/81943/") || Identity(base+"/81943") == Identity(base+"/81944") {
			t.Fatal(host)
		}
		if !(Member{Domain: site.domain}).matchesBoard(b) || (Member{Domain: "other.com", Name: site.name}).matchesBoard(b) {
			t.Fatal(site.domain)
		}
	}
	for _, raw := range []string{"https://jobs.booking.com.evil.example/booking/jobs/123", "https://www.github.careers/careers-home/jobs/1/apply", "https://careers.amd.com/careers-home/jobs/123%2F", "https://jobs.booking.com/api/jobs", "https://careers-githubinc.icims.com/jobs/123/login"} {
		if b, ok := discoveredBoard(raw); ok {
			t.Fatal(raw, b)
		}
	}
}

func icimsSample(id int) string {
	return fmt.Sprintf(`{"data":{"req_id":"%[1]d","slug":"%[1]d","title":"Senior Process Engineer","hiring_organization":"Advanced Micro Devices, Inc","posted_date":"1999-02-13T23:11:12-0500","client_code":"amd","ats_code":"icims","full_location":"Dublin, Ireland","country":"Ireland","location_type":"ANY","description":"<p>Build and validate complex semiconductor processes.</p>","apply_url":"https://global-external-amd.icims.com/jobs/%[1]d/login?source=portal","employment_type":"FULL_TIME","searchable":true,"internal":false,"external":false,"applyable":true}}`, id)
}

func icimsPage(total int, rows ...string) string {
	return fmt.Sprintf(`{"jobs":[%s],"count":%d,"totalCount":%d}`, strings.Join(rows, ","), total, total)
}

func TestICIMSPublication(t *testing.T) {
	b := core.Board{Provider: "icims", Slug: "careers.amd.com"}
	read := func(body string) Batch {
		return readPages(t, b, map[string]string{"https://careers.amd.com/api/jobs?limit=100&page=1&sortBy=req_id": body})
	}
	s := icimsSample(4321)
	ads := read(icimsPage(1, s))
	if !ads.Complete || len(ads.Ads) != 1 || ads.Ads[0].Native != "4321" {
		t.Fatal(ads)
	}
	j := ads.Ads[0].Job
	if j.URL != "https://careers.amd.com/careers-home/jobs/4321" || j.Company != "AMD" || j.Work != "unknown" || j.Contract != "full-time" || j.Published != "1999-02-14" || j.Location != "Dublin, Ireland" || j.Description != "Build and validate complex semiconductor processes." {
		t.Fatal(j)
	}
	for _, x := range [][2]string{{"4321", "9876"}, {"/4321/", "/1234/"}, {"amd.icims.com", "amd.icims.com.evil.example"}, {"global-external-amd", "careers-other"}, {"Advanced Micro Devices", "Other"}, {"\"amd\"", "\"other\""}, {"\"icims\"", "\"other\""}, {"internal\":false", "internal\":true"}, {"searchable\":true", "searchable\":false"}, {"applyable\":true", "applyable\":false"}, {"\"applyable\":true", "\"other\":true"}, {"1999", "2199"}, {"1999", "bad"}, {"Dublin, Ireland", ""}} {
		bad := strings.Replace(s, x[0], x[1], 1)
		if bad == s {
			t.Fatal(x)
		}
		batch := read(icimsPage(2, icimsSample(5555), bad))
		if batch.Complete || !batch.Page.Partial || len(batch.Ads) != 1 || len(batch.Withdrawn) > 0 {
			t.Fatal(x, batch)
		}
	}
	past := strings.Replace(s, `"posted_date":`, `"posting_expiry_date":"2000-02-17T00:00:00Z","posted_date":`, 1)
	if out := read(icimsPage(1, past)); !out.Complete || len(out.Ads) != 0 || !slices.Equal(out.Withdrawn, []string{"4321"}) {
		t.Fatal(out)
	}
	if out := read(icimsPage(2, s, s)); out.Complete || len(out.Ads) != 1 || !out.Page.Partial {
		t.Fatal(out)
	}
	if out := read(icimsPage(1, strings.Replace(s, "Senior Process Engineer", "General Application", 1))); len(out.Ads) != 0 {
		t.Fatal(out)
	}
}

func TestICIMSPages(t *testing.T) {
	c := New("")
	b := core.Board{Provider: "icims", Slug: "careers.amd.com"}
	calls := 0
	var body string
	page := 1
	c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if want := fmt.Sprintf("https://careers.amd.com/api/jobs?limit=100&page=%d&sortBy=req_id", page); r.Method != "GET" || r.URL.String() != want {
			t.Fatal(r.Method, r.URL, want)
		}
		return mockPage(200, body), nil
	})
	for _, malformed := range []string{`{"jobs":[]}`, `{"jobs":null,"count":0,"totalCount":0}`, `{"totalCount":3,"jobs":[]}`, `{"totalCount":0,"count":1,"jobs":[]}`, "<html>Unavailable</html>"} {
		body = malformed
		if out, e := c.Board(t.Context(), b); e == nil || out.Complete || len(out.Ads) > 0 {
			t.Fatal(body, out, e)
		}
	}
	body = icimsPage(0)
	if out, e := c.Board(t.Context(), b); e != nil || !out.Complete {
		t.Fatal(out, e)
	}
	body = icimsPage(101, icimsSample(901))
	if out, e := c.Board(t.Context(), b); e != nil || out.Complete || !out.Page.Partial || out.NextOffset != 0 {
		t.Fatal(out, e)
	}
	var rows []string
	for i := range 100 {
		rows = append(rows, icimsSample(3000+i))
	}
	calls = 0
	body = icimsPage(101, rows...)
	first, e := c.Board(t.Context(), b)
	if e != nil || first.Complete || first.NextOffset != 100 || first.Page.Partial || len(first.Ads) != 100 || calls != 1 {
		t.Fatal(e, first.NextOffset, calls)
	}
	page = 2
	body = icimsPage(101, icimsSample(3100))
	next, e := c.BoardFrom(t.Context(), b, Cursor{Offset: 100})
	if e != nil || next.Complete || next.NextOffset != 0 || next.Page.Partial || len(next.Ads) != 1 || calls != 2 || next.Page.RowOffset != 100 {
		t.Fatal(e, next)
	}
	if _, e = c.BoardFrom(t.Context(), b, Cursor{Offset: 99}); e == nil || calls != 2 {
		t.Fatal(e, calls)
	}
	for _, size := range []int{100, 92, 0} {
		body = icimsPage(size)
		out, e := c.BoardFrom(t.Context(), b, Cursor{Offset: 100})
		if e != nil || out.Complete || out.NextOffset != 0 || !out.Page.Partial || out.Page.Total != size || len(out.Withdrawn) != 0 {
			t.Fatal(e, out)
		}
	}
	body = icimsPage(101)
	if _, e = c.BoardFrom(t.Context(), b, Cursor{Offset: 100}); e == nil {
		t.Fatal("empty page before last row")
	}
}
