package find

import (
	"bytes"
	"encoding/json/v2"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// The NAVER and SNOW indexes also advertise vacancies at affiliates.
// Use the owning employer's board and vacancy ID for every job. The
// parent page still needs to account for those IDs for reconciliation.
type naverSite struct{ slug, domain, company, code string }

var naverSites = []naverSite{
	{"naver", "navercorp.com", "NAVER", "KR"},
	{"navercloud", "navercloudcorp.com", "NAVER CLOUD", "NB"},
	{"naverlabs", "naverlabs.com", "NAVER LABS", "NL"},
	{"webtoon", "webtoonscorp.com", "NAVER WEBTOON", "WTKR"},
	{"naverz", "naverz-corp.com", "NAVER Z", "NAVERZ"},
	{"naverfinancial", "naverfincorp.com", "NAVER FINANCIAL", "NFN"},
	{"naverins", "naverins.com", "NAVER I&S", "NI"},
	{"snow", "snowcorp.com", "SNOW", "SN"},
	{"kream", "kreamcorp.com", "KREAM", "KRM"},
}

func (s naverSite) root() string { return "https://recruit." + s.domain + "/rcrt/" }
func naverCareers() []techSite {
	out := make([]techSite, 0, len(naverSites))
	for _, s := range naverSites {
		out = append(out, techSite{s.slug, s.company, s.root() + "list.do"})
	}
	return out
}
func naverCompany(slug string) (naverSite, bool) {
	for _, s := range naverSites {
		if s.slug == slug {
			return s, true
		}
	}
	return naverSite{}, false
}
func naverDetail(u *url.URL, slug string) bool {
	if u.Path != "/rcrt/view.do" || u.RawPath != "" || !jobNumber.MatchString(u.Query().Get("annoId")) {
		return false
	}
	_, ok := naverCompany(slug)
	return ok
}

type naverRef struct {
	ID      int    `json:"annoId"`
	Code    string `json:"sysCompanyCd"`
	Company string `json:"sysCompanyCdNm"`
	Title   string `json:"annoSubject"`
	State   string `json:"stateCd"`
	Hide    string `json:"hideApplyBtnYn"`
	Start   string `json:"staYmdTime"`
	End     string `json:"endYmdTime"`
	Link    string `json:"jobDetailLink"`
}

func (s naverSite) empty(body []byte) bool {
	root, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return false
	}
	var marked, none bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "meta" && attr(n, "property") == "og:title":
			marked = attr(n, "content") == s.company+" Careers"
		case class(n, "card_link"):
			return false
		case class(n, "result_text"):
			none = nodeText(n) == "진행 중인 공고가 없습니다."
		}
	}
	return marked && none
}

var koreaStandard = time.FixedZone("KST", 9*3600)

const naverTime = "2006.01.02 15:04:05"

func (v *visit) naver(s naverSite, offset int) error {
	raw, err := v.get(s.root() + "loadJobList.do?firstIndex=" + strconv.Itoa(offset))
	if err != nil {
		return err
	}
	var page struct {
		Result string     `json:"result"`
		Total  *int       `json:"totalSize"`
		Rows   []naverRef `json:"list"`
	}
	if json.Unmarshal(raw, &page) != nil || page.Rows == nil || v.numberedPage(offset, 10, len(page.Rows), page.Total) != nil {
		return ErrFeed
	}
	if *page.Total == 0 && offset == 0 {
		// N also represents a failed query. Confirm the empty UI explicitly.
		if page.Result != "N" {
			return ErrFeed
		}
		data, e := v.get(s.root() + "list.do")
		if e != nil {
			return e
		}
		if !s.empty(data) {
			return ErrFeed
		}
		return nil
	}
	if page.Result != "Y" {
		return ErrFeed
	}
	seen := map[int]bool{}
	for _, r := range page.Rows {
		id := strconv.Itoa(r.ID)
		if !jobNumber.MatchString(id) || seen[r.ID] || strings.TrimSpace(r.Title) == "" || r.Link != s.root()+"view.do?annoId="+id {
			return ErrFeed
		}
		seen[r.ID] = true
		if r.Code != s.code {
			// A parent inventory can contain exactly the same announcement
			// already handled by our reader for a different group company.
			known := false
			for _, other := range naverSites {
				if other.code == r.Code && other.company == r.Company {
					known = true
					break
				}
			}
			if !known {
				return ErrFeed
			}
			v.record(id, core.Listing{})
			continue
		}
		if r.Company != s.company || (r.State != "0040" && r.State != "0010") || (r.Hide != "N" && r.Hide != "Y") {
			return ErrFeed
		}
		start, e := time.ParseInLocation(naverTime, r.Start, koreaStandard)
		end, e2 := time.ParseInLocation(naverTime, r.End, koreaStandard)
		if e != nil || e2 != nil || !end.After(start) {
			return ErrFeed
		}
		now := time.Now()
		if r.Hide == "Y" || strings.Contains(r.Title, "인재풀") || now.Before(start) || !now.Before(end) {
			v.record(id, core.Listing{})
			continue
		}
		data, e := v.detail(r.Link + "&lang=ko")
		if e != nil {
			return e
		}
		j, ok := r.job(data)
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		j.Published = start.UTC().Format(time.DateOnly)
		if end.Year() < 2999 {
			j.Expires = end.UTC().Format(time.DateOnly)
		}
		v.record(id, j)
	}
	return nil
}

type naverPosting struct {
	Type         string   `json:"@type"`
	Title        string   `json:"title"`
	Start        string   `json:"datePosted"`
	End          string   `json:"validThrough"`
	Contract     []string `json:"employmentType"`
	Organization struct {
		Name string `json:"name"`
	} `json:"hiringOrganization"`
	Place struct {
		Address struct {
			Street string `json:"streetAddress"`
		} `json:"address"`
	} `json:"jobLocation"`
}

// The JobPosting contains the employer, address and application period,
// but its description and identifier can both be empty. Read the public
// detail text only after checking the matching form ID and visible title.
func (r naverRef) job(data []byte) (core.Listing, bool) {
	root, e := html.Parse(bytes.NewReader(data))
	if e != nil {
		return core.Listing{}, false
	}
	var posting naverPosting
	var title, id string
	var details *html.Node
	apply := false
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "script" && attr(n, "type") == "application/ld+json" && n.FirstChild != nil:
			var p naverPosting
			if json.Unmarshal([]byte(n.FirstChild.Data), &p) != nil {
				return core.Listing{}, false
			}
			if p.Type == "JobPosting" {
				if posting.Type != "" {
					return core.Listing{}, false
				}
				posting = p
			}
		case n.Data == "h4" && class(n, "card_title"):
			if title != "" {
				return core.Listing{}, false
			}
			title = nodeText(n)
		case n.Data == "input" && attr(n, "name") == "annoId":
			if id != "" {
				return core.Listing{}, false
			}
			id = attr(n, "value")
		case n.Data == "a" && class(n, "full_link") && class(n, "active") && attr(n, "onclick") == "apply();":
			apply = true
		case class(n, "detail_wrap"):
			if details != nil {
				return core.Listing{}, false
			}
			details = n
		}
	}
	if !apply || id != strconv.Itoa(r.ID) || details == nil || posting.Organization.Name != r.Company ||
		posting.Start != r.Start || posting.End != r.End || title != strings.Join(strings.Fields(r.Title), " ") ||
		title != strings.Join(strings.Fields(posting.Title), " ") {
		return core.Listing{}, false
	}
	j := core.Listing{Title: title, URL: r.Link + "&lang=ko", Company: r.Company, Location: posting.Place.Address.Street}
	if strings.HasPrefix(j.Location, "경기도 성남시") {
		j.Areas = "Seongnam, Gyeonggi, South Korea"
	}
	if strings.HasPrefix(j.Location, "서울특별시") {
		j.Areas = "Seoul, South Korea"
	}
	if len(posting.Contract) == 1 {
		j.Contract = contract(posting.Contract[0])
	}
	var body strings.Builder
	if html.Render(&body, details) != nil {
		return core.Listing{}, false
	}
	j.Description = strings.ReplaceAll(text(body.String()), "\ufeff", "")
	return j, true
}
