package find

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Some branded Prospective career centers do not publish a medium feed.
// Their public indexes use German links even for French and Italian jobs.
// Only the language segment may differ in the canonical on the job page.
func prospectivePosting(data []byte, ref jobLink) (core.Listing, bool) {
	page, ok := readPostingMarkup(data, false)
	if !ok || page.conflictingURL || page.ogURL != "" && page.ogURL != page.canonical || len(page.job.Link) != 0 {
		return core.Listing{}, false
	}
	for _, lang := range []string{"offene-stellen", "emplois-vacantes", "posizioni-aperte", "job-vacancies"} {
		if page.canonical == strings.Replace(ref.url, "/offene-stellen/", "/"+lang+"/", 1) {
			j, ok := page.job.datedListing(page.canonical)
			j.Title = strings.Join(strings.Fields(text(j.Title)), " ")
			return j, ok && j.Title != "" && j.Location != ""
		}
	}
	return core.Listing{}, false
}

var insurancePath = regexp.MustCompile(`^offene-stellen/[a-z0-9+-]{1,250}/([a-f0-9-]{36})$`)
var jobPercentage = regexp.MustCompile(`^ (?:- )?(?:[0-9]{1,3}\s*[-–]\s*)?[0-9]{1,3}\s*%$`)

func swissInsurer(slug string) bool {
	return slug == "css-ch" || slug == "generali-ch" || slug == "swica"
}

func insuranceLinks(data []byte, site techSite) ([]jobLink, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFeed
	}
	list := "jobs-list"
	if site.slug == "swica" {
		list = "jobResults"
	}
	var refs []jobLink
	seen := map[string]bool{}
	total := -1
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "span" && class(n, "total") && class(n.Parent, "jobs-total") ||
			site.slug == "swica" && n.Data == "h1" && strings.HasSuffix(nodeText(n), " Stellen") {
			if total != -1 {
				return nil, ErrFeed
			}
			total, err = strconv.Atoi(strings.TrimSuffix(nodeText(n), " Stellen"))
			if err != nil || total < 1 || total > 100 {
				return nil, ErrFeed
			}
		}
		if n.Data != "a" || !inCollection(n, "id", list) {
			continue
		}
		link := attr(n, "href")
		if link == "#" && inCollection(n, "id", "pagination") {
			continue
		}
		path, ok := strings.CutPrefix(link, site.url)
		m := insurancePath.FindStringSubmatch(path)
		if !ok || m == nil || !postingUUID.MatchString(m[1]) || seen[m[1]] || len(seen) >= 100 {
			return nil, ErrFeed
		}
		ref := jobLink{id: m[1], url: link}
		if site.slug == "css-ch" && class(n, "job-title") {
			ref.title = nodeText(n)
		} else {
			for child := range n.Descendants() {
				if site.slug == "generali-ch" && class(child, "job-title") || site.slug == "swica" && child.Data == "h2" {
					if ref.title != "" {
						return nil, ErrFeed
					}
					ref.title = nodeText(child)
				}
			}
		}
		if ref.title == "" {
			return nil, ErrFeed
		}
		seen[m[1]] = true
		if !strings.HasPrefix(ref.title, "Spontanbewerbung ") {
			refs = append(refs, ref)
		}
	}
	if len(seen) != total || len(refs) == 0 {
		return nil, ErrFeed
	}
	return refs, nil
}

func insurancePosting(data []byte, site techSite, ref jobLink) (core.Listing, bool) {
	j, ok := prospectivePosting(data, ref)
	if !ok {
		return core.Listing{}, false
	}
	// Workload percentages can occur on just one of the two pages.
	switch site.slug {
	case "css-ch":
		employer := j.Company == "CSS Versicherung" || j.Company == "CSS"
		return j, employer && (j.Title == ref.title || jobPercentage.MatchString(strings.TrimPrefix(ref.title, j.Title)))
	case "generali-ch":
		employer := j.Company == "Generali Personenversicherung AG" || j.Company == "Generali Assurances"
		return j, employer && (j.Title == ref.title || jobPercentage.MatchString(strings.TrimPrefix(j.Title, ref.title)))
	case "swica":
		employer := j.Company == "SWICA Gesundheitsorganisation" || j.Company == "santé24"
		quotes := strings.NewReplacer("«", "\"", "»", "\"")
		return j, employer && quotes.Replace(j.Title) == quotes.Replace(ref.title)
	}
	return core.Listing{}, false
}
