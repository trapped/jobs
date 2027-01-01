package find

import (
	"fmt"
	"github.com/trapped/jobs/internal/core"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
)

const factorialRoot = "https://studio.factorial.com/"
const factorialName = "Studio - Job offers, offices and team"

func factorialIndexHTML(items string) string {
	return `<title>` + factorialName + `</title><meta property="og:title" content="` + factorialName + `"><link rel="canonical" href="` + factorialRoot + `"><div id="jobs"><h3>Madrid</h3><ul>` + items + `</ul></div>`
}

func factorialRow(id int) string {
	link := fmt.Sprintf("%sjob_posting/process-%d", factorialRoot, id)
	return `<li class="job-offer-item" data-controller="job-postings" data-job-postings-url="` + link + `"><span>Process Engineer</span><div>Híbrido</div><a href="` + link + `">Apply</a></li>`
}

const salaryCard = `<li class="items-center border-b">35.000 € - 55.000 € Anual</li>`
const factorialDetail = `<a href="/#jobs">Jobs</a><h1>Process Engineer</h1>
 <ul><li class="items-center border-b"><span class="self-start"></span>Híbrido (Madrid, España)</li>
 <li class="items-center border-b">Jornada completa</li>` + salaryCard + salaryCard + `</ul>
 <div class="styledText"><p>Design industrial processes and improve the production line.</p></div>
 <a href="/apply/process-23">Apply</a>`

func TestFactorialSites(t *testing.T) {
	for _, origin := range []string{"https://studio.factorialhr.com/", "https://studio.factorial.com/"} {
		for _, path := range []string{"", "job_posting/process-23", "apply/process-23"} {
			b, ok := discoveredBoard(origin + path)
			if !ok || b.Provider != "factorial" || b.Slug != "studio.factorialhr.com" || BoardURL(b) != factorialRoot {
				t.Error(origin, path, b)
			}
		}
	}
	for _, raw := range []string{"https://api.factorial.com/", "https://labs.factorial.com/", "https://app.factorial.com/", "https://status.factorialhr.com/", "https://preproduction.factorialhr.com/", "https://careers.factorialhr.com/", "https://a.b.factorial.com/", "https://studio.factorial.com/help", "https://studio.factorial.com.example.org/job_posting/process-23"} {
		if b, ok := discoveredBoard(raw); ok {
			t.Errorf("accepted %q: %+v", raw, b)
		}
	}
	b, ok := discoveredBoard("https://studio.factorial.es/job_posting/process-23")
	if !ok || b.Slug != "studio.factorial.es" || BoardURL(b) != "https://studio.factorial.es/" {
		t.Fatal(b)
	}
}

func TestFactorialEvidence(t *testing.T) {
	const host = "studio.factorial.com"
	row := factorialRow(23)
	form := `<li class="job-offer-item"><span>Open application</span><div>Apply now</div></li>`
	index := factorialIndexHTML(row + form)
	name, rows, err := factorialIndex([]byte(index), host)
	if err != nil || len(rows) != 1 || name != "Studio" || rows[0].id != "23" {
		t.Fatal(name, rows, err)
	}
	for _, bad := range []string{
		factorialIndexHTML(""), factorialIndexHTML(form), factorialIndexHTML(row + row),
		strings.ReplaceAll(index, "studio.factorial.com", "other.factorial.com"),
		strings.Replace(index, "process-23", "process-12", 1),
		strings.Replace(index, "/job_posting/", "/apply/", 1),
		strings.Replace(index, "studio.factorial.com", "other.factorial.com", 1),
		strings.Replace(index, factorialName, "Changed", 1),
		strings.Replace(index, "Open application", "Engineer", 1),
		strings.Replace(index, `id="jobs"`, `id="expired"`, 1),
		index + `<a href="/job_posting/missed-98">Other role</a>`,
	} {
		if _, _, err := factorialIndex([]byte(bad), host); err == nil {
			t.Error("accepted unreliable inventory")
		}
	}
	j, ok := factorialPosting([]byte(factorialDetail), rows[0], name)
	if !ok || j.Title != "Process Engineer" || j.Location != "Madrid, España" || j.Work != "hybrid" || j.Contract != "full-time" || !strings.Contains(j.Description, "production line") || j.Pay != (core.Pay{Low: 35000, High: 55000, Currency: "EUR", Period: "year"}) || strings.Count(j.Description, "35.000") != 1 {
		t.Fatal(j, ok)
	}
	for _, bad := range []string{
		strings.Replace(factorialDetail, "/apply/process-23", "/apply/process-24", 1),
		strings.Replace(factorialDetail, "Process Engineer", "Sales Engineer", 1),
		strings.Replace(factorialDetail, "styledText", "footer", 1),
		strings.Replace(factorialDetail, "35.000", "24.000", 1),
		strings.Replace(factorialDetail, "/#jobs", "/expired", 1),
		`<link rel="canonical" href="https://other.factorial.com/job_posting/process-23">` + factorialDetail,
	} {
		if _, ok := factorialPosting([]byte(bad), rows[0], name); ok {
			t.Error("accepted mismatched detail")
		}
	}
}

func TestFactorialVisit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("")
		b := core.Board{Provider: "factorial", Slug: "studio.factorialhr.com"}
		var rows strings.Builder
		for i := 1; i <= 21; i++ {
			rows.WriteString(factorialRow(i))
		}
		count := 0
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "GET" || r.URL.Host != "studio.factorial.com" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
				t.Fatal(r.Method, r.URL)
			}
			if r.URL.Path == "/" {
				return mockPage(200, factorialIndexHTML(rows.String())), nil
			}
			count++
			slug := fmt.Sprintf("process-%d", count)
			if r.URL.Path != "/job_posting/"+slug {
				t.Fatal(r.URL)
			}
			if count == 21 {
				rr := mockPage(302, "")
				rr.Header.Set("Location", "https://other.factorial.com/job_posting/"+slug)
				return rr, nil
			}
			return mockPage(200, strings.Replace(factorialDetail, "process-23", slug, 1)), nil
		})
		first, err := c.Board(t.Context(), b)
		if err != nil || len(first.Ads) != 20 || first.NextOffset != 20 || first.Complete || first.Page.Total != 21 || first.Page.Partial || first.Ads[0].Source != "factorial:studio.factorialhr.com" || first.Ads[0].Job.URL != factorialRoot+"job_posting/process-1" {
			t.Fatal(len(first.Ads), first.Page, err)
		}
		last, err := c.BoardFrom(t.Context(), b, Cursor{Offset: first.NextOffset})
		if err != nil || len(last.Ads) != 0 || last.Complete || !last.Page.Partial || count != 21 {
			t.Fatal(last, count, err)
		}
	})
}

func TestFactorialGerman(t *testing.T) {
	const host = "studio.factorial.com"
	const form = `<li class="job-offer-item"><span>Initiativbewerbung</span><div>Jetzt bewerben</div></li>`
	index := strings.ReplaceAll(factorialIndexHTML(factorialRow(23)+form), factorialName, "Studio - Stellenangebote, Büros und Team")
	name, rows, err := factorialIndex([]byte(index), host)
	if err != nil || len(rows) != 1 || name != "Studio" {
		t.Fatal(name, rows, err)
	}
	detail := strings.NewReplacer("Jornada completa", "Teilzeit", "35.000 € - 55.000 € Anual", "500 € - 1.500 € Monatlich", "Híbrido (Madrid, España)", "Remote").Replace(factorialDetail)
	j, ok := factorialPosting([]byte(detail), rows[0], name)
	if !ok || j.Contract != "part-time" || j.Work != "remote" || j.Pay.Period != "month" || j.Pay.Low != 500 || j.Pay.High != 1500 {
		t.Fatal(j, ok)
	}
	if _, _, err := factorialIndex([]byte(strings.Replace(index, "Initiativbewerbung", "Prozessingenieur", 1)), host); err == nil {
		t.Fatal("dropped a real position")
	}
}
