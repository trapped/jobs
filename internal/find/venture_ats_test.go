package find

import (
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/trapped/jobs/internal/core"
)

const examplePosition = "7719d273-5509-41b8-a4c5-67f20018e1aa"

func TestVentureBoardLinks(t *testing.T) {
	for _, tc := range []struct{ provider, tenant, segment string }{
		{"comeet", "solar.12.ABC", "/engineer/12.345"},
		{"rippling", "solar", "/" + examplePosition},
		{"bamboohr", "solar", "/55"},
		{"pinpoint", "solar", "postings/" + examplePosition},
		{"freshteam", "solar", "/abc123/engineer"},
		{"trakstar", "solar", "jobs/fkz4qaz/"},
		{"screenloop", "solar", "job_posts/456"},
		{"dover", "solar", ""},
		{"needle", "solar", "/" + examplePosition},
		{"inhire", "solar", "/" + examplePosition + "/analista"},
		{"hiringthing", "solar", "/job/432512/engineer"},
		{"ripplingats", "solar", "/job/892721/software-engineer"},
		{"trinethire", "345-solar-inc", ""},
		{"adp", "aktis", "&jobId=591001"},
		{"jobscore", "solar", "/jobs/sales-engineer-1234567890123456789012"},
		{"join", "solar", "/1234567-sales-engineer"},
		{"ashby", "Solar AI", "/" + examplePosition},
		{"teamtailor", "careers.stoik.io", "/33242-developer"},
		{"jazzhr", "solar", "/abc123/engineer"},
		{"kula", "solar", "/123-engineer"},
		{"manatal", "solar", "/job/ABC453"},
	} {
		b := core.Board{Provider: tc.provider, Slug: tc.tenant}
		link := BoardURL(b) + tc.segment
		if got, ok := discoveredBoard(link); !ok || got != b {
			t.Fatal(link, got, ok)
		}
		if tc.provider == "manatal" || tc.provider == "kula" || tc.provider == "jazzhr" || tc.provider == "freshteam" {
			page := `<meta property="og:title" content="Solar | Career Page"><h4 class="positions">1 Open Position</h4>
    <a href="` + link + `">Engineer</a><a href="` + link + `/apply">Application</a><a href="https://others.example.com/job/ABC453">Other</a>`
			got, count, _, err := hostedLinks([]byte(page), b)
			if err != nil || len(got) != 1 || count != 1 || got[0].url != link {
				t.Fatal(tc.provider, got, count, err)
			}
		}
	}
}

func TestVentureBoardVisibility(t *testing.T) {
	const board = "https://ats.rippling.com/solar/jobs"
	const api = "https://api.rippling.com/platform/api/ats/v1/board/solar/jobs"
	const id = examplePosition
	ref := `"uuid":"` + id + `","name":"Engineer","url":"` + board + "/" + id + `"`
	const bamboo = "https://solar.bamboohr.com/careers"
	const comeet = "https://www.comeet.com/jobs/solar/12.ABC"
	const pinpoint = "https://solar.pinpointhq.com"
	for _, tc := range []struct{ system, slug, endpoint, list, url, detail, replace, with string }{
		{"rippling", "solar", api, "[{" + ref + "}]", api + "/" + id,
			`{` + ref + `,"board":{"slug":"solar","boardURL":"` + board + `","isTest":false},"unlistedFromSearch":false,"companyName":"Solar","workLocations":["Lisbon"],"description":{"role":"` + sampleDescription + `"}}`,
			`"unlistedFromSearch":false`, `"unlistedFromSearch":true`},
		{"bamboohr", "solar", bamboo + "/list", `{"meta":{"totalCount":1},"result":[{"id":"415","jobOpeningName":"Engineer"}]}`, bamboo + "/415/detail",
			`{"result":{"jobOpening":{"jobOpeningName":"Engineer","jobOpeningShareUrl":"` + bamboo + `/415","jobOpeningStatus":"Open","description":"` + sampleDescription + `","datePosted":"2025-01-03","atsLocation":{"country":"Portugal"}}}}`,
			`"Open"`, `"Closed"`},
		{"comeet", "solar.12.ABC", comeet, `<script>COMPANY_POSITIONS_DATA = [{"uid":"12.345","name":"Engineer","company_name":"Solar","is_internal":false,"url_comeet_hosted_page":"` + comeet + `/engineer/12.345","location":{"name":"Lisbon"},"custom_fields":{"details":[{"name":"Role","value":"` + sampleDescription + `"}]}}];</script>`, "", "", "false", "true"},
		{"pinpoint", "solar", pinpoint + "/postings.json", `{"data":[{"id":"13","title":"Engineer","description":"` + sampleDescription + `","url":"` + pinpoint + "/postings/" + id + `","path":"/postings/` + id + `","deadline_at":"2099-12-01","location":{"name":"Lisbon"}}]}`, "", "", "2099", "2009"},
	} {
		t.Run(tc.system, func(t *testing.T) {
			t.Parallel()
			b := core.Board{Provider: tc.system, Slug: tc.slug, Name: "Solar"}
			pages := map[string]string{tc.endpoint: tc.list, tc.url: tc.detail}
			got := readPages(t, b, pages)
			if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.Company != "Solar" {
				t.Fatal(got)
			}
			for u, v := range pages {
				pages[u] = strings.Replace(v, tc.replace, tc.with, 1)
			}
			if got = readPages(t, b, pages); len(got.Ads) != 0 {
				t.Fatal("hidden or closed job shown", got)
			}
		})
	}
}

func TestBadContinuationDoesNotExposeApplicationForms(t *testing.T) {
	t.Parallel()
	const path = "https://www.metacareers.com/profile/job_details/12345678/"
	const other = "https://www.metacareers.com/profile/job_details/99999999/"
	c := New("")
	c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case "https://www.metacareers.com/jobsearch/sitemap.xml":
			return mockPage(200, "<urlset><url><loc>"+path+"</loc></url><url><loc>"+other+"</loc></url></urlset>"), nil
		case path:
			return mockPage(200, jobDocument(path, "Meta", "Talent Pool")), nil
		case other:
			return mockPage(429, "busy"), nil
		default:
			t.Fatal("unexpected URL", r.URL)
			return nil, ErrURL
		}
	})
	got, e := c.Board(t.Context(), core.Board{Provider: "tech", Slug: "meta"})
	if e == nil || got.Complete || len(got.Ads) > 0 {
		t.Fatal(got, e)
	}
	got.Failed(e)
	if got.RetryAfter.IsZero() {
		t.Fatal("lost rate limit")
	}
}

func TestStructuredTenantPosting(t *testing.T) {
	for _, provider := range []string{"deel", "recruiterflow"} {
		t.Run(provider, func(t *testing.T) {
			t.Parallel()
			b := core.Board{Provider: provider, Slug: "solar"}
			board := BoardURL(b)
			url := board + "/job-details/" + examplePosition + "/overview"
			ident := examplePosition
			index := `<script type="application/ld+json">{"@type":"Organization","name":"Solar","url":"` + board + `"}</script>
   <script type="application/ld+json">{"@type":"ItemList","itemListElement":[{"position":1,"url":"` + url + `"}]}</script>`
			if provider == "recruiterflow" {
				url = board + "/1234"
				ident = "db_abc__1234"
				index = `<script>window.jobsList = {"department":[["Technology",[{"job_id":1234,"job_name":"Engineering Lead","apply_link":"solar/jobs/1234","details":"London","remote_type":"Hybrid"}]]]}</script>`
			}
			if got, ok := discoveredBoard(url); !ok || got != b {
				t.Fatal(got, url)
			}
			detail := strings.Replace(jobDocument(url, "Solar", "Engineering Lead"), `"@type":"JobPosting"`, `"@type":"JobPosting","identifier":{"value":"`+ident+`"}`, 1)
			if provider == "recruiterflow" {
				detail = strings.Replace(detail, `link rel="canonical" href`, `meta property="og:url" content`, 1)
				detail = strings.Replace(detail, `"jobLocation":`, `"ignored":`, 1)
			}
			got := readPages(t, b, map[string]string{board: index, url: detail})
			if !got.Complete || len(got.Ads) != 1 || !strings.Contains(got.Ads[0].Job.Location, "London") {
				t.Fatal(got)
			}
			if _, ok := officialPosting([]byte(strings.Replace(detail, `"value":"`+ident+`"`, `"value":"unrelated"`, 1)), url, false); ok {
				t.Fatal("mismatched id")
			}
			if _, ok := officialPosting([]byte(strings.Replace(detail, url, "https://other.example/", 1)), url, false); ok {
				t.Fatal("mismatched URL")
			}
			if provider == "deel" {
				if _, _, e := deelLinks([]byte(strings.Replace(index, url, "https://jobs.deel.com/other", 1)), board); e == nil {
					t.Fatal("wrong customer")
				}
			} else if _, e := recruiterflowLinks([]byte(index), "other"); e == nil {
				t.Fatal("wrong customer")
			}
		})
	}
}

func TestPaylocityBoardOwnership(t *testing.T) {
	t.Parallel()
	b := core.Board{Provider: "paylocity", Slug: examplePosition}
	board := BoardURL(b)
	link := paylocitySite + "/Recruiting/Jobs/Details/1234"
	index := `<script>window.pageData = {"ShowInternal":false,"ModuleId":"2","Jobs":[
 {"JobId":1234,"JobTitle":"Design Engineer","PublishedDate":"2025-03-04","IsInternal":false},
 {"JobId":4321,"JobTitle":"Private opening","PublishedDate":"2025-03-04","IsInternal":true}]};</script>`
	detail := `<a href="` + board + `/Solar-Labs">Return</a><a href="/Recruiting/Jobs/Apply/1234">Apply</a>
 <h1 class="job-preview-title">Design Engineer</h1><h2 class="header-title">Solar Labs</h2>
 <span class="preview-location">Barcelona</span><div class="job-preview-details"><div>` + sampleDescription + `</div></div>`
	if got, ok := discoveredBoard(board + "/Solar-Labs"); !ok || got != b {
		t.Fatal(got)
	}
	if _, ok := discoveredBoard(link); ok {
		t.Fatal("the numeric job id is not a board")
	}
	got := readPages(t, b, map[string]string{board: index, link: detail})
	if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.URL != link || got.Ads[0].Job.Company != "Solar Labs" {
		t.Fatal(got)
	}
	for _, bad := range []string{strings.Replace(detail, "Apply/1234", "Apply/5678", 1), strings.Replace(detail, board, "https://recruiting.paylocity.com.evil.example/", 1), detail + `<a href="` + paylocityList + `aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee">Other</a>`} {
		if _, _, ok := paylocityPosting([]byte(bad), "1234"); ok {
			t.Fatal("unrelated employer or posting")
		}
	}
	for _, bad := range []string{strings.Replace(link, "Details", "Apply", 1), link + "/a/../../", strings.Replace(link, ".com/", ".com.evil.example/", 1), strings.Replace(link, "https:", "http:", 1)} {
		if id := paylocityDetailID(bad); id != "" {
			t.Fatal(bad, id)
		}
	}
	for _, name := range []string{"Solar", "Unrelated"} {
		m := Member{Name: name}
		m.recognize(link)
		m.resolvePaylocity([]byte(detail))
		if name == "Solar" && (len(m.Boards) != 1 || m.Boards[0].Slug != b.Slug) || name != "Solar" && (len(m.Boards) > 0 || len(m.Unassigned) != 1) {
			t.Fatal(m)
		}
	}
}

func TestTrakstarJobs(t *testing.T) {
	t.Parallel()
	const endpoint = "https://solar.hire.trakstar.com/jobfeeds/solar"
	const link = "http://solar.hire.trakstar.com/jobs/fk45cd"
	const rss = `<rss xmlns:atom="http://www.w3.org/2005/Atom" xmlns:j="https://recruiterbox.com/rss/job/">
	<channel><title>Jobs at Solar</title><description>Current open positions at Solar</description>
	<atom:link rel="self" href="http://recruiterbox.com/jobfeeds/solar" />`
	const item = `<item><title>Solar Engineer</title><link>` + link + `</link><guid>` + link + `</guid>
	<description><![CDATA[<div>Overview</div><div id="job_description">` + sampleDescription + `</div>]]></description>
	<pubDate>Mon, 03 Feb 2025 15:04:05 +0000</pubDate>
	<j:locationCity>Oslo</j:locationCity><j:locationCountry>Norway</j:locationCountry><j:positionType>Full-time</j:positionType><j:closeDte>2099-12-01</j:closeDte></item>`
	b := core.Board{Provider: "trakstar", Slug: "solar"}
	read := func(body string) Batch {
		return readPages(t, b, map[string]string{endpoint: rss + body + "</channel></rss>"})
	}
	got := read(item)
	if !got.Complete || len(got.Ads) != 1 {
		t.Fatal(got)
	}
	j := got.Ads[0].Job
	if j.URL != "https://solar.hire.trakstar.com/jobs/fk45cd/" || j.Company != "Solar" || j.Description != sampleDescription || j.Published != "2025-02-03" || j.Expires != "2099-12-01" || !strings.Contains(j.Location, "Oslo") {
		t.Fatal(j)
	}
	for _, bad := range []string{
		strings.ReplaceAll(item, "solar.hire.", "wrong.hire."),
		strings.Replace(item, "fk45cd", "fk45ce", 1),
		strings.Replace(item, "<link>"+link+"</link>", "", 1),
		strings.ReplaceAll(item, "fk45cd", "fk45cd/apply"),
		strings.Replace(item, "2099", "2009", 1),
	} {
		if got = read(bad); len(got.Ads) > 0 {
			t.Fatal("invalid posting shown", got)
		}
	}
	if got = read(""); !got.Complete || len(got.Ads) != 0 {
		t.Fatal(got)
	}
}

func TestAshbyTenantWithSpace(t *testing.T) {
	t.Parallel()
	b := core.Board{Provider: "ashby", Slug: "Solar AI"}
	const api = "https://api.ashbyhq.com/posting-api/job-board/Solar%20AI?includeCompensation=true"
	const link = "https://jobs.ashbyhq.com/Solar%20AI/" + examplePosition
	if board, ok := discoveredBoard(api); !ok || board != b || BoardURL(b)+"/"+examplePosition != link {
		t.Fatal(board, ok)
	}
	if Identity(link) != Identity(strings.ToLower(link)+"/application/?ref=tracking") || Identity(link) == Identity(strings.Replace(link, "%20", "", 1)) {
		t.Fatal("ambiguous posting identity")
	}
	for _, bad := range []string{"Solar%20%20AI", "Solar%2FAI", "%20Solar", "Solar..AI", "Solar%0AAI"} {
		if board, ok := discoveredBoard(strings.Replace(link, "Solar%20AI", bad, 1)); ok {
			t.Fatal(board)
		}
	}
	body := `{"jobs":[{"title":"Solar Engineer","id":"` + examplePosition + `","jobUrl":"` + link + `","descriptionPlain":"` + sampleDescription + `","location":"Oslo","isListed":true}]}`
	got := readPages(t, b, map[string]string{api: body})
	if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.URL != link {
		t.Fatal(got)
	}
}

func TestRipplingBoardIdentity(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const board = "https://ats.rippling.com/rippling/jobs"
		const api = "https://api.rippling.com/platform/api/ats/v1/board/rippling/jobs"
		const ref = `"uuid":"` + examplePosition + `","name":"Engineer","url":"` + board + "/" + examplePosition + `"`
		const job = `{` + ref + `,"board":{"slug":"rippling","boardURL":"http://www.rippling.com/careers/open-roles","isTest":false},"unlistedFromSearch":false,"companyName":"Rippling","workLocations":["Paris"],"description":{"role":"Develop and maintain human resources software."}}`
		for _, tc := range []struct {
			from, to string
			expected int
		}{
			{"Rippling", "Rippling", 1}, {"Rippling", "Somebody Else", 0}, {"careers/open-roles", "fake", 0}, {`"slug":"rippling"`, `"slug":"other"`, 0}, {`"isTest":false`, `"isTest":true`, 0},
		} {
			got := readPages(t, core.Board{Provider: "rippling", Slug: "rippling"}, map[string]string{api: "[{" + ref + "}]", api + "/" + examplePosition: strings.Replace(job, tc.from, tc.to, 1)})
			if len(got.Ads) != tc.expected {
				t.Fatal(tc, got)
			}
		}
	})
}

func TestRipplingCustomCareersPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const base = "https://api.rippling.com/platform/api/ats/v1/board/edgedelta/jobs"
		const board = "https://ats.rippling.com/edgedelta/jobs"
		const ref = `"uuid":"` + examplePosition + `","name":"Senior Product Manager","url":"` + board + `/` + examplePosition + `"`
		const job = `{` + ref + `,"board":{"slug":"edgedelta","boardURL":"https://edgedelta.com/company/careers","isTest":false},"unlistedFromSearch":false,"companyName":"Edge Delta, Inc.","workLocations":["Seattle, WA"],"description":{"role":"` + sampleDescription + `"}}`
		for _, tc := range []struct {
			from, to string
			want     int
		}{
			{"", "", 1},
			{"Edge Delta, Inc.", "Somebody Else", 0},
			{"edgedelta.com/company/careers", "unrelated.com/company/careers", 0},
			{"edgedelta.com/company/careers", "edgedelta.com/company/careers?redirect=elsewhere", 0},
			{`"slug":"edgedelta"`, `"slug":"other"`, 0},
			{"Senior Product Manager", "Project Manager", 0},
			{examplePosition, "00112233-0000-0000-0000-123456789012", 0},
			{`"isTest":false`, `"isTest":true`, 0},
			{`"unlistedFromSearch":false`, `"unlistedFromSearch":true`, 0},
		} {
			got := readPages(t, core.Board{Provider: "rippling", Slug: "edgedelta"}, map[string]string{base: "[{" + ref + "}]", base + "/" + examplePosition: strings.Replace(job, tc.from, tc.to, 1)})
			if len(got.Ads) != tc.want || tc.want == 1 && got.Ads[0].Job.URL != board+"/"+examplePosition {
				t.Fatal(tc, got)
			}
		}
	})
}

func TestBambooPublishedWorkMode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const board = "https://studio.bamboohr.com/careers"
		const list = `{"meta":{"totalCount":1},"result":[{"id":"415","jobOpeningName":"Engineer","isRemote":null,"locationType":"1","location":{"city":"Boston","state":"MA"}}]}`
		const job = `{"result":{"jobOpening":{"jobOpeningName":"Engineer","jobOpeningShareUrl":"` + board + `/415","jobOpeningStatus":"Open","description":"` + sampleDescription + `","datePosted":"1999-01-03","locationType":"1","location":{"city":"Boston","state":"MA","addressCountry":"United States"}}}}`
		for _, tc := range []struct{ list, detail, mode, location string }{
			{list, job, "remote", ""},
			{list, strings.Replace(job, "studio.", "Studio.", 1), "remote", ""},
			{list, strings.Replace(job, "studio.", "other.", 1), "", ""},
			{list, strings.Replace(job, "studio.", "user@studio.", 1), "", ""},
			{list, strings.Replace(job, "/careers/415", "/Careers/415", 1), "", ""},
			{list, strings.Replace(job, "/careers/415", "/careers/416", 1), "", ""},
			{list, strings.Replace(job, "/careers/415", "/careers/415?x", 1), "", ""},
			{list, strings.Replace(job, `"locationType"`, `"atsLocation":{"country":"Canada"},"locationType"`, 1), "remote", "Canada"},
			{strings.Replace(list, `"1"`, `"2"`, 1), strings.Replace(job, `"1"`, `"2"`, 1), "hybrid", "Boston, MA, United States"},
			{strings.Replace(list, `"1"`, `"0"`, 1), strings.Replace(job, `"1"`, `"0"`, 1), "unknown", "Boston, MA, United States"},
			{list, strings.Replace(job, `"1"`, `"2"`, 1), "", ""},
			{strings.Replace(list, "null", "false", 1), job, "", ""},
		} {
			got := readPages(t, core.Board{Provider: "bamboohr", Slug: "studio"}, map[string]string{board + "/list": tc.list, board + "/415/detail": tc.detail})
			if tc.mode == "" {
				if got.Complete || len(got.Ads) != 0 {
					t.Error("conflicting detail", got)
				}
				continue
			}
			if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.URL != board+"/415" || got.Ads[0].Job.Work != tc.mode || got.Ads[0].Job.Location != tc.location {
				t.Error(tc.mode, tc.location, got)
			}
		}
	})
}

func TestRipplingBoardTitle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const board = "https://ats.rippling.com/agora/jobs"
		const api = "https://api.rippling.com/platform/api/ats/v1/board/agora/jobs"
		const ref = `"uuid":"` + examplePosition + `","name":"Content Marketing Manager","url":"` + board + "/" + examplePosition + `"`
		const job = `{` + ref + `,"board":{"slug":"agora","boardURL":"` + board + `","isTest":false,"companyName":"   ","title":"Agora"},"companyName":"  ","unlistedFromSearch":false,"workLocations":["Japan"],"description":{"role":"Lead our content marketing team in Japan."}}`
		for _, tc := range []struct {
			name, from, to string
			want           int
		}{
			{"Agora", "", "", 1},
			{"Other", "", "", 0},
			{"", "", "", 0},
			{"Agora", "Agora", "Current Openings", 0},
			{"Agora", `"companyName":"   "`, `"companyName":"Other"`, 0},
			{"Agora", board, "https://other.example/careers", 0},
			{"Agora", `"agora"`, `"other"`, 0},
		} {
			got := readPages(t, core.Board{Provider: "rippling", Slug: "agora", Name: tc.name}, map[string]string{api: "[{" + ref + "}]", api + "/" + examplePosition: strings.Replace(job, tc.from, tc.to, 1)})
			if len(got.Ads) != tc.want || tc.want == 1 && got.Ads[0].Job.Company != "Agora" {
				t.Error(tc, len(got.Ads))
			}
		}
	})
}

func TestRipplingRoleSections(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const board = "https://ats.rippling.com/example/jobs"
		const api = "https://api.rippling.com/platform/api/ats/v1/board/example/jobs"
		const ref = `"uuid":"` + examplePosition + `","name":"Data Lead","url":"` + board + "/" + examplePosition + `"`
		const body = `<p>This is a remote role consulting with our research team.</p><h2>Role Summary</h2><p>` + sampleDescription + `</p><h2>Scope of Work</h2><p>` + sampleDescription + `</p>`
		const detail = `{` + ref + `,"board":{"slug":"example","companyName":"Sample","boardURL":"` + board + `","isTest":false},"unlistedFromSearch":false,"companyName":"Sample","workLocations":["Data Lead"],"description":{"role":"","company":"` + body + `"}}`
		for _, tc := range []struct {
			from, to string
			want     int
		}{
			{"", "", 1},
			{"Scope of Work", "About us", 0},
			{"Role Summary", "Our mission", 0},
			{`"companyName":"Sample"`, `"companyName":"Different"`, 0},
			{"This is a remote role", "This is an onsite role", 0},
			{body, sampleDescription, 0},
		} {
			got := readPages(t, core.Board{Provider: "rippling", Slug: "example"}, map[string]string{api: "[{" + ref + "}]", api + "/" + examplePosition: strings.Replace(detail, tc.from, tc.to, 1)})
			if len(got.Ads) != tc.want || got.Complete != (tc.want == 1) {
				t.Fatal(tc, len(got.Ads))
			}
			if tc.want == 1 {
				j := got.Ads[0].Job
				if j.Location != "" || j.Areas != "" || j.Work != "remote" || !strings.Contains(j.Description, "Scope of Work") {
					t.Fatal(j)
				}
			}
		}
	})
}

func TestRipplingRegisteredTenants(t *testing.T) {
	for _, r := range []struct{ slug, company, link string }{
		{"hearth-careers", "Hearth", "https://www.gethearth.com/careers/"},
		{"positron", "Positron AI", "https://positron.ai/careers"},
		{"tensorlake", "Tensorlake Inc", "https://www.tensorlake.ai/careers"},
		{"sfr3-llc", "SFR3", "https://www.sfr3.com/careers"},
		{"thoughtspot", "ThoughtSpot", "https://www.thoughtspot.com/careers"},
		{"vividly", "Vividly Inc", "https://www.govividly.com/careers"},
	} {
		j := ripplingJob{Company: r.company}
		j.Board.Slug, j.Board.Link, j.Board.Test = r.slug, r.link, new(bool)
		base := BoardURL(core.Board{Provider: "rippling", Slug: r.slug})
		if !j.matchesBoard(r.slug, base) {
			t.Fatal(r.slug)
		}
		j.Company += " Group"
		if j.matchesBoard(r.slug, base) {
			t.Fatal("custom domain attached to wrong employer")
		}
		j.Company = r.company
		j.Board.Link += "?next=elsewhere"
		if j.matchesBoard(r.slug, base) {
			t.Fatal("unregistered link")
		}
	}
}

func TestRipplingMultiLocation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const board = "https://ats.rippling.com/example/jobs"
		const api = "https://api.rippling.com/platform/api/ats/v1/board/example/jobs"
		const ref = `"uuid":"` + examplePosition + `","name":"Engineer","url":"` + board + "/" + examplePosition + `"`
		const listing = `[{` + ref + `,"workLocation":{"label":"Paris"}},{` + ref + `,"workLocation":{"label":"Berlin"}}]`
		const detail = `{` + ref + `,"board":{"slug":"example","boardURL":"` + board + `","isTest":false},"unlistedFromSearch":false,"companyName":"Acme","workLocations":["Paris","Berlin"],"description":{"role":"Design and maintain the data processing platform."}}`
		b := core.Board{Provider: "rippling", Slug: "example"}
		start := time.Now()
		got := readPages(t, b, map[string]string{api: listing, api + "/" + examplePosition: detail})
		if !got.Complete || len(got.Ads) != 1 || got.Page.Total != 1 || got.Ads[0].Job.Location != "Paris · Berlin" || time.Since(start) != time.Second {
			t.Fatal("one public ID should require one detail request", got)
		}
		c := New("")
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != api {
				t.Fatal("read conflicting detail")
			}
			return mockPage(200, strings.Replace(listing, "Engineer", "Chemist", 1)), nil
		})
		if batch, err := c.Board(t.Context(), b); err == nil || batch.Complete || len(batch.Ads) != 0 {
			t.Fatal("merged conflicting titles", batch, err)
		}
	})
}

func TestRipplingDescriptionHeadings(t *testing.T) {
	for _, tc := range []struct {
		work, background, role string
		valid                  bool
	}{
		{"What You’ll Do:", "What You Bring:", "", true},
		{"What you'll own", "What you bring", "#LI-BN #Hybrid", true},
		{"Key Responsibilities", "Qualifications", "", true},
		{"What you'll own", "Who we are", "", false},
		{"Why join us", "Qualifications", "", false},
		{"What you'll own", "What you bring", "Posting removed", false},
	} {
		j := ripplingJob{Company: "Acme"}
		j.Board.Company = "Acme"
		j.Description.Role = tc.role
		j.Description.Company = "<p>" + sampleDescription + "</p><h2>" + tc.work + "</h2><p>" + sampleDescription + "</p><h2>" + tc.background + "</h2><p>" + sampleDescription + "</p>"
		if _, ok := j.content(); ok != tc.valid {
			t.Error(tc, ok)
		}
	}
}

func TestPaylocityNamedBoard(t *testing.T) {
	const other = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	const named = `<a href="/Recruiting/Jobs/All/` + examplePosition + `">Solar Labs Career Page Jobs</a>`
	const general = `<a href="/Recruiting/Jobs/All/` + other + `">View All Jobs</a>`
	const detail = `<a href="/Recruiting/Jobs/Apply/1234">Apply</a>
	<h1 class="job-preview-title">Design Engineer</h1><h2 class="header-title">Solar Labs Career Page</h2>
	<div class="job-preview-details"><div>` + sampleDescription + `</div></div>`
	const top = `<a href="` + paylocityList + other + `/Group">All Jobs</a><a href="` + paylocityList + examplePosition + `/Solar">Solar Labs Career Page</a>`
	for _, links := range []string{named + general, general + named, top + named + general, general + top} {
		key, j, ok := paylocityPosting([]byte(detail+links), "1234")
		if !ok || key != examplePosition || j.Company != "Solar Labs" {
			t.Fatal(key, j.Company, ok)
		}
	}
	for _, links := range []string{strings.Replace(named, "Solar", "Other", 1) + general, named + strings.Replace(general, "View All Jobs", "Other", 1), named + general + strings.Replace(general, other, "cccccccc-bbbb-cccc-dddd-aaaaaaaaaaaa", 1)} {
		if _, _, ok := paylocityPosting([]byte(detail+links), "1234"); ok {
			t.Fatal("ambiguous owner", links)
		}
	}
}

func TestPinpointBrandedLink(t *testing.T) {
	const board = "https://careers.honeyhomes.com/"
	const path = "/en/postings/" + examplePosition
	b := core.Board{Provider: "pinpoint", Slug: "honeyhomes"}
	if BoardURL(b) != board {
		t.Fatal(BoardURL(b))
	}
	for _, u := range []string{board, board[:len(board)-1] + path, "https://honeyhomes.pinpointhq.com/"} {
		if got, ok := discoveredBoard(u); !ok || got != b {
			t.Fatal(u, ok, got)
		}
	}
	for _, host := range []string{"careers.honeyhomes.com", "careers.honeyhomes.com.example", "somebody.pinpointhq.com"} {
		list := `{"data":[{"id":"13","title":"Engineer","description":"` + sampleDescription + `","url":"https://` + host + path + `","path":"` + path + `","location":{"name":"Boston"}}]}`
		got := readPages(t, b, map[string]string{board + "postings.json": list})
		valid := host == "careers.honeyhomes.com"
		if (len(got.Ads) == 1) != valid || got.Complete != valid {
			t.Fatal(host, got)
		}
	}
}
