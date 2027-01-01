package find

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/trapped/jobs/internal/core"
)

const jobDaysFixtureURL = "https://europeanjobdays.eu/en/job/chemical-%E2%80%93-ingenj%C3%B6r"

const jobDaysItem = `<div class="teaser-item" data-history-node-id="123">
  <span class="field__value">01/02/2025</span>
  <div class="heading"><a href="` + jobDaysFixtureURL + `">A misleading teaser</a></div>
 </div>`

const jobDaysFixture = `<link rel="canonical" href="` + jobDaysFixtureURL + `">
<article id="node-123" class="node type-job">
<div class="node-header">
 <h1>Quotation Engineer</h1>
 <div><div class="field__label">Offered by:</div><div class="field__value"><a href="/en/company/works">Example Works</a></div></div>
 <div><div class="infobox__label">Workplace:</div><div class="infobox__value">Italy, Torino</div></div>
 <div><div class="infobox__label">Number of positions:</div><div class="infobox__value">2</div></div>
</div>
<div class="node-main" id="job-offer-description">
 <div class="node-main__content"><div class="heading">Job offer description</div><div class="body">
   <p>Design equipment. <a href="https://elsewhere.test/submit">Company information</a></p></div></div>
 <div><div class="field__label">Date of expiry:</div><div class="field__value"><time datetime="2099-12-31T12:00:00Z">31 December</time></div></div>
 <div><div class="field__label">Work schedule:</div><div class="field__value">Full-time</div></div>
 <div><div class="field__label">Work location:</div><div class="field__value">Hybrid</div></div>
 <div><div class="field__label">Salary range (Monthly):</div><div class="field__value">50000 - 55000 EUR (Gross pay)</div></div>
</div>
<div><div class="field__label">Offered by:</div><div class="field__value">Other job</div></div>
</article>`

func jobDaysList(from, to, total int, items string) string {
	return fmt.Sprintf(`<div class="listing__bar"><div class="heading">Browse %d to %d of %d results</div></div><div class="listing__main">%s</div>`, from, to, total, items)
}

func TestEuropeanJobDays(t *testing.T) {
	b, ok := fromURL(jobDaysFixtureURL)
	if !ok || b.Provider != "eures" || BoardURL(b) != jobDaysURL || ValidBoard(core.Board{Provider: "eures", Slug: "example.org"}) {
		t.Fatal(b)
	}
	for _, s := range []string{"https://europa.eu/eures/en/job/x", "https://europeanjobdays.eu.evil.example/en/job/1", jobDaysURL, jobDaysFixtureURL + "/apply", jobDaysFixtureURL + "?token=x", jobDaysFixtureURL + "%2fother", "/en/job/..", "/en/job/%2e%2e"} {
		if jobDaysLink(s) != "" {
			t.Error(s)
		}
	}
	c := New("")
	calls := 0
	c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.Body != nil || r.Header.Get("Authorization") != "" {
			t.Fatal(r.Method)
		}
		switch r.URL.String() {
		case jobDaysURL + "?page=1":
			old := strings.NewReplacer("123", "456", jobDaysFixtureURL, jobDaysFixtureURL+"-2").Replace(jobDaysItem)
			return mockPage(200, jobDaysList(16, 17, 17, jobDaysItem+old)), nil
		case jobDaysFixtureURL:
			return mockPage(200, jobDaysFixture), nil
		case jobDaysFixtureURL + "-2":
			return mockPage(200, strings.NewReplacer("123", "456", jobDaysFixtureURL, jobDaysFixtureURL+"-2", "2099-12-31", "2025-02-02").Replace(jobDaysFixture)), nil
		default:
			t.Fatalf("unexpected request %s", r.URL)
			return nil, ErrURL
		}
	})
	batch, err := c.BoardFrom(t.Context(), b, Cursor{Offset: 1})
	if err != nil || calls != 3 || batch.Complete || batch.Page == nil || batch.Page.Total != 17 || batch.Page.Partial || len(batch.Page.IDs) != 2 || len(batch.Ads) != 1 {
		t.Fatal(err, calls, batch)
	}
	ad := batch.Ads[0]
	j := ad.Job
	if ad.Source != "eures:job-days" || ad.Native != "123" || ad.Quality != 3 || j.Title != "Quotation Engineer" || j.Company != "Example Works" || j.Location != "Italy, Torino" || j.Work != "hybrid" || j.Contract != "full-time" || j.Published != "2025-02-01" || j.Expires != "2099-12-31" || j.Pay.Low != 0 || !strings.Contains(j.Description, "Salary range (Monthly)") || strings.Contains(j.Description, "Other job") {
		t.Fatal(ad)
	}
}

func TestJobDaysInvalidEvidence(t *testing.T) {
	ref := euresRef{"123", jobDaysFixtureURL, "2025-02-01"}
	for _, s := range []string{"<html>Empty</html>", jobDaysFixture + jobDaysFixture,
		strings.ReplaceAll(jobDaysFixture, "node-123", "node-222"), strings.ReplaceAll(jobDaysFixture, "2099-12-31", "not-a-date"),
		strings.ReplaceAll(jobDaysFixture, "Offered by:", "Related employer:"), strings.ReplaceAll(jobDaysFixture, jobDaysFixtureURL, jobDaysFixtureURL+"-other"),
		strings.ReplaceAll(jobDaysFixture, ">2</div>", ">0</div>"), strings.ReplaceAll(jobDaysFixture, "job-offer-description", "other-jobs")} {
		if _, err := jobDaysOffer([]byte(s), ref); err == nil {
			t.Error("accepted a job without independent detail evidence")
		}
	}
	for _, s := range []string{jobDaysList(16, 16, 16, jobDaysItem), jobDaysList(1, 2, 2, jobDaysItem)} {
		if _, _, err := jobDaysIndex([]byte(s), 0); err == nil {
			t.Error("invalid page")
		}
	}
	c := New("")
	calls := 0
	c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return mockPage(200, jobDaysList(1, 1, 1, jobDaysItem)), nil
		}
		resp := mockPage(http.StatusTooManyRequests, "")
		resp.Header.Set("Retry-After", "7200")
		return resp, nil
	})
	b, err := c.Board(t.Context(), core.Board{Provider: "eures", Slug: "job-days"})
	if err == nil || b.Complete || b.Page != nil || calls != 2 {
		t.Fatal(b, err)
	}
	b.Failed(err)
	if time.Until(b.RetryAfter) < 119*time.Minute {
		t.Fatal("dropped provider pause", b)
	}
}

func TestJobDaysSkipsBadLinksAndRestartsShrinkingIndex(t *testing.T) {
	board := core.Board{Provider: "eures", Slug: "job-days"}
	c := New("")
	calls := 0
	c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() == jobDaysURL {
			bad := strings.Replace(jobDaysItem, jobDaysFixtureURL, "https://outside.test/", 1)
			return mockPage(200, jobDaysList(1, 2, 2, bad+strings.Replace(jobDaysItem, "123", "0", 1))), nil
		}
		if r.URL.String() == jobDaysURL+"?page=4" {
			return mockPage(404, ""), nil
		}
		t.Fatal("untrusted detail link", r.URL)
		return nil, ErrURL
	})
	for _, offset := range []int{0, 4} {
		page, e := c.BoardFrom(t.Context(), board, Cursor{Offset: offset})
		if e != nil || len(page.Ads) > 0 || page.Page == nil || !page.Page.Partial || page.Complete || page.NextOffset != 0 {
			t.Fatal(page, e)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}

func TestEuresMovedOfferDoesNotBlockOtherRows(t *testing.T) {
	c := New("")
	calls := 0
	c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		switch r.URL.String() {
		case jobDaysURL:
			moved := strings.NewReplacer("123", "987", jobDaysFixtureURL, jobDaysFixtureURL+"-moved").Replace(jobDaysItem)
			return mockPage(200, jobDaysList(1, 2, 2, moved+jobDaysItem)), nil
		case jobDaysFixtureURL + "-moved":
			resp := mockPage(http.StatusFound, "")
			resp.Header.Set("Location", "https://other.example/job/unsupported")
			return resp, nil
		case jobDaysFixtureURL:
			return mockPage(200, jobDaysFixture), nil
		}
		t.Fatalf("unexpected request %s", r.URL)
		return nil, ErrURL
	})
	got, e := c.Board(t.Context(), core.Board{Provider: "eures", Slug: "job-days"})
	if e != nil || calls != 3 || got.Page == nil || !got.Page.Partial || got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != "123" {
		t.Fatal(e, calls, got)
	}
}
