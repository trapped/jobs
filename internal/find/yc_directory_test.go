package find

import (
	"net/http"
	"strings"
	"testing"
)

// The two sitemap routes negotiate XML. Job and company details remain
// separate page reads and cannot be synthesized from a directory entry.
func TestYCSitemapNegotiation(t *testing.T) {
	c := New("")
	c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Host != "www.ycombinator.com" || r.URL.RawQuery != "" {
			t.Fatal(r.Method, r.URL)
		}
		if !strings.HasPrefix(r.Header.Get("Accept"), "application/xml") {
			return mockPage(http.StatusNotFound, `{}`), nil
		}
		var entry string
		switch r.URL.Path {
		case "/jobs/sitemap":
			entry = "/companies/solar/jobs/98u8-engineer"
		case "/companies/sitemap":
			entry = "/companies/solar"
		default:
			t.Fatal(r.URL)
		}
		return mockPage(http.StatusOK, "<urlset><url><loc>"+ycSite+entry+"</loc></url></urlset>"), nil
	})
	out, err := c.InvestorFeed(t.Context(), "yc")
	if err != nil || len(out.Profiles) != 1 || out.Profiles[0].Slug != "solar" || len(out.Members) != 0 {
		t.Fatal(out, err)
	}
	boards, err := c.YCBoards(t.Context())
	if err != nil || len(boards) != 1 || boards[0].Provider != "yc" || boards[0].Slug != "solar" {
		t.Fatal(boards, err)
	}
}
