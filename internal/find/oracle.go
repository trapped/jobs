package find

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

var (
	oracleNumber   = regexp.MustCompile(`^CX(_[1-9][0-9]{0,17})?$`)
	oracleJobsPath = regexp.MustCompile(`^/hcmUI/CandidateExperience/[a-z]{2}(-[A-Z]{2})?/sites/[A-Za-z0-9][A-Za-z0-9_-]{0,60}/jobs$`)
)

// The requisitions endpoint echoes arbitrary site names while silently
// returning tenant-wide inventory. The public site's own base tag binds
// its exact path to the number that actually scopes the requisitions.
// Resolve a handle before reading any page, including a resumed scan.
func (c *Client) oracle(ctx context.Context, b core.Board, resume int) (Batch, error) {
	origin, site := oracleSite(b)
	page := BoardURL(b)
	base, host := strings.TrimPrefix(page, origin), origin
	hc := *c.Public
	hc.CheckRedirect = func(r *http.Request, prev []*http.Request) error {
		u := r.URL
		next := "https://" + u.Hostname()
		// Dell publishes its Oracle pages on this dedicated vanity host.
		// Never derive an API destination from the page or a redirect.
		dell := origin == "https://iawmqy.fa.ocs.oraclecloud.com" && next == "https://enterpriseplatform.dell.com"
		if len(prev) > 2 || u.Scheme != "https" || u.User != nil || (u.Host != u.Hostname() && u.Host != u.Hostname()+":443") || (!dell && next != origin) {
			return ErrURL
		}
		if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || !oracleJobsPath.MatchString(u.Path) {
			return ErrURL
		}
		base, host = u.Path, next
		return nil
	}
	data, err := readAs(ctx, &hc, page, "text/html", 2<<20)
	if err != nil {
		return Batch{}, err
	}
	// The HTML tokenizer keeps only the first duplicate attribute. Reject
	// multiple site declarations before a conflicting value can disappear.
	if bytes.Count(bytes.ToLower(data), []byte("data-sitenumber")) != 1 {
		return Batch{}, ErrFeed
	}
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return Batch{}, ErrFeed
	}
	number := oracleBinding(doc, strings.TrimSuffix(base, "/jobs"), host)
	if number == "" {
		return Batch{}, ErrFeed
	}
	if number != site {
		// A different board owns the lease, cursor and cooldown for this
		// inventory. Do not copy offsets or expose a tenant-wide response.
		return Batch{OracleSlug: strings.TrimSuffix(b.Slug, site) + number}, nil
	}
	if company(b) == b.Slug {
		b.Name = oracleName(doc)
	}
	return c.requisitions(ctx, b, resume)
}

func oracleBinding(doc *html.Node, path, api string) string {
	var number string
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "body" {
			break
		}
		if n.Data != "base" {
			continue
		}
		if number != "" || n.Parent == nil || n.Parent.Data != "head" {
			return ""
		}
		number = attr(n, "data-sitenumber")
		if !oracleNumber.MatchString(number) || attr(n, "href") != path || strings.TrimSuffix(attr(n, "data-apibaseurl"), ":443") != api {
			return ""
		}
	}
	return number
}

// Oracle tenant codes and organization facets can identify a region rather
// than the company. Use only a specific name from the site's own metadata.
func oracleName(doc *html.Node) string {
	var name string
	for node := range doc.Descendants() {
		if node.Type != html.ElementNode {
			continue
		}
		if node.Data == "body" {
			break
		}
		if node.Data != "meta" || !strings.EqualFold(attr(node, "property"), "og:site_name") {
			continue
		}
		value := strings.Join(strings.Fields(attr(node, "content")), " ")
		value = strings.TrimSpace(strings.TrimSuffix(value, " Career Site"))
		if value == "" || len(value) > 120 || (name != "" && name != value) {
			return ""
		}
		switch core.Fold(value) {
		case "", "careers", "jobs", "career site", "candidate experience", "external", "career opportunities", "oracle recruiting", "external career site", "job search", "search jobs":
			return ""
		}
		name = value
	}
	return name
}

type oracleResult struct {
	Items []struct {
		Site   string `json:"SiteNumber"`
		Total  *int   `json:"TotalJobsCount"`
		Offset *int   `json:"Offset"`
		Jobs   []struct {
			ID          string `json:"Id"`
			Title       string `json:"Title"`
			Location    string `json:"PrimaryLocation"`
			Country     string `json:"PrimaryLocationCountry"`
			Description string `json:"ShortDescriptionStr"`
			Published   string `json:"PostedDate"`
			Work        string `json:"WorkplaceType"`
			Employer    string `json:"LegalEmployer"`
			End         string `json:"PostingEndDate"`
			Schedule    string `json:"JobSchedule"`
		} `json:"requisitionList"`
	} `json:"items"`
}

func (c *Client) oraclePage(ctx context.Context, b core.Board, offset int) (jobPage, error) {
	origin, site := oracleSite(b)
	raw := origin + "/hcmRestApi/resources/latest/recruitingCEJobRequisitions?onlyData=true&expand=requisitionList&finder=findReqs;siteNumber=" + site + ",limit=100,offset=" + strconv.Itoa(offset)
	hc := *c.Public
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	data, err := readAs(ctx, &hc, raw, "application/json", 8<<20)
	if err != nil {
		return jobPage{}, err
	}
	var res oracleResult
	if json.Unmarshal(data, &res) != nil || len(res.Items) != 1 {
		return jobPage{}, ErrFeed
	}
	item := res.Items[0]
	if item.Site != site || item.Total == nil || item.Offset == nil || *item.Offset != offset || item.Jobs == nil || len(item.Jobs) > 100 {
		return jobPage{}, ErrFeed
	}
	p := jobPage{total: *item.Total}
	for _, j := range item.Jobs {
		if !slug.MatchString(j.ID) {
			p.rows = append(p.rows, record{})
			continue
		}
		if postingEnded(j.End, time.Now()) {
			p.expired++
			continue
		}
		link := origin + "/hcmUI/CandidateExperience/en/sites/" + site + "/job/" + j.ID
		p.rows = append(p.rows, record{j.ID, core.Listing{Title: j.Title, URL: link, Company: j.Employer, Contract: contract(j.Schedule), Location: j.Location, Areas: addArea("", j.Country), Description: text(j.Description), Published: j.Published, Work: status(j.Work)}})
	}
	return p, nil
}
