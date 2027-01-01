package find

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Each reader reports the provider's total and the number of source rows,
// including any rejected entries. A partial response retains older postings.
type record struct {
	id  string
	job core.Listing
}
type jobPage struct {
	positioned bool // The response confirmed the requested first row.
	expired    int
	total      int
	rows       []record
}

// Record a contiguous window before filtering evergreen forms. Some
// readers check the first page again, then jump to the saved offset.
// Those repeated IDs must match the prefix already stored for this scan.
func (c *collection) window(total, through, resume int) {
	const limit = 15000
	repeated := len(c.batch.Ads) - (through - resume)
	if total > limit || through > limit || through < resume || repeated < 0 || repeated > min(resume, len(c.batch.Ads)) {
		return
	}
	ids := make([]string, len(c.batch.Ads))
	for i, ad := range c.batch.Ads {
		if len(ad.Native) > 200 {
			return
		}
		ids[i] = ad.Native
	}
	c.batch.Page = &Page{Total: total, RowOffset: resume, Prefix: ids[:repeated], IDs: ids[repeated:]}
}

func (c *Client) requisitions(ctx context.Context, b core.Board, resume int) (Batch, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var page func(context.Context, core.Board, int) (jobPage, error)
	delay := 500 * time.Millisecond
	switch b.Provider {
	case "successfactors":
		page = c.sapPage
		delay = 800 * time.Millisecond
	case "phenom":
		links, e := c.phenomLinks(ctx, b)
		if e != nil {
			return Batch{}, e
		}
		page = func(ctx context.Context, b core.Board, offset int) (jobPage, error) {
			return c.phenomPage(ctx, b, offset, links)
		}
	case "prospective":
		page = c.prospectivePage
	case "oracle":
		page = c.oraclePage
	case "smartrecruiters":
		page = c.smartPage
	default:
		return Batch{}, ErrFeed
	}
	dst := collect(b)
	total, offset := -1, 0
	skipped, repeated := false, false
	completeIDs := true
	checkpoint := func() {
		if completeIDs && dst.batch.Complete {
			dst.window(total, offset, resume)
		}
	}
	resumeLater := func() (Batch, error) {
		checkpoint()
		dst.batch.Complete = false
		dst.batch.NextOffset = offset
		dst.batch.Warning = fmt.Sprintf("Continuing at row %d of %d. Previous listings kept.", offset+1, total)
		return dst.finish()
	}
	const pagesPerVisit = 55
	for pageIndex := range pagesPerVisit {
		if offset > 0 {
			select {
			case <-ctx.Done():
				dst.batch.NextOffset = offset
				dst.batch.Failed(ctx.Err())
				return dst.finish()
			case <-time.After(delay):
			}
		}
		p, err := page(ctx, b, offset)
		if err != nil {
			if offset == 0 {
				return Batch{}, err
			}
			dst.batch.NextOffset = offset
			dst.batch.Failed(err)
			return dst.finish()
		}
		if offset == 0 {
			total = p.total
		}
		// Live indexes change between requests. A page at a confirmed
		// position can still supply jobs, but cannot prove any removals.
		positioned := p.positioned && offset > 0 || b.Provider == "smartrecruiters" && offset >= smartLimit
		if positioned && total != p.total && p.total >= offset+len(p.rows) && p.total <= 1000000 {
			total = p.total
			completeIDs = false
			dst.batch.Complete = false
			dst.batch.Warning = "Board totals changed during the read. Previous listings kept."
		}
		if total < 0 || total > 1000000 || p.total != total || len(p.rows)+p.expired > 200 {
			dst.batch.Warning = "Board totals changed during the read. Previous listings kept."
			break
		}
		if len(dst.batch.Ads)+len(p.rows) > 4000 {
			// A page can straddle the in-memory limit. Resume at the start
			// of that page so its remaining valid jobs cannot be skipped.
			return resumeLater()
		}
		completeIDs = completeIDs && p.expired == 0
		before := len(dst.batch.Ads)
		for _, r := range p.rows {
			dst.add(r.id, r.job)
		}
		offset += len(p.rows) + p.expired
		if offset > total {
			dst.batch.Warning = "Provider returned more rows than its stated total. Previous listings kept."
			break
		}
		// SAP can repeat a whole page of ties even with the correct
		// position. Tolerate one such page between productive pages.
		// add has already marked the scan incomplete for duplicate IDs.
		empty := p.expired == 0 && len(p.rows) > 0 && len(dst.batch.Ads) == before
		if empty {
			dst.batch.Warning = "A page repeated or had no valid jobs. Previous listings kept."
			if repeated || !p.positioned || !allSeen(dst.ids, p.rows) {
				break
			}
		}
		repeated = empty
		if offset == total {
			if skipped {
				checkpoint()
				dst.batch.Complete = false
				dst.batch.Warning = "Finished a resumed scan. Previous listings kept."
			}
			return dst.finish()
		}
		if len(p.rows)+p.expired == 0 {
			break
		}
		if offset < resume && resume < total {
			offset = resume
			skipped = true
		}
		// The provider cursor counts source rows. Repeated, invalid and
		// expired entries still occupy positions in a paginated feed.
		if len(dst.batch.Ads) >= 4000 || pageIndex+1 == pagesPerVisit {
			return resumeLater()
		}
	}
	dst.batch.Complete = false
	if dst.batch.Warning == "" {
		dst.batch.Warning = fmt.Sprintf("Read %d of %d. Previous listings kept.", len(dst.batch.Ads), total)
	}
	return dst.finish()
}

func allSeen(ids map[string]bool, rows []record) bool {
	for _, row := range rows {
		if !ids[row.id] {
			return false
		}
	}
	return true
}

var sapPath = regexp.MustCompile(`^/(?:[A-Za-z0-9_-]+/)?job/[^/]+/([0-9]{1,22})/?$`)
var sapCount = regexp.MustCompile(`(?i)([0-9,]+)(?:\s*[-–—]\s*|\s+to\s+)([0-9,]+)\s+of\s+([0-9,]+)`)
var sapCountDE = regexp.MustCompile(`\bErgebnisse ([0-9]+) (?:bis|–) ([0-9]+) von ([0-9]+)\b`)

func class(n *html.Node, key string) bool {
	return strings.Contains(" "+attr(n, "class")+" ", " "+key+" ")
}
func sapJob(host string, row *html.Node, locationColumn string) record {
	var r record
	for n := range row.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "a" && class(n, "jobTitle-link") && r.id == "":
			u := employerURL(host, attr(n, "href"))
			if u == nil {
				continue
			}
			m := sapPath.FindStringSubmatch(u.Path)
			if m != nil {
				r.id = m[1]
				r.job.Title = nodeText(n)
				r.job.URL = u.String()
			}
		case class(n, "colLocation") || strings.HasSuffix(attr(n, "id"), "-section-location-value"):
			r.job.Location = nodeText(n)
		case host == "jobs.swisscard.ch" && r.job.Location == "" && class(n, "jobLocation"):
			r.job.Location = nodeText(n)
		case locationColumn != "" && n.Data == "td" && attr(n, "headers") == locationColumn && r.job.Location == "":
			r.job.Location = nodeText(n)
		case r.job.Location == "" && strings.HasSuffix(attr(n, "id"), "-desktop-section-country-value"):
			// This is an explicit country field, never an address inferred
			// from a title or a URL. Prefer a city if one is available.
			r.job.Location = nodeText(n)
			switch r.job.Location {
			case "ES":
				r.job.Location = "Spain"
			case "PT":
				r.job.Location = "Portugal"
			}
		case class(n, "colDate"):
			if d, e := time.Parse("Jan 2, 2006", nodeText(n)); e == nil {
				r.job.Published = d.Format(time.DateOnly)
			}
		}
	}
	return r
}

func (c *Client) sapPage(ctx context.Context, b core.Board, offset int) (jobPage, error) {
	order := "referencedate&sortDirection=desc"
	// Lubrizol's date index serves pages from different snapshots.
	if b.Slug == "jobs.lubrizol.com" {
		order = "sort_title&sortDirection=asc"
	}
	endpoint := BoardURL(b) + "?q=&sortColumn=" + order + "&startrow=" + strconv.Itoa(offset) + "&locale=en_US"
	data, err := read(ctx, c.Public, endpoint, 4<<20)
	if err != nil {
		return jobPage{}, err
	}
	return parseSAP(data, b.Slug, offset)
}

func parseSAP(data []byte, host string, offset int) (jobPage, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return jobPage{}, ErrFeed
	}
	p := jobPage{total: -1}
	expected, tileSize, after := -1, -1, -1
	tiles := false
	var locationColumn string
	// A repeated label must agree with the first. A table number
	// is the last result, but the second tile number is a page size.
	// Desktop and mobile markup repeat each link. Count each vacancy once.
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case host == "careers.epfl.ch" && n.Data == "th" && attr(n, "id") == "hdrShifttype":
			// EPFL repurposes the shift column. Trust its current label.
			if nodeText(n) == "Location" {
				locationColumn = "hdrShifttype"
			}
		case class(n, "paginationLabel"), attr(n, "id") == "tile-search-results-label", n.Data == "table" && attr(n, "id") == "searchresults":
			if n.Data == "table" {
				locationColumn = ""
			}
			label := attr(n, "aria-label")
			if n.Data != "table" {
				label = nodeText(n)
			}
			m := sapCount.FindStringSubmatch(label)
			if m == nil && (host == "jobs.swisscard.ch" || host == "careers.sbb.ch") {
				m = sapCountDE.FindStringSubmatch(label)
			}
			if m == nil {
				continue
			}
			integer := func(s string) int { v, _ := strconv.Atoi(strings.ReplaceAll(s, ",", "")); return v }
			first, last, total := integer(m[1]), integer(m[2]), integer(m[3])
			size := last - offset
			if attr(n, "id") == "tile-search-results-label" {
				size = last
				tiles = true
			}
			if first != offset+1 || size < 1 || size > 200 || total > 1000000 ||
				expected >= 0 && (size != expected || total != p.total) {
				return jobPage{}, ErrFeed
			}
			expected, p.total, p.positioned = size, total, true
		case attr(n, "id") == "job-tile-list":
			if after >= 0 {
				return jobPage{}, ErrFeed
			}
			var e error
			after, e = strconv.Atoi(attr(n, "aria-rowcount"))
			if e != nil || after < 0 || after > 1000000 {
				return jobPage{}, ErrFeed
			}
			tileSize, e = strconv.Atoi(attr(n, "data-record-returned"))
			if e != nil || tileSize < 1 || tileSize > 200 {
				return jobPage{}, ErrFeed
			}
		case (n.Data == "tr" && class(n, "data-row")) || class(n, "job-row"):
			p.rows = append(p.rows, sapJob(host, n, locationColumn))
		}
	}
	// In the labeled layout aria-rowcount counts only the rows
	// following this page. In the older layout it includes this page.
	if tiles {
		if tileSize != expected || after < 0 || p.total != offset+tileSize+after {
			return jobPage{}, ErrFeed
		}
	} else if after >= 0 {
		if expected >= 0 && (tileSize != expected || offset+after != p.total) {
			return jobPage{}, ErrFeed
		}
		p.total, expected = offset+after, tileSize
	}
	if offset < 0 || p.total > 1000000 || p.total < offset+len(p.rows) || expected != len(p.rows) || len(p.rows) == 0 {
		return jobPage{}, ErrFeed
	}
	return p, nil
}

// A calendar date includes the whole day. An explicit offset carries its
// own instant. A missing deadline cannot establish that a role expired.
func postingEnded(end string, now time.Time) bool {
	if t, e := time.Parse(time.RFC3339, end); e == nil {
		return !now.Before(t)
	}
	t, e := time.Parse(time.DateOnly, end)
	return e == nil && !now.Before(t.AddDate(0, 0, 1))
}
