package find

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

var (
	shopifyPath   = regexp.MustCompile(`^/careers/[a-zA-Z0-9_-]+_([a-f0-9-]{36})/?$`)
	atlassianPath = regexp.MustCompile(`^/company/careers/details/([0-9]{4,12})$`)
	snapID        = regexp.MustCompile(`^R[0-9]{6,12}$`)
)

// Only individual links rendered on the company's job board can lead
// to a detail read. Restrict each reader to the board's own path grammar.
func careersLinks(data []byte, slug string) ([]jobLink, error) {
	if slug == "cursor" {
		return cursorLinks(data)
	}
	switch slug {
	case "srgssr":
		return srgLinks(data)
	case "onedoc":
		return oneDocLinks(data)
	case "sensirion-ch":
		return sensirionLinks(data)
	case "css-ch", "generali-ch", "swica":
		return insuranceLinks(data, technologySite(slug))
	case "scs":
		return scsLinks(data)
	case "deskbird":
		return deskbirdLinks(data)
	case "ipt":
		return iptLinks(data)
	case "adesso-ch":
		return adessoLinks(data)
	case "rivero", "singularity", "ringier":
		return swissCards(data, technologySite(slug))
	case "galadyne", "untitled", "cygnvs", "saphenia", "adcubum", "dream-machines", "logicstar", "aldine", "scait",
		"copebit", "cudos", "mesoneer", "panter", "digt-it", "disney-research":
		return boardLinks(data, slug)
	}
	if slug == "netris" {
		return netrisLinks(data)
	}
	var refs []jobLink
	seen := map[string]bool{}
	z := html.NewTokenizer(bytes.NewReader(data))
	for {
		t := z.Next()
		if t == html.ErrorToken {
			break
		}
		if t != html.StartTagToken {
			continue
		}
		tag := z.Token()
		if tag.Data != "a" {
			continue
		}
		for _, a := range tag.Attr {
			if a.Key != "href" {
				continue
			}
			var r jobLink
			switch slug {
			case "snap":
				id, ok := strings.CutPrefix(a.Val, "/job?id=")
				if !ok || !snapID.MatchString(id) {
					continue
				}
				r = jobLink{id: id, url: "https://careers.snap.com" + a.Val}
			case "shopify":
				m := shopifyPath.FindStringSubmatch(a.Val)
				if m == nil || !postingUUID.MatchString(m[1]) {
					continue
				}
				r = jobLink{id: m[1], url: "https://www.shopify.com" + strings.TrimSuffix(a.Val, "/")}
			case "atlassian":
				m := atlassianPath.FindStringSubmatch(a.Val)
				if m == nil {
					continue
				}
				r = jobLink{id: m[1], url: "https://www.atlassian.com" + a.Val}
			default:
				return nil, ErrFeed
			}
			if !seen[r.id] {
				refs = append(refs, r)
				seen[r.id] = true
			}
		}
	}
	if len(refs) == 0 || len(refs) > 5000 {
		return nil, ErrFeed
	}
	return refs, nil
}

type snapDetail struct {
	Data struct {
		Body struct {
			ID      string `json:"id"`
			Title   string `json:"title"`
			Public  string `json:"External_Posting"`
			Site    string `json:"jobPostingSite"`
			Body    string `json:"jobDescription"`
			Offices []struct {
				Location string `json:"location"`
			} `json:"offices"`
			Start string `json:"startDate"`
			Type  string `json:"employment_type"`
			Hours string `json:"timeType"`
		} `json:"body"`
	} `json:"data"`
}

func snapPosting(data []byte, ref jobLink) (core.Listing, bool) {
	var rows map[string]jsontext.Value
	if json.Unmarshal(literal(data, "window.ASYNC_DATA_CONTROLLER_CACHE="), &rows) != nil {
		return core.Listing{}, false
	}
	var detail snapDetail
	if json.Unmarshal(rows["job-"+ref.id], &detail) != nil {
		return core.Listing{}, false
	}
	r := detail.Data.Body
	if r.ID != ref.id || r.Public != "1" || r.Site != "Snap Inc." || datePart(r.Start) == "" {
		return core.Listing{}, false
	}
	var loc string
	for _, o := range r.Offices {
		loc = addArea(loc, o.Location)
	}
	kind := contract(r.Type)
	if kind == "unknown" {
		kind = contract(r.Hours)
	}
	return core.Listing{URL: ref.url, Company: "Snap", Title: r.Title, Location: loc, Areas: loc, Published: datePart(r.Start), Description: text(r.Body), Contract: kind}, true
}

func careerPosting(data []byte, site techSite, ref jobLink) (core.Listing, bool) {
	if site.slug == "sensirion-ch" {
		return sensirionPosting(data, ref)
	}
	if swissInsurer(site.slug) {
		return insurancePosting(data, site, ref)
	}
	if site.slug == "srgssr" {
		return srgPosting(data, ref)
	}
	if site.slug == "scs" || site.slug == "deskbird" {
		return swissPortalJob(data, site, ref)
	}
	if site.slug == "ringier" {
		j, ok := officialPosting(data, ref.url, false)
		switch j.Company {
		case "Ringier AG", "Ringier Medien Schweiz", "Energy AG", "Ticketcorner AG":
			j.Title, j.Location = text(j.Title), strings.TrimSpace(j.Location)
			city, _, _ := strings.Cut(j.Location, ",")
			// Ticketcorner can append workplace and contract terms to
			// the French title. The structured address still has to agree.
			title, _, _ := strings.Cut(j.Title, " - Lieu de travail: ")
			return j, ok && title == ref.title && city == ref.location
		}
		return core.Listing{}, false
	}
	if site.slug == "scait" {
		j, ok := officialPosting(data, ref.url, false)
		return j, ok && j.Company == site.name && j.Title == ref.title && j.Location != ""
	}
	if site.slug == "adesso-ch" {
		j, ok := officialPosting(data, ref.url, false)
		j.Title = strings.Join(strings.Fields(j.Title), " ")
		if !ok || j.Title != ref.title || j.Location == "" || j.Company != "adesso Schweiz AG Jobportal" {
			return core.Listing{}, false
		}
		j.Company = "adesso Schweiz AG"
		return j, true
	}
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return core.Listing{}, false
	}
	if site.slug == "cursor" {
		return cursorPosting(data, root, ref)
	}
	if site.slug == "galadyne" {
		return galadyneJob(root, ref)
	}
	if site.slug == "adcubum" {
		return adcubumJob(root, ref)
	}
	if site.slug == "rivero" {
		return riveroJob(data, root, ref)
	}
	if site.slug == "ipt" {
		return iptPosting(root, ref, site)
	}
	if site.slug == "panter" {
		return panterJob(root, ref, site)
	}
	var canonical string
	var container *html.Node
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "link" && attr(n, "rel") == "canonical" {
			if canonical != "" {
				return core.Listing{}, false
			}
			canonical = attr(n, "href")
		}
		if n.Data == "main" && (site.slug == "atlassian" && attr(n, "id") == "content" ||
			site.slug == "copebit" || site.slug == "cudos" || site.slug == "mesoneer") ||
			n.Data == "article" && site.slug == "shopify" {
			if container != nil {
				return core.Listing{}, false
			}
			container = n
		}
	}
	if canonical != ref.url {
		return core.Listing{}, false
	}
	if site.slug == "onedoc" {
		return oneDocPosting(root, ref)
	}
	if site.slug == "logicstar" || site.slug == "aldine" {
		return labPosting(root, ref, site)
	}
	if site.slug == "digt-it" {
		return digtJob(root, ref, site)
	}
	if site.slug == "disney-research" {
		return disneyResearchJob(root, ref, site)
	}
	if site.slug == "singularity" {
		return singularityJob(root, ref)
	}
	if site.slug == "saphenia" {
		return sapheniaJob(root, ref)
	}
	if site.slug == "dream-machines" {
		return dreamMachinesJob(root, ref)
	}
	if site.slug == "untitled" {
		return untitledJob(root, ref)
	}
	if site.slug == "cygnvs" {
		return cygnvsJob(root, ref)
	}
	if site.slug == "netris" {
		return netrisPosting(root, ref)
	}
	if site.slug == "snap" {
		return snapPosting(data, ref)
	}
	if container == nil {
		return core.Listing{}, false
	}
	switch site.slug {
	case "copebit", "cudos", "mesoneer":
		return consultingJob(data, container, ref, site)
	}
	j := core.Listing{URL: ref.url, Company: site.name}
	var header *html.Node
	var paragraphs []string
	var postingLink bool
	for n := range container.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "h1" {
			if j.Title != "" {
				return core.Listing{}, false
			}
			j.Title, header = nodeText(n), n.Parent
			continue
		}
		if header == nil {
			continue
		}
		if n.Data == "p" && (n.Parent == header || site.slug == "atlassian" && n.Parent.Parent == header && j.Location == "") {
			j.Location = nodeText(n)
			if site.slug == "atlassian" {
				_, place, ok := strings.Cut(j.Location, " | ")
				if !ok {
					return core.Listing{}, false
				}
				j.Location = place
			} else if strings.HasPrefix(j.Location, "Remote") {
				j.Work = "remote"
			}
			continue
		}
		switch site.slug {
		case "atlassian":
			if n.Data == "h2" && strings.Contains(nodeText(n), "Talent Community") {
				j.Description = strings.Join(paragraphs, "\n\n")
			}
			if n.Data == "a" && strings.Contains(attr(n, "href"), ".icims.com/jobs/"+ref.id+"/") {
				postingLink = true
			}
			if n.Data == "p" && j.Description == "" {
				paragraphs = append(paragraphs, nodeText(n))
			}
		case "shopify":
			if n.Data == "div" && class(n, "careers-role-copy") {
				j.Description = nodeText(n)
			}
		}
	}
	if site.slug == "atlassian" {
		if !postingLink {
			return core.Listing{}, false
		}
		if j.Description == "" {
			j.Description = strings.Join(paragraphs, "\n\n")
		}
	}
	return j, j.Title != "" && j.Location != "" && len(j.Description) >= 30
}

func (v *visit) careersSite(offset int) error {
	site := technologySite(v.board.Slug)
	index := site.url
	if swissInsurer(site.slug) {
		index += "?lang=de&offset=0&limit=100"
	}
	if site.slug == "ipt" {
		index = iptSitemap
	}
	if site.slug == "scs" {
		index = scsPermanent
	}
	data, err := v.get(index)
	if err != nil {
		return err
	}
	refs, err := careersLinks(data, site.slug)
	if err != nil {
		return err
	}
	start, end := v.window(offset, len(refs))
	for _, r := range refs[start:end] {
		data, err := v.detail(r.url)
		if err != nil {
			return err
		}
		j, ok := careerPosting(data, site, r)
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(r.id, j)
	}
	return nil
}
