package find

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/trapped/jobs/internal/core"
)

// Production adapters see the same URL and transport as the crawler. The
// search result is deliberately different from the public requisition.
func tenantFixture(t *testing.T, provider, link, endpoint, payload string) Batch {
	t.Helper()
	board, ok := discoveredBoard(link)
	if !ok || board.Provider != provider || board.Slug != "chemicalworks" {
		t.Fatal(board, ok)
	}
	client := New("")
	client.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.String() != endpoint || r.Header.Get("Authorization") != "" {
			t.Fatal(r.Method, r.URL)
		}
		return mockPage(200, payload), nil
	})
	batch, e := client.Board(t.Context(), board)
	if e != nil || len(batch.Ads) != 1 {
		t.Fatal(batch, e)
	}
	if batch.Ads[0].Source != provider+":chemicalworks" || batch.Ads[0].Quality != 3 {
		t.Fatal(batch.Ads[0])
	}
	return batch
}

func TestPublishedRecruiteeOffers(t *testing.T) {
	const base = "https://chemicalworks.recruitee.com/"
	const raw = `{"offers":[
 {"id":25,"slug":"process","status":"published","title":"Process Engineer","company_name":"Chemical Works",
  "careers_url":"https://chemicalworks.recruitee.com/o/process","location":"Visp","locations":[{"city":"Visp","country":"Schweiz","country_code":"CH"}],
  "hybrid":true,"description":"<p>Validation</p>","requirements":"<p>GMP</p>","employment_type_code":"fulltime_permanent",
  "salary":{"min":"86000","max":"95000","currency":"CHF","period":"year"},"published_at":"2025-03-01 09:00:00 UTC"},
 {"id":26,"slug":"old","status":"published","careers_url":"https://chemicalworks.recruitee.com/o/old","title":"Closed role","close_at":"2000-01-01 23:59:59 UTC"},
 {"id":27,"slug":"future","status":"published","careers_url":"https://chemicalworks.recruitee.com/o/future","title":"New role","published_at":"2099-12-01T00:00:00Z"},
 {"id":28,"slug":"draft","status":"draft","title":"Draft role"}]}`
	read := func(s string) Batch {
		return tenantFixture(t, "recruitee", base+"o/any?source=external", base+"api/offers/", s)
	}
	b := read(raw)
	r := b.Ads[0]
	if !b.Complete || r.Native != "25" || r.Job.Location != "Visp" || !strings.Contains(r.Job.Areas, "Switzerland") || r.Job.Contract != "full-time" || r.Job.Work != "hybrid" || r.Job.Published != "2025-03-01T09:00:00Z" || r.Job.Pay.Low != 86000 || r.Job.Pay.Period != "year" || !strings.Contains(r.Job.Description, "GMP") {
		t.Fatal(b)
	}
	if read(strings.Replace(raw, "2000-01-01 23:59:59 UTC", "not a date", 1)).Complete {
		t.Fatal("unknown closing time accepted")
	}
	if read(strings.Replace(raw, `"draft","title"`, `"published","title"`, 1)).Complete {
		t.Fatal("missing canonical link accepted")
	}
}

func TestBreezyTenantAndListing(t *testing.T) {
	const base = "https://chemicalworks.breezy.hr/"
	const raw = `[{"id":"a48f221","friendly_id":"a48f221-bid","name":"Quotation Engineer",
 "url":"https://chemicalworks.breezy.hr/p/a48f221-bid","company":{"name":"Chemical Works","friendly_id":"chemicalworks"},
 "location":{"name":"Basel","country":{"name":"Switzerland"},"is_remote":true},
 "locations":[{"name":"Visp","is_remote":false}],"type":{"name":"Full-Time"}},
 {"id":"abfe221","friendly_id":"abfe221-pool","name":"General Application","url":"https://chemicalworks.breezy.hr/p/abfe221-pool"}]`
	read := func(s string) Batch { return tenantFixture(t, "breezy", base+"p/abfe221-pool", base+"json", s) }
	b := read(raw)
	r := b.Ads[0]
	if !b.Complete || r.Native != "a48f221" || r.Job.Company != "Chemical Works" || r.Job.Location != "Basel" || !strings.Contains(r.Job.Areas, "Visp") || r.Job.Contract != "full-time" || r.Job.Work != "unknown" {
		t.Fatal(b)
	}
	if read(strings.Replace(raw, "/p/abfe221-pool", "/p/wrong", 1)).Complete {
		t.Fatal("mismatched ID accepted")
	}
	if read(strings.Replace(raw, "chemicalworks.breezy.hr/p/abfe221", "other.breezy.hr/p/abfe221", 1)).Complete {
		t.Fatal("different tenant accepted")
	}
}

func TestJobviteListingTables(t *testing.T) {
	const raw = `<a href="/chemicalworks/job/faq">FAQ</a>
 <table class="jv-job-list"><tr><th>Title</th></tr>
 <tr><td class="jv-job-list-name"><a href="/chemicalworks/job/o42">Chemical Engineer</a></td>
 <td class="jv-job-list-location">Lyon, France</td></tr></table>`
	const base = "https://jobs.jobvite.com/"
	read := func(s string) Batch {
		return tenantFixture(t, "jobvite", base+"careers/chemicalworks/job/o567", base+"chemicalworks/jobs", s)
	}
	b := read(raw)
	if !b.Complete || b.Ads[0].Native != "o42" || b.Ads[0].Job.Location != "Lyon, France" || b.Ads[0].Job.Title != "Chemical Engineer" {
		t.Fatal(b)
	}
	for _, tail := range []string{
		`<a rel="next" href="?page=2">Next</a>`,
		`<table class="jv-job-list"><tr><td class="jv-job-list-name"><a href="/other/job/o45">Cross tenant</a></td></tr></table>`,
		`<table class="jv-job-list"><tr><td class="jv-job-list-name"><a href="/chemicalworks/job/o61">First</a><a href="/chemicalworks/job/o62">Second</a></td></tr></table>`,
	} {
		if read(raw + tail).Complete {
			t.Fatal("unreliable snapshot", tail)
		}
	}
}

func TestPublicTenantRestrictions(t *testing.T) {
	for _, input := range []string{"https://example.org/o/chemical-engineer", "https://api.recruitee.com/o/opening", "https://jobs.jobvite.com.evil.example/ads/jobs", "https://foo.breezy.hr.example.org/json", "https://foo.bar.recruitee.com/o/chemist", "https://foo-.breezy.hr/p/123"} {
		if b, ok := discoveredBoard(input); ok {
			t.Errorf("%s became %v", input, b)
		}
	}
	for _, p := range []string{"breezy", "recruitee", "jobvite"} {
		b := core.Board{Provider: p, Slug: "chemicalworks"}
		c := New("")
		c.Public.Transport = transport(func(*http.Request) (*http.Response, error) { return mockPage(200, "<p>No open positions</p>"), nil })
		if _, e := c.Board(t.Context(), b); e == nil {
			t.Errorf("%s accepted a directory", p)
		}
	}
}

// Branded sites may identify a board but only the fixed Recruitee API
// can certify an opening. Employer URL, requisition slug and ID must agree.
func TestRecruiteePublishedHosts(t *testing.T) {
	for slug, host := range recruiteeDomains {
		b := core.Board{Provider: "recruitee", Slug: slug}
		for _, raw := range []string{"https://" + host + "/", "https://" + host + "/o/process-engineer", "https://" + slug + ".recruitee.com/o/process-engineer"} {
			if got, ok := discoveredBoard(raw); !ok || got != b {
				t.Fatal(raw, got, ok)
			}
		}
		if BoardURL(b) != "https://"+host+"/" {
			t.Fatal("wrong public domain", b)
		}
	}
	for _, site := range []string{"momomedical", "momomedicalbv"} {
		b, ok := discoveredBoard("https://" + site + ".recruitee.com/o/chemist")
		if !ok || b.Provider != "recruitee" || b.Slug != "momomedicalbv" || BoardURL(b) != "https://momomedical.recruitee.com/" {
			t.Fatal("created a duplicate for a renamed account", site, b)
		}
	}
	for _, raw := range []string{"https://careers.soundboks.com/o/designer/c/new", "https://careers.soundboks.com/other", "https://careers.soundboks.com.evil.example/o/reseller", "https://jobs.crazygames.com/o/a%2Fb"} {
		if got, ok := discoveredBoard(raw); ok {
			t.Fatalf("accepted %q as %v", raw, got)
		}
	}

	for _, tc := range []struct {
		slug, tenant, host string
	}{
		{"patsnap", "patsnap", "careers.patsnap.com"},
		{"bexioag", "bexioag", "careers.bexio.com"},
		{"ergoninformatikag", "ergoninformatikag", "apply.ergon.ch"},
		{"twint", "twint", "careers.twint.ch"},
		{"proptech", "proptech", "careers.neho.ch"},
		{"soundboks", "soundboks", "careers.soundboks.com"},
		{"momomedicalbv", "momomedical", "momomedical.recruitee.com"},
	} {
		client := New("")
		link := "https://" + tc.host + "/o/designer"
		var target string
		client.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "GET" || r.URL.String() != "https://"+tc.tenant+".recruitee.com/api/offers/" {
				t.Fatal("provider endpoint changed", r.URL)
			}
			return mockPage(200, `{"offers":[{"id":3,"slug":"designer","status":"published","title":"Designer","company_name":"Studio","careers_url":"`+target+`"}]}`), nil
		})
		for _, target = range []string{link, "https://jobs.crazygames.com/o/designer", "https://careers.soundboks.com.evil.example/o/designer", link + "-other", link + "/c/new", strings.Replace(link, "designer", "%64esigner", 1)} {
			batch, err := client.Board(t.Context(), core.Board{Provider: "recruitee", Slug: tc.slug})
			if target == link {
				if err != nil || !batch.Complete || len(batch.Ads) != 1 || batch.Ads[0].Source != "recruitee:"+tc.slug || batch.Ads[0].Job.URL != link {
					t.Fatal(tc, err, batch)
				}
			} else if err == nil || len(batch.Ads) > 0 || batch.Complete {
				t.Fatal("unverified job URL", target)
			}
		}
	}
}

func TestStreamedRecruitee(t *testing.T) {
	b := core.Board{Provider: "recruitee", Slug: "chemicalworks"}
	// Repeated geography and translation fields can push even a small
	// board above 8 MiB. Verify the last posting as well as the first.
	var parts []io.Reader
	parts = append(parts, strings.NewReader(`{"offers":[`))
	large := strings.Repeat("x", 550<<10)
	for id := 1; id <= 16; id++ {
		if id > 1 {
			parts = append(parts, strings.NewReader(","))
		}
		start := fmt.Sprintf(`{"id":%[1]d,"slug":"role-%[1]d","title":"Process Engineer","status":"published","careers_url":"https://chemicalworks.recruitee.com/o/role-%[1]d","translations":"`, id)
		parts = append(parts, strings.NewReader(start), strings.NewReader(large), strings.NewReader(`"}`))
	}
	parts = append(parts, strings.NewReader(`]}`))
	got, err := streamRecruitee(io.MultiReader(parts...), b)
	if err != nil || !got.Complete || len(got.Ads) != 16 || got.Ads[15].Native != "16" {
		t.Fatal(len(got.Ads), err)
	}
	const one = `{"id":5,"title":"Engineer","slug":"abc","status":"published","careers_url":"https://chemicalworks.recruitee.com/o/abc"}`
	for _, raw := range []string{`{}`, `{"offers":null}`, `{"offers":[],"offers":[]}`, `{"offers":[` + one, `{"offers":[` + one + `]}{}`, `{"offers":[` + one + `,{"title":"` + strings.Repeat("y", 2<<20) + `"}]}`} {
		if x, err := streamRecruitee(strings.NewReader(raw), b); err == nil || x.Complete || len(x.Ads) != 0 {
			t.Fatal("damaged feed supplied an inventory", len(raw))
		}
	}
	for _, raw := range []string{`{"offers":[` + one + `,` + one + `]}`, `{"meta":{"total":3},"offers":[` + one + `]}`} {
		if x, err := streamRecruitee(strings.NewReader(raw), b); err != nil || x.Complete || len(x.Ads) != 1 {
			t.Fatal("lost partial inventory", x, err)
		}
	}
	if x, err := streamRecruitee(strings.NewReader(`{"offers":[]}`), b); err != nil || !x.Complete || len(x.Ads) != 0 {
		t.Fatal("explicit empty board", x, err)
	}
}

func TestNoahLabUsesThePublishedDepartment(t *testing.T) {
	const payload = `{"offers":[{"id":91,"slug":"models","title":"LLM Research Engineer","status":"published",
		"company_name":"Huawei Technologies Canada Co., Ltd.","department":"Noah's Ark Laboratory",
		"careers_url":"https://huaweicanada.recruitee.com/o/models"}]}`
	for _, r := range []struct{ tenant, payload, want string }{
		{"huaweicanada", payload, "Huawei Technologies Canada Co., Ltd. · Noah's Ark Laboratory"},
		{"other", strings.ReplaceAll(payload, "huaweicanada", "other"), huaweiCanada},
		{"huaweicanada", strings.Replace(payload, huaweiCanada, "Other", 1), "Other"},
		{"huaweicanada", strings.Replace(payload, noahLab, "Noah's Ark Laboratory Partners", 1), huaweiCanada},
		{"huaweicanada", strings.Replace(payload, `"Noah's Ark Laboratory"`, `null`, 1), huaweiCanada},
		{"huaweicanada", strings.Replace(payload, `"Noah's Ark Laboratory"`, `{"name":"Noah's Ark Laboratory"}`, 1), huaweiCanada},
	} {
		got, err := streamRecruitee(strings.NewReader(r.payload), core.Board{Provider: "recruitee", Slug: r.tenant})
		if err != nil || !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.Company != r.want || got.Ads[0].Native != "91" {
			t.Errorf("%s, wanted %s, got %v, %v", r.tenant, r.want, got, err)
		}
	}
}
