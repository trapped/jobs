package find

import (
	"github.com/trapped/jobs/internal/core"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
)

const jobviteMain = "https://jobs.jobvite.com/factory/jobs"
const jobviteHeader = `<title>Factory Careers</title><title>Join us | Factory Careers</title><article class="jv-page-body"><form method="get" class="jv-search-form" action="/factory/search"></form>`
const jobviteCard = `<li class="row"><a href="/factory/job/o31"><div class="jv-job-list-name">Proposal Engineer</div>
 <div class="jv-job-list-location">Lyon, France</div><div class="jv-job-list-location">Engineering</div><div class="jv-job-list-location">Full-Time</div></a></li>`
const jobviteList = `<div class="jv-job-list"><ul>` + jobviteCard + `</ul></div>`
const jobviteEmpty = `<p class="jv-text-center">There are currently no open jobs.</p>`

func TestJobviteLists(t *testing.T) {
	b := core.Board{Provider: "jobvite", Slug: "factory"}
	for _, route := range []string{"", "viewall", "positions", "all", "alljobs", "careers"} {
		t.Run(route, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				pages := map[string]string{jobviteMain: jobviteHeader + jobviteList}
				if route != "" {
					pages[jobviteMain] = jobviteHeader + `<div class="featured-job"><a href="/factory/job/o900">Featured job</a></div>
    <a href="/factory/jobs/all?c=Engineering">One department</a>
    <a href="/factory/jobs/` + route + `">View all jobs</a><a href="/factory/jobs/` + route + `">Careers</a>`
					pages[jobviteMain+"/"+route] = jobviteHeader + jobviteList
				}
				batch := readPages(t, b, pages)
				if len(batch.Ads) != 1 || !batch.Complete {
					t.Fatal(batch)
				}
				ad := batch.Ads[0]
				j := ad.Job
				if ad.Native != "o31" || j.Company != "Factory" || j.Title != "Proposal Engineer" || j.Location != "Lyon, France" || j.Contract != "full-time" || j.URL != "https://jobs.jobvite.com/factory/job/o31" || j.Published != "" || ad.Quality != 3 {
					t.Fatal(ad)
				}
			})
		})
	}
	for _, content := range []string{
		`<ul class="jv-job-list"><li class="jv-job-list-item"><a href="/careers/factory/job/o31"><div class="jv-job-list-item-name">Proposal Engineer</div><div class="jv-job-list-item-location">Lyon, France</div></a></li></ul>`,
		`<div class="jv-job-list"><div class="tbody"><div class="tr"><div class="jv-job-list-name"><a href="/factory/job/o31">Proposal Engineer</a></div><div class="jv-job-list-location">Lyon, France</div></div></div></div>`,
		`<table class="jv-job-list"><tbody><div class="jv-job-item"><div class="jv-job-list-name"><a href="/factory/job/o31">Proposal Engineer</a></div><div class="jv-job-list-location">Lyon, France</div></div></tbody></table>`,
	} {
		got := readPages(t, b, map[string]string{jobviteMain: jobviteHeader + content})
		if !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.Location != "Lyon, France" || got.Ads[0].Job.Title != "Proposal Engineer" {
			t.Fatal(got)
		}
	}
}

func TestJobviteEvidence(t *testing.T) {
	b := core.Board{Provider: "jobvite", Slug: "factory"}
	empty := readPages(t, b, map[string]string{jobviteMain: jobviteHeader + jobviteEmpty})
	if len(empty.Ads) != 0 || !empty.Complete {
		t.Fatal(empty)
	}
	for _, tail := range []string{
		jobviteEmpty, `<a rel="next">Next</a>`, jobviteList,
		`<div class="jv-job-list"><ul><li><a href="/factory/job/o31"><div class="jv-job-list-name">Mismatched title</div></a></li></ul></div>`,
		`<div class="jv-job-list"><ul><li><a href="/factory/job/o32">Wrong</a><div class="jv-job-list-name">Different</div></li></ul></div>`,
		`<div class="jv-job-list"><ul><li class="row"><span>Error</span></li></ul></div>`,
		strings.Replace(jobviteList, "factory/job/o31", "other/job/o32", 1),
		strings.Replace(jobviteList, "factory/job/o31", "careers//factory/job/o32", 1),
		strings.Replace(jobviteList, "factory/job/o31", "factory/job/o32/apply", 1),
		strings.Replace(jobviteList, `/factory/job/o31`, `https://jobs.jobvite.com.evil.example/factory/job/o33`, 1),
		strings.Replace(jobviteList, `</li>`, `<a href="/factory/job/o32">Other</a></li>`, 1),
	} {
		batch := readPages(t, b, map[string]string{jobviteMain: jobviteHeader + jobviteList + tail})
		if batch.Complete || len(batch.Ads) != 1 {
			t.Error(tail, batch)
		}
	}
	for _, page := range []string{
		jobviteEmpty, jobviteHeader,
		jobviteHeader + jobviteEmpty + `<a rel="next">Next</a>`,
		jobviteHeader + jobviteEmpty + `<form class="jv-search-form" method="get" action="/other/search"></form>`,
		jobviteHeader + jobviteEmpty + `<div class="jv-pagination-text">1-50 of 100</div>`,
		jobviteHeader + jobviteEmpty + jobviteEmpty,
		jobviteHeader + `<div class="jv-job-list"><ul><li><a href="/factory/job/o31">Not the title</a><div class="jv-job-list-name">Proposal Engineer</div></li></ul></div>`,
		jobviteHeader + `<div class="jv-job-list"></div><div class="jv-job-item"><div class="jv-job-list-name"><a href="/factory/job/o32">Featured</a></div></div>`,
		jobviteHeader + jobviteEmpty + `<a href="/factory/job/o7">Featured</a>`,
		strings.Replace(jobviteHeader, "/factory/search", "/other/search", 1) + jobviteEmpty,
		jobviteHeader + `<div class="featured"><a href="/factory/job/o1">Featured</a></div><a href="https://other.example/factory/jobs/all">View all</a>`,
		`<a href="/wrong/jobs/positions">Careers</a><a href="/factory/jobs/all?l=Paris">Paris</a>`,
		`<a href="/factory/jobs/all">One</a><a href="/factory/jobs/alljobs">Two</a>`,
		jobviteHeader + strings.Replace(jobviteList, "o31", "o31?tracking=paid", 1),
	} {
		client := indexFixture(t, func(r *http.Request) (int, string) {
			if r.URL.String() != jobviteMain {
				t.Fatalf("followed untrusted path %s", r.URL)
			}
			return 200, page
		})
		if batch, err := client.Board(t.Context(), b); err == nil {
			t.Error(page, batch)
		}
	}
}

func TestJobviteUnfilteredPages(t *testing.T) {
	b := core.Board{Provider: "jobvite", Slug: "factory"}
	const search = "https://jobs.jobvite.com/factory/search"
	const preview = jobviteHeader + `<div class="jv-featured-job"><a href="/factory/job/o31">Featured</a></div>`
	const limited = jobviteHeader + jobviteList + `<table class="jv-job-list"><tr><td><a href="/factory/search?c=Engineering&amp;p=0">Show More</a></td></tr></table>`
	const first = jobviteHeader + jobviteList + `<div class="jv-pagination"><div class="jv-pagination-text">1-1 of 2</div>
 <a href="//jobs.jobvite.com/factory/search/?p=1" class="jv-pagination-next">Next</a></div>`
	last := strings.Replace(jobviteHeader+jobviteList, "o31", "o32", 1) + `<div class="jv-pagination"><div class="jv-pagination-text">2-2 of 2</div></div>`
	for _, index := range []string{preview, limited} {
		synctest.Test(t, func(t *testing.T) {
			batch := readPages(t, b, map[string]string{jobviteMain: index, search: first, search + "/?p=1": last})
			if !batch.Complete || len(batch.Ads) != 2 || batch.Ads[0].Native != "o31" || batch.Ads[1].Native != "o32" {
				t.Error(batch)
			}
		})
	}
	for _, bad := range []string{
		strings.Replace(last, "2-2", "1-1", 1), strings.Replace(last, "of 2", "of 3", 1),
		strings.Replace(last, "o32", "o31", 1), strings.Replace(last, "factory/job", "other/job", 1),
		strings.Replace(last, "2-2 of 2", "-", 1),
	} {
		synctest.Test(t, func(t *testing.T) {
			client := indexFixture(t, func(r *http.Request) (int, string) {
				return 200, map[string]string{jobviteMain: preview, search: first, search + "/?p=1": bad}[r.URL.String()]
			})
			if got, err := client.Board(t.Context(), b); err == nil && got.Complete {
				t.Error(bad, got)
			}
		})
	}
	for _, broken := range []string{
		strings.Replace(first, "/factory/search/?p=1", "/other/search/?p=1", 1), strings.Replace(first, "?p=1", "?p=2", 1),
		strings.Replace(first, "jobs.jobvite.com/", "jobs.jobvite.com.evil.example/", 1),
	} {
		synctest.Test(t, func(t *testing.T) {
			got := readPages(t, b, map[string]string{jobviteMain: preview, search: broken})
			if got.Complete || len(got.Ads) != 1 {
				t.Error(got)
			}
		})
	}
	synctest.Test(t, func(t *testing.T) {
		// If a valid row disappears between reads, hold the old inventory.
		got := readPages(t, b, map[string]string{jobviteMain: limited, search: strings.Replace(jobviteHeader+jobviteList, "o31", "o55", 1)})
		if got.Complete {
			t.Error(got)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		const route = `<a href="/factory/jobs/viewall">Open positions</a>`
		got := readPages(t, b, map[string]string{jobviteMain: jobviteHeader + route, jobviteMain + "/viewall": jobviteHeader + route + jobviteEmpty})
		if !got.Complete || len(got.Ads) != 0 {
			t.Error(got)
		}
	})
}
