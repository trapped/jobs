package find

import (
	"bytes"
	"encoding/json/v2"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// SK Group has a shared public board. An employer filter on this site
// is a subset of the same inventory and uses the same notice IDs.
const skCareers = "https://www.skcareers.com/Recruit"
const skQuery = "sort=2&searchText=&corpCode=&jobRole=0&recruitType=&workingType=&workingRegion="

var skNotice = regexp.MustCompile(`^R[0-9]{6,9}$`)

type skJob struct {
	ID       string `json:"noticeID"`
	Title    string `json:"title"`
	Employer string `json:"corpName"`
	Areas    string `json:"workingArea"`
	Type     string `json:"workingType"`
	Start    string `json:"start"`
	End      string `json:"end"`
}

func (v *visit) sk(offset int) error {
	if err := v.pace(); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(v.ctx, http.MethodPost, skCareers+"/GetRecruitList", strings.NewReader(skQuery))
	if err != nil {
		return ErrURL
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("User-Agent", "Jobs/1.0 (personal job search)")
	resp, err := v.client.Do(req)
	if err != nil {
		return ErrFeed
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return providerError(resp)
	}
	body, err := limited(resp.Body, 2<<20)
	if err != nil {
		return err
	}
	var page struct {
		OK    bool    `json:"success"`
		Total int     `json:"totalCount"`
		Jobs  []skJob `json:"list"`
	}
	if json.Unmarshal(body, &page) != nil || !page.OK || page.Total < 1 || page.Total != len(page.Jobs) {
		return ErrFeed
	}
	seen := make(map[string]bool, page.Total)
	for _, r := range page.Jobs {
		if !skNotice.MatchString(r.ID) || seen[r.ID] {
			return ErrFeed
		}
		seen[r.ID] = true
	}
	lo, hi := v.window(offset, page.Total)
	for _, r := range page.Jobs[lo:hi] {
		data, err := v.detail(skCareers + "/Detail/" + r.ID)
		if err != nil {
			return err
		}
		j, ok := r.posting(data, time.Now())
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(r.ID, j)
	}
	return nil
}

// The detail page displays an office and a local cutoff, while the list
// has regions and dates. The application button identifies the notice even
// for logged-out visitors. Read the target as evidence, never follow it.
func (r skJob) posting(data []byte, now time.Time) (core.Listing, bool) {
	var blank core.Listing
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil || len(data) == 0 {
		return blank, false
	}
	var box, body *html.Node
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case class(n, "floating-box"):
			if box != nil {
				return blank, false
			}
			box = n
		case class(n, "detail-content-wrapper"):
			if body != nil {
				return blank, false
			}
			body = n
		}
	}
	if box == nil || body == nil {
		return blank, false
	}
	var title string
	var apply bool
	var last string
	var offices, roles []string
	fields := map[string]string{}
	for n := range box.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case class(n, "box-title"):
			if title != "" {
				return blank, false
			}
			title = nodeText(n)
		case class(n, "box-detail-item"):
			var label, value string
			for f := range n.Descendants() {
				if class(f, "label") {
					label = nodeText(f)
				}
				if class(f, "value") {
					value = nodeText(f)
				}
			}
			// Continuation rows for additional regions and occupations
			// use an empty label on this board.
			if label != "" {
				last = label
			}
			switch last {
			case "지역":
				offices = append(offices, value)
			case "직무":
				if value != "" {
					roles = append(roles, value)
				}
			case "회사", "지원 기간", "마감 시간":
				if fields[last] != "" || value == "" {
					return blank, false
				}
				fields[last] = value
			}
		case n.Data == "button" && class(n, "btn-submit"):
			target := `location.href="/User/Login?returnUrl=` + url.QueryEscape("/Recruit/Detail/"+r.ID) + `"`
			if apply || attr(n, "onclick") != target || nodeText(n) != "지원하기" || attr(n, "aria-disabled") == "true" || slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == "disabled" }) {
				return blank, false
			}
			apply = true
		}
	}
	compact := func(s string) string { return strings.Join(strings.Fields(s), "") }
	if title == "" || fields["회사"] == "" || compact(title) != compact(r.Title) || compact(fields["회사"]) != compact(r.Employer) ||
		compact(fields["지원 기간"]) != compact(r.Start+"~"+r.End) || !skLocations(offices, r.Areas) {
		return blank, false
	}
	const date = "January 2, 2006(Mon)"
	start, e := time.ParseInLocation(date, r.Start, koreaStandard)
	end, e2 := time.ParseInLocation(date+" 15:04", r.End+" "+fields["마감 시간"], koreaStandard)
	if e != nil || e2 != nil || !end.After(start) {
		return blank, false
	}
	if now.Before(start) || !now.Before(end) || strings.Contains(title, "인재풀") {
		return blank, true
	}
	if !apply {
		return blank, false
	}
	var parts []string
	var image bool
	for n := range body.Descendants() {
		if class(n, "detail-content-item") {
			if content := nodeText(n); content != "" {
				parts = append(parts, content)
			} else {
				for child := range n.Descendants() {
					if child.Data == "img" && attr(child, "src") != "" {
						image = true
					}
				}
			}
		}
	}
	// Some notices use an image for the longer description. Keep only
	// the visible job functions from the same page. Don't follow embeds
	// or include the "other jobs" block in the description.
	if len(parts) == 0 && image {
		parts = roles
	}
	if len(parts) == 0 {
		return blank, false
	}
	j := core.Listing{Title: title, Company: fields["회사"], Location: offices[0], URL: skCareers + "/Detail/" + r.ID, Contract: contract(r.Type),
		Description: strings.Join(parts, "\n\n"), Published: start.Format(time.DateOnly), Expires: end.UTC().Format(time.DateOnly)}
	areas := offices[1:]
	// Only attach the country to a confirmed domestic region. Standalone
	// Nationwide and Abroad notices don't identify an office.
	for region := range strings.SplitSeq(r.Areas, ",") {
		switch strings.TrimSpace(region) {
		case "Gyeonggi/Incheon", "Seoul", "Gyeongsang", "Gangwon", "Jeolla", "Chungcheong", "Daejeon", "Busan", "Daegu", "Gwangju", "Ulsan":
			j.Areas = strings.Join(append(areas, "South Korea"), ", ")
			return j, true
		}
	}
	j.Areas = strings.Join(areas, ", ")
	return j, true
}

// Areas in the inventory are coarser than the locations on the detail
// page (e.g. Seoul vs Seoul - T-Tower). Require agreement both ways.
func skLocations(offices []string, areas string) bool {
	remaining := map[string]bool{}
	for name := range strings.SplitSeq(areas, ",") {
		if strings.TrimSpace(name) == "" {
			return false
		}
		remaining[strings.TrimSpace(name)] = false
	}
	for _, location := range offices {
		name, _, _ := strings.Cut(location, " - ")
		if _, ok := remaining[name]; !ok {
			return false
		}
		remaining[name] = true
	}
	for _, found := range remaining {
		if !found {
			return false
		}
	}
	return true
}
