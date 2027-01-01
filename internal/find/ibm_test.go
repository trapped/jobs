package find

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/trapped/jobs/internal/core"
)

func TestIBMOfficialBoard(t *testing.T) {
	t.Parallel()
	b := core.Board{Provider: "tech", Slug: "ibm"}
	for _, link := range []string{ibmRole + "124567", ibmPublic + "124567&source=search"} {
		got, ok := discoveredBoard(link)
		if !ok || got != b || Identity(link) != Identity(ibmPublic+"124567") {
			t.Fatal(got, ok, link)
		}
	}
	for _, bad := range []string{ibmRole + "124567&jobId=1", ibmRole + "abc", "https://careers.ibm.com/en_US/careers/JobAlerts?jobId=124567", "https://example.org/careers/JobDetail?jobId=124567"} {
		if got, ok := discoveredBoard(bad); ok {
			t.Fatal(bad, got)
		}
	}
	const row = `{"_source":{"url":"https://careers.ibm.com/careers/JobDetail?jobId=124567","title":"Chemical Engineer","entitled":"","description":"Work with the team to improve production processes...","field_keyword_17":"Hybrid","field_keyword_19":"Dublin, IE","field_keyword_08":"Engineering","field_keyword_18":"Professional"}}`
	page := func(rows ...string) string {
		return fmt.Sprintf(`{"_shards":{"failed":0,"total":12,"successful":12},"timed_out":false,"hits":{"total":{"value":%d,"relation":"eq"},"hits":[%s]}}`, len(rows), strings.Join(rows, ","))
	}
	inspect := func(body string) (Batch, error) {
		c := New("")
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			var req struct {
				App    string   `json:"appId"`
				Scopes []string `json:"scopes"`
				Size   int      `json:"size"`
				Start  int      `json:"from"`
			}
			if r.Method != "POST" || r.URL.String() != ibmSearch || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Content-Type") != "application/json" || json.UnmarshalRead(r.Body, &req) != nil || req.App != "careers" || !slices.Equal(req.Scopes, []string{"careers2"}) || req.Size != 30 || req.Start != 0 {
				t.Fatal(req)
			}
			return mockPage(200, body), nil
		})
		return c.Board(t.Context(), b)
	}
	out, e := inspect(page(row))
	if e != nil || len(out.Ads) != 1 || !out.Complete {
		t.Fatal(out, e)
	}
	a := out.Ads[0]
	if a.Source != "tech:ibm" || a.Native != "124567" || a.Job.Company != "IBM" || a.Job.URL != ibmPublic+"124567" || a.Job.Work != "hybrid" || a.Job.Location != "Dublin, IE" || !strings.Contains(a.Job.Description, "Engineering · Professional") {
		t.Fatal(a)
	}
	for _, bad := range []string{row, strings.Replace(row, "careers.ibm.com", "other.org", 1), strings.Replace(row, "124567", "124567&other=1", 1), strings.Replace(row, `"entitled":""`, `"entitled":"staff"`, 1), strings.Replace(row, "jobId=", "profile=", 1)} {
		mixed, e := inspect(page(row, bad))
		if e != nil || len(mixed.Ads) != 1 || mixed.Complete || !mixed.Page.Partial {
			t.Fatal(mixed, e)
		}
	}
	for _, f := range [][2]string{{"false", "true"}, {`"eq"`, `"gte"`}, {`"failed":0`, `"failed":1`}, {`"successful":12`, `"successful":10`}} {
		if out, e := inspect(strings.Replace(page(row), f[0], f[1], 1)); e == nil || len(out.Ads) != 0 || out.Complete {
			t.Fatal(out, e)
		}
	}
}

// A timeout while advancing must leave the first unread row pending.
// A short, malformed page cannot shift all later page boundaries.
func TestIBMContinuation(t *testing.T) {
	t.Parallel()
	c := New("")
	calls := 0
	c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
		var req struct {
			Offset int                 `json:"from"`
			Sort   []map[string]string `json:"sort"`
		}
		if json.UnmarshalRead(r.Body, &req) != nil || len(req.Sort) != 2 || req.Sort[0]["dcdate"] != "desc" || req.Offset != (calls+1)*ibmPageSize {
			t.Fatal(req)
		}
		calls++
		if calls == 2 {
			return mockPage(503, ""), nil
		}
		var rows []string
		for i := range ibmPageSize {
			rows = append(rows, fmt.Sprintf(`{"_source":{"url":"%s%d","title":"Platform Engineer","description":"%s","field_keyword_19":"Madrid, ES","entitled":""}}`, ibmRole, 100000+i, sampleDescription))
		}
		return mockPage(200, `{"_shards":{"failed":0,"total":12,"successful":12},"timed_out":false,"hits":{"total":{"value":900,"relation":"eq"},"hits":[`+strings.Join(rows, ",")+`]}}`), nil
	})
	b := core.Board{Provider: "tech", Slug: "ibm"}
	batch, err := c.BoardFrom(t.Context(), b, Cursor{Offset: ibmPageSize})
	if err == nil || batch.Complete || len(batch.Ads) != ibmPageSize || batch.NextOffset != ibmPageSize*2 || batch.Page.RowOffset != ibmPageSize || batch.Page.Total != 900 {
		t.Fatal(err, batch)
	}
	if _, err = c.BoardFrom(t.Context(), b, Cursor{Offset: ibmPageSize + 1}); err == nil || calls != 2 {
		t.Fatal(err, calls)
	}
}
