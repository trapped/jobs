package find

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Summary feeds can prove that a role is open without returning its body.
// A detail read can verify text or an explicit withdrawal for that posting.
// It cannot create an opening, refresh its clock or follow an apply link.
func SupportsDescription(source string) bool {
	provider, _, _ := strings.Cut(source, ":")
	return provider == "smartrecruiters" || provider == "workday" || provider == "successfactors" || provider == "jobvite"
}

func (c *Client) Description(ctx context.Context, b core.Board, id string, j core.Listing) (string, error) {
	if !ValidBoard(b) || !strings.HasPrefix(j.URL, "https://") || j.Title == "" {
		return "", ErrFeed
	}
	raw := j.URL
	// Workday returns HTTP 200 with a navigation widget when JSON is
	// preferred. Request only the representation validated by each reader.
	accept := "text/html"
	var parse func([]byte, core.Board, string, core.Listing) (string, error)
	switch b.Provider {
	case "jobvite":
		if id == "" || jobviteID(b.Slug, raw) != id {
			return "", ErrFeed
		}
		parse = jobviteText
	case "smartrecruiters":
		if !postingNumber.MatchString(id) || raw != BoardURL(b)+"/"+id {
			return "", ErrFeed
		}
		raw = "https://api.smartrecruiters.com/v1/companies/" + b.Slug + "/postings/" + id
		accept = "application/json"
		parse = smartText
	case "workday":
		if !strings.HasPrefix(raw, BoardURL(b)+"/job/") || !workdayLink(b, id, raw) {
			return "", ErrFeed
		}
		shard := workdayOrigin(b).shard
		if err := reserveRequest(ctx, c.recovery.gate(shard), 10*time.Second); err != nil {
			return "", err
		}
		parse = workdayText
	case "successfactors":
		if len(unifiedLocales(b.Slug)) > 0 {
			if !unifiedJobURL(b.Slug, id, raw) {
				return "", ErrFeed
			}
			parse = unifiedText
			break
		}
		u := employerURL(b.Slug, raw)
		if u == nil || !postingNumber.MatchString(id) {
			return "", ErrFeed
		}
		if m := sapPath.FindStringSubmatch(u.Path); len(m) != 2 || m[1] != id {
			return "", ErrFeed
		}
		parse = sapText
	default:
		return "", ErrFeed
	}
	data, err := readAs(ctx, c.inventoryClient(), raw, accept, 4<<20)
	if err != nil {
		return "", err
	}
	body, err := parse(data, b, id, j)
	if err != nil {
		return "", err
	}
	if len(body) < 30 || strings.ContainsRune(body, 0) {
		return "", ErrFeed
	}
	return Short(body, 24000), nil
}

type smartSection struct {
	Text string `json:"text"`
}
type smartDetail struct {
	smartPosting
	Link string `json:"postingUrl"`
	Ad   struct {
		Sections struct {
			Description    smartSection `json:"jobDescription"`
			Qualifications smartSection `json:"qualifications"`
			More           smartSection `json:"additionalInformation"`
			About          smartSection `json:"companyDescription"`
		} `json:"sections"`
	} `json:"jobAd"`
}

func sameTitle(a, b string) bool {
	return strings.Join(strings.Fields(a), " ") == b
}

func smartText(data []byte, b core.Board, id string, j core.Listing) (string, error) {
	var r smartDetail
	if json.Unmarshal(data, &r) != nil || r.Active == nil || r.Visibility != "PUBLIC" || r.ID != id || !sameTitle(r.Title, j.Title) ||
		!strings.EqualFold(b.Slug, r.Company.Identifier) || smartCompany(b.Slug, r.Company.Name, r.Fields) != j.Company ||
		r.Location.String() != j.Location || r.Published != j.Published || offerDate(r.Published).IsZero() {
		return "", ErrFeed
	}
	u := employerURL("jobs.smartrecruiters.com", r.Link)
	if u == nil {
		return "", ErrFeed
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(parts) != 2 || !strings.EqualFold(parts[0], b.Slug) || (parts[1] != id && !strings.HasPrefix(parts[1], id+"-")) {
		return "", ErrFeed
	}
	// An expired advert can still return a full description with 200.
	// Only an explicit false on the matching public advert is definitive.
	if !*r.Active {
		return "", ErrPostingInactive
	}
	s := r.Ad.Sections
	desc, about := text(s.Description.Text), text(s.About.Text)
	qualifications, more := text(s.Qualifications.Text), text(s.More.Text)
	if desc == "" && qualifications == "" && more == "" {
		// A combined advert can appear entirely in the company field.
		// Require a separate heading, a lead that names this exact role
		// and a substantive body. Company boilerplate alone is insufficient.
		const heading = "\nJob Description\n"
		company, role, ok := strings.Cut("\n"+about, heading)
		lead, details, _ := strings.Cut(role, "\n")
		title := core.Fold(j.Title)
		if !ok || strings.Contains("\n"+role+"\n", heading) || len(details) < 30 ||
			title == "" || !strings.Contains(" "+core.Fold(lead)+" ", " "+title+" ") {
			return "", ErrFeed
		}
		return strings.TrimSpace(role + "\n" + strings.TrimSpace(company)), nil
	}
	if len(desc) < 30 {
		return "", ErrFeed
	}
	return strings.TrimSpace(strings.Join([]string{desc, qualifications, more, about}, "\n")), nil
}

// A canonical link may add a locale or omit the location segment. Neither
// change can move a Workday posting across boards or requisition IDs.
func workdayLink(b core.Board, id, raw string) bool {
	s := workdayOrigin(b)
	u := employerURL(s.host, raw)
	if u == nil || !slug.MatchString(id) {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if s.shared.language != "" {
		if len(parts) < 6 || parts[0] != s.shared.language || parts[1] != "recruiting" || parts[2] != s.tenant {
			return false
		}
		parts = parts[3:]
	} else if locale.MatchString(parts[0]) {
		parts = parts[1:]
	}
	if len(parts) < 3 || len(parts) > 4 || parts[0] != s.name || parts[1] != "job" || parts[2] == "." || parts[2] == "" {
		return false
	}
	return strings.HasSuffix(parts[len(parts)-1], "_"+id)
}

// The page's canonical link loses the tenant on shared hosts. Verify
// the tenant-specific permalink and the complete posting slug as well.
// Workday can append a sequence to the URL while retaining the base
// requisition in JobPosting. Never strip that sequence from the cache key.
func workdayIdentity(b core.Board, id string, j core.Listing, canonical, permalink string, r jobLD) bool {
	var key struct {
		Value string `json:"value"`
		Name  string `json:"name"`
	}
	if json.Unmarshal(r.Identifier, &key) != nil {
		return false
	}
	s := workdayOrigin(b)
	shared := s.shared.language != ""
	if !shared && !workdayLink(b, id, canonical) {
		return false
	}
	// A conventional tenant host and matching ID are sufficient.
	if !shared && key.Value == id {
		return true
	}
	if key.Value != id {
		sequence, ok := strings.CutPrefix(id, key.Value+"-")
		if !ok || !slug.MatchString(key.Value) || !postingNumber.MatchString(sequence) || len(sequence) > 3 || !sameTitle(key.Name, j.Title) {
			return false
		}
	}
	public, link, listing := employerURL(s.host, canonical), employerURL(s.host, permalink), employerURL(s.host, j.URL)
	if public == nil || link == nil || listing == nil || !workdayLink(b, id, permalink) || path.Base(public.Path) != path.Base(listing.Path) {
		return false
	}
	if shared {
		// Local subsidiaries publish under distinct legal names.
		brand := s.shared.brand
		return (brand == "" || r.Employer.Name == brand || strings.HasPrefix(r.Employer.Name, brand+" ")) && link.Path == listing.Path &&
			public.Path == "/"+s.shared.canonical+"/job/"+path.Base(listing.Path)
	}
	// The provider adds a locale to the link in the page metadata.
	dir, rest, _ := strings.Cut(strings.TrimPrefix(link.Path, "/"), "/")
	return link.Path == listing.Path || locale.MatchString(dir) && "/"+rest == listing.Path
}

func workdayText(data []byte, b core.Board, id string, j core.Listing) (string, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return "", ErrFeed
	}
	var jobs []jobLD
	var canonical, permalink string
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "link" && attr(n, "rel") == "canonical" {
			if canonical != "" || attr(n, "href") == "" {
				return "", ErrFeed
			}
			canonical = attr(n, "href")
		}
		if n.Data == "meta" && attr(n, "property") == "og:url" {
			if permalink != "" || attr(n, "content") == "" {
				return "", ErrFeed
			}
			permalink = attr(n, "content")
		}
		if n.Data == "script" && attr(n, "type") == "application/ld+json" && n.FirstChild != nil {
			jobs = append(jobs, extract([]byte(n.FirstChild.Data), 0)...)
		}
	}
	if canonical == "" || len(jobs) != 1 {
		return "", ErrFeed
	}
	r := jobs[0]
	if !workdayIdentity(b, id, j, canonical, permalink, r) || !sameTitle(r.Title, j.Title) || strings.TrimSpace(r.Employer.Name) == "" || offerDate(r.Date).IsZero() ||
		r.Until != "" && (offerDate(r.Until).IsZero() || postingEnded(r.Until, time.Now())) {
		return "", ErrFeed
	}
	if len(r.Link) > 0 {
		var link string
		if json.Unmarshal(r.Link, &link) != nil || !workdayLink(b, id, link) {
			return "", ErrFeed
		}
	}
	return text(r.Desc), nil
}

func sapText(data []byte, b core.Board, id string, j core.Listing) (string, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return "", ErrFeed
	}
	link := employerURL(b.Slug, j.URL)
	posted, ok := sapDocument(j.URL, root)
	if b.Slug == "careers.novonordisk.com" && !ok {
		posted, ok = novoDescription(root, j)
	}
	if !ok || strings.TrimSpace(posted.Company) == "" || (j.Published != "" && posted.Published != j.Published) {
		return "", ErrFeed
	}
	// Some SAP sites omit the title in their JobPosting shell. Require
	// matching employer and page titles. ESTEVE omits the date in its
	// index, so require a date on the detail and its exact legal name.
	if posted.Title == "" {
		dated := j.Published != "" || b.Slug == "careers.esteve.com" && j.Company == "ESTEVE HEALTHCARE S.L." && !offerDate(posted.Published).IsZero()
		if !dated || posted.Company != j.Company || !sapSummaryTitle(root, j) {
			return "", ErrFeed
		}
	} else if !sameTitle(posted.Title, j.Title) {
		return "", ErrFeed
	}
	canonical, apply := false, false
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "link" && attr(n, "rel") == "canonical" {
			u := employerURL(b.Slug, attr(n, "href"))
			if canonical || u == nil || u.Path != link.Path {
				return "", ErrFeed
			}
			canonical = true
		}
		if n.Data == "a" && strings.HasPrefix(attr(n, "href"), "/talentcommunity/apply/") {
			u, e := url.Parse(attr(n, "href"))
			if e != nil || u.Path != "/talentcommunity/apply/"+id+"/" {
				return "", ErrFeed
			}
			apply = true
		}
	}
	if !canonical || !apply {
		return "", ErrFeed
	}
	return posted.Description, nil
}

func sapSummaryTitle(root *html.Node, j core.Listing) bool {
	var title, role bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "title":
			if title || !sameTitle(nodeText(n), j.Title+" Job Details | "+j.Company) {
				return false
			}
			title = true
		case n.Data == "meta" && attr(n, "property") == "og:title":
			if role || !sameTitle(attr(n, "content"), j.Title) {
				return false
			}
			role = true
		}
	}
	return title && role
}

// Novo Nordisk's SAP shell has no schema.org type. Only enrich a dated
// index entry after its employer, titles, location and SAP fields agree.
// sapText also requires the canonical URL and native apply ID.
func novoDescription(root *html.Node, j core.Listing) (core.Listing, bool) {
	var shell *html.Node
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || !class(n, "jobDisplayShell") {
			continue
		}
		if shell != nil || attr(n, "itemtype") != "" {
			return core.Listing{}, false
		}
		shell = n
	}
	if shell == nil || j.Company != "Novo Nordisk" || j.Published == "" || j.Location == "" || !sapSummaryTitle(root, j) {
		return core.Listing{}, false
	}
	var title, location, description string
	for field := range shell.Descendants() {
		if field.Type != html.ElementNode {
			continue
		}
		switch attr(field, "data-careersite-propertyid") {
		case "title":
			if title != "" || attr(field, "itemprop") != "title" || field.Parent.Data != "h1" {
				return core.Listing{}, false
			}
			title = nodeText(field)
		case "location":
			if location != "" {
				return core.Listing{}, false
			}
			location = jobText(field)
		case "description":
			if description != "" || attr(field, "itemprop") != "description" {
				return core.Listing{}, false
			}
			description = jobText(field)
		}
	}
	j.Description = description
	return j, sameTitle(title, j.Title) && sameTitle(location, j.Location) && len(description) >= 30
}
