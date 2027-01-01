package find

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestRadancyRequisitions(t *testing.T) {
	for _, tc := range []struct{ slug, origin, index, path, company, host, site, id string }{
		{"paloaltonetworks", "https://jobs.paloaltonetworks.com", "/en/sitemap.xml", "/en/job/chiyoda/%e3%83%95-engineer/47263/105181192864", "Palo Alto Networks K.K.", "paloaltonetworks.wd5", "panwexternalcareers", "JR-025785"},
		{"amgen", "https://careers.amgen.com", "/en/sitemap.xml", "/en/job/holly-springs/associate-process-engineer/87/104141564352", "Amgen", "amgen.wd1", "Careers", "R-262895"},
		{"sonypictures", "https://www.sonypicturesjobs.com", "/sitemap.xml", "/job/london/post-production-engineer/22978/104776887248", "SPE", "spe.wd1", "SonyPicturesEntertainment", "JR115489"},
	} {
		t.Run(tc.slug, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := core.Board{Provider: "tech", Slug: tc.slug}
				link := tc.origin + tc.path
				if got, ok := discoveredBoard(link); !ok || got != b {
					t.Fatal(got, ok)
				}
				for _, part := range []string{"%2Fother", "%2fother", "%2e%2e", "%65ngineer", "%255cother"} {
					if _, ok := discoveredBoard(strings.Replace(link, "engineer", part, 1)); ok {
						t.Fatal("escaped path", part)
					}
					if key := radancySites[tc.slug].key(strings.Replace(tc.path, "engineer", part, 1)); key != "" {
						t.Fatal(part, key)
					}
				}
				native := tc.id + "-1"
				apply := "https://" + tc.host + ".myworkdayjobs.com/" + tc.site + "/job/London/Engineer_" + native + "/apply"
				markup := strings.Replace(jobDocument(link, tc.company, "Engineer"), `"title"`, `"identifier":{"name":"Job ID","value":"`+tc.id+`"},"url":"`+link+`","title"`, 1)
				action := `<a href="` + apply + `">Apply</a>`
				doc := strings.Replace(markup, "2025-03-07", "1999-10-10", 1) + action + action
				page := func(content string) Batch {
					return readPages(t, b, map[string]string{tc.origin + tc.index: "<urlset><url><loc>" + tc.origin + "/about</loc></url><url><loc>" + link + "</loc></url></urlset>", link: content})
				}
				if tc.slug == "amgen" {
					local := strings.Replace(doc, "holly-springs", "holly", 1)
					if x := page(local); !x.Complete || len(x.Ads) != 1 || x.Ads[0].Job.URL != link {
						t.Fatal("localized city changed public link", x)
					}
					for _, wrong := range []string{"amgen.com", "associate-process-engineer", "/87/", "104141564352"} {
						if x := page(strings.Replace(local, wrong, "other", 1)); x.Complete || len(x.Ads) > 0 {
							t.Fatal(wrong, x)
						}
					}
				}
				got := page(doc)
				if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != native || got.Ads[0].Job.Company != technologySite(tc.slug).name || got.Ads[0].Job.URL != link {
					t.Fatal(got)
				}
				ad := got.Ads[0]
				key, peer := ad.CatalogIdentity()
				if peer != "workday:"+tc.host+"."+tc.site {
					t.Fatal(peer)
				}
				alt := ad
				alt.Source = peer
				alt.Job.URL = strings.TrimSuffix(apply, "/apply")
				if resolved, source := alt.CatalogIdentity(); resolved != key || source != ad.Source {
					t.Fatal(resolved, source)
				}
				for _, bad := range []string{
					markup, strings.ReplaceAll(doc, tc.company, "Unrelated"),
					`<meta property="og:url" content="https://example.com/">` + doc,
					strings.ReplaceAll(doc, tc.host+".myworkdayjobs.com", "jobs.example.com"),
					strings.ReplaceAll(doc, "/"+tc.site+"/job/", "/other/job/"),
					strings.ReplaceAll(doc, "_"+native, "_"+tc.id+"-x"),
					strings.Replace(doc, "Job ID", "Referral ID", 1),
					strings.Replace(doc, tc.id, "JR123000", 1),
					strings.Replace(doc, "/"+link[strings.LastIndex(link, "/")+1:]+`"`, `/123456"`, 1),
					doc + strings.Replace(action, native, tc.id+"-2", 1),
				} {
					if result := page(bad); result.Complete || !result.Page.Partial || len(result.Ads) != 0 {
						t.Fatal(result)
					}
				}
			})
		})
	}
}

// Rakuten's public XML sitemap stops at 500. The additional roles
// are available through the normal paginated job search.
func TestRakutenSearchInventory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const origin = "https://japan-job-en.rakuten.careers"
		const path = "/job/tokyo/engineering-manager/32045/104409528624"
		const link = origin + path
		const listing = `<section id="search-results" data-ajax-url="/search-jobs/results" data-total-results="736" data-total-job-results="736" data-total-pages="50" data-current-page="50" data-records-per-page="15" data-search-type="5" data-results-type="0"><ul><li><a href="` + path + `" data-job-id="104409528624"><h2>Engineering Manager</h2></a></li></ul></section>`
		b := core.Board{Provider: "tech", Slug: "rakuten"}
		if got, ok := discoveredBoard(link); !ok || got != b || BoardURL(b) != origin+"/search-jobs" {
			t.Fatal(got)
		}
		detail := strings.Replace(jobDocument(link, "Rakuten", "Engineering Manager"), `"datePosted":"2025-03-07"`, `"datePosted":"1999-03-07","identifier":{"name":"Job ID","value":"1036750"},"url":"`+link+`"`, 1)
		detail += `<a href="https://rakuten.wd1.myworkdayjobs.com/RakutenInc/job/Tokyo/Engineering-Manager_1036750-154/apply/applyManually">Apply</a>`
		read := func(results, doc string) (Batch, error) {
			c := New("")
			c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
				if r.Method != "GET" || r.URL.Host != "japan-job-en.rakuten.careers" {
					t.Errorf("unexpected request %s", r.URL)
					return mockPage(500, ""), nil
				}
				if r.URL.String() == link {
					return mockPage(200, doc), nil
				}
				q := r.URL.Query()
				if r.URL.Path != "/search-jobs/results" || q.Get("CurrentPage") != "50" || q.Get("RecordsPerPage") != "15" || q.Get("SearchType") != "5" {
					t.Errorf("unexpected page %s", r.URL)
					return mockPage(404, ""), nil
				}
				return mockPage(200, fmt.Sprintf(`{"results":%q,"hasJobs":true,"hasContent":false}`, results)), nil
			})
			return c.BoardFrom(t.Context(), b, Cursor{Offset: 735})
		}
		got, e := read(listing, detail)
		if e != nil || len(got.Ads) != 1 || got.Page.Partial || got.Page.Total != 736 || got.Page.RowOffset != 735 || got.NextOffset != 0 || got.Ads[0].Native != "1036750-154" || got.Ads[0].Job.URL != link {
			t.Fatal(got, e)
		}
		if _, peer := got.Ads[0].CatalogIdentity(); peer != "workday:rakuten.wd1.RakutenInc" {
			t.Fatal(peer)
		}
		for _, wrong := range []string{
			strings.Replace(listing, `page="50"`, `page="1"`, 1),
			strings.Replace(listing, `pages="50"`, `pages="49"`, 1),
			strings.Replace(listing, "736", "735", 1),
			strings.ReplaceAll(listing, "736", "737"),
			strings.Replace(listing, "32045", "32046", 1),
			strings.Replace(listing, `data-job-id="1`, `data-job-id="3`, 1),
			strings.Replace(listing, `href="/job/`, `href="https://elsewhere.test/job/`, 1),
			strings.Replace(listing, "Engineering Manager", "Director", 1),
			listing + listing,
		} {
			out, e := read(wrong, detail)
			if len(out.Ads) != 0 || out.Complete || e == nil && (out.Page == nil || !out.Page.Partial) {
				t.Fatal(wrong, out, e)
			}
		}
	})
}
