package find

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/trapped/jobs/internal/core"
)

const skSample = `<div class="floating-box"><div class="box-title">Process Engineer</div>
 <div class="box-detail-item"><span class="label">회사</span><span class="value">SK bioscience</span></div>
 <div class="box-detail-item"><span class="label">직무</span><span class="value">Manufacturing - Process Engineering</span></div>
 <div class="box-detail-item"><span class="label"></span><span class="value">Manufacturing - Quality Control</span></div>
 <div class="box-detail-item"><span class="label">지역</span><span class="value">Seoul - T-Tower</span></div>
 <div class="box-detail-item"><span class="label"></span><span class="value">Gyeonggi/Incheon</span></div>
 <div class="box-detail-item"><span class="label">지원 기간</span><span class="value">April 01, 1999(Thu)~December 28, 2026(Mon)</span></div>
 <div class="box-detail-item"><span class="label">마감 시간</span><span class="value">18:10</span></div>
 <button class="btn-submit" onclick='location.href="/User/Login?returnUrl=%2FRecruit%2FDetail%2FR260001"'>지원하기</button></div>
 <div class="detail-content-wrapper"><div class="detail-content-item">Develop processes for vaccine manufacturing in Korea.</div>
 <div class="detail-more-list">More jobs with SK</div></div>`

func TestSKPosting(t *testing.T) {
	r := skJob{ID: "R260001", Title: "Process Engineer", Employer: "SK bioscience", Areas: "Gyeonggi/Incheon,Seoul", Type: "Contract", Start: "April 01, 1999(Thu)", End: "December 28, 2026(Mon)"}
	end := time.Date(2026, 12, 28, 9, 10, 0, 0, time.UTC)
	now := end.Add(-time.Minute)
	j, ok := r.posting([]byte(skSample), now)
	if !ok || j.Company != r.Employer || j.Title != r.Title || j.Location != "Seoul - T-Tower" || j.Areas != "Gyeonggi/Incheon, South Korea" || j.Contract != "contract" || j.URL != skCareers+"/Detail/R260001" || j.Expires != "2026-12-28" || j.Description != "Develop processes for vaccine manufacturing in Korea." {
		t.Fatal(j, ok)
	}
	if b, ok := discoveredBoard(j.URL); !ok || b.Provider != "tech" || b.Slug != "sk" {
		t.Fatal(b, ok)
	}
	for _, at := range []time.Time{end, time.Date(1999, 3, 31, 14, 59, 0, 0, time.UTC)} {
		if j, ok := r.posting([]byte(skSample), at); !ok || j.URL != "" {
			t.Fatal("outside application period", at)
		}
	}
	for _, change := range [][2]string{{"Process Engineer</", "Another role</"}, {"SK bioscience", "SK telecom"}, {"18:10", "08:67"}, {"1999", "1998"}, {"Seoul - T-Tower", "Busan"}, {"Gyeonggi/Incheon", ""}, {"R260001", "R2600019"}, {"지원하기", "마감"}, {"<button", "<button disabled"}, {"detail-content-item", "detail-more-list"}, {j.Description, ""}, {"box-title", "title"}} {
		if wrong, ok := r.posting([]byte(strings.Replace(skSample, change[0], change[1], 1)), now); ok || wrong.URL != "" {
			t.Fatal("accepted inconsistent detail", change)
		}
	}
	image := strings.Replace(skSample, j.Description, `<img src="https://example.org/poster.png">`, 1)
	if j, ok := r.posting([]byte(image), now); !ok || j.Description != "Manufacturing - Process Engineering\n\nManufacturing - Quality Control" {
		t.Fatal("job function labels", j.Description)
	}
}

func TestSKInventory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := core.Board{Provider: "tech", Slug: "sk"}
		c := New("")
		var rows []string
		for i := 1; i <= 21; i++ {
			rows = append(rows, fmt.Sprintf(`{"noticeID":"R26%04d","title":"Process Engineer","corpName":"SK bioscience","workingArea":"Seoul,Gyeonggi/Incheon","workingType":"Permanent","start":"April 01, 1999(Thu)","end":"December 28, 2026(Mon)"}`, i))
		}
		good := `{"success":true,"totalCount":21,"list":[` + strings.Join(rows, ",") + `]}`
		index := good
		read := 0
		c.Public.Transport = transport(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
				t.Fatal("non-public request")
			}
			if r.Method == "POST" && r.URL.String() == skCareers+"/GetRecruitList" {
				body, e := io.ReadAll(r.Body)
				if e != nil || string(body) != skQuery || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
					t.Fatal("wrong query")
				}
				return mockPage(200, index), nil
			}
			read++
			id := fmt.Sprintf("R26%04d", read)
			if r.Method != "GET" || r.URL.String() != skCareers+"/Detail/"+id {
				t.Fatal("unexpected detail", r.URL)
			}
			return mockPage(200, strings.Replace(skSample, "R260001", id, 1)), nil
		})
		for _, wrong := range []string{`{}`, strings.Replace(good, "true", "false", 1), strings.Replace(good, ":21", ":22", 1), strings.Replace(good, "R260021", "R260001", 1), strings.Replace(good, "R260021", "../other", 1)} {
			index = wrong
			if x, e := c.Board(t.Context(), b); e == nil || x.Complete || read != 0 {
				t.Fatal("invalid index", e, read)
			}
		}
		index = good
		x, e := c.Board(t.Context(), b)
		if e != nil || x.Page == nil || x.Page.Total != 21 || x.NextOffset != 20 || x.Complete || len(x.Ads) != 20 {
			t.Fatal(e, x.NextOffset, len(x.Ads))
		}
		last, e := c.BoardFrom(t.Context(), b, Cursor{Offset: 20})
		if e != nil || last.NextOffset != 0 || last.Page == nil || last.Page.Partial || len(last.Ads) != 1 || last.Ads[0].Native != "R260021" || last.Ads[0].Job.Contract != "unknown" {
			t.Fatal(e, last.NextOffset, len(last.Ads))
		}
	})
}
