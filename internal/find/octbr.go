package find

import (
	"encoding/json/v2"
	"regexp"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

const octbrSuffix = ".octbr.ai"

var (
	octbrPath  = regexp.MustCompile(`^/jobs/[a-z0-9][a-z0-9-]{0,184}-([a-zA-Z0-9]{6})$`)
	octbrTotal = regexp.MustCompile(`^We have ([1-9][0-9]{0,3}) open positions?$`)
	octbrID    = regexp.MustCompile(`^job-[1-9][0-9]{0,14}$`)
)

func octbrHost(host string) bool {
	tenant, ok := strings.CutSuffix(host, octbrSuffix)
	return ok && providerTenant.MatchString(tenant)
}

// The board prints a total independently of its links. A missing list,
// duplicate role token or inconsistent count cannot establish removals.
func octbrLinks(root *html.Node, b core.Board) ([]jobLink, int, string, error) {
	home := "https://" + b.Slug
	var heading, title string
	var canonical, og bool
	var total int
	var links []jobLink
	seen := map[string]bool{}
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "title":
			if title != "" {
				return nil, 0, "", ErrFeed
			}
			title = nodeText(n)
		case n.Data == "h1":
			if heading != "" {
				return nil, 0, "", ErrFeed
			}
			heading = nodeText(n)
		case n.Data == "link" && attr(n, "rel") == "canonical":
			if canonical || attr(n, "href") != home {
				return nil, 0, "", ErrFeed
			}
			canonical = true
		case n.Data == "meta" && attr(n, "property") == "og:url":
			if og || attr(n, "content") != home {
				return nil, 0, "", ErrFeed
			}
			og = true
		case n.Data == "p":
			if match := octbrTotal.FindStringSubmatch(nodeText(n)); match != nil {
				if total != 0 {
					return nil, 0, "", ErrFeed
				}
				total, _ = strconv.Atoi(match[1])
			}
		case n.Data == "a":
			href := attr(n, "href")
			if href == home {
				continue
			}
			path, local := strings.CutPrefix(href, home)
			token := octbrPath.FindStringSubmatch(path)
			name := nodeText(n)
			if !local || token == nil || seen[token[1]] || n.Parent.Data != "li" || name == "" || len(links) >= 5000 {
				return nil, 0, "", ErrFeed
			}
			seen[token[1]] = true
			links = append(links, jobLink{url: href, title: name})
		}
	}
	company, ok := strings.CutPrefix(title, "Careers - ")
	if !ok || company == "" || heading != title || !canonical || !og || total == 0 || total != len(links) {
		return nil, 0, "", ErrFeed
	}
	return links, total, company, nil
}

// Use the posting's stable native ID, not its editable URL slug.
func octbrJob(data []byte, r jobLink, board, name string) (core.Listing, string, bool) {
	page, ok := readPostingMarkup(data, true)
	ld := page.job
	var key struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	var link, home string
	if !ok || page.conflictingURL || page.canonical != r.url || page.ogURL != r.url || page.title != r.title+" - "+name ||
		json.Unmarshal(ld.Link, &link) != nil || link != r.url || ld.Title != r.title || ld.Employer.Name != name ||
		json.Unmarshal(ld.Employer.SameAs, &home) != nil || home+"/" != board ||
		json.Unmarshal(ld.Identifier, &key) != nil || key.Name != name || !octbrID.MatchString(key.Value) {
		return core.Listing{}, "", false
	}
	j, valid := ld.datedListing(r.url)
	return j, key.Value, valid
}
