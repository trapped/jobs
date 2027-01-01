package find

import (
	"bytes"
	"context"
	"encoding/xml"
	"golang.org/x/net/html"
	"io"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

var (
	enIndex  = regexp.MustCompile(`^/sitemap-[a-f0-9]{8}-en\.xml$`)
	bayerJob = regexp.MustCompile(`^/([^/]+)/job/(JR[0-9]+)$`)
)

// Only accept literal links on the expected employer origin. No arbitrary
// links, locale alternates or nested indexes are followed.
func employerURL(host, raw string) *url.URL {
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		raw = "https://" + host + raw
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.Host != host || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || strings.ContainsAny(u.Path, "\\\r\n\t") || strings.Contains(u.Path, "..") || strings.Contains(strings.ToLower(u.EscapedPath()), "%2f") {
		return nil
	}
	return u
}

// Decode only loc inside url or sitemap. Ignoring alternate language links
// keeps even large multilingual indexes within the memory budget.
func sitemap(data []byte, kind string, visit func(string)) error {
	d := xml.NewDecoder(bytes.NewReader(data))
	depth, count := 0, 0
	root, entry := "urlset", "url"
	if kind == "index" {
		root, entry = "sitemapindex", "sitemap"
	}
	var item bool
	for {
		tok, err := d.Token()
		if err == io.EOF && depth == 0 && count > 0 {
			return nil
		}
		if err != nil {
			return ErrFeed
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch depth {
			case 1:
				if t.Name.Local != root || count > 0 {
					return ErrFeed
				}
			case 2:
				item = t.Name.Local == entry
			case 3:
				if item && t.Name.Local == "loc" {
					var s string
					if d.DecodeElement(&s, &t) != nil || len(s) > 2048 {
						return ErrFeed
					}
					depth--
					count++
					if count > 50000 {
						return ErrFeed
					}
					visit(strings.TrimSpace(s))
				}
			}
			if depth > 20 {
				return ErrFeed
			}
		case xml.EndElement:
			depth--
		}
	}
}

// An employer sitemap supplies navigation, never listing data. Only a
// single, structured JobPosting on an allowlisted job page can be stored.
func (c *Client) structuredBoard(ctx context.Context, b core.Board, resume int) (Batch, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	data, err := read(ctx, c.Public, "https://"+b.Slug+"/sitemap.xml", 4<<20)
	if err != nil {
		return Batch{}, err
	}
	if b.Slug == "jobs.bayer.com" {
		var child string
		err = sitemap(data, "index", func(s string) {
			if u := employerURL(b.Slug, s); u != nil && enIndex.MatchString(u.Path) && child == "" {
				child = u.String()
			}
		})
		if err != nil || child == "" {
			return Batch{}, ErrFeed
		}
		data, err = read(ctx, c.Public, child, 4<<20)
		if err != nil {
			return Batch{}, err
		}
	}
	type target struct{ id, link string }
	var targets []target
	seen := map[string]bool{}
	err = sitemap(data, "jobs", func(s string) {
		u := employerURL(b.Slug, s)
		if u == nil {
			return
		}
		var id string
		if b.Slug == "jobs.bayer.com" {
			if m := bayerJob.FindStringSubmatch(u.Path); m != nil {
				id = m[2]
			}
		} else if m := sapPath.FindStringSubmatch(u.Path); m != nil {
			id = m[1]
		}
		if id != "" && !seen[id] {
			seen[id] = true
			targets = append(targets, target{id, u.String()})
		}
	})
	if err != nil || len(targets) == 0 {
		return Batch{}, ErrFeed
	}
	if resume >= len(targets) {
		resume = 0
	}
	dst := collect(b)
	end := min(len(targets), resume+32)
	if end < len(targets) {
		dst.batch.NextOffset = end
	}
	if resume > 0 || end < len(targets) {
		dst.batch.Complete = false
		dst.batch.Warning = "Checking individual job pages in batches. Previous listings kept."
	}
	for i := resume; i < end; i++ {
		if i > resume {
			select {
			case <-ctx.Done():
				dst.batch.NextOffset = i
				dst.batch.Failed(ctx.Err())
				return dst.finish()
			case <-time.After(850 * time.Millisecond):
			}
		}
		target := targets[i]
		data, err = read(ctx, c.Public, target.link, 4<<20)
		if err != nil {
			dst.batch.Failed(err)
			if !dst.batch.RetryAfter.IsZero() {
				if len(dst.batch.Ads) == 0 {
					return Batch{}, err
				}
				dst.batch.NextOffset = i
				return dst.finish()
			}
			continue
		}
		var job core.Listing
		var ok bool
		if b.Provider == "successfactors" {
			job, ok = sapDetail(target.link, data)
		} else {
			job, ok, err = parsePage(target.link, data)
		}
		if !ok || err != nil || job.Description == "" {
			dst.batch.Complete = false
			continue
		}
		dst.add(target.id, job)
	}
	return dst.finish()
}

var siteLocation = regexp.MustCompile(`^[^,]{1,65},\s*[A-Z]{2}(?:,\s*[A-Z]{2,3},\s*[\w-]{3,15})?$`)

func sapDetail(link string, data []byte) (core.Listing, bool) {
	root, e := html.Parse(bytes.NewReader(data))
	if e != nil {
		return core.Listing{}, false
	}
	j, ok := sapDocument(link, root)
	return j, ok && j.Title != ""
}

const sapDate = "Mon Jan _2 15:04:05 UTC 2006"

func sapDocument(link string, root *html.Node) (core.Listing, bool) {
	j := core.Listing{URL: link}
	// Nestlé repeats the same marked fields for two layouts in one
	// JobPosting. Never concatenate these or choose between conflicts.
	repeated := strings.HasPrefix(link, "https://jobdetails.nestle.com/job/")
	var found bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		kind := attr(n, "itemtype")
		if kind != "https://schema.org/JobPosting" && kind != "http://schema.org/JobPosting" {
			continue
		}
		if found || !class(n, "jobDisplayShell") {
			return core.Listing{}, false
		}
		found = true
		for field := range n.Descendants() {
			if field.Type != html.ElementNode {
				continue
			}
			switch attr(field, "itemprop") {
			case "title":
				if repeated && j.Title != "" && attr(field, "data-careersite-propertyid") == "title" && j.Title == nodeText(field) {
					continue
				}
				if j.Title != "" {
					return core.Listing{}, false
				}
				j.Title = nodeText(field)
				if j.Title == "" {
					return core.Listing{}, false
				}
			case "description":
				// BASF wraps its body in several description elements,
				// including empty blocks above and below the actual text.
				if part := jobText(field); part != "" {
					if repeated && j.Description != "" {
						if attr(field, "data-careersite-propertyid") != "description" || j.Description != part+"\n" {
							return core.Listing{}, false
						}
						continue
					}
					j.Description += part + "\n"
				}
			case "datePosted":
				j.Published = nodeText(field)
				if posted, err := time.Parse(sapDate, attr(field, "content")); err == nil {
					j.Published = posted.Format(time.DateOnly)
				}
			case "validThrough":
				end, err := time.Parse(sapDate, attr(field, "content"))
				if err != nil || !time.Now().Before(end) {
					return core.Listing{}, false
				}
			case "hiringOrganization":
				j.Company = attr(field, "content")
			case "jobLocation":
				j.Location = nodeText(field)
			default:
				if field.Data == "span" && class(field, "rtltextaligneligible") && j.Location == "" {
					if v := nodeText(field); siteLocation.MatchString(v) {
						j.Location = v
					}
				}
			}
		}
	}
	j.Description = strings.TrimSpace(j.Description)
	return j, found && j.Description != ""
}
