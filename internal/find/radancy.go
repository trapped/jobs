package find

import (
	"bytes"
	"encoding/json/v2"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Each Radancy job URL identifies both a tenant and a posting. The
// text in the two location/title segments may be localized.
type radancySite struct {
	prefix string
	path   *regexp.Regexp
	code   *regexp.Regexp
}

var radancySites = map[string]radancySite{
	"rakuten":          {"/job/", regexp.MustCompile(`^/job/[\pL\pM\pN-]+/[\pL\pM\pN-]+/32045/([1-9][0-9]{5,18})$`), regexp.MustCompile(`^[1-9][0-9]{5,10}$`)},
	"arm":              {"/job/", regexp.MustCompile(`^/job/[a-z0-9-]+/[a-z0-9-]+/33099/([0-9]{6,19})$`), nil},
	"intuit":           {"/job/", regexp.MustCompile(`^/job/[a-z0-9-]+/[a-z0-9-]+/27595/([1-9][0-9]{5,18})$`), nil},
	"amgen":            {"/en/job/", regexp.MustCompile(`^/en/job/[\pL\pM\pN-]+/[\pL\pM\pN-]+/87/([1-9][0-9]{5,18})$`), regexp.MustCompile(`^R-[0-9]{6,9}$`)},
	"paloaltonetworks": {"/en/job/", regexp.MustCompile(`^/en/job/[\pL\pM\pN-]+/[\pL\pM\pN-]+/47263/([1-9][0-9]{5,18})$`), regexp.MustCompile(`^JR-[0-9]{6,10}$`)},
	"sonypictures":     {"/job/", regexp.MustCompile(`^/job/[a-z0-9-]+/[a-z0-9-]+/22978/([1-9][0-9]{5,18})$`), regexp.MustCompile(`^JR[0-9]{6,10}$`)},
}

func (s radancySite) key(path string) string {
	if s.path == nil || !strings.HasPrefix(path, s.prefix) || strings.Contains(strings.ToLower(path), "%2f") {
		return ""
	}
	decoded, err := url.PathUnescape(path)
	if err != nil || strings.Contains(path, "%") && !strings.EqualFold(path, (&url.URL{Path: decoded}).EscapedPath()) {
		return ""
	}
	if m := s.path.FindStringSubmatch(decoded); m != nil {
		return m[1]
	}
	return ""
}

// Amgen abbreviates city names differently in the sitemap and
// canonical URL. Only that one component may differ. The structured
// posting still has to identify the original link exactly.
func radancyCanonical(site techSite, link, canonical string) bool {
	if canonical == link {
		return true
	}
	if site.slug != "amgen" {
		return false
	}
	s := radancySites[site.slug]
	origin := strings.TrimSuffix(site.url, "search-jobs")
	jobPath := func(raw string) string {
		path, ok := strings.CutPrefix(raw, origin+"job/")
		if !ok || s.key(s.prefix+path) == "" {
			return ""
		}
		_, job, _ := strings.Cut(path, "/")
		return job
	}
	expected := jobPath(link)
	return expected != "" && jobPath(canonical) == expected
}

// These employers put the external hiring system's requisition
// code in JobPosting and its full native ID in a public apply link.
// Inspect that link as evidence only. Never fetch an application form.
func radancyPosting(data []byte, site techSite, link string) (string, core.Listing, bool) {
	codePattern := radancySites[site.slug].code
	if codePattern == nil {
		return "", core.Listing{}, false
	}
	page, ok := readPostingMarkup(data, false)
	var code struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	var raw string
	if !ok || page.conflictingURL || page.ogURL != "" && page.ogURL != link || !radancyCanonical(site, link, page.canonical) || json.Unmarshal(page.job.Link, &raw) != nil || raw != link ||
		json.Unmarshal(page.job.Identifier, &code) != nil || code.Name != "Job ID" || !codePattern.MatchString(code.Value) {
		return "", core.Listing{}, false
	}
	name := core.Fold(page.job.Employer.Name)
	switch site.slug {
	case "amgen":
		if name != "amgen" {
			return "", core.Listing{}, false
		}
	case "paloaltonetworks":
		if name != "palo alto networks" && !strings.HasPrefix(name, "palo alto networks ") {
			return "", core.Listing{}, false
		}
	case "rakuten":
		if name != "rakuten" {
			return "", core.Listing{}, false
		}
	case "sonypictures":
		if name != "spe" && name != "sony pictures entertainment" {
			return "", core.Listing{}, false
		}
	default:
		return "", core.Listing{}, false
	}
	j, ok := page.job.datedListing(link)
	if !ok {
		return "", core.Listing{}, false
	}
	j.Company = site.name
	var native string
	z := html.NewTokenizer(bytes.NewReader(data))
	for {
		t := z.Next()
		if t == html.ErrorToken {
			break
		}
		if t != html.StartTagToken {
			continue
		}
		tag, attrs := z.TagName()
		if !bytes.Equal(tag, []byte("a")) {
			continue
		}
		for attrs {
			var k, v []byte
			k, v, attrs = z.TagAttr()
			if !bytes.Equal(k, []byte("href")) || !bytes.Contains(v, []byte(".myworkdayjobs.com/")) || !bytes.Contains(v, []byte("/job/")) {
				continue
			}
			link := string(v)
			if site.slug == "rakuten" {
				link = strings.TrimSuffix(link, "/applyManually")
			}
			id := applicationRequisition("tech:"+site.slug, code.Value, link)
			if id == "" || native != "" && native != id {
				return "", core.Listing{}, false
			}
			native = id
		}
	}
	return native, j, native != ""
}

// Rakuten lists more roles in its public paginated search than in
// its XML sitemap. Verify the page number, size, total and tenant on
// every visit, including a resumed prefix after a throttled detail.
const rakutenPageSize = 15

func rakutenResults(data []byte, page int) (int, []jobLink, error) {
	var response struct {
		HasJobs bool   `json:"hasJobs"`
		Results string `json:"results"`
	}
	if json.Unmarshal(data, &response) != nil || !response.HasJobs {
		return 0, nil, ErrFeed
	}
	root, err := html.Parse(strings.NewReader(response.Results))
	if err != nil {
		return 0, nil, ErrFeed
	}
	var results *html.Node
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || attr(n, "id") != "search-results" {
			continue
		}
		if results != nil || n.Data != "section" {
			return 0, nil, ErrFeed
		}
		results = n
	}
	if results == nil {
		return 0, nil, ErrFeed
	}
	field := func(key string) string { return attr(results, "data-"+key) }
	total, err := strconv.Atoi(field("total-job-results"))
	start := (page - 1) * rakutenPageSize
	if err != nil || total < 1 || total > 15000 || start >= total || field("total-results") != strconv.Itoa(total) ||
		field("current-page") != strconv.Itoa(page) || field("records-per-page") != strconv.Itoa(rakutenPageSize) ||
		field("total-pages") != strconv.Itoa((total-1)/rakutenPageSize+1) || field("ajax-url") != "/search-jobs/results" ||
		field("search-type") != "5" || field("results-type") != "0" {
		return 0, nil, ErrFeed
	}
	var rows []jobLink
	seen := map[string]bool{}
	for a := range results.Descendants() {
		if a.Type != html.ElementNode || a.Data != "a" {
			continue
		}
		path := attr(a, "href")
		if attr(a, "data-job-id") == "" && !strings.HasPrefix(path, "/job/") {
			continue
		}
		key := radancySites["rakuten"].key(path)
		if key == "" || attr(a, "data-job-id") != key || seen[key] {
			return 0, nil, ErrFeed
		}
		var title string
		for h := range a.Descendants() {
			if h.Type == html.ElementNode && h.Data == "h2" {
				if title != "" {
					return 0, nil, ErrFeed
				}
				title = nodeText(h)
			}
		}
		if title == "" {
			return 0, nil, ErrFeed
		}
		seen[key] = true
		rows = append(rows, jobLink{url: "https://japan-job-en.rakuten.careers" + path, title: title})
	}
	if len(rows) != min(rakutenPageSize, total-start) {
		return 0, nil, ErrFeed
	}
	return total, rows, nil
}

func (v *visit) rakuten(offset int) error {
	site := technologySite(v.board.Slug)
	page := 1 + offset/rakutenPageSize
	data, err := v.get(site.url + "/results?ActiveFacetID=0&CurrentPage=" + strconv.Itoa(page) + "&RecordsPerPage=" + strconv.Itoa(rakutenPageSize) + "&SearchResultsModuleName=Search+Results&SearchFiltersModuleName=Search+Filters&SortCriteria=0&SortDirection=0&SearchType=5&ResultsType=0")
	if err != nil {
		return err
	}
	total, rows, err := rakutenResults(data, page)
	if err != nil || offset < 0 || offset >= total {
		return ErrFeed
	}
	v.rowCursor = true
	p := v.batch.Page
	p.Total, p.RowOffset = total, offset
	for _, row := range rows[offset%rakutenPageSize:] {
		detail, e := v.detail(row.url)
		if e != nil {
			return e
		}
		native, j, ok := radancyPosting(detail, site, row.url)
		if !ok || core.Fold(row.title) != core.Fold(j.Title) {
			p.Partial = true
			continue
		}
		v.record(native, j)
	}
	if end := page * rakutenPageSize; end < total {
		v.batch.NextOffset = end
	}
	return nil
}
