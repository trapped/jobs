package find

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Some employers publish their listings on Ashby's hosted site without
// a Posting API feed. Only a missing feed can start a hosted-board scan.
// A denied, throttled, failed, malformed or empty feed is conclusive here.
func (c *Client) ashbyBoard(ctx context.Context, b core.Board, cursor Cursor) (Batch, error) {
	if cursor.Offset == 0 {
		endpoint := "https://api.ashbyhq.com/posting-api/job-board/" + url.PathEscape(b.Slug) + "?includeCompensation=true"
		client := *c.Public
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		data, e := read(ctx, &client, endpoint, 32<<20)
		if e == nil {
			return decodeBoard(data, b)
		}
		var s *statusError
		if !errors.As(e, &s) || s.code != http.StatusNotFound || !s.retryAfter.IsZero() {
			return Batch{}, e
		}
	}
	return c.nativeBoard(ctx, b, cursor)
}

type ashbyOrg struct {
	ID    string `json:"organizationId"`
	Slug  string `json:"hostedJobsPageSlug"`
	Name  string `json:"name"`
	Index bool   `json:"allowJobPostIndexing"`
	Demo  *bool  `json:"isDemoOrg"`
}

type ashbyRef struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Location string `json:"locationName"`
	Work     string `json:"workplaceType"`
	Type     string `json:"employmentType"`
}

type ashbySite struct {
	Org   ashbyOrg `json:"organization"`
	Board *struct {
		Stealth *bool `json:"stealthAccess"`
		Posts   []struct {
			ashbyRef
			Other []struct {
				Name string `json:"locationName"`
			} `json:"secondaryLocations"`
		} `json:"jobPostings"`
	} `json:"jobBoard"`
	Job *struct {
		ashbyRef
		Listed       bool     `json:"isListed"`
		Confidential *bool    `json:"isConfidential"`
		Body         string   `json:"descriptionHtml"`
		Other        []string `json:"secondaryLocationNames"`
		Deadline     string   `json:"applicationDeadline"`
	} `json:"posting"`
}

// Read the public page as data. Both the board and detail must name their
// own exact URL, production tenant and public indexing status.
func parseAshbySite(data []byte, link string) (ashbySite, []jobLD, bool) {
	var p ashbySite
	var records []jobLD
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return p, nil, false
	}
	var canonical, found bool
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "meta" && attr(n, "property") == "og:url":
			if canonical || attr(n, "content") != link {
				return p, nil, false
			}
			canonical = true
		case n.Data == "link" && attr(n, "rel") == "canonical" && attr(n, "href") != link:
			return p, nil, false
		case n.Data == "script" && n.FirstChild != nil && n.FirstChild.Type == html.TextNode:
			s := strings.TrimSpace(n.FirstChild.Data)
			if attr(n, "type") == "application/ld+json" {
				records = append(records, extract([]byte(s), 0)...)
			} else if strings.HasPrefix(s, "window.__appData = ") {
				if found || json.Unmarshal(literal([]byte(s), "window.__appData = "), &p) != nil {
					return p, nil, false
				}
				found = true
			}
		}
	}
	public := canonical && found && postingUUID.MatchString(p.Org.ID) && strings.TrimSpace(p.Org.Name) != "" &&
		p.Org.Demo != nil && !*p.Org.Demo && p.Org.Index && ashbyTenant.MatchString(p.Org.Slug)
	return p, records, public
}

func (v *visit) ashbyHosted(offset int) error {
	if offset == 0 {
		v.reads++ // Pace the request following the API response.
	}
	base := BoardURL(v.board)
	data, e := v.get(base)
	if e != nil {
		return e
	}
	site, evidence, ok := parseAshbySite(data, base)
	b := site.Board
	if !ok || site.Org.Slug != v.board.Slug || b == nil || b.Stealth == nil || *b.Stealth || site.Job != nil || len(evidence) != 0 || b.Posts == nil || len(b.Posts) > 5000 {
		return ErrFeed
	}
	seen := make(map[string]bool, len(b.Posts))
	for _, r := range b.Posts {
		if !postingUUID.MatchString(r.ID) || seen[r.ID] || strings.TrimSpace(r.Title) == "" {
			return ErrFeed
		}
		seen[r.ID] = true
	}
	lo, hi := v.window(offset, len(b.Posts))
	for _, r := range b.Posts[lo:hi] {
		link := base + "/" + r.ID
		data, e := v.detail(link)
		if e != nil {
			return e
		}
		if data == nil {
			continue
		}
		page, records, ok := parseAshbySite(data, link)
		if !ok || page.Board != nil || page.Job == nil || page.Org.ID != site.Org.ID || page.Org.Name != site.Org.Name || page.Org.Slug != site.Org.Slug || len(records) != 1 {
			v.batch.Page.Partial = true
			continue
		}
		j, ok := page.listing(link, r.ashbyRef, records[0])
		if !ok || len(r.Other) != len(page.Job.Other) {
			v.batch.Page.Partial = true
			continue
		}
		for i, area := range r.Other {
			if area.Name != page.Job.Other[i] {
				v.batch.Page.Partial = true
				ok = false
				break
			}
			j.Areas = addArea(j.Areas, area.Name)
		}
		if ok {
			v.record(r.ID, j)
		}
	}
	return nil
}

func (p ashbySite) listing(link string, ref ashbyRef, ld jobLD) (core.Listing, bool) {
	r := p.Job
	var key struct {
		Value string `json:"value"`
	}
	if r.ashbyRef != ref || !r.Listed || r.Confidential == nil || *r.Confidential || json.Unmarshal(ld.Identifier, &key) != nil ||
		key.Value != r.ID || ld.Employer.Name != p.Org.Name || ld.Title != r.Title || ld.Desc != r.Body || datePart(ld.Date) == "" {
		return core.Listing{}, false
	}
	if len(ld.Link) > 0 {
		var canonical string
		if json.Unmarshal(ld.Link, &canonical) != nil || canonical != link {
			return core.Listing{}, false
		}
	}
	j := ld.listing(link)
	if r.Deadline != "" {
		end, err := time.Parse(time.RFC3339, r.Deadline)
		if err != nil {
			return core.Listing{}, false
		}
		if !time.Now().Before(end) {
			return core.Listing{}, true
		}
		j.Expires = end.Add(-time.Nanosecond).UTC().Format(time.DateOnly)
	}
	if ld.Until != "" {
		if datePart(ld.Until) == "" {
			return core.Listing{}, false
		}
		if postingEnded(ld.Until, time.Now()) {
			return core.Listing{}, true
		}
		if j.Expires == "" || datePart(ld.Until) < j.Expires {
			j.Expires = datePart(ld.Until)
		}
	}
	if j.Location != ref.Location {
		j.Areas = addArea(j.Areas, j.Location)
	}
	j.Location = ref.Location
	if w := status(ref.Work); w != "unknown" {
		j.Work = w
	}
	if k := contract(ref.Type); k != "unknown" {
		j.Contract = k
	}
	return j, true
}
