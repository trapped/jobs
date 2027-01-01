package find

import (
	"fmt"
	"github.com/trapped/jobs/internal/core"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestPhenomRequisitions(t *testing.T) {
	for _, tc := range []struct {
		slug, root, name, code, seq, locale, workday, tenant, site string
	}{
		{"www.pgcareers.com.global.en", "https://www.pgcareers.com/global/en/", "Procter & Gamble", "R000159511", "PGBPGNGLOBALR000159511EXTERNALENGLOBAL", "en_GLOBAL", "pg.wd5.1000", "pg.wd5", "1000"},
		{"careers.ppg.com.us.en", "https://careers.ppg.com/us/en/", "PPG", "JR2613177", "PIIPIIUSJR2613177EXTERNALENUS", "en_US", "ppg.wd5.PPG_CAREERS", "ppg.wd5", "PPG_CAREERS"},
		{"careers.ppg.com.us.en", "https://careers.ppg.com/us/en/", "PPG", "JR26774", "PIIPIIUSJR26774EXTERNALENUS", "en_US", "ppg.wd5.PPG_CAREERS", "ppg.wd5", "PPG_CAREERS"},
		{"careers.mastercard.com.us.en", "https://careers.mastercard.com/us/en/", "Mastercard", "R-296550", "MASRUSR296550EXTERNALENUS", "en_US", "mastercard.wd1.CorporateCareers", "mastercard.wd1", "CorporateCareers"},
		{"careers.wbd.com.global.en", "https://careers.wbd.com/global/en/", "Warner Bros. Discovery", "R000096304", "WAMEGLOBALR000096304EXTERNALENGLOBAL", "en_GLOBAL", "warnerbros.wd5.global", "warnerbros.wd5", "global"},
		{"careers.fisglobal.com.us.en", "https://careers.fisglobal.com/us/en/", "FIS Global", "JR0302559", "FIGLUSJR0302559EXTERNAL", "en_US", "fis.wd5.SearchJobs", "fis.wd5", "SearchJobs"},
		{"careers.blizzard.com.global.en", "https://careers.blizzard.com/global/en/", "Blizzard Entertainment", "R028327", "BLENGLOBALR028327EXTERNALENGLOBAL", "en_GLOBAL", "xboxgaming.wd1.Blizzard_External_Careers", "xboxgaming.wd1", "Blizzard_External_Careers"},
		{"careers.circle.com.us.en", "https://careers.circle.com/us/en/", "Circle", "JR100849", "CIICIRUSJR100849EXTERNALENUS", "en_US", "circle.wd1.Circle", "circle.wd1", "Circle"},
		{"careers.circle.com.us.en", "https://careers.circle.com/us/en/", "Circle", "JR100014-EG", "CIICIRUSJR100014EGEXTERNALENUS", "en_US", "circle.wd1.Circle", "circle.wd1", "Circle"},
		{"careers.activision.com.us.en", "https://careers.activision.com/", "Activision", "R028288", "ACPUUSR028288EXTERNAL", "en_US", "xboxgaming.wd1.External", "xboxgaming.wd1", "External"},
		{"careers.hpe.com.us.en", "https://careers.hpe.com/us/en/", "HPE", "1208414", "HPE1US1208414EXTERNALENUS", "en_US", "hpe.wd5.jobsathpe", "hpe.wd5", "Jobsathpe"},
	} {
		t.Run(tc.slug+"/"+tc.code, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := core.Board{Provider: "phenom", Slug: tc.slug}
				board := tc.root + "search-results"
				token := tc.code
				if tc.name == "FIS Global" || tc.name == "Activision" || tc.name == "Circle" || tc.name == "PPG" {
					token = tc.seq
				}
				link := tc.root + "job/" + token + "/Principal-Engineer"
				for _, raw := range []string{board, link} {
					if got, ok := discoveredBoard(raw); !ok || got != b || !ValidBoard(got) || BoardURL(got) != board {
						t.Fatal(raw, got)
					}
				}
				native := strings.TrimSuffix(tc.code, "-EG") + "-2"
				application := "https://" + tc.tenant + ".myworkdayjobs.com/" + tc.site + "/job/Dublin/Principal-Engineer_" + native + "/apply"
				row := fmt.Sprintf(`{"jobId":%q,"reqId":%q,"jobSeqNo":%q,"siteType":"external","visibilityType":"External","jobVisibility":["external","internal"],"locale":%q,"title":"Principal Engineer","location":"Dublin","multi_location":["Dublin","London"],"applyUrl":%q,"postedDate":"1999-03-08"}`, tc.code, tc.code, tc.seq, tc.locale, application)
				doc := strings.Replace(strings.Replace(jobDocument(link, tc.name, "Principal Engineer"), "2025-03-07", "1999-03-07", 1), `"title"`, fmt.Sprintf(`"identifier":{"name":%q,"value":%q},"title"`, tc.name, tc.code), 1)
				read := func(data, body, href string) Batch {
					t.Helper()
					manifest := `<urlset><url><loc>` + href + `</loc></url><url><loc>` + tc.root + `job/0000/Older</loc></url></urlset>`
					pages := map[string]string{board + "?from=0&s=1": `<script>var data={"eagerLoadRefineSearch":{"status":200,"totalHits":1,"data":{"jobs":[` + data + `]}}}</script>`, link: body}
					if tc.name == "HPE" || tc.name == "Procter & Gamble" || tc.name == "PPG" {
						pages[tc.root+"sitemap_index.xml"] = `<sitemapindex><sitemap><loc>` + tc.root + `sitemap1.xml</loc></sitemap></sitemapindex>`
						pages[tc.root+"sitemap1.xml"] = manifest
					} else {
						pages[tc.root+"sitemap.xml"] = manifest
					}
					return readPages(t, b, pages)
				}
				out := read(row, doc, link)
				if tc.name == "Blizzard Entertainment" {
					noType := strings.Replace(row, `"visibilityType":"External",`, "", 1)
					onlyPublic := strings.Replace(noType, `"external","internal"`, `"external"`, 1)
					if check := read(onlyPublic, doc, link); !check.Complete || len(check.Ads) != 1 {
						t.Fatal(check)
					}
					if check := read(noType, doc, link); check.Complete || len(check.Ads) > 0 {
						t.Fatal(check)
					}
				}
				if !out.Complete || len(out.Ads) != 1 || out.Page.Total != 1 || out.Ads[0].Native != native || out.Ads[0].Job.Company != tc.name || out.Ads[0].Job.URL != link || out.Ads[0].Job.Areas != "Dublin · London" {
					t.Fatal(out)
				}
				ad := out.Ads[0]
				site := phenomSites[tc.slug]
				if site.searchCode(token) != tc.code || len(phenomUnseen(site, map[string]string{token: link}, map[string]bool{ad.Native: true})) != 0 {
					t.Fatal("cannot reconcile", token, ad.Native)
				}
				key, peer := ad.CatalogIdentity()
				if peer != "workday:"+tc.workday {
					t.Fatal(peer)
				}
				alt := ad
				alt.Source = peer
				alt.Job.URL = BoardURL(core.Board{Provider: "workday", Slug: tc.workday}) + "/job/Dublin/Principal-Engineer_" + native
				if k, p := alt.CatalogIdentity(); k != key || p != ad.Source {
					t.Fatal(k, p)
				}
				reject := func(row, doc, url string) {
					t.Helper()
					if got := read(row, doc, url); got.Complete || got.Page == nil || !got.Page.Partial || len(got.Ads) > 0 {
						t.Fatal(got)
					}
				}
				for _, bad := range []string{
					strings.Replace(row, tc.seq, tc.seq+"1", 1), strings.Replace(row, tc.locale, "other", 1),
					strings.Replace(row, `"reqId":"`, `"reqId":"9`, 1), strings.Replace(row, `"External"`, `"Internal"`, 1),
					strings.Replace(row, `"external","internal"`, `"internal"`, 1), strings.Replace(row, "Principal Engineer", "Director", 1),
					strings.Replace(row, tc.tenant+".myworkdayjobs.com", "site.example.com", 1),
					strings.Replace(row, "/"+tc.site+"/job/", "/other/job/", 1), strings.Replace(row, native+"/apply", tc.code+"3/apply", 1),
				} {
					reject(bad, doc, link)
				}
				reject(row, strings.ReplaceAll(doc, tc.name, "Other"), link)
				reject(row, strings.Replace(doc, `"value":"`, `"value":"0`, 1), link)
				reject(row, doc, "https://wrong.example.org/job/"+token+"/Principal-Engineer")
				reject(row, doc, tc.root+"job/other/Principal-Engineer")
			})
		})
	}
}

// The map is a URL lookup. Never cache job results or stale openings.
func TestPhenomSitemapScopeAndFreshness(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		handle := "careers.hpe.com.us.en"
		site := phenomSites[handle]
		root := site.root
		const path = "job/1208414/Ingénieur"
		const escaped = "job/1208414/Ing%C3%A9nieur"
		link := root + path
		data := strings.Replace(jobDocument(link, "HPE", "Ingénieur"), `"title"`, `"identifier":{"name":"HPE","value":"1208414"},"title"`, 1)
		if _, ok := site.posting([]byte(data), root+escaped, "1208414"); !ok {
			t.Error("expected canonical UTF-8 link")
		}
		for _, wrong := range []string{root + escaped + "-Other", root + "job/1208414/Ing%2Fnieur", strings.Replace(link, "careers.hpe.com", "elsewhere.example", 1), link + "?next=1"} {
			if _, ok := site.posting([]byte(strings.Replace(data, link, wrong, 1)), root+escaped, "1208414"); ok {
				t.Fatal(wrong)
			}
		}
		var cache phenomCache
		part := root + "sitemap1.xml"
		var hits []string
		v := visit{ctx: t.Context()}
		v.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
			hits = append(hits, r.URL.String())
			switch r.URL.String() {
			case root + "sitemap_index.xml":
				return mockPage(200, "<sitemapindex><sitemap><loc>"+part+"</loc></sitemap></sitemapindex>"), nil
			case root + "sitemap1.xml":
				return mockPage(200, "<urlset><url><loc>"+link+"</loc></url></urlset>"), nil
			default:
				t.Errorf("unexpected request %s", r.URL)
				return mockPage(404, ""), nil
			}
		})
		for _, wanted := range []int{2, 2, 4} {
			if len(hits) == 2 && wanted == 4 {
				time.Sleep(31 * time.Minute)
			}
			links, e := cache.links(&v, site)
			if e != nil || len(hits) != wanted || len(links) != 1 || links["1208414"] != root+escaped {
				t.Fatal(hits, links, e)
			}
		}
		// Foreign hosts, repeated pages, query URLs or arbitrary map names
		// must not result in any more requests.
		for _, bad := range []string{"https://example.com/sitemap1.xml", root + "sitemap2.xml", root + "sitemap1.xml?q=1", root + "../sitemap1.xml"} {
			before := len(hits)
			part = bad
			time.Sleep(31 * time.Minute)
			if _, e := cache.links(&v, site); e == nil || len(hits) != before+1 {
				t.Fatal(hits, e)
			}
		}
	})
}

// P&G also advertises regional Moka jobs on the same global board.
// PPG's customer relationship system contributes leads, not vacancies.
func TestPhenomMixedChannels(t *testing.T) {
	const uuid = "15463d45-a37b-496f-8281-3fce31187c76"
	for _, tc := range []struct {
		handle, code, seq, locale, channel, link string
	}{
		{"www.pgcareers.com.global.en", "CNJ003016", "PGBPGNGLOBALCNJ003016EXTERNALENGLOBAL", "en_GLOBAL", "MOKA", "https://recruit.pg.com.cn/social-recruitment/pg/91934#/job/" + uuid},
		{"www.pgcareers.com.global.en", "CNC003308", "PGBPGNGLOBALCNC003308EXTERNALENGLOBAL", "en_GLOBAL", "MOKA", "https://recruit.pg.com.cn/campus-recruitment/pg/91935#/job/" + uuid},
		{"careers.ppg.com.us.en", "P-100065", "PIIPIIUSP100065EXTERNALENUS", "en_US", "CRM", ""},
	} {
		t.Run(tc.code, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := core.Board{Provider: "phenom", Slug: tc.handle}
				site := phenomSites[tc.handle]
				token, vis := tc.code, ""
				if tc.channel == "CRM" {
					token, vis = tc.seq, "External"
				}
				link := site.root + "job/" + token + "/Process-Engineer"
				row := fmt.Sprintf(`{"jobId":%q,"reqId":%q,"jobSeqNo":%q,"siteType":"external","visibilityType":%q,"jobVisibility":["external"],"locale":%q,"title":"Process Engineer","location":"Shanghai","applyUrl":%q,"postedDate":"1999-03-08"}`, tc.code, tc.code, tc.seq, vis, tc.locale, tc.link)
				body := fmt.Sprintf(`<script>var data={"jobDetail":{"status":200,"hits":1,"totalHits":1,"data":{"job":{"jobId":%q,"reqId":%q,"jobSeqNo":%q,"applyUrl":%q,"source":%q,"ats":%q}}}}</script>`, tc.code, tc.code, tc.seq, tc.link, tc.channel, tc.channel)
				if tc.channel == "MOKA" {
					body += strings.Replace(strings.Replace(jobDocument(link, site.employer, "Process Engineer"), "2025-03-07", "1999-03-07", 1), `"title"`, fmt.Sprintf(`"identifier":{"name":%q,"value":%q},"title"`, site.employer, tc.code), 1)
				}
				read := func(data, doc string) Batch {
					return readPages(t, b, map[string]string{
						site.root + "search-results?from=0&s=1": `<script>var data={"eagerLoadRefineSearch":{"status":200,"totalHits":1,"data":{"jobs":[` + data + `]}}}</script>`,
						site.root + "sitemap_index.xml":         "<sitemapindex><sitemap><loc>" + site.root + "sitemap1.xml</loc></sitemap></sitemapindex>",
						site.root + "sitemap1.xml":              "<urlset><url><loc>" + link + "</loc></url></urlset>",
						link:                                    doc,
					})
				}
				got := read(row, body)
				if !got.Complete || len(got.Page.IDs) != 1 || got.Page.IDs[0] != tc.code {
					t.Fatal(got)
				}
				reject := func(data, doc string) {
					t.Helper()
					if out := read(data, doc); out.Complete || !out.Page.Partial || len(out.Ads) != 0 {
						t.Fatal(out)
					}
				}
				if tc.channel == "CRM" {
					if len(got.Ads) != 0 {
						t.Fatal(got)
					}
				} else {
					if len(got.Ads) != 1 || got.Ads[0].Native != tc.code {
						t.Fatal(got)
					}
					if key, peer := got.Ads[0].CatalogIdentity(); key != Identity(link) || peer != "" {
						t.Fatal(key, peer)
					}
					for _, bad := range []string{strings.Replace(row, "pg.com.cn", "invalid.example", 1), strings.Replace(row, "9193", "9199", 1), strings.Replace(row, uuid, "", 1), strings.Replace(row, "external\"]", "internal\"]", 1)} {
						reject(bad, body)
					}
					reject(row, strings.Replace(body, uuid, "", 1))
				}
				reject(row, strings.Replace(body, tc.code, "other", 1))
				reject(row, strings.Replace(body, tc.channel, "other", 1))
				reject(row, strings.Replace(body, `"ats"`, `"other"`, 1))
				reject(row, strings.Replace(body, `"hits":1`, `"hits":2`, 1))
			})
		})
	}
}

// Equal-ranking results can change order on consecutive pages while
// the advertised total stays constant. A sitemap link alone isn't proof.
func TestPhenomDisplacedRows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "phenom", Slug: "careers.hpe.com.us.en"}
		root := phenomSites[b.Slug].root
		row := func(id string) string {
			return fmt.Sprintf(`{"jobId":"%[1]s","reqId":"%[1]s","jobSeqNo":"HPE1US%[1]sEXTERNALENUS","siteType":"external","visibilityType":"External","jobVisibility":["external"],"locale":"en_US","title":"Process Engineer","location":"Dublin","applyUrl":"https://hpe.wd5.myworkdayjobs.com/jobsathpe/job/Dublin/Process-Engineer_%[1]s-1/apply","postedDate":"1999-03-08"}`, id)
		}
		result := func(total int, rows string) string {
			return fmt.Sprintf(`<script>var data={"eagerLoadRefineSearch":{"status":200,"totalHits":%d,"data":{"jobs":[%s]}}}</script>`, total, rows)
		}
		link := func(id string) string { return root + "job/" + id + "/Process-Engineer" }
		read := func(hit string) (Batch, int) {
			t.Helper()
			c := New("")
			reads := 0
			c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
				switch r.URL.String() {
				case root + "search-results?from=1&s=1":
					return mockPage(200, result(2, row("1201230"))), nil
				case root + "sitemap_index.xml":
					return mockPage(200, "<sitemapindex><sitemap><loc>"+root+"sitemap1.xml</loc></sitemap></sitemapindex>"), nil
				case root + "sitemap1.xml":
					return mockPage(200, "<urlset><url><loc>"+link("1201230")+"</loc></url><url><loc>"+link("1201231")+"</loc></url></urlset>"), nil
				case root + "search-results?keywords=1201231":
					return mockPage(200, hit), nil
				case link("1201231"):
					reads++
					data := strings.Replace(strings.Replace(jobDocument(r.URL.String(), "HPE", "Process Engineer"), "2025-03-07", "1999-03-07", 1), `"title"`, `"identifier":{"name":"HPE","value":"1201231"},"title"`, 1)
					return mockPage(200, data), nil
				default:
					t.Errorf("unexpected request %s", r.URL)
					return mockPage(404, ""), nil
				}
			})
			got, err := c.BoardFrom(t.Context(), b, Cursor{Offset: 1, Known: []string{"1201230-1"}})
			if err != nil {
				t.Fatal(err)
			}
			return got, reads
		}
		got, reads := read(result(1, row("1201231")))
		if reads != 1 || got.Page == nil || got.Page.Partial || got.Page.Total != 2 || got.Page.RowOffset != 1 || len(got.Ads) != 1 || got.Ads[0].Native != "1201231-1" || got.Ads[0].Job.URL != link("1201231") {
			t.Fatal(got)
		}
		for _, bad := range []string{result(0, ""), result(1, row("1201230")), result(1, strings.Replace(row("1201231"), "hpe.wd5", "elsewhere.wd5", 1)), result(2, row("1201231")+","+row("1201230"))} {
			if got, n := read(bad); n != 0 || got.Page == nil || !got.Page.Partial || len(got.Ads) != 0 || len(got.Page.IDs) != 0 {
				t.Fatal(got)
			}
		}
	})
}

func TestGivaudanSAPIdentity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "phenom", Slug: "careers.givaudan.com.global.en"}
		const root = "https://careers.givaudan.com/global/en/"
		const link = root + "job/GIVGIVGB120057EXTERNALENGLOBAL/Process-Engineer"
		const index = `"eagerLoadRefineSearch":{"status":200,"totalHits":1,"data":{"jobs":[{"jobId":"120057","reqId":"10001255","jobSeqNo":"GIVGIVGB120057EXTERNALENGLOBAL","title":"Process Engineer","locale":"en_GLOBAL","siteType":"external","visibilityType":"External","jobVisibility":["internal","external"],"postedDate":"1999-03-05T00:00:00.000+0000"}]}}`
		const detail = `<script>var data={"jobDetail":{"status":200,"hits":1,"totalHits":1,"data":{"job":{"jobId":"120057","reqId":"10001255","jobSeqNo":"GIVGIVGB120057EXTERNALENGLOBAL","ats":"SUCCESSFACTOR","source":"SUCCESSFACTORS"}}}}</script>`
		body := detail + strings.Replace(jobDocument(link, "Givaudan", "Process Engineer"), `"datePosted"`, `"identifier":{"name":"Givaudan","value":"120057"},"datePosted"`, 1)
		body = strings.Replace(body, "2025-03-07", "1999-10-10", 1)
		if got, ok := discoveredBoard(link); !ok || got != b {
			t.Fatal(got, ok)
		}
		check := func(row, doc string) Batch {
			return readPages(t, b, map[string]string{
				root + "search-results?from=0&s=1": row,
				root + "sitemap.xml":               "<urlset><url><loc>" + link + "</loc></url><url><loc>" + root + "job/GIVGIVGB111111EXTERNALENGLOBAL/Old-Post</loc></url></urlset>",
				link:                               doc,
			})
		}
		got := check(index, body)
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != "120057" || got.Ads[0].Job.Company != "Givaudan" {
			t.Fatal(got)
		}
		for _, invalid := range []string{strings.Replace(index, "120057", "120058", 1), strings.Replace(index, "10001255", "10001254", 1), strings.Replace(index, "external", "internal", 1), strings.Replace(index, "ENGLOBAL", "ENUS", 1), strings.Replace(index, "Process Engineer", "Other", 1)} {
			if x := check(invalid, body); len(x.Ads) > 0 || x.Complete {
				t.Fatal(invalid, x)
			}
		}
		for _, wrong := range []string{"10001255", "120057", "SUCCESSFACTORS", "GIVGIVGB120057", "Givaudan", "Process Engineer", "jobDetail"} {
			if x := check(index, strings.Replace(body, wrong, "other", 1)); len(x.Ads) > 0 || x.Complete {
				t.Fatal(wrong, x)
			}
		}
	})
}
