package find

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
)

const considerSite = "https://jobs.usv.com"
const considerStart = `<script>window.serverInitialData = {"fixedBoard":"union-square-ventures","hostname":"jobs.usv.com","board":{"id":"union-square-ventures","isParent":true},"csrfToken":"this-visit"};</script>`
const considerOne = `{"errors":null,"companies":[{"name":"Solar Inc.","slug":"solar","website":{"url":"https://www.solar.com/team?"},"domain":"old.example.com","investorSlugs":["union-square-ventures"],"jobSources":[{"id":"ashbyhq","url":"https://jobs.ashbyhq.com/other"}],"numJobs":999}],"total":2,"meta":{"sequence":"next+"}}`
const considerTwo = `{"companies":[{"name":"Stealth","slug":"stealth-company","domain":"www.linkedin.com","parentSlugs":["union-square-ventures"]}],"total":2,"meta":{}}`

func TestConsiderPublicDirectory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("")
		calls := 0
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Header.Get("Authorization") != "" {
				t.Fatal("unexpected authorization")
			}
			if calls == 1 {
				if r.Method != "GET" || r.URL.String() != considerSite+"/companies" || r.Header.Get("Cookie") != "" {
					t.Fatal(r.URL)
				}
				page := mockPage(200, considerStart)
				page.Header.Add("Set-Cookie", "anon=visitor; Path=/; Secure; HttpOnly")
				return page, nil
			}
			if r.Method != "POST" || r.URL.String() != considerSite+"/api-boards/search-companies" || r.Header.Get("X-CSRF-Token") != "this-visit" || r.Header.Get("Cookie") != "anon=visitor" || r.Header.Get("Origin") != considerSite || r.Referer() != considerSite+"/companies" {
				t.Fatal("wrong request")
			}
			raw, err := io.ReadAll(r.Body)
			var q considerQuery
			if err != nil || json.Unmarshal(raw, &q) != nil || q.Search.Parent != "union-square-ventures" || !q.Search.Featured || q.Board.ID != q.Search.Parent || !q.Board.Parent {
				t.Fatal("wrong fund")
			}
			if calls == 2 && q.Meta.Sequence == "" && q.Meta.Size == 23 {
				return mockPage(200, considerOne), nil
			}
			if calls == 3 && q.Meta.Sequence == "next+" && q.Meta.Size == 45 {
				return mockPage(200, considerTwo), nil
			}
			t.Fatal("wrong pagination")
			return nil, nil
		})
		feed, err := c.InvestorFeed(t.Context(), "usv-jobs")
		if err != nil || len(feed.Members) != 2 || len(feed.Profiles) != 1 || feed.Profiles[0] != (InvestorRef{Slug: "solar", Sample: "solar.com|Solar Inc."}) || calls != 3 || c.Public.Jar != nil {
			t.Fatal(feed, err, calls)
		}
		for _, m := range feed.Members {
			if !slices.Equal(m.Funds, []string{"usv"}) || len(m.Boards)+len(m.Unassigned) != 0 {
				t.Fatal(m)
			}
		}
		first, second := feed.Members[0], feed.Members[1]
		if first.Domain != "solar.com" || !first.Probe || second.Domain != "" || second.Probe || !strings.HasPrefix(second.Key, "@usv:") {
			t.Fatal(feed)
		}
	})
}

func TestConsiderRequiresSameFundAndCompleteSet(t *testing.T) {
	for scenario, swap := range map[string][2]string{
		"foreign host":      {"jobs.usv.com", "redirect.test"},
		"different board":   {`"fixedBoard":"union-square-ventures"`, `"fixedBoard":"another"`},
		"not parent":        {`"isParent":true`, `"isParent":false`},
		"other investor":    {`"parentSlugs":["union-square-ventures"]`, `"parentSlugs":["elsewhere"]`},
		"error":             {`"errors":null`, `"errors":[{"code":"busy"}]`},
		"lost continuation": {`"sequence":"next+"`, `"sequence":""`},
		"repeated company":  {`"slug":"stealth-company"`, `"slug":"solar"`},
		"redirect":          {},
	} {
		t.Run(scenario, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c := New("")
				calls := 0
				c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
					calls++
					if calls > 3 || r.URL.Host != "jobs.usv.com" {
						t.Fatal("unexpected request")
					}
					if calls > 1 && scenario == "redirect" {
						resp := mockPage(307, "")
						resp.Header.Set("Location", "https://unrelated.org/next")
						return resp, nil
					}
					raw := []string{considerStart, considerOne, considerTwo}[calls-1]
					if strings.Contains(considerStart, swap[0]) && scenario != "redirect" && calls > 1 {
						t.Fatal("search after invalid page")
					}
					return mockPage(200, strings.ReplaceAll(raw, swap[0], swap[1])), nil
				})
				if feed, e := c.InvestorFeed(t.Context(), "usv-jobs"); e == nil || len(feed.Members) > 0 {
					t.Fatal(feed, e)
				}
			})
		})
	}
}

func TestCompanyPagesAfterAcquisition(t *testing.T) {
	useCatalog(t, map[string]string{"portfolios.tsv": formerFixture("bostonscientific.com", "BridgePoint Medical", "nea") + formerFixture("novonordisk.com", "Calibrium", "fiveam") + formerFixture("takeda.com", "Envoy", "racapital") + formerFixture("sanofi.us", "True North Therapeutics", "kleiner")})
	m, err := investorProfile("yc", InvestorRef{Slug: "humi"}, []byte(`<div data-page='{"props":{"company":{"name":"Humi","slug":"humi","website":"https://employmenthero.com/ca/"}}}'></div>`))
	if err != nil || m.Key != "humi.ca" || m.YC != "humi" {
		t.Fatal(m, err)
	}
	m, err = investorProfile("yc", InvestorRef{Slug: "1000memories"}, []byte(`<div data-page='{"props":{"company":{"name":"1000Memories","slug":"1000memories","website":"https://ancestry.com/"}}}'></div>`))
	if err != nil || m.Key != "@yc:1000memories" || m.Domain != "" || m.YC != "1000memories" || m.Probe {
		t.Fatal(m, err)
	}
	var out PortfolioFeed
	for _, tc := range []struct{ fund, name, site string }{
		{"nea", "BridgePoint Medical", "bostonscientific.com"},
		{"fiveam", "Calibrium", "novonordisk.com"},
		{"racapital", "Envoy", "takeda.com"},
		{"kleiner", "True North Therapeutics", "sanofi.us"},
	} {
		former := out.add(tc.fund, tc.name, "https://"+tc.site+"/", true)
		if former == nil || former.Probe || former.FormerSite() != tc.site || former.Domain != "" {
			t.Fatal(former)
		}
	}
}

func TestConsiderCompanyResolvesOnlyATS(t *testing.T) {
	useCatalog(t, map[string]string{"employer_aliases.tsv": "bland.com\tbland.ai"})
	synctest.Test(t, func(t *testing.T) {
		if investorProfileLink("usv-jobs", InvestorRef{Slug: "../alternate"}) != "" {
			t.Fatal("untrusted path")
		}
		reply := `{"total":7,"jobs":[
   {"companySlug":"solar","companyDomain":"www.solar.com","url":"https://job-boards.greenhouse.io/solar/jobs/8535618","applyUrl":"https://job-boards.greenhouse.io/solar/jobs/8535618"},
   {"companySlug":"solar","companyDomain":"solar.com","url":"https://news.example.com/jobs/article"},
   {"companySlug":"solar","companyDomain":"solar.com","applyUrl":"https://jobs.ashbyhq.com/other-business/4ecc65e1-4ad6-4c93-8a8c-89e0407807f2"}
  ]}`
		// The profile can predate an alias, or the directory may keep
		// publishing the former domain after the profile was refreshed.
		renamed := strings.ReplaceAll(reply, "solar.com", "bland.com")
		for _, tc := range []struct{ sample, response, want string }{
			{"solar.com", reply, "solar.com"},
			{"bland.ai", renamed, "bland.ai"},
			{"bland.com", strings.Replace(renamed, "www.bland.com", "bland.ai", 1), "bland.ai"},
			{"bland.ai", strings.Replace(renamed, "www.bland.com", "bland.com.example.org", 1), ""},
			{"solar.com", strings.Replace(reply, "www.solar.com", "unrelated.com", 1), ""},
			{"solar.com", strings.Replace(reply, `"companySlug":"solar"`, `"companySlug":"another"`, 1), ""},
			{"solar.com", `{"total":7,"jobs":[]}`, ""},
		} {
			ref := InvestorRef{Slug: "solar", Sample: tc.sample + "|Solar Inc."}
			c := New("")
			requests := 0
			c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
				requests++
				switch r.URL.String() {
				case considerSite + "/jobs/solar":
					if r.Method != "GET" {
						t.Fatal(r.Method)
					}
					return mockPage(200, considerStart), nil
				case considerSite + "/api-boards/search-jobs":
					if r.Method != "POST" || r.Header.Get("X-CSRF-Token") != "this-visit" || r.Referer() != considerSite+"/jobs/solar" {
						t.Fatal("unexpected session")
					}
					raw, err := io.ReadAll(r.Body)
					var q considerQuery
					if err != nil || json.Unmarshal(raw, &q) != nil || q.Board.ID != "solar" || q.Board.Parent || q.Search.Parent != "" || q.Meta.Size != 15 || !q.Search.Featured {
						t.Fatal("mismatched company")
					}
					return mockPage(200, tc.response), nil
				default:
					t.Fatal("followed untrusted listing URL")
				}
				return nil, nil
			})
			m, err := c.InvestorProfile(t.Context(), "usv-jobs", ref)
			if (tc.want != "") != (err == nil) || requests != 2 {
				t.Fatal(tc.sample, m, err, requests)
			}
			if tc.want != "" && (m.Domain != tc.want || len(m.Boards) != 1 || m.Boards[0].Provider != "greenhouse" || m.Boards[0].Slug != "solar" || len(m.Unassigned) != 1 || m.Unassigned[0].Slug != "other-business") {
				t.Fatal(m)
			}
			if tc.want == "" && len(m.Boards) != 0 {
				t.Fatal("partially accepted mixed company response")
			}
		}
	})
}

func TestProfilesOnSharedDomains(t *testing.T) {
	useCatalog(t, map[string]string{"employer_aliases.tsv": "fanatics.com\tfanaticsinc.com\nbastion.io\tbastion.com\ncaptions.ai\tmirage.app\nrecursionpharma.com\trecursion.com\nwellsaidlabs.com\twellsaid.io"})
	var out PortfolioFeed
	for _, tc := range []struct {
		fund, slug, name, site string
		ok                     bool
	}{
		{"a16z-jobs", "substack", "Substack", "https://substack.com/", true},
		{"a16z-jobs", "andreessen-horowitz", "Andreessen Horowitz", "https://a16z.com/", true},
		{"a16z-jobs", "newsletter", "Substack", "https://substack.com/", false},
		{"a16z-jobs", "substack", "Other", "https://substack.com/", false},
		{"a16z-jobs", "substack", "Substack", "https://substack.com/investor", false},
		{"a16z-jobs", "andreessen-horowitz", "Andreessen Horowitz", "https://portfoliojobs.a16z.com/", false},
		{"yc", "andreessen-horowitz", "Andreessen Horowitz", "https://a16z.com/", false},
		{"yc", "substack", "Substack", "https://letter.substack.com/", false},
		{"yc", "newsletter", "Substack", "https://substack.com/", false},
		{"yc", "substack", "Substack", "https://substack.com", true},
		{"usv-jobs", "substack", "Substack", "https://substack.com", false},
	} {
		got := out.addProfile(tc.fund, tc.slug, tc.name, tc.site, true)
		if (got != nil) != tc.ok {
			t.Fatal(tc, got)
		}
	}
	m, err := investorProfile("yc", InvestorRef{Slug: "substack"}, []byte(`<div data-page='{"props":{"company":{"name":"Substack","slug":"substack","website":"https://substack.com"}}}'></div>`))
	if err != nil || m.Domain != "substack.com" || m.YC != "substack" {
		t.Fatal(m, err)
	}
	for _, src := range []struct{ input, domain string }{
		{"https://fanatics.com", "fanaticsinc.com"},
		{"https://bastion.io", "bastion.com"},
		{"https://captions.ai", "mirage.app"},
		{"https://recursionpharma.com", "recursion.com"},
		{"https://wellsaidlabs.com", "wellsaid.io"},
	} {
		got := out.add("a16z", "Firm", src.input, true)
		if got == nil || got.Domain != src.domain {
			t.Fatal(got)
		}
	}
}
