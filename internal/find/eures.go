package find

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	dom "golang.org/x/net/html"
)

// European Job Days is EURES' recruiting platform. Employers post jobs and
// receive applications here. Read only the public directory and job nodes.
const jobDaysURL = "https://europeanjobdays.eu/en/jobs"
const jobsPerPage = 15

var (
	jobDaysCount = regexp.MustCompile(`^Browse ([0-9]+) to ([0-9]+) of ([0-9,]+) results?$`)
	jobDaysID    = regexp.MustCompile(`^[1-9][0-9]{0,17}$`)
	jobDaysPath  = regexp.MustCompile(`^/en/job/[^./\\%?#\pC][^/\\%?#\pC]{0,399}$`)
)

func jobDaysLink(raw string) string {
	if strings.HasPrefix(raw, "/en/job/") {
		raw = "https://europeanjobdays.eu" + raw
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.Host != "europeanjobdays.eu" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !jobDaysPath.MatchString(u.Path) {
		return ""
	}
	u.RawPath = ""
	return u.String()
}

type euresRef struct {
	id, link, published string
}

// The listing is an index, never vacancy evidence. Confirm page boundaries
// and IDs so repeated first pages cannot advance the cursor.
func jobDaysIndex(raw []byte, page int) ([]euresRef, int, error) {
	doc, e := dom.Parse(bytes.NewReader(raw))
	if e != nil {
		return nil, 0, ErrFeed
	}
	total := -1
	var items []euresRef
	for n := range doc.Descendants() {
		if class(n, "listing__bar") {
			for h := range n.Descendants() {
				if !class(h, "heading") {
					continue
				}
				m := jobDaysCount.FindStringSubmatch(nodeText(h))
				if len(m) == 0 {
					continue
				}
				from, _ := strconv.Atoi(m[1])
				to, _ := strconv.Atoi(m[2])
				count, _ := strconv.Atoi(strings.ReplaceAll(m[3], ",", ""))
				if total >= 0 || count < 1 || count > 15000 || from != page*jobsPerPage+1 || to != min(from+jobsPerPage-1, count) || to < from {
					return nil, 0, ErrFeed
				}
				total = count
			}
		}
		if !class(n, "listing__main") {
			continue
		}
		for row := range n.Descendants() {
			if !class(row, "teaser-item") {
				continue
			}
			r := euresRef{id: attr(row, "data-history-node-id")}
			for field := range row.Descendants() {
				if field.Data == "a" && class(field.Parent, "heading") {
					r.link = jobDaysLink(attr(field, "href"))
				}
				if class(field, "field__value") && r.published == "" {
					if date, err := time.Parse("02/01/2006", nodeText(field)); err == nil {
						r.published = date.Format(time.DateOnly)
					}
				}
			}
			if !jobDaysID.MatchString(r.id) || r.published == "" {
				r.link = ""
			}
			items = append(items, r)
		}
	}
	if total < 1 || len(items) != min(jobsPerPage, total-page*jobsPerPage) {
		return nil, 0, ErrFeed
	}
	return items, total, nil
}

func jobDaysOffer(raw []byte, ref euresRef) (core.Listing, error) {
	doc, e := dom.Parse(bytes.NewReader(raw))
	if e != nil {
		return core.Listing{}, ErrFeed
	}
	var offer *dom.Node
	var canonical string
	for n := range doc.Descendants() {
		if n.Data == "link" && attr(n, "rel") == "canonical" {
			canonical = jobDaysLink(attr(n, "href"))
		}
		if n.Data == "article" && class(n, "type-job") {
			if offer != nil || attr(n, "id") != "node-"+ref.id {
				return core.Listing{}, ErrFeed
			}
			offer = n
		}
	}
	if offer == nil || canonical == "" || canonical != ref.link {
		return core.Listing{}, ErrFeed
	}
	job := core.Listing{URL: ref.link, Published: ref.published}
	positions := 0
	var content, details []string
	for block := range offer.ChildNodes() {
		header := class(block, "node-header")
		if !header && attr(block, "id") != "job-offer-description" {
			continue
		}
		for n := range block.Descendants() {
			if header && n.Data == "h1" {
				job.Title = html.UnescapeString(nodeText(n))
			}
			if !header && class(n, "node-main__content") {
				for el := range n.Descendants() {
					if class(el, "body") || class(el, "heading") {
						content = append(content, nodeText(el))
					}
				}
			}
			if !class(n, "field__label") && !class(n, "infobox__label") {
				continue
			}
			k := nodeText(n)
			for v := range n.Parent.ChildNodes() {
				if !class(v, "field__value") && !class(v, "infobox__value") {
					continue
				}
				value := html.UnescapeString(nodeText(v))
				switch {
				case header && k == "Offered by:":
					job.Company = value
				case header && k == "Workplace:":
					job.Location = value
				case header && k == "Number of positions:":
					positions, _ = strconv.Atoi(value)
				case !header && k == "Date of expiry:":
					for date := range v.Descendants() {
						if date.Data == "time" {
							stamp, _, _ := strings.Cut(attr(date, "datetime"), "T")
							if _, err := time.Parse(time.DateOnly, stamp); err == nil {
								job.Expires = stamp
							}
						}
					}
				case !header && k == "Work schedule:":
					job.Contract = contract(value)
				case !header && k == "Work location:":
					job.Work = status(value)
				// Job Days sometimes labels an annual amount as monthly.
				// Keep the original label for review. Never multiply it.
				case !header && (strings.HasPrefix(k, "Salary range") || k == "Language skills:" || k == "Contract type:"):
					if value != "" {
						details = append(details, k+" "+value)
					}
				}
			}
		}
	}
	if job.Title == "" || job.Company == "" || job.Location == "" || positions < 1 || job.Expires == "" || job.Expires < ref.published || len(content) < 2 {
		return core.Listing{}, ErrFeed
	}
	job.Description = strings.Join(append(details, content...), "\n\n")
	return Validate(job)
}

// One bounded page per visit. Never follow redirects, application links or
// links supplied in descriptions. A provider pause replays the same page.
func (c *Client) eures(ctx context.Context, b core.Board, page int) (Batch, error) {
	if page >= 1000 {
		return Batch{}, ErrFeed
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	client := *c.Public
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	link, indexPage := jobDaysURL, jobDaysIndex
	slovak := b.Slug == "slovakia"
	if slovak {
		link, indexPage = slovakSitemap, slovakIndex
	} else if page != 0 {
		link += "?page=" + strconv.Itoa(page)
	}
	index, err := read(ctx, &client, link, 2<<20)
	if err != nil {
		var gone *statusError
		if page > 0 && errors.As(err, &gone) && (gone.code == 404 || gone.code == 410) {
			return Batch{Page: &Page{Partial: true}}, nil
		}
		return Batch{}, err
	}
	refs, total, err := indexPage(index, page)
	if err != nil {
		if page > 0 {
			// The last page can disappear while we are reading earlier pages.
			// Start a fresh sweep without treating this as a complete one.
			return Batch{Page: &Page{Partial: true}}, nil
		}
		return Batch{}, err
	}
	batch := Batch{Page: &Page{Total: total}}
	links, ids := map[string]bool{}, map[string]bool{}
	today := time.Now().UTC()
	for _, ref := range refs {
		if ref.link == "" || links[ref.link] || ids[ref.id] {
			batch.Page.Partial = true
			continue
		}
		links[ref.link] = true
		select {
		case <-ctx.Done():
			return Batch{}, ErrFeed
		case <-time.After(time.Second):
		}
		data, err := read(ctx, &client, ref.link, 2<<20)
		if err != nil {
			var status *statusError
			if errors.As(err, &status) && status.code >= 300 && status.code < 400 {
				// Skip a moved posting without following a redirect or
				// abandoning the other detail pages in this inventory.
				batch.Page.Partial = true
				continue
			}
			if errors.As(err, &status) && (status.code == 404 || status.code == 410) {
				if ref.id == "" {
					batch.Page.Partial = true
				} else {
					ids[ref.id] = true
					batch.Page.IDs = append(batch.Page.IDs, ref.id)
				}
				continue
			}
			return Batch{}, err
		}
		var j core.Listing
		if slovak {
			j, ref.id, err = slovakOffer(data, ref.link)
		} else {
			j, err = jobDaysOffer(data, ref)
		}
		if err != nil || ref.id == "" || ids[ref.id] {
			batch.Page.Partial = true
			continue
		}
		ids[ref.id] = true
		batch.Page.IDs = append(batch.Page.IDs, ref.id)
		if postingEnded(j.Expires, today) || j.Published > today.Format(time.DateOnly) {
			continue
		}
		batch.Ads = append(batch.Ads, Ad{j, b.Provider + ":" + b.Slug, ref.id, 3})
	}
	end := page*jobsPerPage + len(refs)
	if end < total {
		batch.NextOffset = page + 1
		batch.Warning = fmt.Sprintf("Checked %d of %d offers. Sync in progress.", end, total)
	} else if page == 0 && !batch.Page.Partial {
		batch.Complete = true
	}
	return batch, nil
}
