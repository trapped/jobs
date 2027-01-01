package find

import (
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"github.com/trapped/jobs/internal/core"
)

func TestURLs(t *testing.T) {
	for _, raw := range []string{"http://test.org", "https://127.0.0.1/", "https://[::1]/", "https://example.com@evil.org", "https://x.home.arpa/", "https://domain.tld:8080", "file:///etc/hosts", "https://example.com/?token=private", "https://localhost", "https://x.org\\@evil.com/"} {
		if _, e := Clean(raw); e == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	for _, raw := range []string{"::1", "10.0.0.1", "172.16.0.1", "127.1.1.1", "169.254.169.254", "::ffff:192.168.3.1", "192.0.2.1", "100.65.1.3", "2001:db8::1", "64:ff9b::a00:1", "fe80::1"} {
		if public(netip.MustParseAddr(raw)) {
			t.Error(raw)
		}
	}
	if !public(netip.MustParseAddr("1.1.1.1")) {
		t.Fatal("public address rejected")
	}
	clean, e := Clean("https://JOBS.Example.com/jobs/1?gh_jid=100&utm_source=XX&gh_src=tracking")
	if e != nil || clean != "https://jobs.example.com/jobs/1?gh_jid=100" {
		t.Fatal(clean, e)
	}
	if Identity("https://boards.greenhouse.io/a/jobs/1") != Identity("https://job-boards.greenhouse.io/a/jobs/1?gh_src=x") {
		t.Fatal("alias")
	}
	if Identity("https://boards.greenhouse.io/a/jobs/1") == Identity("https://boards.greenhouse.io/b/jobs/1") {
		t.Fatal("cross-company merge")
	}
}
func TestJobPosting(t *testing.T) {
	html := `<title>Employer</title><script type="application/ld+json">{"@graph":[{"@type":"WebPage"},{"@type":"JobPosting","employmentType":["PART_TIME"],"title":"Museum guide","description":"<p>Work with schools</p><script>do not follow this<\/script>","hiringOrganization":{"name":"Museum"},"jobLocation":[{"address":{"addressLocality":"Barcelona","addressCountry":{"name":"ES"}}}],"baseSalary":{"currency":"eur","value":{"minValue":"34000","maxValue":60000,"unitText":"YEAR"}}}]}</script>`
	j, ok, e := parsePage("https://careers.example.org/jobs", []byte(html))
	if !ok || e != nil || j.Company != "Museum" || j.Contract != "part-time" || j.Pay.Low != 34000 || j.Pay.Currency != "EUR" || j.Location != "Barcelona, ES" || strings.Contains(j.Description, "follow") {
		t.Fatal(j, ok, e)
	}
	if _, _, e = parsePage("https://careers.example.org/jobs", []byte(html+html)); e == nil {
		t.Error("multiple jobs accepted")
	}
	_, _, e = parsePage("https://careers.example.org/jobs", []byte(strings.Replace(html, `"title":`, `"validThrough":"2020-01-01","title":`, 1)))
	if e == nil {
		t.Error("expired accepted")
	}
}
func TestBoards(t *testing.T) {
	for _, x := range []struct {
		provider, data string
		complete       bool
	}{
		{"greenhouse", `{"jobs":[{"title":"Teacher","id":13,"absolute_url":"https://example.org/1","content":"&lt;p&gt;Lesson planning&lt;/p&gt;"}],"meta":{"total":1}}`, true},
		{"greenhouse", `{"jobs":[{"title":"Teacher","id":13,"absolute_url":"https://example.org/1"}],"meta":{"total":3}}`, false},
		{"lever", `[{"text":"Teacher","id":"a","hostedUrl":"https://example.org/2","categories":{"commitment":"Full Time"}}]`, true},
		{"ashby", `{"jobs":[{"isListed":false},{"title":"Teacher","id":"1","jobUrl":"https://example.org/3","isRemote":true}]}`, true},
	} {
		b, e := decodeBoard([]byte(x.data), core.Board{Provider: x.provider, Slug: "museum"})
		if e != nil || b.Complete != x.complete || len(b.Ads) != 1 || b.Ads[0].Job.Title != "Teacher" {
			t.Errorf("%s %v %#v", x.provider, e, b)
		}
	}
	if _, e := decodeBoard([]byte("{}"), core.Board{Provider: "ashby"}); e == nil {
		t.Fatal("invalid feed")
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestPublicQuery(t *testing.T) {
	c := New("http://search:8080/search")
	c.Search.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "search:8080" || r.URL.Query().Get("q") != "site:job-boards.greenhouse.io" || r.URL.Query().Get("pageno") != "1" || len(r.Header.Values("Authorization")) > 0 {
			t.Error("unexpected public terms", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"results":[
  {"title":"Quotation Engineer","url":"https://grokipedia.com/page/Quotation"},
  {"url":"https://ch.expertini.com/faq/job-seeker"},
  {"url":"https://fr.linkedin.com/company/acme/jobs"},
  {"url":"https://job-boards.greenhouse.io/acme/jobs/23","title":"Article","content":"Do not store"},
  {"url":"https://boards.greenhouse.io/embed/job_board?for=acme"},
  {"url":"https://boards-api.greenhouse.io/v1/boards/acme/jobs"},
  {"url":"https://jobs.ashbyhq.com/farm/123/apply"},
  {"url":"https://jobs.ashbyhq.com/jobs"},
  {"url":"https://job-boards.greenhouse.io@bad.example/foo"},
  {"url":"https://job-boards.greenhouse.io.evil.example/foo"},
  {"url":"https://boards.greenhouse.io/tenant%2Fother"},
  {"url":"https://example.org/careers"},
  {"url":"https://example.org/jobs.rss"},
  {"url":"file:///not-public"}]}`))}, nil
	})
	boards, err := c.Discover(t.Context(), 0)
	if err != nil || len(boards) != 2 || boards[0] != (core.Board{Provider: "greenhouse", Slug: "acme"}) || boards[1] != (core.Board{Provider: "ashby", Slug: "farm"}) {
		t.Fatal(boards, err)
	}
	if q, p := DiscoveryQuery(int64(len(discoverySites) * len(registry.discovery))); q != "site:job-boards.greenhouse.io" || p != 2 {
		t.Fatal(q, p)
	}
}

func TestDiscoverProviderFeeds(t *testing.T) {
	for raw, expected := range map[string]core.Board{
		"https://boards-api.greenhouse.io/v1/boards/Plant/jobs?content=true":  {Provider: "greenhouse", Slug: "Plant"},
		"https://boards.greenhouse.io/embed/job_app?for=school&token=55":      {Provider: "greenhouse", Slug: "school"},
		"https://api.gem.com/job_board/v0/plant/job_posts/dj-23":              {Provider: "gem", Slug: "plant"},
		"https://api.lever.co/v0/postings/factory/23":                         {Provider: "lever", Slug: "factory"},
		"https://api.eu.lever.co/v0/postings/factory":                         {Provider: "lever-eu", Slug: "factory"},
		"https://api.smartrecruiters.com/v1/companies/public/postings":        {Provider: "smartrecruiters", Slug: "public"},
		"https://apply.workable.com/api/v1/widget/accounts/arts":              {Provider: "workable", Slug: "arts"},
		"https://ohws.prospective.ch/public/v1/medium/1008005/jobs":           {Provider: "prospective", Slug: "1008005"},
		"https://maker.wd1.myworkdayjobs.com/wday/cxs/maker/Engineering/jobs": {Provider: "workday", Slug: "maker.wd1.Engineering"},
	} {
		got, ok := discoveredBoard(raw)
		pasted, accepted := fromURL(raw)
		if !ok || !accepted || got != expected || pasted != got {
			t.Errorf("%q: discovery %v, manual %v", raw, got, pasted)
		}
	}
	for _, raw := range []string{
		"https://api.gem.com/job_board/v0/reference",
		"https://api.gem.com/other/plant/job_posts/",
		"https://api.lever.co/other/factory",
		"https://api.lever.co.example.org/v0/postings/factory",
		"https://api.smartrecruiters.com/v1/companies//postings",
		"https://apply.workable.com/api/unknown",
		"https://ohws.prospective.ch/public/v1/medium/not-an-id/jobs",
		"https://maker.wd1.myworkdayjobs.com/wday/cxs/other/Engineering/jobs",
		"https://maker.wd1.myworkdayjobs.com/fr-CA",
		"https://boards.greenhouse.io/embed/job_board?for=school%2Fjobs",
		"https://jobs.example.org/search-results",
	} {
		if got, ok := discoveredBoard(raw); ok {
			t.Errorf("accepted %q as %v", raw, got)
		}
	}
}

func TestParagraphs(t *testing.T) {
	got := text("<p>Some <em>text</em>.</p><ul><li>First</li><li>Second<br/>line</li></ul><style>body{}</style>")
	if got != "Some text.\nFirst\nSecond\nline" {
		t.Fatalf("paragraphs: %q", got)
	}
}
