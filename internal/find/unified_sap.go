package find

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	stdhtml "html"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// SuccessFactors Unified sites publish an empty search shell. The public
// search behind it uses page numbers, localized fields, and a different
// requisition ID from the legacy sitemap. Only these origins use this API.
func unifiedLocales(host string) []string {
	switch host {
	case "job.post.ch":
		return []string{"en_US", "de_DE", "fr_FR", "it_IT"}
	case "jobs.zkb.ch":
		return []string{"de_DE"}
	case "jobs.mobiliar.ch":
		return []string{"de_DE", "fr_FR", "it_IT"}
	case "jobs.worldline.com":
		return []string{"en_US"}
	case "careers.hexagon.com":
		return []string{"en_GB", "de_DE"}
	}
	return nil
}

type unifiedRole struct {
	ID        string   `json:"id"`
	Title     string   `json:"unifiedStandardTitle"`
	Slug      string   `json:"urlTitle"`
	Locales   []string `json:"supportedLocales"`
	Locations []string `json:"jobLocationShort"`
	Companies []string `json:"cust_brandCompanyJobSearch"`
	Work      []string `json:"custWorkMode"`
	Brand     string   `json:"brandUrl"`
	Start     string   `json:"unifiedStandardStart"`
	End       string   `json:"unifiedStandardEnd"`
}

var unifiedPath = regexp.MustCompile(`^(/PostKG|/payone|/Protekta|/Xpertcenter)?/job/[-a-zA-Z0-9_%&'()+.]{1,512}/([1-9][0-9]{0,20})-([a-z]{2}_[A-Z]{2})/$`)

func unifiedJobURL(host, id, raw string) bool {
	origin := host
	if host == "job.post.ch" && strings.HasPrefix(raw, "https://jobs.postfinance.ch/") {
		origin = "jobs.postfinance.ch"
	}
	u := employerURL(origin, raw)
	if u == nil || u.String() != raw || strings.Contains(u.Path, "/./") || strings.ContainsRune(u.Path, 0) {
		return false
	}
	m := unifiedPath.FindStringSubmatch(u.EscapedPath())
	if m == nil || m[2] != id || !slices.Contains(unifiedLocales(host), m[3]) {
		return false
	}
	switch m[1] {
	case "":
		return true
	case "/PostKG":
		return origin == "job.post.ch"
	case "/payone":
		return origin == "jobs.worldline.com"
	case "/Protekta", "/Xpertcenter":
		return origin == "jobs.mobiliar.ch"
	}
	return false
}

func unifiedDate(locale, s string) string {
	formats := map[string]string{"de_DE": "02.01.06", "fr_FR": "02/01/2006", "it_IT": "02/01/06", "en_US": "1/2/06", "en_GB": "02/01/2006"}
	if t, err := time.Parse(formats[locale], s); err == nil {
		return t.Format(time.DateOnly)
	}
	return ""
}

func (r unifiedRole) listing(b core.Board, locale string) (core.Listing, bool) {
	base := "https://" + b.Slug
	j := core.Listing{Title: stdhtml.UnescapeString(r.Title), Company: company(b), Published: unifiedDate(locale, r.Start), Expires: unifiedDate(locale, r.End)}
	if !postingNumber.MatchString(r.ID) || !slices.Contains(r.Locales, locale) || r.Title == "" || j.Published == "" || r.End != "" && j.Expires == "" {
		return core.Listing{}, false
	}
	switch r.Brand {
	case "", "default":
	case "PostFinance":
		if b.Slug != "job.post.ch" {
			return core.Listing{}, false
		}
		base = "https://jobs.postfinance.ch"
		j.Company = "PostFinance"
	case "PostKG", "payone", "Protekta", "Xpertcenter":
		base += "/" + r.Brand
	default:
		return core.Listing{}, false
	}
	j.URL = base + "/job/" + stdhtml.UnescapeString(r.Slug) + "/" + r.ID + "-" + locale + "/"
	if !unifiedJobURL(b.Slug, r.ID, j.URL) {
		return core.Listing{}, false
	}
	if b.Slug == "job.post.ch" && r.Brand != "PostFinance" && len(r.Companies) == 1 && r.Companies[0] != "" {
		j.Company = text(r.Companies[0])
	}
	if b.Slug == "jobs.worldline.com" && len(r.Work) == 1 {
		j.Work = status(r.Work[0])
	}
	for _, raw := range r.Locations {
		location := text(raw)
		if b.Slug == "job.post.ch" {
			// The country and code come last. Office entries also have
			// a city and region. Home office is a separate location.
			fields := strings.Split(location, "|")
			switch len(fields) {
			case 2:
				location = fields[0]
			case 3, 5:
				location = strings.Trim(fields[0]+", "+fields[len(fields)-2], ", ")
			default:
				return core.Listing{}, false
			}
		}
		j.Areas = addArea(j.Areas, location)
	}
	j.Location = j.Areas
	return j, j.Location != ""
}

// An ID can occur in several languages. Keep the first published translation,
// preferring English. Repeated IDs within a locale indicate a shifting index
// and must never provide evidence for withdrawing a missing posting.
func (c *Client) unifiedSAP(ctx context.Context, b core.Board, locales []string) (Batch, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	dst := collect(b)
	first := true
	for _, locale := range locales {
		seen := map[string]bool{}
		total := -1
		for page := 0; page < 50; page++ {
			if !first {
				select {
				case <-ctx.Done():
					dst.batch.Failed(ctx.Err())
					return dst.finish()
				case <-time.After(800 * time.Millisecond):
				}
			}
			first = false
			payload := fmt.Appendf(nil, `{"locale":%q,"pageNumber":%d,"sortBy":"date"}`, locale, page)
			data, err := c.index(ctx, "https://"+b.Slug+"/services/recruiting/v1/jobs", payload)
			if err != nil {
				if len(dst.batch.Ads) == 0 {
					return Batch{}, err
				}
				dst.batch.Failed(err)
				return dst.finish()
			}
			var result struct {
				Total *int `json:"totalJobs"`
				Jobs  []struct {
					Role unifiedRole `json:"response"`
				} `json:"jobSearchResult"`
			}
			if json.Unmarshal(data, &result) != nil || result.Total == nil || *result.Total < 0 || *result.Total > 500 || result.Jobs == nil ||
				total >= 0 && total != *result.Total || len(result.Jobs) != min(10, *result.Total-page*10) {
				dst.batch.Complete = false
				break
			}
			total = *result.Total
			for _, row := range result.Jobs {
				r := row.Role
				j, ok := r.listing(b, locale)
				if !ok || seen[r.ID] {
					dst.batch.Complete = false
					continue
				}
				seen[r.ID] = true
				if !dst.ids[r.ID] && !postingEnded(j.Expires, time.Now()) && j.Published <= time.Now().UTC().Format(time.DateOnly) {
					dst.add(r.ID, j)
				}
			}
			if (page+1)*10 >= total {
				break
			}
		}
	}
	if len(dst.batch.Ads) == 0 {
		return Batch{}, ErrFeed
	}
	return dst.finish()
}

// These sites publish an exact canonical URL and Open Graph title. Swiss
// Post repeats the rich-text body for alternate layouts. Its separate
// "description" field can contain only internal template placeholders.
func unifiedText(data []byte, b core.Board, id string, j core.Listing) (string, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil || !unifiedJobURL(b.Slug, id, j.URL) {
		return "", ErrFeed
	}
	// PostFinance leaves the standard shell empty and renders the
	// vacancy inside its own layout on the branded origin.
	finance := strings.HasPrefix(j.URL, "https://jobs.postfinance.ch/")
	var shell *html.Node
	canonical, title := false, false
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "link" && attr(n, "rel") == "canonical":
			link := attr(n, "href")
			if b.Slug == "jobs.mobiliar.ch" {
				link = stdhtml.UnescapeString(link)
			}
			if canonical || link != j.URL {
				return "", ErrFeed
			}
			canonical = true
		case n.Data == "meta" && attr(n, "property") == "og:title":
			if !sameTitle(attr(n, "content"), j.Title) {
				return "", ErrFeed
			}
			title = true
		case finance && attr(n, "id") == "search-wrapper" || !finance && class(n, "jobDisplayShell"):
			if shell != nil {
				return "", ErrFeed
			}
			shell = n
		}
	}
	if shell == nil || !canonical || !title {
		return "", ErrFeed
	}
	var parts []string
	for n := range shell.Descendants() {
		if n.Type != html.ElementNode || n.Data != "span" || !class(n, "rtltextaligneligible") {
			continue
		}
		if b.Slug == "jobs.worldline.com" || b.Slug == "careers.hexagon.com" {
			if attr(n, "itemprop") != "description" {
				continue
			}
		} else {
			if attr(n, "itemprop") != "" {
				continue
			}
			list := false
			for child := range n.Descendants() {
				if child.Data == "li" && child.Type == html.ElementNode {
					list = true
					break
				}
			}
			if !list {
				continue
			}
		}
		s := jobText(n)
		if s != "" && !strings.Contains(s, "[[") && !slices.Contains(parts, s) {
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 || b.Slug != "jobs.worldline.com" && len(parts) != 1 {
		return "", ErrFeed
	}
	return strings.Join(parts, "\n\n"), nil
}
