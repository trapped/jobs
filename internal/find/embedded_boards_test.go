package find

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestScreenloopPublication(t *testing.T) {
	t.Parallel()
	b := core.Board{Provider: "screenloop", Slug: "solar"}
	base := BoardURL(b)
	link := base + "job_posts/555"
	const company = `"companyInfo":{"name":"Solar","subdomain":"solar","organizationId":42}`
	const index = `<div data-react-props='{` + company + `,"jobPosts":[{"id":555,"name":"Engineer"}]}'></div>`
	detail := `<div data-react-props='{` + company + `,"previewMode":false,"previewJobPost":{"status":"published","jobPostId":555,"name":"Engineer","locationType":"Hybrid","location":"London, UK"}}'></div>` +
		strings.Replace(jobDocument(link, "Solar", "Engineer"), `<link rel="canonical" href=`, `<meta property="og:url" content=`, 1)
	check := func(body string) Batch { return readPages(t, b, map[string]string{base: index, link: body}) }
	got := check(detail)
	if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != "555" || got.Ads[0].Job.Location != "London, UK" || got.Ads[0].Job.Work != "hybrid" {
		t.Fatal(got)
	}
	for _, pair := range [][2]string{{"false", "true"}, {"published", "draft"}, {"555", "556"}, {"solar", "other"}, {link, link + "2"}, {"42", "43"}} {
		if result := check(strings.Replace(detail, pair[0], pair[1], 1)); len(result.Ads) != 0 || result.Complete {
			t.Fatal(pair, result)
		}
	}
}

func TestJoinRepostedPosition(t *testing.T) {
	t.Parallel()
	b := core.Board{Provider: "join", Slug: "solar"}
	base := BoardURL(b)
	const company = `"company":{"id":12,"domain":"solar","name":"Solar","isPublic":true,"inReview":false,"preference":{"isSpontaneousApplicationEnabled":true}}`
	const index = `<script id="island-page-data">{"pageData":{` + company + `,"jobs":{"items":[{"id":81,"idParam":"115-engineer","title":"Engineer"}],"pagination":{"page":1,"pageSize":5,"total":2}}}}</script>`
	const record = `<script id="island-page-data">{"pageData":{"job":{` + company + `,"id":81,"idParam":"125-engineer","lastId":125,"companyId":12,"title":"Engineer","status":"ONLINE","closedAt":null}}}</script>`
	link := base + "/125-engineer"
	detail := record + jobDocument(link, "Solar", "Engineer")
	run := func(dest, body string) Batch {
		c := New("")
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "GET" {
				t.Fatal(r.Method)
			}
			switch r.URL.String() {
			case base:
				return mockPage(200, index), nil
			case base + "/115-engineer":
				return &http.Response{StatusCode: 301, Header: http.Header{"Location": []string{dest}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
			case link:
				return mockPage(200, body), nil
			default:
				t.Fatal(r.URL)
				return nil, ErrURL
			}
		})
		result, err := c.Board(t.Context(), b)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	got := run(link, detail)
	if len(got.Ads) != 1 || got.Ads[0].Native != "81" || got.Ads[0].Job.URL != link || !got.Complete || got.Page.Total != 1 {
		t.Fatal(got)
	}
	for _, pair := range [][2]string{{"ONLINE", "CLOSED"}, {`"id":81`, `"id":89`}, {`"companyId":12`, `"companyId":42`}, {`"lastId":125`, `"lastId":123`}, {`"closedAt":null`, `"closedAt":"2025-01-01"`}, {"solar", "other"}} {
		if result := run(link, strings.Replace(detail, pair[0], pair[1], 1)); len(result.Ads) != 0 || result.Complete {
			t.Fatal(pair, result)
		}
	}
	for _, dest := range []string{"https://unrelated.com/125-engineer", "https://join.com/companies/moon/125-engineer", base + "/spontaneous-application", link + "/apply", link + "?next=1"} {
		if result := run(dest, detail); len(result.Ads) > 0 || result.Complete {
			t.Fatal(dest, result)
		}
	}
}

func TestJobScoreIdentity(t *testing.T) {
	t.Parallel()
	b := core.Board{Provider: "jobscore", Slug: "solar"}
	base := BoardURL(b)
	const id = "c4W79noKLm-yBqpvMFhTYN"
	link := base + "/jobs/engineer-" + id
	index := `<h1 class="js-breadcrumb-title">Jobs at Solar</h1><a href="` + link + `">Engineer</a><a href="` + base + `/jobs/talent-network">Join us</a>`
	doc := strings.Replace(jobDocument(link, "Solar", "Engineer"), `"@type":"JobPosting"`, `"@type":"JobPosting","identifier":{"value":"`+id+`"}`, 1)
	check := func(detail string) Batch { return readPages(t, b, map[string]string{base: index, link: detail}) }
	if got := check(doc); len(got.Ads) != 1 || got.Ads[0].Native != id || !got.Complete {
		t.Fatal(got)
	}
	if got := check(strings.Replace(doc, `"value":"c`, `"value":"b`, 1)); len(got.Ads) != 0 || got.Complete {
		t.Fatal(got)
	}
}

// An application URL only tells us where to look for the actual client.
// Both the public group list and the detail must independently agree.
func TestDoverBoardIdentity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const client = "373dffd8-7795-4db4-bf50-3c627d00cea9"
		const company = `{"id":"` + client + `","name":"Solar Inc.","slug":"solar-careers","primary_domain":"solar.example"}`
		const index = `[{"jobs":[{"id":"` + examplePosition + `","title":"Engineer","is_sample":false,"is_published":true}]}]`
		const detail = `{"id":"` + examplePosition + `","title":"Engineer","client_id":"` + client + `","client_name":"Solar Inc.","is_sample":false,"is_private":false,"active":true,"is_on_careers_page":true,"is_description_published":true,"user_provided_description":"` + sampleDescription + `","created":"1999-03-07T10:00:00Z","workplace_type":"HYBRID","locations":[{"location_option":{"display_name":"London, UK"}}]}`
		const link = "https://jobs.dover.com/Solar%20Inc./" + examplePosition
		b := core.Board{Provider: "dover", Slug: "solar-careers"}
		if found, ok := discoveredBoard("https://app.dover.com/jobs/solar-careers"); !ok || found != b {
			t.Fatal("Dover board", found, ok)
		}
		for _, path := range []string{"apply/solar-careers", "jobs/" + examplePosition, "jobs/solar-careers/" + examplePosition} {
			if found, ok := discoveredBoard("https://app.dover.com/" + path); ok {
				t.Fatal("accepted non-board", found)
			}
		}
		check := func(body string) Batch {
			return readPages(t, b, map[string]string{
				doverPublic + "careers-page-slug/solar-careers":                   company,
				doverPublic + "job-groups/" + client + "/job-groups":              index,
				doverPublic + "inbound/application-portal-job/" + examplePosition: body,
			})
		}
		if result := check(detail); !result.Complete || len(result.Ads) != 1 || result.Ads[0].Native != examplePosition || result.Ads[0].Job.URL != link || result.Ads[0].Job.Location != "London, UK" {
			t.Fatal(result)
		}
		for _, pair := range [][2]string{{client, examplePosition}, {examplePosition, client}, {"Solar Inc.", "Another business"}, {"Engineer", "Architect"}, {`"is_private":false`, `"is_private":true`}, {`"is_private":false,`, ""}, {`"is_sample":false`, `"is_sample":true`}, {`"active":true`, `"active":false`}, {`"is_on_careers_page":true`, `"is_on_careers_page":false`}, {`"is_description_published":true`, `"is_description_published":false`}} {
			if result := check(strings.Replace(detail, pair[0], pair[1], 1)); result.Complete || len(result.Ads) != 0 {
				t.Fatal(pair, result)
			}
		}
		c := New("")
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			switch r.URL.String() {
			case doverPublic + "inbound/application-portal-job/" + examplePosition:
				return mockPage(200, detail), nil
			case doverPublic + "careers-page/" + client:
				return mockPage(200, company), nil
			default:
				t.Fatal(r.URL)
				return nil, ErrURL
			}
		})
		for _, raw := range []string{link, "https://app.dover.com/apply/Solar%20Inc./" + examplePosition + "/"} {
			m := Member{Name: "Solar", Domain: "solar.example"}
			m.recognize(raw)
			if m.doverID != examplePosition || len(m.Boards) != 0 || len(m.Unassigned) != 0 {
				t.Fatal(m)
			}
			v := visit{ctx: t.Context(), client: *c.Public}
			v.resolveDover(&m)
			if len(m.Boards) != 1 || m.Boards[0].Provider != "dover" || m.Boards[0].Slug != b.Slug {
				t.Fatal(m)
			}
			other := Member{Name: "Lunar", Domain: "lunar.example", doverID: examplePosition}
			v.resolveDover(&other)
			if len(other.Boards) != 0 || len(other.Unassigned) != 1 {
				t.Fatal(other)
			}
		}
		for _, raw := range []string{link + "/apply", "https://app.dover.com/Solar/" + examplePosition, "https://jobs.dover.com.evil.example/Solar/" + examplePosition} {
			if doverPostingID(raw) != "" {
				t.Fatal(raw)
			}
		}
	})
}

func TestPublicHiringPages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, provider := range []string{"needle", "ripplingats", "hiringthing"} {
			b := core.Board{Provider: provider, Slug: "solar"}
			base := BoardURL(b)
			id := "894010"
			link := base + "/job/" + id + "/engineer"
			index := `<title>Solar Career Opportunities</title><a class="mobile-apply-link" href="` + link + `"><h2>Engineer</h2></a><a href="` + link + `">Learn more</a>`
			if provider == "needle" {
				id = examplePosition
				link = base + "/" + id
				index = `<title>Careers at Solar</title><h2>Open Positions (1)</h2><a href="` + link + `"><h4>Engineer</h4>London</a><svg><title>Needle</title></svg>`
			}
			doc := strings.Replace(jobDocument(link, "Solar", "Engineer"), `"@type":"JobPosting"`, `"@type":"JobPosting","identifier":{"value":"`+id+`"}`, 1)
			doc = strings.ReplaceAll(doc, "2025-03-07", "1999-03-07")
			check := func(body string) Batch { return readPages(t, b, map[string]string{base: index, link: body}) }
			if got := check(doc); !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != id {
				t.Fatal(provider, got)
			}
			for _, pair := range [][2]string{{"Solar", "Lunar"}, {link, link + "/apply"}, {"Engineer", "Architect"}} {
				if got := check(strings.Replace(doc, pair[0], pair[1], 1)); got.Complete || len(got.Ads) != 0 {
					t.Fatal(pair, got)
				}
			}
			if provider == "needle" {
				if r := check(strings.Replace(doc, `"value":"`+id, `"value":"bad-`+id, 1)); r.Complete || len(r.Ads) > 0 {
					t.Fatal(r)
				}
				if _, _, _, e := hostedLinks([]byte(strings.Replace(index, "(1)", "(2)", 1)), b); e == nil {
					t.Fatal("missing card")
				}
			}
		}
	})
}

func TestInhirePublicTenant(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "inhire", Slug: "solar"}
		const data = `"jobId":"` + examplePosition + `","displayName":"Engineer","careerPageIds":["default"],"status":"published"`
		const list = `{"tenantName":"Solar","jobsPage":[{` + data + `}]}`
		const detail = `{"tenantName":"Solar",` + data + `,"description":"` + sampleDescription + `","publishedAt":"1999-01-02T15:00:00Z","location":"São Paulo, BR","workplaceType":"Hybrid"}`
		check := func(body string) Batch {
			c := New("")
			c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
				if r.Method != "GET" || r.Header.Get("X-Tenant") != b.Slug || r.Header.Get("Authorization") != "" {
					t.Fatal(r.URL)
				}
				switch r.URL.String() {
				case inhireIndex:
					return mockPage(200, list), nil
				case inhireIndex + "/" + examplePosition:
					return mockPage(200, body), nil
				default:
					t.Fatal(r.URL)
					return nil, ErrURL
				}
			})
			batch, err := c.Board(t.Context(), b)
			if err != nil {
				t.Fatal(err)
			}
			return batch
		}
		if r := check(detail); !r.Complete || len(r.Ads) != 1 || r.Ads[0].Job.Work != "hybrid" || r.Ads[0].Job.URL != BoardURL(b)+"/"+examplePosition {
			t.Fatal(r)
		}
		for _, pair := range [][2]string{{"Solar", "Lunar"}, {"default", "private"}, {"published", "closed"}, {"Engineer", "Analyst"}, {examplePosition, "3705913f-674e-4d10-ad32-b480bc22fb99"}} {
			if r := check(strings.Replace(detail, pair[0], pair[1], 1)); r.Complete || len(r.Ads) > 0 {
				t.Fatal(pair, r)
			}
		}
	})
}

func TestTriNetListing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "trinethire", Slug: "78-solar-inc"}
		base := BoardURL(b)
		link := triNetURL(b.Slug) + "/521-clinical-researcher"
		index := `<title>Open Jobs | Solar Inc</title><ul id="jobs-list"><li><a href="` + link + `">Clinical Researcher</a></li></ul>`
		body := `<meta property="og:url" content="` + link + `?source=Job+Board"><meta property="og:title" content="Solar Inc | Clinical Researcher"><div class="header-links">Solar Inc</div><h3 class="job-name">Clinical Researcher</h3><ul class="job-meta"><li><span class="map-pin-icon"></span>Madrid, Spain</li><li>Type: Full-time</li></ul><article><div class="job-descr">` + sampleDescription + `</div></article><aside><h2>Apply for this job</h2><form>Excluded application fields</form></aside>`
		check := func(doc string) Batch { return readPages(t, b, map[string]string{base: index, link: doc}) }
		r := check(body)
		if len(r.Ads) != 1 || !r.Complete || r.Ads[0].Native != "521" || r.Ads[0].Job.Location != "Madrid, Spain" || r.Ads[0].Job.Description != sampleDescription || r.Ads[0].Job.Contract != "full-time" {
			t.Fatal(r)
		}
		for _, pair := range [][2]string{{"Solar Inc", "Lunar Inc"}, {"Clinical Researcher", "Analyst"}, {link, link + "/apply"}, {"Apply for this job", "Job closed"}} {
			if r := check(strings.Replace(body, pair[0], pair[1], 1)); r.Complete || len(r.Ads) > 0 {
				t.Fatal(pair, r)
			}
		}
		if _, _, e := triNetIndex([]byte(strings.Replace(index, "78-solar", "79-lunar", 1)), b.Slug); e == nil {
			t.Fatal("accepted another board")
		}
	})
}

func TestADPExternalRequisitions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "adp", Slug: "aktis"}
		site := adpSites[b.Slug]
		link := site.listingURL("591001")
		query := site.query() + "&locale=en_US"
		const role = `"itemID":"925600_3","clientRequisitionID":"1054","requisitionTitle":"Engineer","postDate":"1999-02-13T10:00:00","customFieldGroup":{"indicatorFields":[{"nameCode":{"codeValue":"InternalPostingFlag"},"indicatorValue":false}],"stringFields":[{"nameCode":{"codeValue":"ExternalJobID"},"stringValue":"591001"}],"codeFields":[{"nameCode":{"codeValue":"SalaryType"},"codeValue":"AN"}]}`
		const list = `{"jobRequisitions":[{` + role + `}],"meta":{"totalNumber":1,"startSequence":1}}`
		const doc = `{` + role + `,"requisitionDescription":"<p>Location &ndash; <strong>Remote-US</strong></p><p>` + sampleDescription + `</p>","payGradeRange":{"minimumRate":{"amountValue":144000.0,"currencyCode":"USD"},"maximumRate":{"amountValue":176000,"currencyCode":"USD"}}}`
		check := func(body string) Batch {
			return readPages(t, b, map[string]string{adpIndex + query + "&$top=20&$skip=1": list, adpIndex + "/591001" + query: body, "https://www.aktisoncology.com/join-us/": `<a href="` + link + `">Engineer, Remote</a>`})
		}
		r := check(doc)
		if !r.Complete || len(r.Ads) != 1 || r.Ads[0].Native != "591001" || r.Ads[0].Job.Company != "Aktis Oncology" || r.Ads[0].Job.Location != "Remote · United States" || r.Ads[0].Job.Pay != (core.Pay{Low: 144000, High: 176000, Currency: "USD", Period: "year"}) {
			t.Fatal(r)
		}
		if r := check(strings.Replace(doc, "Location", "Benefit", 1)); len(r.Ads) != 1 || r.Ads[0].Job.Location != "Remote" {
			t.Fatal(r)
		}
		for _, change := range [][2]string{{"591001", "591002"}, {"925600_3", "925600_4"}, {"1054", "1053"}, {"false", "true"}, {"InternalPostingFlag", "IsPrivate"}, {"Engineer", "Scientist"}} {
			if r := check(strings.Replace(doc, change[0], change[1], 1)); r.Complete || len(r.Ads) > 0 {
				t.Fatal(change, r)
			}
		}
		for _, raw := range []string{link + "&ccId=2", strings.Replace(link, site.cid, examplePosition, 1), strings.Replace(link, site.center, "19000101_000003", 1)} {
			if _, ok := discoveredBoard(raw); ok {
				t.Fatal("unbound employer", raw)
			}
		}
	})
}
