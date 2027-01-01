package find

import (
	"fmt"
	"github.com/trapped/jobs/internal/core"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
)

func TestCompanyNativeRequisitions(t *testing.T) {
	for _, tc := range []struct {
		slug, handle, title, index, page, invalid, replace, location string
	}{
		{"galadyne", "inventory-control-associate", "Inventory Control Associate",
			`<a href="/careers/inventory-control-associate"><h2>Inventory Associate</h2><span>Austin, TX</span>Learn More &amp; Apply</a>`,
			`<title>Inventory Control Associate | Galadyne</title><div><h2>Inventory Control Associate</h2><div><p>` + sampleDescription + sampleDescription + `</p></div><form><button type="submit">Submit Application</button></form></div>`,
			"Submit Application", "Notify me", "Austin, TX"},
		{"untitled", "product-designer", "Product Designer",
			`<a href="./other">Other</a><section id="openroles"><h1><a href="./product-designer">Product designer</a></h1></section>`,
			`<link rel="canonical" href="https://jobs.untitled.stream/product-designer"><section data-framer-name="Open Roles"><div data-framer-name="Content Wrap"><div><h1>Product Designer</h1><h1>In-office  /  Brooklyn, NY.</h1></div><div data-framer-name="Wrap"><p>` + sampleDescription + sampleDescription + `</p></div></div><form><button type="submit">Submit</button></form></section>`,
			"Product Designer", "Other job", "Brooklyn, NY"},
		{"cygnvs", "engineer", "Engineer",
			`<a href="https://cygnvs.com/careers/previous/">Archive</a><a href="https://cygnvs.com/careers/engineer/" class="blk-job-openings__role"><span class="blk-job-openings__role-title">Engineer</span></a>`,
			`<link rel="canonical" href="https://cygnvs.com/careers/engineer/"><body class="single-career career-template-default"><h1 class="cy-page-intro__title">Engineer</h1><article class="cy-article__body"><p>Remote, US<br>Reports to: Manager</p><p>` + sampleDescription + sampleDescription + `</p><a href="mailto:jobs@cygnvs.com">Apply</a></article></body>`,
			"single-career", "single-article", "Remote, US"},
		{"saphenia", "product-engineer", "Product Engineer",
			`<a class="uc-row" href="/careers/product-engineer"><span>Engineering</span><span>Product Engineer</span><span>Zurich<!-- --> · Full-time</span></a>`,
			`<link rel="canonical" href="https://saphenia.com/careers/product-engineer"><h1>Product Engineer</h1><div class="row"><span class="chip">Zurich</span></div><div class="job-md">` + sampleDescription + sampleDescription + `</div><div id="apply"><a href="mailto:jobs@saphenia.com?subject=Engineer">Submit</a></div>`,
			"Zurich", "London", "Zurich"},
		{"adcubum", "12340000-0000-0000-0000-000000000000", "Software Engineer",
			`<ul><li><a href="/de/job/detail/12340000-0000-0000-0000-000000000000"><div><h3>Software Engineer</h3><div><span>Wallisellen</span></div></div><span>Zum Job</span></a></li></ul>`,
			`<meta property="og:title" content="Software Engineer"><div><h1>Software Engineer</h1><div><div>Wallisellen</div><div>Vollzeit</div></div><div>` + sampleDescription + `</div><div>` + sampleDescription + `</div><div><a href="/de/job/form/12340000-0000-0000-0000-000000000000">Submit</a></div></div>`,
			"12340000", "99990000", "Wallisellen"},
		{"dream-machines", "research-intern", "Research Intern",
			`<a href="/careers/wild-card">General application</a><a class="group" href="/careers/research-intern">Research Intern</a>`,
			`<link rel="canonical" href="https://dream-machines.eu/careers/research-intern"><section><p>Currently hiring</p><h1>Research Intern</h1><div><p>ZURICH / IN-PERSON</p></div><div>` + sampleDescription + sampleDescription + `</div></section><a href="mailto:jobs@dream-machines.eu">Apply via email</a>`,
			"Currently hiring", "Position filled", "Zurich, Switzerland"},
		{"logicstar", "staff-backend", "Staff Backend Engineer",
			`<a href="/careers/staff-backend"></a><h3 class="name"><a href="/careers/staff-backend">Staff Backend Engineer</a></h3><a href="/careers/staff-backend">READ MORE</a>`,
			`<link rel="canonical" href="https://logicstar.ai/careers/staff-backend"><main><section><h1>Staff Backend Engineer</h1><ul class="facts"><li>Zurich, Switzerland</li><li>Full-time</li><li>Primarily in office</li><li>English</li></ul></section><section class="band body">` + strings.Repeat(sampleDescription, 3) + `<a href="mailto:jobs@logicstar.ai">Contact</a></section></main>`,
			"jobs@logicstar.ai", "jobs@logicstar.ai.example", "Zurich, Switzerland"},
		{"aldine", "founding-product-engineer", "Founding Product Engineer",
			`<a class="role-row" href="/careers/talent-pool">Open application</a><a href="/careers/founding-product-engineer" class="role-row"><span class="role-title">Founding Product Engineer</span><span class="role-facts"><span>Salary</span><span>Rolle</span></span></a>`,
			`<link rel="canonical" href="https://aldine.ai/careers/founding-product-engineer"><main><div><h1>Founding Product Engineer</h1><p class="facts"><span>Rolle</span><span>On-site</span><span>Full time</span></p><p class="facts pay">Salary</p></div><section>` + strings.Repeat(sampleDescription, 3) + `</section><section id="apply" class="apply-box">Submit</section></main>`,
			"Rolle", "Paris", "Rolle"},
		{"scait", "backend-ai", "Backend & AI Engineer",
			`<a href="/karriere/backend-ai"><span class="karolle"><b>Backend &amp; AI Engineer</b><small>ML</small></span></a>`,
			strings.NewReplacer("2025", "1999", "GB", "CH", "London", "Rotkreuz").Replace(jobDocument("https://www.scait.ch/karriere/backend-ai", "Scait", "Backend & AI Engineer")),
			"Scait", "Other", "Rotkreuz, CH"},
		{"copebit", "senior-software-engineer", "Senior Software Engineer – AI",
			`<a href="/jobs/">Jobs</a><div><h1>Senior Software Engineer</h1><p>AI – 80%-100%</p><div><a href="/jobs/senior-software-engineer/">Learn More</a></div></div>`,
			`<link rel="canonical" href="https://copebit.ch/jobs/senior-software-engineer/"><main><h1>Senior Software Engineer – AI</h1><p>Based in Zürich, working hybrid.</p><p>` + strings.Repeat(sampleDescription, 3) + `</p><a href="mailto:jobs@copebit.ch">Contact</a></main>`,
			"Based in Zürich", "Based in Paris", "Zürich, Switzerland"},
		{"cudos", "software-engineer", "Software Engineer",
			`<a class="teaser" href="/de/jobs/software-engineer/"><h3>Software Engineer</h3></a><footer><a href="/de/jobs/software-engineer/">Software Engineer</a></footer>`,
			`<link rel="canonical" href="https://cudos.ch/de/jobs/software-engineer/"><main><h1>Software Engineer</h1><div class="content-plugin text-plugin">` + strings.Repeat(sampleDescription, 3) + `</div><div class="content-plugin text-plugin"><h2>Jetzt bewerben</h2>Submit</div><a href="https://jobs.dualoo.com/link/81afb927-cd4b-4e9a-89e8-2057a764b9d6/apply?lang=DE">Bewerben für Zürich</a><a href="https://jobs.dualoo.com/link/ebc894b6-a174-4ed8-ae29-5eb06c08f025/apply?lang=DE">Bewerben für Chur</a><footer>Basel</footer></main>`,
			"jobs.dualoo.com", "other.invalid", "Zürich · Chur"},
		{"mesoneer", "engineering-lead", "Engineering Lead",
			`<a class="open_collection-item-link" href="/de/job/engineering-lead"><h3 fs-list-field="Jobs">Engineering Lead</h3><div class="text-size-regular">Ho Chi Minh City</div><div class="text-size-regular">Full-time</div></a>`,
			strings.NewReplacer("2025", "1999", "GB", "VN", "London", "Ho Chi Minh City", `"@type":"JobPosting"`, `"@type":"JobPosting","url":"/job/engineering-lead"`).Replace(jobDocument("https://www.mesoneer.io/de/job/engineering-lead", "mesoneer", "Engineering Lead")) +
				`<main><h1>Engineering Lead</h1><div class="job-body_list-item-v2">` + strings.Repeat(sampleDescription, 3) + `</div><div class="job-body_list-item-v2 w-condition-invisible">Submit</div></main>`,
			`"/job/engineering-lead"`, `"/job/different"`, "Ho Chi Minh City, VN"},
	} {
		t.Run(tc.slug, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := core.Board{Provider: "tech", Slug: tc.slug}
				board := BoardURL(b)
				link := strings.TrimSuffix(board, "/") + "/" + tc.handle
				if tc.slug == "adcubum" {
					link = strings.TrimSuffix(board, "/list") + "/detail/" + tc.handle
				}
				if tc.slug == "mesoneer" {
					link = "https://www.mesoneer.io/de/job/" + tc.handle
				}
				if tc.slug == "cygnvs" || tc.slug == "copebit" || tc.slug == "cudos" {
					link += "/"
				}
				pages := map[string]string{board: tc.index, link: tc.page}
				got := readPages(t, b, pages)
				if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.Location != tc.location || got.Ads[0].Job.Title != tc.title || strings.Contains(got.Ads[0].Job.Description, "Submit") {
					t.Fatal(got)
				}
				pages[link] = strings.Replace(tc.page, tc.invalid, tc.replace, 1)
				rejected := readPages(t, b, pages)
				if rejected.Complete || len(rejected.Ads) != 0 {
					t.Fatal(rejected)
				}
			})
		})
	}
}

func TestAlephRequiresPositionID(t *testing.T) {
	b := core.Board{Provider: "tech", Slug: "aleph-surgical"}
	card := `<details><summary><span class="underline">Software Engineer</span></summary><div>` + sampleDescription + sampleDescription + `</div><a href="/jobs/software-engineer/apply">Apply</a></details>`
	page := `<p>Join our team in San Francisco.</p>` + card + strings.Replace(card, "/jobs/software-engineer/apply", "mailto:jobs@example.com", 1)
	got := readPages(t, b, map[string]string{BoardURL(b): page})
	if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != "software-engineer" || got.Ads[0].Job.Location != "San Francisco" {
		t.Fatal(got)
	}
}

func TestDifferentIndustriesWithSameName(t *testing.T) {
	for _, tc := range []struct{ slug, owner, other string }{
		{"peloton", "onepeloton.com", "peloton.com"}, {"relativity", "relativityspace.com", "relativity.com"},
	} {
		b := core.Board{Provider: "greenhouse", Slug: tc.slug}
		for _, site := range []string{tc.owner, tc.other} {
			m := Member{Domain: site, Name: tc.slug}
			m.Attach([]core.Board{b})
			if (len(m.Boards) == 1) != (site == tc.owner) {
				t.Fatal(site, m)
			}
		}
	}
}

func TestBambooOfficeFallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "bamboohr", Slug: "solar"}
		board := BoardURL(b)
		location := `"location":{"city":"Katy","state":"Texas","addressCountry":"United States"}`
		pages := map[string]string{
			board + "/list":       `{"meta":{"totalCount":1},"result":[{"id":"415","jobOpeningName":"Engineer",` + location + `}]}`,
			board + "/415/detail": `{"result":{"jobOpening":{"jobOpeningName":"Engineer","jobOpeningShareUrl":"` + board + `/415","jobOpeningStatus":"Open","description":"` + sampleDescription + `","atsLocation":{"city":null},"datePosted":"1999-01-03",` + location + `}}}`,
		}
		got := readPages(t, b, pages)
		if len(got.Ads) != 1 || got.Ads[0].Job.Location != "Katy, Texas, United States" {
			t.Fatal(got)
		}
		pages[board+"/list"] = strings.Replace(pages[board+"/list"], "Katy", "Other", 1)
		if bad := readPages(t, b, pages); bad.Complete || len(bad.Ads) != 0 {
			t.Fatal(bad)
		}
	})
}

func TestChangingSmartInventoryOnlyAdds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := indexFixture(t, func(r *http.Request) (int, string) {
			switch r.URL.Query().Get("offset") {
			case "0":
				rows := make([]string, smartLimit)
				for i := range rows {
					rows[i] = fmt.Sprintf(`{"id":"R%d","name":"Quotation Engineer"}`, i)
				}
				return 200, `{"offset":0,"totalFound":101,"content":[` + strings.Join(rows, ",") + `]}`
			case "100":
				return 200, `{"offset":100,"totalFound":102,"content":[{"id":"R99","name":"Quotation Engineer"},{"id":"R100","name":"Process Engineer"}]}`
			default:
				t.Fatal(r.URL)
				return 500, ""
			}
		})
		got, err := c.Board(t.Context(), core.Board{Provider: "smartrecruiters", Slug: "solar"})
		if err != nil || len(got.Ads) != 101 || got.Complete || got.Page != nil || got.NextOffset != 0 || got.Warning == "" {
			t.Fatal(got, err)
		}
	})
}
