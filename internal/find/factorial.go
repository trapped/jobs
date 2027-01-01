package find

import (
	"bytes"
	stdhtml "html"
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Factorial moved the international tenant sites to factorial.com. Keep
// the stored handle so a discovery on either domain shares one board,
// posting history, lease and cursor. The Spanish namespace is distinct.
func factorialHandle(host string) string {
	if host == "careers.factorial.com" {
		return host
	}
	tenant, base, ok := strings.Cut(host, ".")
	if !ok || !providerTenant.MatchString(tenant) {
		return ""
	}
	switch base {
	case "factorial.com", "factorialhr.com":
		return tenant + ".factorialhr.com"
	case "factorial.es":
		return host
	}
	return ""
}

func factorialHost(key string) string {
	if tenant, ok := strings.CutSuffix(key, ".factorialhr.com"); ok && providerTenant.MatchString(tenant) {
		return tenant + ".factorial.com"
	}
	return key
}

var factorialID = regexp.MustCompile(`-([1-9][0-9]{0,20})$`)

func factorialWork(s string) string {
	switch core.Fold(s) {
	case "presencial":
		return "onsite"
	case "remoto", "en remoto":
		return "remote"
	case "hibrido":
		return "hybrid"
	}
	return status(s)
}

func factorialCard(n *html.Node, host string, hosted bool) (jobLink, bool) {
	raw := attr(n, "data-job-postings-url")
	link := localLink(host, raw, "/job_posting/")
	id := factorialID.FindStringSubmatch(link)
	if id == nil || hosted && (raw != link || !inCollection(n, "id", "jobs") || attr(n, "data-controller") != "job-postings") {
		return jobLink{}, false
	}
	r := jobLink{id: id[1], url: link}
	if n.Parent != nil && n.Parent.Parent != nil {
		for el := range n.Parent.Parent.Descendants() {
			if el.Data == "h3" {
				r.location = nodeText(el)
				break
			}
		}
	}
	linked := false
	for el := range n.Descendants() {
		switch el.Data {
		case "a":
			if attr(el, "href") != link {
				return jobLink{}, false
			}
			linked = true
		case "span":
			if r.title == "" {
				r.title = nodeText(el)
			}
		case "div":
			if work := factorialWork(nodeText(el)); work != "unknown" {
				r.work = work
			}
		}
	}
	if r.work == "" && attr(n, "data-is-remote") == "true" {
		r.work = "remote"
	}
	return r, r.title != "" && (linked || !hosted)
}

// A missing or empty jobs widget is ambiguous. A page may link to
// another recruiting system instead of publishing an inventory here.
func factorialIndex(data []byte, host string) (string, []jobLink, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return "", nil, ErrFeed
	}
	var title, meta string
	var rows []jobLink
	seen := map[string]bool{}
	links := 0
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "title":
			if n.Parent != nil && n.Parent.Data == "head" {
				title = nodeText(n)
			}
		case "meta":
			if attr(n, "property") == "og:title" {
				meta = strings.TrimSpace(stdhtml.UnescapeString(attr(n, "content")))
			}
		case "link":
			if attr(n, "rel") == "canonical" && strings.TrimSuffix(attr(n, "href"), "/") != "https://"+host {
				return "", nil, ErrFeed
			}
		case "a":
			if strings.Contains(attr(n, "href"), "/job_posting/") {
				links++
			}
		case "li":
			if !class(n, "job-offer-item") && attr(n, "data-job-postings-url") == "" {
				continue
			}
			if attr(n, "data-job-postings-url") == "" {
				switch core.Fold(nodeText(n)) {
				case "open application apply now", "candidatura espontanea inscribete ahora", "initiativbewerbung jetzt bewerben":
					continue
				}
			}
			r, ok := factorialCard(n, host, true)
			if !ok || seen[r.id] || len(rows) >= 4000 {
				return "", nil, ErrFeed
			}
			seen[r.id] = true
			rows = append(rows, r)
		}
	}
	if len(rows) == 0 || len(rows) != links || title != meta {
		return "", nil, ErrFeed
	}
	for _, suffix := range []string{" - Job offers, offices and team", " - Ofertas de empleo, oficinas y equipo", " - Stellenangebote, Büros und Team"} {
		if name, ok := strings.CutSuffix(title, suffix); ok && strings.TrimSpace(name) != "" {
			return name, rows, nil
		}
	}
	return "", nil, ErrFeed
}

// Mobile and desktop copies of the same attributes can appear together.
// The location is marked separately from the team and contract badges.
func factorialAttribute(n *html.Node, j *core.Listing, salary *string) bool {
	s := nodeText(n)
	for child := range n.ChildNodes() {
		if child.Data == "span" && class(child, "self-start") {
			if prefix, rest, found := strings.Cut(s, " ("); found && strings.HasSuffix(rest, ")") {
				if work := factorialWork(prefix); work != "unknown" {
					j.Work = work
					s = strings.TrimSuffix(rest, ")")
				}
			} else if work := factorialWork(s); work != "unknown" {
				j.Work = work
			}
			if j.Location != "" && j.Location != s {
				return false
			}
			j.Location = s
			return true
		}
	}
	switch core.Fold(s) {
	case "intern", "internship", "practicas", "praktikum":
		j.Contract = "internship"
	case "temporary", "temporal":
		if j.Contract != "internship" {
			j.Contract = "temporary"
		}
	case "full time", "jornada completa", "vollzeit":
		if j.Contract == "" {
			j.Contract = "full-time"
		}
	case "part time", "jornada parcial", "media jornada", "teilzeit":
		if j.Contract == "" {
			j.Contract = "part-time"
		}
	default:
		if strings.ContainsAny(s, "€£$") && strings.ContainsAny(s, "0123456789") {
			if *salary != "" && *salary != s {
				return false
			}
			*salary = s
		}
	}
	return true
}

func factorialPosting(data []byte, r jobLink, name string) (core.Listing, bool) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return core.Listing{}, false
	}
	j := core.Listing{URL: r.url, Title: r.title, Company: name, Work: r.work}
	_, slug, _ := strings.Cut(r.url, "/job_posting/")
	var heading, salary string
	var apply, back bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "link":
			if attr(n, "rel") == "canonical" && attr(n, "href") != r.url {
				return j, false
			}
		case "a":
			href := attr(n, "href")
			if strings.HasPrefix(href, "/apply/") {
				if href != "/apply/"+slug {
					return j, false
				}
				apply = true
			}
			if href == "/#jobs" {
				back = true
			}
		case "h1":
			if heading == "" {
				heading = nodeText(n)
			}
		case "div":
			if class(n, "styledText") {
				if j.Description != "" {
					return j, false
				}
				j.Description = jobText(n)
			}
		case "li":
			if class(n, "items-center") && class(n, "border-b") && !factorialAttribute(n, &j, &salary) {
				return j, false
			}
		}
	}
	if !apply || !back || heading != r.title || len(j.Description) < 30 {
		return j, false
	}
	if j.Location == "" {
		j.Location = r.location
	}
	if salary != "" {
		j.Pay = core.PostedPayRange(salary)
		j.Description = salary + "\n\n" + j.Description
	}
	return j, true
}

func (v *visit) factorial(offset int) error {
	data, err := v.get(BoardURL(v.board))
	if err != nil {
		return err
	}
	name, rows, err := factorialIndex(data, factorialHost(v.board.Slug))
	if err != nil {
		return err
	}
	start, end := v.window(offset, len(rows))
	for _, r := range rows[start:end] {
		if !PostedRole(core.Fold(r.title), r.title) {
			v.record(r.id, core.Listing{})
			continue
		}
		body, e := v.detail(r.url)
		if e != nil {
			return e
		}
		job, ok := factorialPosting(body, r, name)
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(r.id, job)
	}
	return nil
}
