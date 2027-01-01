package find

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

const luccaBase = "https://jobs.world.luccasoftware.com/"

var (
	luccaJob   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,299}-([a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12})$`)
	luccaRange = regexp.MustCompile(`^([1-9][0-9]{0,6}(?:,[0-9]{3})?K?) *- *([1-9][0-9]{0,6}(?:,[0-9]{3})?K?) € (per year|par an)$`)
)

func luccaAnnual(raw string) core.Pay {
	m := luccaRange.FindStringSubmatch(raw)
	if m == nil {
		return core.Pay{}
	}
	amount := func(s string) float64 {
		n, k := strings.CutSuffix(s, "K")
		if strings.ContainsRune(n, ',') {
			if k || m[3] != "per year" || len(n) > 7 {
				return 0
			}
			n = strings.ReplaceAll(n, ",", "")
		}
		v, _ := strconv.Atoi(n)
		if k {
			v *= 1000
		}
		return float64(v)
	}
	return band(amount(m[1]), amount(m[2]), "EUR", "year")
}

// Lucca renders all job cards server-side. An incomplete index cannot
// establish that the previously observed offers have closed.
func luccaIndex(data []byte, slug string) ([]jobLink, string, error) {
	site := luccaBase + slug
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, "", ErrFeed
	}
	var rows []jobLink
	var name, canonical string
	offers, cards := 0, 0
	seen := map[string]bool{}
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "title":
			name = nodeText(n)
		case n.Data == "link" && attr(n, "rel") == "canonical":
			if canonical != "" {
				return nil, "", ErrFeed
			}
			canonical = attr(n, "href")
		case class(n, "jobBoard-offers"):
			offers++
		case class(n, "jobBoard-offers-item"):
			cards++
		case n.Data == "a" && class(n, "jobBoard-offers-item-link"):
			tail, ok := strings.CutPrefix(attr(n, "href"), "/"+slug+"/")
			match := luccaJob.FindStringSubmatch(tail)
			if !ok || match == nil || seen[match[1]] || nodeText(n) == "" || len(rows) >= 5000 {
				return nil, "", ErrFeed
			}
			seen[match[1]] = true
			rows = append(rows, jobLink{id: match[1], url: site + "/" + tail, title: nodeText(n)})
		}
	}
	if name == "" || canonical != site || offers != 1 || cards != len(rows) {
		return nil, "", ErrFeed
	}
	return rows, name, nil
}

func luccaPosting(data []byte, row jobLink, slug, company string) (core.Listing, bool) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return core.Listing{}, false
	}
	fields := map[string]string{}
	var link, canonical, name string
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "link" && attr(n, "rel") == "canonical":
			if canonical != "" {
				return core.Listing{}, false
			}
			canonical = attr(n, "href")
		case n.Data == "a" && class(n, "jobOffer-link"):
			link = attr(n, "href")
		case class(n, "jobOffer-article-company"):
			name = nodeText(n)
		}
		if key, ok := strings.CutPrefix(attr(n, "data-testid"), "job-offer-"); ok {
			if _, duplicate := fields[key]; duplicate {
				return core.Listing{}, false
			}
			if key == "description" || key == "expected-profile" {
				var buf bytes.Buffer
				// Lucca nests paragraphs in the marked paragraph. HTML5
				// closes the wrapper before the first block, so read the
				// section through its next heading in the same container.
				if n.Parent == nil || !class(n.Parent, "jobOffer-article-content") {
					return core.Listing{}, false
				}
				for part := n; part != nil; part = part.NextSibling {
					if part != n && (part.Data == "h2" || attr(part, "data-testid") != "") {
						break
					}
					if html.Render(&buf, part) != nil {
						return core.Listing{}, false
					}
				}
				fields[key] = text(buf.String())
			} else {
				fields[key] = nodeText(n)
			}
		}
	}
	if link != "/"+slug || canonical != row.url || name != company || fields["title"] != row.title || len(fields["description"]) < 30 || fields["location"] == "" {
		return core.Listing{}, false
	}
	j := core.Listing{URL: row.url, Title: row.title, Company: name, Location: fields["location"], Description: fields["description"], Contract: contract(fields["work-contract-text"])}
	if body := fields["expected-profile"]; body != "" {
		j.Description += "\n\n" + body
	}
	if pay := fields["salary-range"]; pay != "" {
		j.Description = "Pay · " + pay + "\n\n" + j.Description
		j.Pay = luccaAnnual(pay)
	}
	switch w := fields["remote-work"]; w {
	case "Partial remote working", "Télétravail partiel":
		j.Work = "hybrid"
	case "Présentiel":
		j.Work = "onsite"
	case "Full remote working", "Télétravail total":
		j.Work = "remote"
	default:
		j.Work = status(w)
	}
	// Labels identify the format. Offices in Spain and Germany can publish
	// in English with month-first dates and French with day-first dates.
	raw := fields["publication-date"]
	for _, layout := range []string{"On 1/2/2006", "Le 2/1/2006"} {
		if d, e := time.Parse(layout, raw); e == nil {
			j.Published = d.Format(time.DateOnly)
			break
		}
	}
	return j, true
}

func (v *visit) lucca(offset int) error {
	raw, err := v.get(BoardURL(v.board))
	if err != nil {
		return err
	}
	rows, name, err := luccaIndex(raw, v.board.Slug)
	if err != nil {
		return err
	}
	start, end := v.window(offset, len(rows))
	for _, r := range rows[start:end] {
		if !VacancyTitle(core.Fold(r.title)) {
			v.record(r.id, core.Listing{})
			continue
		}
		data, err := v.detail(r.url)
		if err != nil {
			return err
		}
		j, ok := luccaPosting(data, r, v.board.Slug, name)
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(r.id, j)
	}
	return nil
}
