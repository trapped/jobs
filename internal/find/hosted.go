package find

import (
	"bytes"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Each matched path is relative to the exact board. Do not follow an apply
// form, ad link, referral code, or cross-tenant redirect to collect details.
var (
	hiringThingPath = regexp.MustCompile(`^job/([1-9][0-9]{0,20})/[A-Za-z0-9_-]{1,290}/?$`)
	needleTotal     = regexp.MustCompile(`^Open Positions\s*\(\s*([0-9]{1,5})\s*\)$`)
	jobScorePath    = regexp.MustCompile(`^jobs/[a-zA-Z0-9_-]{1,290}-([a-zA-Z0-9_-]{22})$`)
	hostedToken     = regexp.MustCompile(`^([A-Za-z0-9_-]{5,64})/[a-zA-Z0-9_-]{1,290}/?$`)
	kulaPath        = regexp.MustCompile(`^([1-9][0-9]{0,20})-[a-zA-Z0-9_-]{1,290}$`)
	manatalPath     = regexp.MustCompile(`^job/([A-Z0-9]{6,20})$`)
	positionCount   = regexp.MustCompile(`^([0-9]{1,5}) Open Positions?$`)
)

type jobLink struct {
	id, url, title, location, work string
	canonical                      string
}

func iconLabel(n *html.Node, key string) string {
	for child := range n.Descendants() {
		if child.Data == "i" && class(child, key) {
			return nodeText(child.Parent)
		}
	}
	return ""
}

func hostedLinks(data []byte, b core.Board) ([]jobLink, int, string, error) {
	board := BoardURL(b)
	base, err := url.Parse(board)
	if err != nil {
		return nil, 0, "", ErrFeed
	}
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, 0, "", ErrFeed
	}
	if b.Provider == "hiringthing" || b.Provider == "ripplingats" {
		return hiringThingLinks(root, b)
	}
	if b.Provider == "careers" && octbrHost(b.Slug) {
		return octbrLinks(root, b)
	}
	total := -1
	var name string
	if b.Provider == "jazzhr" {
		root, total, name, err = jazzIndex(root, b)
		if err != nil {
			return nil, 0, "", err
		}
	}
	var links []jobLink
	seen := map[string]string{}
	for node := range root.Descendants() {
		if node.Type != html.ElementNode {
			continue
		}
		if b.Provider == "needle" {
			if node.Data == "title" && node.Parent != nil && node.Parent.Data == "head" {
				name, _ = strings.CutPrefix(nodeText(node), "Careers at ")
			}
			if node.Data == "h1" || node.Data == "h2" {
				if parts := needleTotal.FindStringSubmatch(nodeText(node)); parts != nil {
					total, _ = strconv.Atoi(parts[1])
				}
			}
		}
		if b.Provider == "jobscore" && node.Data == "h1" && class(node, "js-breadcrumb-title") {
			name, _ = strings.CutPrefix(nodeText(node), "Jobs at ")
		}
		if b.Provider == "manatal" {
			if node.Data == "h4" && class(node, "positions") {
				if match := positionCount.FindStringSubmatch(nodeText(node)); match != nil {
					total, _ = strconv.Atoi(match[1])
				}
			}
			if node.Data == "meta" && attr(node, "property") == "og:title" {
				name, _ = strings.CutSuffix(attr(node, "content"), " | Career Page")
			}
		}
		if node.Data != "a" {
			continue
		}
		u, e := base.Parse(attr(node, "href"))
		if e != nil {
			continue
		}
		suffix, ok := strings.CutPrefix(u.String(), board+"/")
		if !ok {
			continue
		}
		ref := jobLink{url: u.String()}
		switch b.Provider {
		case "needle":
			if !postingUUID.MatchString(suffix) {
				continue
			}
			for child := range node.Descendants() {
				if child.Data == "h4" {
					ref.title = nodeText(child)
					break
				}
			}
			if ref.title == "" {
				return nil, 0, "", ErrFeed
			}
			ref.id = suffix
		case "jobscore":
			match := jobScorePath.FindStringSubmatch(suffix)
			if match == nil {
				continue
			}
			ref.id, ref.title = match[1], nodeText(node)
		case "manatal":
			match := manatalPath.FindStringSubmatch(suffix)
			if match == nil {
				continue
			}
			ref.id, ref.title = match[1], nodeText(node)
		case "kula":
			match := kulaPath.FindStringSubmatch(suffix)
			if match == nil {
				continue
			}
			ref.id = match[1]
		case "jazzhr", "freshteam":
			match := hostedToken.FindStringSubmatch(suffix)
			if match == nil {
				continue
			}
			ref.id = match[1]
			if b.Provider == "jazzhr" {
				ref.title = nodeText(node)
				if node.Parent != nil && node.Parent.Parent != nil {
					ref.location = iconLabel(node.Parent.Parent, "fa-map-marker")
				}
			} else {
				ref.location = attr(node, "data-portal-location")
			}
		}
		if prev := seen[ref.id]; prev != "" {
			if prev != ref.url {
				return nil, 0, "", ErrFeed
			}
			continue
		}
		seen[ref.id] = ref.url
		links = append(links, ref)
	}
	if b.Provider == "jazzhr" && total >= 0 {
		if total != len(links) || total > 5000 {
			return nil, 0, "", ErrFeed
		}
		return links, total, name, nil
	}
	if b.Provider == "needle" {
		if total != len(links) || name == "" {
			return nil, 0, "", ErrFeed
		}
		return links, total, name, nil
	}
	if b.Provider != "manatal" {
		total = len(links)
	} else if total < 0 || name == "" || total < len(links) {
		return nil, 0, "", ErrFeed
	}
	if len(links) == 0 && !(b.Provider == "manatal" && total == 0) || total > 5000 {
		return nil, 0, "", ErrFeed
	}
	return links, total, name, nil
}

func manatalJob(data []byte, r jobLink, company string) (core.Listing, bool) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return core.Listing{}, false
	}
	page, _ := url.Parse(r.url)
	var body, title, meta string
	var related bool
	for n := range root.Descendants() {
		switch n.Data {
		case "h1":
			if class(n, "job-position-break") {
				title = nodeText(n)
			}
		case "meta":
			if attr(n, "property") == "og:title" {
				meta = attr(n, "content")
			}
		case "a":
			if attr(n, "href") == page.Path+"/apply" {
				related = true
			}
		case "div":
			if class(n, "redactor-styles") {
				body = nodeText(n)
			}
		}
	}
	if !related || title == "" || title != r.title || meta != title+" - "+company+" | Career Page" {
		return core.Listing{}, false
	}
	return core.Listing{URL: r.url, Title: title, Company: company, Location: iconLabel(root, "fa-map-marker-alt"), Description: body}, true
}

func (v *visit) hosted(offset int) error {
	board := BoardURL(v.board)
	endpoint := board
	if v.board.Provider == "manatal" && offset > 0 {
		if offset%20 != 0 {
			return ErrFeed
		}
		endpoint += "?page=" + strconv.Itoa(offset/20+1)
	}
	data, err := v.get(endpoint)
	if err != nil {
		return err
	}
	links, total, name, err := hostedLinks(data, v.board)
	if err != nil {
		return err
	}
	start, end := v.window(offset, total)
	if v.board.Provider == "manatal" {
		if len(links) != end-start {
			return ErrFeed
		}
	} else {
		links = links[start:end]
	}
	verifyEmployer := v.board.Provider == "jobscore" || v.board.Provider == "needle"
	for _, r := range links {
		if v.board.Provider == "jazzhr" && name != "" && r.title != "" && !PostedRole(core.Fold(r.title), r.title) {
			v.record(r.id, core.Listing{})
			continue
		}
		data, err := v.detail(r.url)
		if err != nil {
			return err
		}
		var j core.Listing
		var ok bool
		switch v.board.Provider {
		case "jazzhr":
			j, ok = jazzPosting(data, v.board, r, name)
		case "manatal":
			j, ok = manatalJob(data, r, name)
		case "freshteam":
			j, ok = postingDocument(data, r.url, false, board+"/"+r.id+"/")
		case "hiringthing", "ripplingats":
			j, ok = hiringThingJob(data, r, name)
		case "careers":
			j, r.id, ok = octbrJob(data, r, board, name)
			ok = ok && !slices.Contains(v.batch.Page.IDs, r.id)
		default:
			j, ok = officialPosting(data, r.url, false)
		}
		if !ok || verifyEmployer && (name == "" || core.Fold(name) != core.Fold(j.Company)) || (r.title != "" && core.Fold(r.title) != core.Fold(j.Title)) {
			v.batch.Page.Partial = true
			continue
		}
		if j.Location == "" {
			j.Location = r.location
		}
		v.record(r.id, j)
	}
	return nil
}
