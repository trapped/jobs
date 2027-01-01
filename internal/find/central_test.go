package find

import (
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/trapped/jobs/internal/core"
)

const samplePortalID = "Uk9MRS0xMjMgMzM"
const portalSample = `{
  "id":"Uk9MRS0xMjMgMzM","reference":"ROLE-123","connectionPointId":33,
  "source":"Member service","creationDate":1735689600000,"preferredLanguage":"en",
  "jvProfiles":{
    "en":{"title":"Quotation Engineer","employer":{"name":"Assembly Ltd"},
       "description":"<p>Build cost estimates for process equipment.</p><script>hidden</script>",
       "locations":[{"countryCode":"be","cityName":"Gent","region":"be1"},{"countryCode":"nl","cityName":"NL223","region":"nl223"}],
       "positionScheduleCodes":["fulltime"],"numberOfPosts":2,
       "lastApplicationDate":4070908800000,
       "offeredRemunerationPackage":{"salaries":[{"minimumSalary":90000,"maximumSalary":110000,"currencyCode":"EUR","payingIntervalCode":"year"}]},
       "personContacts":[{"name":"Private person"}],"applicationInstructions":[{"uri":"https://example.test/submit"}]},
    "de":{"title":"Different translation","numberOfPosts":1}
  }}`

func TestPortalDetails(t *testing.T) {
	today := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	j, gone, err := portalOffer([]byte(portalSample), samplePortalID, today)
	if err != nil || gone || j.Title != "Quotation Engineer" || j.Contract != "full-time" || j.Company != "Assembly Ltd" || j.Location != "Gent, Belgium" || j.Areas != "Netherlands" || j.Description != "Build cost estimates for process equipment." || j.Published != "2025-01-01" || j.Expires != "2099-01-01" || j.Pay.Low != 90000 || j.Pay.High != 110000 || j.URL != portalLink(samplePortalID) {
		t.Fatal(j, gone, err)
	}
	for old, replacement := range map[string]string{
		"ROLE-123": "ROLE-999", samplePortalID: "Uk9MRS0xMjUgMzM",
		"Assembly Ltd": "", "Quotation Engineer": "Future opportunities",
		"Build cost estimates for process equipment.": "", `"be"`: `"??"`,
		`"numberOfPosts":2`: `"numberOfPosts":0`, "1735689600000": "3999999999999",
		"4070908800000": "-42", `"source":"Member service"`: `"source":""`,
		`"preferredLanguage":"en"`: `"preferredLanguage":"fr"`,
	} {
		body := strings.Replace(portalSample, old, replacement, 1)
		if old == `"be"` {
			body = strings.Replace(body, `"nl"`, `"??"`, 1)
		}
		if _, closed, e := portalOffer([]byte(body), samplePortalID, today); e == nil || closed {
			t.Fatal("unverified", old)
		}
	}
	end := strings.Replace(portalSample, "4070908800000", "1767225600000", 1)
	for _, day := range []int{0, 1} {
		_, closed, e := portalOffer([]byte(end), samplePortalID, today.AddDate(0, 0, day))
		if e != nil || closed != (day == 1) {
			t.Fatal("deadline", day, e, closed)
		}
	}
	monthly := strings.Replace(portalSample, `"year"`, `"month"`, 1)
	j, _, err = portalOffer([]byte(monthly), samplePortalID, today)
	if err != nil || j.Pay.Low != 0 || !strings.Contains(j.Description, "EUR per month") {
		t.Fatal(j, err)
	}
}

func TestPortalEmploymentAndLanguages(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	body := strings.Replace(portalSample, `"numberOfPosts":2`, `"numberOfPosts":2,
		"workingLanguageCodes":["nl","nl","und","not-a-language"],
		"positionLanguages":[{"languageCode":"fr","requiredSkillLevel":"c1"},
			{"languageCode":"en","desiredSkillLevel":"B2"},
			{"languageCode":"de","desiredSkillLevel":"bad"}],
		"positionOfferingCode":"temporary","employmentPeriod":{"endDate":1767225600000}`, 1)
	j, gone, err := portalOffer([]byte(body), samplePortalID, now)
	want := "Working language · Dutch\nRequired · French C1\nPreferred · English B2\n\nEmployment · temporary\n\nBuild cost estimates for process equipment."
	if err != nil || gone || j.Contract != "full-time" || j.Description != want || j.Expires != "2099-01-01" {
		t.Fatal(j, gone, err)
	}
	_, gone, err = portalOffer([]byte(body), samplePortalID, now.AddDate(0, 0, 1))
	if err != nil || !gone {
		t.Fatal(gone, err)
	}
	anySchedule := strings.Replace(body, "fulltime", "any", 1)
	j, gone, err = portalOffer([]byte(anySchedule), samplePortalID, now)
	if err != nil || gone || j.Contract != "temporary" || strings.Contains(j.Description, "Employment ·") {
		t.Fatal(j, gone, err)
	}
}

func TestPortalSearchVerifiesEveryID(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Sub(time.Now()))
		c := New("")
		calls := 0
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.Host != "europa.eu" || r.URL.Scheme != "https" || r.Header.Get("Authorization") != "" {
				t.Fatal(r.URL)
			}
			if r.Method == "POST" && r.URL.String() == portalAPI+"jv-search/search" {
				data, e := io.ReadAll(r.Body)
				var q portalSearch
				if e != nil || json.Unmarshal(data, &q) != nil || q.Page != 2 || q.Size != 10 || q.Session == "" || q.Language != "en" || !slices.Equal(q.Keywords, []portalKeyword{{"quotation", "TITLE"}, {"engineer", "TITLE"}}) {
					t.Fatal(q, e)
				}
				return mockPage(200, `{"numberRecords":15,"jvs":[
      {"id":"Uk9MRS0xMjMgMzM","title":"Quotation Engineer • index only","description":"wrong","employer":{"name":"Do not store"}},
      {"id":"Uk9MRS0xMjMgMzM","title":"Quotation Engineer"},
      {"id":"Uk9MRS0xMjQgMzM","title":"Automation Engineer"},
      {"id":"../x","title":"Quotation Engineer"},
      {"id":"Uk9MRS0xMjUgMzM","title":"Quotation Engineer"}
     ]}`), nil
			}
			if r.Method != "GET" || r.Body != nil || r.URL.Query().Get("requestLang") != "en" {
				t.Fatal(r)
			}
			switch r.URL.Path {
			case "/eures/api/jv-searchengine/public/jv/id/" + samplePortalID:
				return mockPage(200, portalSample), nil
			case "/eures/api/jv-searchengine/public/jv/id/Uk9MRS0xMjUgMzM":
				return mockPage(200, portalSample), nil // mismatched ID
			case "/eures/api/jv-searchengine/public/jv/id/Uk9MRS0xNDQgMzM":
				return mockPage(410, ""), nil
			}
			t.Fatal("unexpected URL", r.URL)
			return nil, ErrURL
		})
		b := core.Board{Provider: "eures", Slug: "portal"}
		q := PortalQuery{"title", "Quotation Engineer", 2, []string{"Uk9MRS0xNDQgMzM"}}
		batch, err := c.BoardFrom(t.Context(), b, Cursor{Portal: &q})
		if err != nil || batch.Complete || batch.Portal == nil || batch.Portal.NextPage != 1 || batch.Portal.Total != 15 || calls != 4 || len(batch.Ads) != 1 || !slices.Equal(batch.Portal.Gone, q.Recheck) {
			t.Fatal(calls, batch, err)
		}
		a := batch.Ads[0]
		if a.Native != samplePortalID || a.Source != PortalSource || a.Quality != 3 || a.Job.Title != "Quotation Engineer" || a.Job.Company != "Assembly Ltd" {
			t.Fatal(a)
		}
		j, ok, e := c.Preview(t.Context(), strings.Replace(a.Job.URL, "lang=en", "lang=fr&foo=abc", 1))
		if e != nil || !ok || j.URL != a.Job.URL || j.Title != a.Job.Title || calls != 5 {
			t.Fatal(j, e)
		}
		if board, hit := fromURL(j.URL); !hit || board != b || BoardURL(b) != portalHome {
			t.Fatal(board, hit)
		}
	})
}

func TestPortalFiltersAndErrors(t *testing.T) {
	for _, item := range []struct {
		term, field, actual string
		want                bool
	}{
		{"Lonza", "employer", "Lona", false},
		{"Lonza", "employer", "Lonza AG", true},
		{"Johnson & Johnson", "employer", "Johansson Consulting", false},
		{"Johnson & Johnson", "employer", "Johnson & Johnson MedTech", true},
		{"Chemical Engineer", "title", "Engineer, chemical process", true},
		{"Chemical Engineer", "title", "Biochemical Engineer", false},
		{"Ingénieur procédés", "title", "Ingenieur des Procedes", true},
		{"C++", "title", "C# Developer", false},
	} {
		q := PortalQuery{Term: item.term, Field: item.field}
		if !ValidPortalTerm(item.field, item.term) || q.matches(item.actual, item.actual) != item.want {
			t.Fatal(item)
		}
	}
	for _, term := range []string{"", "+++", "email@example.invalid", "https://example.invalid", "abc\nx", "one two three four five six seven eight nine", strings.Repeat("x", 71)} {
		if ValidPortalTerm("title", term) {
			t.Fatal(term)
		}
	}
	for _, link := range []string{portalHome, "https://europa.eu" + portalPath + "../home", "https://europa.eu" + portalPath + "abc%2F123", portalLink("x"), "https://europa.eu/eures/api/jv-searchengine/public/jv/id/" + samplePortalID} {
		if _, e := Clean(link); e == nil {
			t.Fatal(link)
		}
	}
	c := New("")
	for _, code := range []int{200, 302, 429} {
		calls := 0
		c.Public.Transport = transport(func(_ *http.Request) (*http.Response, error) {
			calls++
			r := mockPage(code, `{"numberRecords":99,"jvs":[]}`)
			r.Header.Set("Location", "https://example.com/other")
			return r, nil
		})
		b, e := c.Board(t.Context(), core.Board{Provider: "eures", Slug: "portal"})
		if e == nil || calls != 1 || b.Portal != nil {
			t.Fatal(code, calls, b)
		}
		b.Failed(e)
		if b.RetryAfter.IsZero() != (code != 429) {
			t.Fatal(b)
		}
	}
}

func TestPortalTemporaryError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Sub(time.Now()))
		const busy = `{"errorType":"RESOURCE_UNAVAILABLE"}`
		now := time.Now()
		var bodies []string
		c := New("")
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			if r.Method == "POST" {
				payload, e := io.ReadAll(r.Body)
				if e != nil {
					t.Error(e)
				}
				bodies = append(bodies, string(payload))
				if len(bodies) == 1 {
					return mockPage(400, busy), nil
				}
				return mockPage(200, `{"numberRecords":11,"jvs":[
					{"id":"Uk9MRS0xMjMgMzM","title":"Quotation Engineer"},
					{"id":"Uk9MRS0xMjQgMzM","title":"Quotation Engineer"}]}`), nil
			}
			if strings.HasSuffix(r.URL.Path, "/"+samplePortalID) {
				return mockPage(200, portalSample), nil
			}
			return mockPage(400, busy), nil
		})
		b, err := c.portal(t.Context(), PortalQuery{Field: "title", Term: "Quotation Engineer", Page: 1})
		if len(bodies) != 2 || bodies[0] != bodies[1] || time.Since(now) != 12*time.Second || !errors.Is(err, ErrPortalBusy) {
			t.Fatal("retry count, payload or pace", len(bodies), time.Since(now), err)
		}
		if len(b.Ads) != 1 || b.Ads[0].Native != samplePortalID || b.Complete || b.Portal != nil {
			t.Fatal("discarded offer or advanced interrupted page", b)
		}
		b.Failed(err)
		if !strings.HasPrefix(b.Warning, "EURES temporarily unavailable") || !b.RetryAfter.IsZero() {
			t.Fatal(b)
		}
		for _, test := range []struct {
			code        int
			body, retry string
			wait        time.Duration
		}{
			{400, `{"errorType":"INVALID_REQUEST"}`, "", 0},
			{400, busy, "7200", 2 * time.Hour}, {429, busy, "", time.Hour}, {503, busy, "7200", 2 * time.Hour}, {403, busy, "", 0},
		} {
			calls := 0
			c.Public.Transport = transport(func(_ *http.Request) (*http.Response, error) {
				calls++
				r := mockPage(test.code, test.body)
				if test.retry != "" {
					r.Header.Set("Retry-After", test.retry)
				}
				return r, nil
			})
			b, e := c.portal(t.Context(), PortalQuery{Field: "latest", Page: 1})
			b.Failed(e)
			if e == nil || calls != 1 || errors.Is(e, ErrPortalBusy) || test.wait > 0 && time.Until(b.RetryAfter) != test.wait || test.wait == 0 && !b.RetryAfter.IsZero() {
				t.Fatal(test, calls, b, e)
			}
		}
	})
}
