package find

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/trapped/jobs/internal/core"
)

func TestPlatsbankenAddressesOnly(t *testing.T) {
	const when = "2026-03-26T14:15:16"
	row := func(link string) string {
		return fmt.Sprintf(`{"publication_date":%q,"application_details":{"url":%q},"headline":"Never a listing"}`, when, link)
	}
	body := `{"hits":[` + strings.Join([]string{
		row("https://jobs.smartrecruiters.com/Workshop/post-id?ref=ads"),
		row("https://jobs.smartrecruiters.com/Workshop/another-id"),
		row("https://lab.teamtailor.com/jobs/123"),
		row("https://www.example.org/jobs.rss"), row("https://job-boards.greenhouse.io.example.org/other"),
		row("https://europa.eu/eures/portal/jv-se/jv-details/some-id"), row("https://127.0.0.1/"),
		`{"publication_date":"2026-03-26T14:15:16","application_details":null}`,
	}, ",") + `]}`
	client := New("")
	calls := 0
	client.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "jobsearch.api.jobtechdev.se" || r.URL.Path != "/search" || r.Method != "GET" || r.URL.Scheme != "https" || r.Header.Get("X-Fields") != "hits{publication_date,application_details{url}}" || r.Body != nil || r.URL.Query().Get("limit") != "100" || r.URL.Query().Get("sort") != "pubdate-desc" {
			t.Fatal(r)
		}
		if calls == 3 && (r.URL.Query().Get("published-before") != when || r.URL.Query().Get("offset") != "0") {
			t.Fatal("cursor ignored", r.URL)
		}
		if body == "redirect" {
			resp := mockPage(http.StatusFound, "")
			resp.Header.Set("Location", "https://jobs.lever.co/")
			return resp, nil
		}
		return mockPage(200, body), nil
	})
	got, err := client.Platsbanken(t.Context(), "", 0)
	if err != nil || got.Before != "" || !slices.Equal(got.Boards, []core.Board{{Provider: "smartrecruiters", Slug: "Workshop"}, {Provider: "teamtailor", Slug: "lab.teamtailor.com"}}) {
		t.Fatal(got, err)
	}
	item := row("https://jobs.lever.co/workshop/a")
	body = `{"hits":[` + strings.Repeat(item+",", 99) + item + `]}`
	got, err = client.Platsbanken(t.Context(), "", 0)
	if err != nil || got.Before != when || got.Offset != 0 || len(got.Boards) != 1 {
		t.Fatal(got, err)
	}
	got, err = client.Platsbanken(t.Context(), got.Before, got.Offset)
	if err != nil || got.Before != when || got.Offset != 100 {
		t.Fatal(got, err)
	}
	got, err = client.Platsbanken(t.Context(), when, 2000)
	if err != nil || got.Before != "2026-03-26T14:15:15" || got.Offset != 0 {
		t.Fatal(got, err)
	}
	for _, bad := range []string{"redirect", `{}`, `{"hits":null}`, `{"hits":[{}]}`, `{"hits":[{"publication_date":"2025-11-11T00:00:00"},` + item + `]}`, strings.Replace(body, "[", "["+item+",", 1)} {
		body = bad
		if got, err = client.Platsbanken(t.Context(), "", 0); err == nil || len(got.Boards) != 0 {
			t.Fatal(got, err)
		}
	}
	if calls != 10 {
		t.Fatal("unexpected redirect", calls)
	}
}
