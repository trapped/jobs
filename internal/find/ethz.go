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

// ETH's inventory includes the Swiss National Supercomputing Centre. Keep
// its exact department label so the shared board can be scoped to CSCS.
const cscsName = "CSCS - Swiss National Supercomputing Centre"

var (
	ethPath  = regexp.MustCompile(`^/job/view/JOPG_ethz_([A-Za-z0-9]{18})$`)
	ethCount = regexp.MustCompile(`^([1-9][0-9]{0,3}) offene Stellen?$`)
)

type ethPosition struct {
	id, details string
	job         core.Listing
}

func ethCard(a *html.Node) (ethPosition, bool) {
	var p ethPosition
	link := employerURL("jobs.ethz.ch", attr(a, "href"))
	if link == nil || link.RawPath != "" {
		return p, false
	}
	id := ethPath.FindStringSubmatch(link.Path)
	if id == nil {
		return p, false
	}
	p.id = id[1]
	p.job.URL = link.String()
	p.job.Company = "ETH Zurich"
	for n := range a.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "h3" && class(n, "job-ad__item__title"):
			p.job.Title = nodeText(n)
		case class(n, "job-ad__item__details"):
			p.details = nodeText(n)
			fields := strings.Split(p.details, ",")
			// Apprenticeships omit the workload. The last two fields are
			// the actual workplace (also outside Switzerland) and contract.
			if len(fields) != 2 && len(fields) != 3 {
				return p, false
			}
			p.job.Location = strings.TrimSpace(fields[len(fields)-2])
		case class(n, "job-ad__item__company"):
			date, dept, ok := strings.Cut(nodeText(n), "|")
			day, err := time.Parse("02.01.2006", strings.TrimSpace(date))
			if err != nil || !ok {
				return p, false
			}
			p.job.Published = day.Format(time.DateOnly)
			if strings.TrimSpace(dept) == cscsName {
				p.job.Company = cscsName
			}
		}
	}
	return p, p.job.Title != "" && p.job.Location != "" && p.job.Published != ""
}

func ethIndex(data []byte) ([]ethPosition, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFeed
	}
	var rows []ethPosition
	seen := map[string]bool{}
	total := 0
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "h2" {
			if m := ethCount.FindStringSubmatch(nodeText(n)); m != nil {
				if total != 0 {
					return nil, ErrFeed
				}
				total, _ = strconv.Atoi(m[1])
			}
		}
		if n.Data != "a" || !class(n, "job-ad__item__link") {
			continue
		}
		p, ok := ethCard(n)
		if !ok || seen[p.id] {
			return nil, ErrFeed
		}
		seen[p.id] = true
		rows = append(rows, p)
	}
	if total == 0 || total > 1000 || len(rows) != total {
		return nil, ErrFeed
	}
	return rows, nil
}

func (p ethPosition) posting(data []byte) (core.Listing, bool) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return core.Listing{}, false
	}
	var section *html.Node
	confirmed := false
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "h1" && class(n, "description__title") && attr(n, "id") == "job-title":
			// A second description section carries generic university
			// information. Only the vacancy has a titled section.
			if section != nil || n.Parent.Data != "section" || !class(n.Parent, "description") || nodeText(n) != p.job.Title {
				return core.Listing{}, false
			}
			section = n.Parent
		case n.Data == "a" && class(n, "application__button--link"):
			// Check the reference without following the application link.
			link, _, _ := strings.Cut(attr(n, "href"), "#")
			if link != "https://emea2.softfactors.com/job-opening/rgum-"+p.id {
				return core.Listing{}, false
			}
			confirmed = true
		}
	}
	if !confirmed || section == nil {
		return core.Listing{}, false
	}
	var parts []string
	details := false
	for n := range section.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "h4":
			if nodeText(n) == p.details {
				details = true
			}
		case n.Data == "div" && class(n, "description__paragraph"):
			if s := jobText(n); s != "" {
				parts = append(parts, s)
			}
		}
	}
	p.job.Description = strings.Join(parts, "\n\n")
	return p.job, details && len(parts) > 0
}

func (v *visit) ethZurich(offset int) error {
	data, err := v.get(BoardURL(v.board))
	if err != nil {
		return err
	}
	rows, err := ethIndex(data)
	if err != nil {
		return err
	}
	start, end := v.window(offset, len(rows))
	for _, r := range rows[start:end] {
		data, err := v.detail(r.job.URL)
		if err != nil {
			return err
		}
		j, ok := r.posting(data)
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(r.id, j)
	}
	return nil
}
