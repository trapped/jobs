package find

import (
	"bytes"
	"encoding/json/v2"
	"regexp"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// The first widget on SCS's careers page lists regular positions. Its
// other widgets include internships, temporary projects and student work.
// Read only the JSON argument of that fixed callback, never execute it.
const scsPermanent = "https://my.jobalino.ch/custel_jobExternalList/de/supercomputing-systems-ag?custelid=jobalino-joblist1&internship=off&temporary=off"

var scsAd = regexp.MustCompile(`^https://my\.jobalino\.ch/job/de/([a-f0-9]{32})/([a-z0-9-]{2,160})\?origin=joblist$`)

func scsLinks(data []byte) ([]jobLink, error) {
	s := strings.TrimSpace(string(data))
	s, ok := strings.CutPrefix(s, "jb_ShowJsonHtml(")
	s, end := strings.CutSuffix(s, ",'jobalino_joblist_elementjobalino-joblist1');")
	var widget struct {
		Error *string `json:"error"`
		HTML  string  `json:"html"`
	}
	if !ok || !end || json.Unmarshal([]byte(s), &widget) != nil || widget.Error == nil || *widget.Error != "" {
		return nil, ErrFeed
	}
	root, err := html.Parse(strings.NewReader(widget.HTML))
	if err != nil {
		return nil, ErrFeed
	}
	var refs []jobLink
	rows := 0
	seen := map[string]bool{}
	for n := range root.Descendants() {
		if n.Type == html.ElementNode && class(n, "framejob-list-element") {
			rows++
		}
		if n.Type != html.ElementNode || n.Data != "a" || !class(n, "reflink") {
			continue
		}
		m := scsAd.FindStringSubmatch(attr(n, "href"))
		if m == nil || seen[m[1]] || !class(n.Parent, "framejob-list-element") {
			return nil, ErrFeed
		}
		r := jobLink{id: m[1], url: "https://my.jobalino.ch/job/" + m[1] + "/supercomputing-systems-ag/" + m[2]}
		var work, company, country string
		for x := range n.Descendants() {
			if x.Type != html.ElementNode || x.Data != "span" {
				continue
			}
			switch {
			case class(x, "title"):
				r.title = nodeText(x)
			case class(x, "workload"):
				work = nodeText(x)
			case class(x, "company"):
				company = nodeText(x)
			case class(x, "country"):
				country = nodeText(x)
			case class(x, "city"):
				r.location = nodeText(x)
			case class(x, "place_of_work"):
				r.work = status(nodeText(x))
			}
		}
		if r.title == "" || work == "" || company != "Supercomputing Systems AG" || country != "Schweiz" || r.location == "" {
			return nil, ErrFeed
		}
		r.title += " / " + work
		r.location += ", CH"
		seen[r.id] = true
		refs = append(refs, r)
	}
	if len(refs) == 0 || len(refs) > 250 || rows != len(refs) {
		return nil, ErrFeed
	}
	return refs, nil
}

// Leapsome's public listing includes an independent posting ID to URL
// mapping. A changed slug must still match the detail's identifier.
const deskbirdHome = "https://jobs.leapsome.com/deskbird"

var leapsomeID = regexp.MustCompile(`^[0-9a-f]{24}$`)

func deskbirdLinks(data []byte) ([]jobLink, error) {
	var index struct {
		Type   string            `json:"documentType"`
		Kind   string            `json:"kind"`
		Home   string            `json:"listingHref"`
		Links  map[string]string `json:"jobHrefs"`
		Portal struct {
			Company  string `json:"companySlug"`
			Postings []struct {
				ID    string `json:"_id"`
				Path  string `json:"publicSlug"`
				Title string `json:"externalTitle"`
				Work  string `json:"locationType"`
			} `json:"postings"`
		} `json:"portalData"`
	}
	if json.Unmarshal(scriptID(data, "career-portal-document-data"), &index) != nil ||
		index.Type != "careerPortal" || index.Kind != "listing" || index.Home != deskbirdHome || index.Portal.Company != "deskbird" ||
		len(index.Links) != len(index.Portal.Postings) || len(index.Links) < 1 || len(index.Links) > 250 {
		return nil, ErrFeed
	}
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFeed
	}
	cards := map[string]string{}
	var count bool
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "h2" && nodeText(n) == "Open positions • "+strconv.Itoa(len(index.Links)) {
			count = true
		}
		if n.Data != "a" || !class(n, "portal-job-card") {
			continue
		}
		link := attr(n, "href")
		if _, ok := cards[link]; ok {
			return nil, ErrFeed
		}
		cards[link] = ""
		for x := range n.Descendants() {
			if x.Data == "h4" && class(x, "portal-job-card__title") {
				cards[link] = nodeText(x)
			}
		}
	}
	if !count || len(cards) != len(index.Links) {
		return nil, ErrFeed
	}
	refs := make([]jobLink, 0, len(index.Links))
	for _, p := range index.Portal.Postings {
		link := deskbirdHome + "/jobs/" + p.Path
		if !leapsomeID.MatchString(p.ID) || !companyRole.MatchString(p.Path) ||
			p.Title == "" || index.Links[p.ID] != link || cards[link] != p.Title {
			return nil, ErrFeed
		}
		delete(index.Links, p.ID)
		delete(cards, link)
		refs = append(refs, jobLink{id: p.ID, title: p.Title, url: link, work: status(p.Work)})
	}
	return refs, nil
}

func swissPortalJob(data []byte, site techSite, ref jobLink) (core.Listing, bool) {
	page, ok := readPostingMarkup(data, false)
	var link string
	if !ok || page.canonical != ref.url || page.conflictingURL || page.ogURL != "" && page.ogURL != ref.url || json.Unmarshal(page.job.Link, &link) != nil || link != ref.url {
		return core.Listing{}, false
	}
	j, ok := page.job.datedListing(ref.url)
	if !ok || j.Title != ref.title {
		return core.Listing{}, false
	}
	switch site.slug {
	case "scs":
		if j.Company != "Supercomputing Systems AG" || j.Location != ref.location {
			return core.Listing{}, false
		}
	case "deskbird":
		var key struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		}
		if j.Company != site.name || json.Unmarshal(page.job.Identifier, &key) != nil || key.Name != "leapsome-posting-id" || key.Value != ref.id {
			return core.Listing{}, false
		}
	default:
		return core.Listing{}, false
	}
	if ref.work != "" && ref.work != "unknown" {
		if j.Work != "unknown" && j.Work != "" && j.Work != ref.work {
			return core.Listing{}, false
		}
		j.Work = ref.work
	}
	return j, j.Location != "" || j.Work == "remote" && j.Areas != ""
}
