package find

import (
	"bytes"
	"encoding/json/v2"
	"net/url"
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

const werecruitHost = "careers.werecruit.io"

var werecruitPath = regexp.MustCompile(`^([a-z0-9-]{1,310})-([a-f0-9]{6})$`)

type werecruitSite struct{ tenant, locale string }

func werecruitLookup(slug string) (werecruitSite, bool) {
	tenant, lang, _ := strings.Cut(slug, ".")
	if !providerTenant.MatchString(tenant) || (lang != "fr" && lang != "en") || tenant == "home" || tenant == "redirecttopage" {
		return werecruitSite{}, false
	}
	if tenant == "naver-labs-europe" && lang != "en" {
		return werecruitSite{}, false
	}
	return werecruitSite{tenant, lang}, true
}
func (s werecruitSite) path() string { return "/" + s.locale + "/" + s.tenant }
func (s werecruitSite) root() string { return "https://" + werecruitHost + s.path() }
func (s werecruitSite) offers() string {
	if s.locale == "en" {
		return "/offers/"
	}
	return "/offres/"
}
func werecruitBoard(u *url.URL) (core.Board, bool) {
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if u.Host != werecruitHost || u.RawPath != "" || len(parts) < 2 || len(parts) > 4 {
		return core.Board{}, false
	}
	lang := parts[0]
	if parts[1] == "naver-labs-europe" && (lang == "fr" || lang == "en-gb") {
		lang = "en"
	}
	b := core.Board{Provider: "werecruit", Slug: parts[1] + "." + lang}
	if _, ok := werecruitLookup(b.Slug); !ok {
		return core.Board{}, false
	}
	if len(parts) > 2 && parts[2] != "offers" && parts[2] != "offres" && !(len(parts) == 3 && parts[2] == "site-map") {
		return core.Board{}, false
	}
	if len(parts) == 4 && !werecruitPath.MatchString(parts[3]) {
		return core.Board{}, false
	}
	return b, true
}

type werecruitOwner struct {
	Kind string `json:"@type"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

func werecruitOrg(doc *html.Node) (werecruitOwner, bool) {
	var owner werecruitOwner
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "script" || attr(n, "type") != "application/ld+json" || n.FirstChild == nil {
			continue
		}
		var entry werecruitOwner
		if json.Unmarshal([]byte(n.FirstChild.Data), &entry) != nil {
			return owner, false
		}
		if entry.Kind != "Organization" {
			continue
		}
		if owner.Kind != "" || entry.Name == "" || entry.URL == "" {
			return owner, false
		}
		owner = entry
	}
	return owner, owner.Kind != ""
}

// The public site map contains the complete job section, including links
// absent from the initial widget. Other sections contain editorial pages,
// categories and navigation, none of which constitute an offer.
func (s werecruitSite) index(data []byte) (werecruitOwner, []jobLink, error) {
	doc, e := html.Parse(bytes.NewReader(data))
	if e != nil {
		return werecruitOwner{}, nil, ErrFeed
	}
	org, ok := werecruitOrg(doc)
	if !ok || s.tenant == "naver-labs-europe" && (org.Name != "NAVER LABS Europe" || org.URL != "https://europe.naverlabs.com") {
		return org, nil, ErrFeed
	}
	var offers *html.Node
	marked := false
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "a" && attr(n, "href") == s.path()+"/site-map" {
			marked = true
		}
		if n.Data != "h2" {
			continue
		}
		if t := nodeText(n); t == "Offers" && s.locale == "en" || t == "Offres" && s.locale == "fr" {
			if offers != nil {
				return org, nil, ErrFeed
			}
			offers = nextElement(n)
			if offers == nil || offers.Data != "ul" {
				return org, nil, ErrFeed
			}
		}
	}
	if !marked || offers == nil {
		return org, nil, ErrFeed
	}
	var refs []jobLink
	ids := map[string]bool{}
	for item := range offers.ChildNodes() {
		if item.Type != html.ElementNode {
			continue
		}
		if item.Data != "li" {
			return org, nil, ErrFeed
		}
		var n *html.Node
		for child := range item.Descendants() {
			if child.Type != html.ElementNode || child.Data != "a" {
				continue
			}
			if n != nil {
				return org, nil, ErrFeed
			}
			n = child
		}
		if n == nil {
			return org, nil, ErrFeed
		}
		raw := attr(n, "href")
		if page, ok := strings.CutPrefix(raw, "/"+s.locale+"/redirectToPage/"); ok && postingNumber.MatchString(page) {
			continue
		}
		slug, ok := strings.CutPrefix(raw, s.root()+s.offers())
		match := werecruitPath.FindStringSubmatch(slug)
		title := nodeText(n)
		if !ok || match == nil || ids[match[2]] || title == "" || len(refs) >= 5000 {
			return org, nil, ErrFeed
		}
		ids[match[2]] = true
		refs = append(refs, jobLink{id: match[2], title: title, url: raw})
	}
	// A missing list may be a temporary problem. Even companies with
	// no current roles normally retain a general application here.
	if len(refs) == 0 {
		return org, nil, ErrFeed
	}
	return org, refs, nil
}

func werecruitJob(data []byte, owner werecruitOwner, r jobLink) (core.Listing, bool) {
	j, ok := officialPosting(data, r.url, false)
	if !ok || core.Fold(j.Title) != core.Fold(r.title) {
		return core.Listing{}, false
	}
	doc, e := html.Parse(bytes.NewReader(data))
	if e != nil {
		return core.Listing{}, false
	}
	org, ok := werecruitOrg(doc)
	if !ok || org != owner {
		return core.Listing{}, false
	}
	var heading string
	form := false
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "h1" {
			if heading != "" {
				return core.Listing{}, false
			}
			heading = nodeText(n)
		}
		if n.Data != "form" || attr(n, "id") != "form" || attr(n, "action") != r.url || !strings.EqualFold(attr(n, "method"), "post") {
			continue
		}
		for child := range n.Descendants() {
			if child.Data == "button" && attr(child, "type") == "submit" && attr(child, "id") == "submit-button" {
				for _, a := range child.Attr {
					if a.Key == "disabled" || a.Key == "aria-disabled" && a.Val == "true" {
						return core.Listing{}, false
					}
				}
				form = true
			}
		}
	}
	// The site's Organization identifies the parent. hiringOrganization
	// can be an individual group company and must remain the employer.
	for place := range strings.SplitSeq(j.Location, " / ") {
		country := place
		if i := strings.LastIndex(place, ", "); i >= 0 {
			country = place[i+2:]
		}
		if len(country) == 2 {
			j.Areas = addArea(j.Areas, country)
		}
	}
	return j, form && heading != "" && core.Fold(heading) == core.Fold(j.Title)
}

func (v *visit) werecruit(offset int) error {
	site, ok := werecruitLookup(v.board.Slug)
	if !ok {
		return ErrURL
	}
	page, e := v.get(site.root() + "/site-map")
	if e != nil {
		return e
	}
	org, refs, e := site.index(page)
	if e != nil {
		return e
	}
	start, end := v.window(offset, len(refs))
	for _, r := range refs[start:end] {
		if !PostedRole(core.Fold(r.title), r.title) {
			v.record(r.id, core.Listing{})
			continue
		}
		data, e := v.detail(r.url)
		if e != nil {
			return e
		}
		j, ok := werecruitJob(data, org, r)
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(r.id, j)
	}
	return nil
}
