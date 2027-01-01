package find

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

const amazonSearch = "https://www.amazon.jobs/en/search.json?"
const (
	amazonCap = 10000
	// A business-category cursor is not a position in a job-family scan.
	// Give the new cursor a disjoint range, including for manual checks.
	amazonFamilyCursor = 4 * amazonCap
)

type amazonRecord struct {
	Category  string   `json:"job_category"`
	ID        string   `json:"id_icims"`
	Path      string   `json:"job_path"`
	Title     string   `json:"title"`
	Company   string   `json:"company_name"`
	Published string   `json:"posted_date"`
	Detail    string   `json:"description"`
	Required  string   `json:"basic_qualifications"`
	Preferred string   `json:"preferred_qualifications"`
	Location  string   `json:"normalized_location"`
	Other     []string `json:"locations"`
	Schedule  string   `json:"job_schedule_type"`
}

type amazonResults struct {
	Failure jsontext.Value `json:"error"`
	Hits    *int           `json:"hits"`
	Rows    []amazonRecord `json:"jobs"`
	Facets  struct {
		Categories []map[string]int `json:"category_facet"`
	} `json:"facets"`
	Request string `json:"job_posting_search_request"`
}

// The service echoes the applied filters as a JSON-encoded string.
// Verify that it honored the requested partition and row offset.
func (a amazonResults) agrees(offset int, categories []string) bool {
	var req struct {
		Query struct {
			Start   string `json:"start"`
			Access  string `json:"accessLevel"`
			Filters []struct {
				Name   string  `json:"name"`
				Values []named `json:"values"`
			} `json:"filterFacets"`
		} `json:"jobPostingSearchRequest"`
	}
	if json.Unmarshal([]byte(a.Request), &req) != nil {
		return false
	}
	q := req.Query
	if q.Start != strconv.Itoa(offset) || q.Access != "EXTERNAL" || len(q.Filters) != 1 || q.Filters[0].Name != "category" {
		return false
	}
	var got []string
	for _, v := range q.Filters[0].Values {
		got = append(got, v.Name)
	}
	slices.Sort(got)
	return slices.Equal(categories, got)
}

var amazonCategory = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 /&,+()'-]{0,100}$`)

// The unfiltered API stops at 10,000. Amazon rewrites some business
// category names to aliases of other categories, even when both appear
// as separate facets. Job families are echoed as requested and appear on
// every row. Assign a family independently of its size or rank.
func amazonShards(body []byte) ([4][]string, int, error) {
	var parts [4][]string
	var data amazonResults
	if json.Unmarshal(body, &data) != nil || data.Hits == nil || *data.Hits <= 0 || len(data.Facets.Categories) == 0 || len(data.Facets.Categories) > 200 {
		return parts, 0, ErrFeed
	}
	seen := map[string]bool{}
	total := 0
	for _, pair := range data.Facets.Categories {
		if len(pair) != 1 {
			return parts, 0, ErrFeed
		}
		for name, count := range pair {
			if !amazonCategory.MatchString(name) || count < 0 || count > 100000 || seen[name] {
				return parts, 0, ErrFeed
			}
			seen[name] = true
			sum := 2 // Start with the group that includes Software Development.
			for _, c := range name {
				sum += int(c)
			}
			part := sum % len(parts)
			total += count
			parts[part] = append(parts[part], name)
		}
	}
	if min(total, amazonCap) != *data.Hits || total > 100000 {
		return parts, 0, ErrFeed
	}
	for i := range parts {
		slices.Sort(parts[i])
	}
	return parts, total, nil
}

func (r amazonRecord) listing() (core.Listing, bool) {
	path, ok := strings.CutPrefix(r.Path, "/en/jobs/"+r.ID+"/")
	// A title without a Latin transliteration can leave the slug empty.
	// The numeric requisition and its exact path prefix still have to match.
	if !ok || strings.ContainsAny(path, "/\\?#%") || path == "." || path == ".." || !jobNumber.MatchString(r.ID) {
		return core.Listing{}, false
	}
	j := core.Listing{URL: "https://www.amazon.jobs" + r.Path, Title: r.Title, Company: r.Company, Location: r.Location, Contract: contract(r.Schedule)}
	if d, err := time.Parse("January 2, 2006", r.Published); err == nil {
		j.Published = d.Format(time.DateOnly)
	}
	j.Description = text(strings.Join([]string{r.Detail, r.Required, r.Preferred}, "<br><br>"))
	for _, raw := range r.Other {
		var loc struct {
			Place string `json:"locationNonStemming"`
		}
		if json.Unmarshal([]byte(raw), &loc) == nil {
			j.Areas = addArea(j.Areas, loc.Place)
		}
	}
	if j.Location == "" {
		j.Location = j.Areas
	}
	return j, true
}

func (v *visit) amazon(cursor int) error {
	body, err := v.get(amazonSearch + "offset=0&result_limit=1&facets%5B%5D=category")
	if err != nil {
		return err
	}
	parts, total, err := amazonShards(body)
	if err != nil {
		return err
	}
	p := v.batch.Page
	p.Total = total
	if cursor >= amazonFamilyCursor {
		cursor -= amazonFamilyCursor
	} else if cursor > 0 {
		// Restart a legacy scan. Its prior IDs must not prove any omissions.
		cursor = 0
		p.Partial = true
	}
	part, offset := cursor/amazonCap, cursor%amazonCap
	if part >= len(parts) {
		return ErrFeed
	}
	for visits := 0; part < len(parts) && visits < 2; {
		if len(parts[part]) == 0 {
			part++
			offset = 0
			continue
		}
		args := url.Values{"category[]": parts[part], "sort": {"recent"}, "offset": {strconv.Itoa(offset)}, "result_limit": {"100"}}
		data, err := v.get(amazonSearch + args.Encode())
		if err != nil {
			return err
		}
		visits++
		var page amazonResults
		if json.Unmarshal(data, &page) != nil || page.Hits == nil || *page.Hits < 0 || page.Rows == nil || len(page.Rows) > 100 ||
			len(page.Failure) > 0 && page.Failure.Kind() != 'n' || !page.agrees(offset, parts[part]) {
			return ErrFeed
		}
		n := min(*page.Hits, amazonCap)
		if n == amazonCap || len(page.Rows) != min(100, n-offset) {
			p.Partial = true
		}
		if len(page.Rows) == 0 && offset < n {
			return ErrFeed
		}
		for _, r := range page.Rows {
			if _, found := slices.BinarySearch(parts[part], r.Category); !found {
				p.Partial = true
				continue
			}
			j, ok := r.listing()
			if !ok {
				p.Partial = true
				continue
			}
			v.record(r.ID, j)
		}
		offset += len(page.Rows)
		if offset >= n {
			part++
			offset = 0
			for part < len(parts) && len(parts[part]) == 0 {
				part++
			}
			break
		}
	}
	if part < len(parts) {
		v.batch.NextOffset = amazonFamilyCursor + part*amazonCap + offset
	}
	return nil
}
