package find

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/trapped/jobs/internal/core"
)

func TestHiringThingBrands(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "hiringthing", Slug: "solar"}
		base := BoardURL(b)
		const path = "/job/132142/perfusion-engineer"
		for _, host := range []string{"solar.prismhr-hire.com", "solar.primepay-recruit.com", "solar.viewpointhr-ats.com"} {
			brand := "https://" + host
			link := brand + path
			for _, u := range []string{brand, link, brand + "/job/132142", link + "?utm_source=weekly", base + path} {
				if board, ok := discoveredBoard(u); !ok || board != b {
					t.Fatal(u, board, ok)
				}
			}
			for _, u := range []string{brand + ".example" + path, "https://other." + host + path, brand + "/admin", brand + path + "/apply", "https://www.prismhr-hire.com/"} {
				if board, ok := discoveredBoard(u); ok {
					t.Fatal(u, board)
				}
			}
			const title = "Perfusion Engineer"
			head := `<title>Solar Career Opportunities</title><link rel="stylesheet" href="` + brand + `/companies/company.css">`
			card := `<div data-testid="careers-job-132142"><a class="mobile-apply-link" href="` + path + `"><h2>` + title + `</h2></a></div>`
			index := head + `<div data-testid="careers-job-list">` + card + `</div>`
			doc := strings.Replace(jobDocument(link, "Solar", title), "2025-03-07", "1999-03-07", 1)
			detail := `<title>` + title + ` @ Solar</title><meta property="og:url" content="` + link + `">` + strings.Replace(doc, `"@type":"JobPosting"`, `"@type":"JobPosting","url":"`+link+`"`, 1)
			check := func(body string) Batch {
				return readPages(t, b, map[string]string{base: index, base + path: body})
			}
			if got := check(detail); !got.Complete || len(got.Ads) != 1 || got.Ads[0].Native != "132142" || got.Ads[0].Job.URL != link || got.Ads[0].Source != "hiringthing:solar" {
				t.Fatal(host, got)
			}
			for _, bad := range []string{
				doc, strings.Replace(detail, `"url":"`+link+`",`, "", 1),
				strings.Replace(detail, link, base+path, 1),
				strings.Replace(detail, `"url":"`+link, `"url":"`+base+path, 1),
				strings.ReplaceAll(detail, "132142", "132143"),
				strings.ReplaceAll(detail, host, "other.prismhr-hire.com"),
				strings.ReplaceAll(detail, host, host+".example"),
				strings.Replace(detail, "Solar", "Lunar", 1),
				strings.Replace(detail, title, "Software Engineer", 1),
				strings.ReplaceAll(detail, "https://", "http://"),
			} {
				if got := check(bad); got.Complete || len(got.Ads) > 0 {
					t.Fatal(host, bad, got)
				}
			}
			const empty = `<p data-testid="careers-no-open-positions">No open positions at this time</p>`
			if got := readPages(t, b, map[string]string{base: head + empty}); !got.Complete || len(got.Ads) != 0 {
				t.Fatal(host, got)
			}
			for _, bad := range []string{
				head, empty, index + empty, head + `<p>No open positions at this time</p>`,
				strings.Replace(index, host, "other.primepay-recruit.com", 1),
				strings.Replace(index, "https://", "http://", 1),
				strings.Replace(index, "Solar Career Opportunities", "Error", 1),
				strings.Replace(index, card, card+card, 1),
				strings.Replace(index, "careers-job-132142", "careers-job-140000", 1),
				strings.Replace(index, `data-testid="careers-job-132142"`, `data-testid="careers-job-132142" data-job-id="140000"`, 1),
				strings.Replace(index, path, path+"/apply", 1),
				strings.Replace(index, path, "https://other.hiringthing.com"+path, 1),
				strings.Replace(index, card, card+`<div data-testid="careers-job-140000"></div>`, 1),
			} {
				if _, _, _, err := hostedLinks([]byte(bad), b); err == nil {
					t.Fatal(host, bad)
				}
			}
		}
	})
}

func TestOneroPharmacyIdentity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "hiringthing", Slug: "onerorx"}
		base := BoardURL(b)
		const suffix = "/job/123456/pharmacy-technician"
		const affiliate = "https://medley-pharmacy.primepay-recruit.com"
		const url = affiliate + suffix
		const index = `<title>OneroRx Career Opportunities</title><link rel="stylesheet" href="https://onerorx.primepay-recruit.com/companies/company.css"><div data-testid="careers-job-list"><div data-job-id="123456" data-testid="careers-job-123456"><a class="mobile-apply-link" href="` + suffix + `">Pharmacy Technician</a></div></div>`
		const meta = `<title>Pharmacy Technician @ OneroRx</title><meta property="og:url" content="` + url + `">`
		doc := strings.NewReplacer(`"name":"Sinks Pharmacy"`, `"name":"Sinks Pharmacy","sameAs":"https://onerorx.com"`, `"@type":"JobPosting"`, `"@type":"JobPosting","url":"`+url+`"`, "2025-03-07", "1999-03-07").Replace(jobDocument(url, "Sinks Pharmacy", "Pharmacy Technician"))
		check := func(list, body string) Batch {
			return readPages(t, b, map[string]string{base: list, base + suffix: body})
		}
		detail := meta + doc
		if got := check(index, detail); !got.Complete || len(got.Ads) != 1 || got.Ads[0].Job.Company != "Sinks Pharmacy" || got.Ads[0].Job.URL != url || got.Ads[0].Source != "hiringthing:onerorx" || got.Ads[0].Native != "123456" {
			t.Fatal(got)
		}
		for _, pair := range [][2]string{
			{"@ OneroRx", "@ Other"}, {"Sinks Pharmacy", "OneroRx"}, {"Sinks Pharmacy", "Bristol Pharmacy"},
			{"medley-pharmacy", "other"}, {"medley-pharmacy", "bristol-pharmacy"}, {"primepay-recruit.com", "hiringthing.com"},
			{"https://onerorx.com", "https://onerorx.com.example"}, {"123456", "123455"}, {suffix, suffix + "/apply"},
		} {
			got := check(index, strings.ReplaceAll(detail, pair[0], pair[1]))
			if got.Complete || len(got.Ads) > 0 {
				t.Fatal(pair, got)
			}
		}
		for _, bad := range []string{
			detail + doc, doc, meta + `<meta property="og:url" content="https://example.org/">` + doc,
			strings.Replace(detail, `"url":"`+url, `"url":"https://other.invalid`+suffix, 1),
			strings.Replace(detail, `href="`+url, `href="https://other.invalid`+suffix, 1),
		} {
			if got := check(index, bad); got.Complete || len(got.Ads) != 0 {
				t.Fatal(got)
			}
		}
	})
}
