package find

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/trapped/jobs/internal/core"
)

func TestDirectory(t *testing.T) {
	field, ok := reflect.TypeFor[core.Board]().FieldByName("Provider")
	if !ok || field.Tag.Get("enum") == "" {
		t.Fatal("missing board provider contract")
	}
	providers := strings.Split(field.Tag.Get("enum"), ",")
	seen := map[core.Board]bool{}
	for _, d := range registry.entries {
		b := d.employer.Board
		if !ValidBoard(b) || seen[b] || d.employer.Name == "" {
			t.Fatal(b)
		}
		seen[b] = true
		if !slices.Contains(providers, b.Provider) {
			t.Fatal("unknown platform", b.Provider)
		}
	}
	for input, want := range map[string]core.Board{
		"https://jobs.jobvite.com/acme/job/123":   {Provider: "jobvite", Slug: "acme"},
		"https://apply.workable.com/studio/":      {Provider: "workable", Slug: "studio"},
		"https://jobs.eu.lever.co/Museum/123":     {Provider: "lever-eu", Slug: "Museum"},
		"https://careers.smartrecruiters.com/Art": {Provider: "smartrecruiters", Slug: "Art"},
	} {
		r, e := Suggest(t.Context(), DirectoryQuery{Term: input})
		if e != nil || len(r.Employers) == 0 || r.Employers[0].Board != want {
			t.Fatal(input, r, e)
		}
	}
	for _, raw := range []string{"https://example.net/figma", "https://jobs.lever.co@wrong.org/foo", "https://jobs.ashbyhq.com/foo%2fother", "https://apply.workable.com/j/1234"} {
		if b, ok := fromURL(raw); ok {
			t.Fatal(b)
		}
	}
}
func TestWorkable(t *testing.T) {
	raw := `{"name":"School","jobs":[{"title":"Teacher","shortcode":"ABC","locations":[{"city":"Rome","country":"Italy"},{"city":"Private","hidden":true}],"description":"<p>Teach</p>","employment_type":"Part-time","telecommuting":true}]}`
	b, e := decodeBoard([]byte(raw), core.Board{Provider: "workable", Slug: "school"})
	if e != nil || !b.Complete || len(b.Ads) != 1 {
		t.Fatal(e, b)
	}
	j := b.Ads[0].Job
	if j.Contract != "part-time" || j.Work != "remote" || j.Location != "Rome, Italy" || j.Description != "Teach" || Identity(j.URL) != Identity("https://apply.workable.com/j/ABC") {
		t.Fatal(j)
	}
}
func TestSmartPagination(t *testing.T) {
	for _, test := range []struct {
		second   string
		complete bool
		count    int
	}{
		{`{"offset":1,"totalFound":2,"content":[{"id":"2","name":"Builder"}]}`, true, 2},
		{`{"offset":1,"totalFound":2,"content":[{"id":"2","name":"Builder","active":false}]}`, false, 1},
		{`{"offset":1,"totalFound":2,"content":[{"id":"2","name":"Builder","visibility":"PRIVATE"}]}`, false, 1},
		{`{"offset":1,"totalFound":2,"content":[{"id":"2","name":"Builder","company":{"identifier":"other"}}]}`, false, 1},
		{`{"offset":1,"totalFound":2,"content":[{"id":"1","name":"Builder"}]}`, false, 1},
		{`{"offset":1,"totalFound":3,"content":[{"id":"2","name":"Builder"}]}`, false, 1},
		{`{}`, false, 1},
	} {
		c := New("")
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "GET" || r.URL.Host != "api.smartrecruiters.com" {
				t.Fatal("unexpected board request")
			}
			body := `{"offset":0,"totalFound":2,"content":[{"id":"1","name":"Architect","location":{"hybrid":true},"typeOfEmployment":{"label":"Full-time"}}]}`
			if r.URL.Query().Get("offset") == "1" {
				body = test.second
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		b, e := c.Board(t.Context(), core.Board{Provider: "smartrecruiters", Slug: "test"})
		if e != nil || b.Complete != test.complete || len(b.Ads) != test.count || b.Ads[0].Job.Work != "hybrid" || b.Ads[0].Job.Contract != "full-time" {
			t.Fatal(e, b)
		}
		if Identity(b.Ads[0].Job.URL) != Identity("https://jobs.smartrecruiters.com/test/1-architect") {
			t.Fatal("slug changed identity")
		}
	}
}

func TestPublicBoards(t *testing.T) {
	if os.Getenv("JOBS_PROBE") != "synthetic" {
		t.Skip("opt-in public index checks")
	}
	c := New("")
	for _, b := range []core.Board{{Provider: "workable", Slug: "raspberrypi"}, {Provider: "smartrecruiters", Slug: "wise"}, {Provider: "ashby", Slug: "notion"}, {Provider: "greenhouse", Slug: "figma"}, {Provider: "lever", Slug: "blablacar"}} {
		t.Run(b.Provider, func(t *testing.T) {
			result, e := c.Board(t.Context(), b)
			if e != nil || len(result.Ads) == 0 {
				t.Fatal("reading public board", e)
			}
			t.Log(fmt.Sprintf("%d ads, complete=%t", len(result.Ads), result.Complete))
		})
	}
}

func TestBoardPay(t *testing.T) {
	for _, tc := range []struct {
		provider, data string
		low, high      int
		period         string
	}{
		{"greenhouse", `{"pay_input_ranges":[{"title":"Annual base pay","min_cents":8200000,"max_cents":9950000,"currency_type":"USD"}]}`, 82000, 99500, "year"},
		{"greenhouse", `{"pay_input_ranges":[{"title":"Hourly rate","min_cents":4200,"max_cents":5600,"currency_type":"USD"}]}`, 42, 56, "hour"},
		{"greenhouse", `{"pay_input_ranges":[{"title":"Salary","min_cents":4200,"max_cents":5600,"currency_type":"USD"}]}`, 0, 0, "unknown"},
		{"greenhouse", `{"pay_input_ranges":[{"title":"Annual","min_cents":4200,"max_cents":5600,"currency_type":"USD"},{}]}`, 0, 0, "unknown"},
		{"ashby", `{"shouldDisplayCompensationOnJobPostings":true,"compensation":{"compensationTiers":[{"components":[{"compensationType":"Salary","interval":"1 YEAR","currencyCode":"USD","minValue":40000,"maxValue":60000},{"compensationType":"EquityPercentage","interval":"NONE"}]}]}}`, 40000, 60000, "year"},
		{"ashby", `{"shouldDisplayCompensationOnJobPostings":false,"compensation":{"compensationTiers":[{"components":[{"compensationType":"Salary","interval":"1 YEAR","currencyCode":"USD","minValue":40000,"maxValue":60000}]}]}}`, 0, 0, "unknown"},
		{"lever-eu", `{"salaryRange":{"interval":"per-hour","currency":"USD","min":12.5,"max":15}}`, 0, 0, "unknown"},
		{"lever", `{"salaryRange":{"interval":"per-year","currency":"USD","min":60000,"max":85000}}`, 60000, 85000, "year"},
	} {
		data := `{"id":"1","title":"Driver","text":"Driver","hostedUrl":"https://example.org/a","absolute_url":"https://example.org/a","jobUrl":"https://example.org/a",` + tc.data[1:]
		if tc.provider == "greenhouse" {
			data = strings.Replace(data, `"id":"1"`, `"id":1`, 1)
		}
		data = "[" + data + "]"
		if !strings.HasPrefix(tc.provider, "lever") {
			data = `{"jobs":` + data + `,"meta":{"total":1}}`
		}
		b, e := decodeBoard([]byte(data), core.Board{Provider: tc.provider, Slug: "office"})
		if e != nil || len(b.Ads) != 1 {
			t.Fatal(tc.provider, e)
		}
		p := b.Ads[0].Job.Pay
		if p.Low != tc.low || p.High != tc.high || p.Period != tc.period || p.Low != 0 && p.Currency != "USD" {
			t.Errorf("%s unexpected pay %+v", tc.provider, p)
		}
	}
}

func TestDeliveryHeroBrands(t *testing.T) {
	const glovo = `{"fieldId":"655ce69d695b8c5663cf1f55","fieldLabel":"Brands","valueId":"Glovo","valueLabel":"Glovo"}`
	for _, tt := range []struct{ tenant, fields, want string }{
		{"deliveryhero", glovo, "Glovo (Delivery Hero)"},
		{"DeliveryHero", strings.ReplaceAll(glovo, "Glovo", "foodpanda"), "foodpanda (Delivery Hero)"},
		{"deliveryhero", glovo + "," + glovo, "Delivery Hero"},
		{"deliveryhero", strings.Replace(glovo, "Glovo", "other", 1), "Delivery Hero"},
		{"deliveryhero", strings.Replace(glovo, "655ce6", "000000", 1), "Delivery Hero"},
		{"other", glovo, "Delivery Hero"},
	} {
		c := New("")
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			return mockPage(200, `{"offset":0,"totalFound":1,"content":[{"id":"1234","name":"Backend Engineer","company":{"name":"Delivery Hero"},"customField":[`+tt.fields+`]}]}`), nil
		})
		rows, err := c.Board(t.Context(), core.Board{Provider: "smartrecruiters", Slug: tt.tenant})
		if err != nil || len(rows.Ads) != 1 || rows.Ads[0].Job.Company != tt.want || rows.Ads[0].Native != "1234" {
			t.Fatal(tt, err, rows)
		}
	}
}

func TestSpaceXProgramAndTeam(t *testing.T) {
	const program = `{"id":28070425002,"name":"Program","value":["SpaceXSI"],"value_type":"multi_select"}`
	for _, tt := range []struct{ board, title, field, want string }{
		{"spacex", "Data Engineer", program, "SpaceXSI"},
		{"SpaceX", "Data Engineer (X)", program, "X (SpaceXSI)"},
		{"spacex", "Principal Software Engineer, X Chat", program, "X (SpaceXSI)"},
		{"spacex", "Technician, X-ray", program, "SpaceXSI"},
		{"spacex", "Data Engineer (X)", strings.Replace(program, "SpaceXSI", "Starship", 1), "SpaceX"},
		{"spacex", "Engineer", strings.Replace(program, `"SpaceXSI"`, `"SpaceXSI","Starlink"`, 1), "SpaceX"},
		{"spacex", "Recruiter", strings.Replace(program, "2807", "9912", 1), "SpaceX"},
		{"spacex", "Software Engineer", program + "," + program, "SpaceX"},
		{"unrelated", "Data Engineer (X)", program, "SpaceX"},
	} {
		role := greenhouseJob{Company: "SpaceX", Title: tt.title, Metadata: []byte("[" + tt.field + "]")}
		if got := role.employer(tt.board); got != tt.want {
			t.Fatal(tt.title, tt.field, got)
		}
	}
}

func TestWorkableLocationRows(t *testing.T) {
	b := core.Board{Provider: "workable", Slug: "school"}
	const role = `{"title":"Chemist","shortcode":"ABC","published_on":"2025-01-02","description":"Chemical process quality","locations":[{"city":"Rome"}]}`
	second := strings.Replace(role, "Rome", "Milan", 1)
	read := func(next string) (Batch, error) {
		return decodeBoard([]byte(`{"name":"School","jobs":[`+role+","+next+","+role+`]}`), b)
	}
	got, err := read(second)
	if err != nil || !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.Location != "Rome · Milan" {
		t.Fatal(got, err)
	}
	for _, conflict := range []string{strings.Replace(second, "Chemist", "Sales", 1), strings.Replace(second, "2025", "2024", 1), strings.Replace(second, "quality", "work", 1)} {
		if stale, err := read(conflict); err == nil || stale.Complete || len(stale.Ads) != 0 {
			t.Fatal("merged conflicting postings", stale, err)
		}
	}
}
