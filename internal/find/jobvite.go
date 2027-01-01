package find

import (
	"bytes"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

const jobviteOrigin = "https://jobs.jobvite.com"

// Jobvite hosts several templates. A landing page may show a handful
// of featured jobs alongside a link to the real, unfiltered inventory.
func (c *Client) jobvite(ctx context.Context, b core.Board) (Batch, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	client := c.inventoryClient()
	dst := collect(b)
	base := BoardURL(b)
	target := base
	search := jobviteOrigin + "/" + b.Slug + "/search"
	page, total := 0, 0
	var preview map[string]bool
	var employer string
	for {
		if target != base {
			select {
			case <-ctx.Done():
				return Batch{}, ctx.Err()
			case <-time.After(time.Second):
			}
		}
		data, err := readAs(ctx, client, target, "text/html", 8<<20)
		if err != nil {
			return Batch{}, err
		}
		root, err := html.Parse(bytes.NewReader(data))
		if err != nil {
			return Batch{}, ErrFeed
		}
		before := len(dst.batch.Ads)
		info := dst.jobviteIndex(root)
		if employer != "" && employer != info.name {
			return Batch{}, ErrFeed
		}
		employer = info.name
		if info.more && !strings.HasPrefix(target, search) && info.name != "" && !info.empty {
			// A department preview may cap each category separately.
			// Read the same board's full list, never a filtered query.
			preview = dst.ids
			dst = collect(dst.board)
			target = search
			continue
		}
		if before == len(dst.batch.Ads) {
			if before > 0 || !dst.batch.Complete || info.list || info.paged || preview != nil {
				return Batch{}, ErrFeed
			}
			switch {
			case info.empty && info.name != "" && info.search && !info.featured && !info.link && (info.route == "" || target == base+"/"+info.route):
				return dst.finish()
			case target != base || info.empty:
				return Batch{}, ErrFeed
			case info.route != "":
				target = base + "/" + info.route
			case info.search && info.featured && info.name != "":
				target = search
			default:
				return Batch{}, ErrFeed
			}
			continue
		}
		if info.empty {
			dst.batch.Complete = false
		}
		if !info.paged {
			if page != 0 || target == search && len(dst.batch.Ads) >= 50 {
				dst.batch.Complete = false
			}
			break
		}
		// Only the unfiltered search template supplies an exact range.
		// Check both bounds, the unchanged total and every next-page link.
		end := len(dst.batch.Ads)
		if page == 0 {
			total = info.total
		}
		want := strconv.Itoa(before+1) + "-" + strconv.Itoa(end) + " of " + strconv.Itoa(total)
		next := search + "/?p=" + strconv.Itoa(page+1)
		switch {
		case !strings.HasPrefix(target, search) || !dst.batch.Complete || info.window != want || total < end:
			dst.batch.Complete = false
		case end == total:
			dst.batch.Complete = info.next == ""
		case info.next == next && page < 19:
			target = next
			page++
			continue
		default:
			dst.batch.Complete = false
		}
		break
	}
	for id := range preview {
		if !dst.ids[id] {
			dst.batch.Complete = false
		}
	}
	return dst.finish()
}

type jobvitePage struct {
	name, route, next, window                        string
	total                                            int
	paged, list, featured, search, link, empty, more bool
}

// Some Jobvite templates use scheme-relative links. Scope them to the
// provider's HTTPS origin before checking the exact tenant and job ID.
func jobviteHref(raw string) string {
	switch {
	case strings.HasPrefix(raw, "//jobs.jobvite.com/"):
		return "https:" + raw
	case strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//"):
		return jobviteOrigin + raw
	}
	return raw
}

func (c *collection) jobviteIndex(root *html.Node) jobvitePage {
	var p jobvitePage
	base := BoardURL(c.board) + "/"
	search := jobviteOrigin + "/" + c.board.Slug + "/search"
	var rows []*html.Node
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "title" && n.Parent.Data == "head":
			if name, ok := strings.CutSuffix(nodeText(n), " Careers"); ok && !strings.Contains(name, " | ") {
				name = strings.TrimSuffix(name, " -")
				if p.name != "" && p.name != name {
					c.batch.Complete = false
				}
				p.name = name
			}
		case n.Data == "form" && class(n, "jv-search-form") && strings.EqualFold(attr(n, "method"), "get"):
			if p.search || jobviteHref(attr(n, "action")) != search {
				c.batch.Complete = false
			}
			p.search = true
		case class(n, "jv-featured-job"):
			p.featured = true
		case n.Data == "p" && class(n, "jv-text-center") && nodeText(n) == "There are currently no open jobs.":
			if p.empty {
				c.batch.Complete = false
			}
			p.empty = true
		case class(n, "jv-pagination-text"):
			if p.window != "" {
				c.batch.Complete = false
			}
			p.window = nodeText(n)
			_, count, _ := strings.Cut(p.window, " of ")
			p.total, _ = strconv.Atoi(count)
		case n.Data == "a":
			href := jobviteHref(attr(n, "href"))
			if strings.HasPrefix(href, search+"?c=") && nodeText(n) == "Show More" {
				p.more = true
			}
			if strings.Contains(href, "/job/") {
				p.link = true
			}
			if class(n, "jv-pagination-next") {
				if p.next != "" {
					c.batch.Complete = false
				}
				p.next = href
			}
			if route, ok := strings.CutPrefix(href, base); ok {
				switch route {
				case "all", "alljobs", "viewall", "positions", "careers":
					if p.route != "" && p.route != route {
						c.batch.Complete = false
					}
					p.route = route
				}
			}
		case class(n, "jv-job-list"):
			p.list = true
			// HTML parsing moves non-table children of a tbody just
			// before the enclosing table. Only take that adjacent run.
			if n.Data == "table" {
				start := len(rows)
				for prev := n.PrevSibling; prev != nil; prev = prev.PrevSibling {
					if prev.Type == html.TextNode && strings.TrimSpace(prev.Data) == "" {
						continue
					}
					if prev.Data != "div" || !class(prev, "jv-job-item") {
						break
					}
					rows = append(rows, prev)
				}
				slices.Reverse(rows[start:])
			}
		case n.Data == "tr" || n.Data == "li" || n.Data == "div" && class(n, "tr"):
			for parent := range n.Ancestors() {
				if class(parent, "jv-job-list") {
					rows = append(rows, n)
					break
				}
			}
		}
		if attr(n, "rel") == "next" || strings.Contains(attr(n, "class"), "pagination") {
			p.paged = true
		}
	}
	if !p.list {
		return p
	}
	if company(c.board) == c.board.Slug && p.name != "" {
		c.board.Name = p.name
	}
	for _, row := range rows {
		if r, found := jobviteRow(c.board.Slug, row); found {
			c.add(r.id, r.job)
		}
	}
	return p
}

// The same cells occur in tables and cards. In the latter the link
// encloses the name and location. Reject conflicting or incomplete rows.
func jobviteRow(tenant string, row *html.Node) (record, bool) {
	var r record
	var header, location bool
	var name, link, heading *html.Node
	for n := range row.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "th" || class(n, "th") || class(row, "header") && class(n, "job-title"):
			header = true
		case n.Data == "a":
			if link != nil {
				return record{}, true
			}
			link = n
		case class(n, "jv-job-list-name") || class(n, "jv-job-list-item-name"):
			if name != nil {
				return record{}, true
			}
			name = n
			r.job.Title = nodeText(n)
			if r.job.Title == "Department / Job Title" {
				header = true
			}
		case n.Data == "h4":
			heading = n
		case class(n, "jv-job-list-location") || class(n, "jv-job-list-item-location"):
			value := nodeText(n)
			if !location {
				r.job.Location = value
				location = true
			} else if kind := contract(value); kind != "unknown" {
				r.job.Contract = kind
			}
		case class(n, "jv-job-contract-duration") || class(n, "jv-job-type"):
			r.job.Contract = contract(strings.TrimPrefix(nodeText(n), "Regular "))
		}
	}
	if link == nil && header {
		return record{}, false
	}
	if name == nil && heading != nil && location && row.Data == "li" {
		// The heading template puts a department in the location cell.
		name = heading
		r.job.Title, r.job.Location = nodeText(name), ""
	}
	if name == nil || link == nil || !(jobviteContains(link, name) || jobviteContains(name, link)) {
		return record{}, true
	}
	r.job.URL = jobviteHref(attr(link, "href"))
	r.id = jobviteID(tenant, r.job.URL)
	r.job.Work = workFromLocation(r.job.Location)
	return r, true
}

func jobviteContains(parent, child *html.Node) bool {
	for p := range child.Ancestors() {
		if p == parent {
			return true
		}
	}
	return false
}

func jobviteID(tenant, raw string) string {
	u := employerURL("jobs.jobvite.com", raw)
	if u == nil || u.RawPath != "" || raw != u.String() {
		return ""
	}
	id, ok := strings.CutPrefix(u.Path, "/"+tenant+"/job/")
	if !ok {
		id, ok = strings.CutPrefix(u.Path, "/careers/"+tenant+"/job/")
	}
	if !ok || !slug.MatchString(id) {
		return ""
	}
	return id
}
