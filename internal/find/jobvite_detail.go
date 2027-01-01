package find

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// The board can be a group while a subsidiary is recruiting. Match the
// group against the document title and the hiring organization against
// Jobvite's own role-specific Open Graph title.
type jobviteOffer struct {
	Kind     string         `json:"@type"`
	Context  string         `json:"@context"`
	ID       string         `json:"identifier"`
	Title    string         `json:"title"`
	URL      string         `json:"url"`
	Date     string         `json:"datePosted"`
	Until    string         `json:"validThrough"`
	Employer jsontext.Value `json:"hiringOrganization"`
}

func (o jobviteOffer) hiringName(id string, j core.Listing) string {
	now, posted := time.Now().UTC(), offerDate(o.Date)
	if o.Kind != "JobPosting" || o.Context != "http://schema.org" && o.Context != "https://schema.org" || o.ID != id || !sameTitle(o.Title, j.Title) ||
		o.URL != "" && o.URL != j.URL || j.Published != "" && o.Date != j.Published || posted.IsZero() || posted.After(now) ||
		o.Until != "" && (offerDate(o.Until).IsZero() || postingEnded(o.Until, now)) {
		return ""
	}
	var name string
	if o.Employer.Kind() == '"' {
		if json.Unmarshal(o.Employer, &name) != nil {
			return ""
		}
	} else {
		var org struct {
			Kind string `json:"@type"`
			Name string `json:"name"`
		}
		if json.Unmarshal(o.Employer, &org) != nil || org.Kind != "Organization" {
			return ""
		}
		name = org.Name
	}
	return strings.Join(strings.Fields(name), " ")
}

func jobviteText(data []byte, _ core.Board, id string, j core.Listing) (string, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil || j.Company == "" {
		return "", ErrFeed
	}
	var header, body *html.Node
	var canonical, apply, structured bool
	var meta string
	employer := j.Company
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "title" && n.Parent.Data == "head":
			title := nodeText(n)
			if title == j.Company+" Careers - "+j.Title || title == j.Company+" - "+j.Title {
				canonical = true
			}
		case n.Data == "meta" && attr(n, "property") == "og:title":
			if value := attr(n, "content"); strings.Contains(value, " is looking for ") {
				if meta != "" {
					return "", ErrFeed
				}
				meta = value
			}
		case n.Data == "script" && strings.EqualFold(attr(n, "type"), "application/ld+json"):
			var offer jobviteOffer
			if structured || n.FirstChild == nil || json.Unmarshal([]byte(n.FirstChild.Data), &offer) != nil {
				return "", ErrFeed
			}
			structured = true
			employer = offer.hiringName(id, j)
		case n.Data == "h2" && class(n, "jv-header"):
			if header != nil {
				return "", ErrFeed
			}
			header = n
		case n.Data == "div" && class(n, "jv-job-detail-description"):
			if body != nil {
				return "", ErrFeed
			}
			body = n
		case n.Data == "a":
			target := jobviteHref(attr(n, "href"))
			if strings.Contains(target, "/job/") && strings.HasSuffix(target, "/apply") {
				if target != j.URL+"/apply" {
					return "", ErrFeed
				}
				apply = true
			}
		}
	}
	if !canonical || !apply || employer == "" || header == nil || body == nil || !sameTitle(meta, employer+" is looking for "+j.Title+".") {
		return "", ErrFeed
	}
	// A few templates nest a separate requisition label in the heading.
	for child := header.FirstChild; child != nil; child = child.NextSibling {
		if child.Data == "h4" && class(child, "job-id") {
			header.RemoveChild(child)
			break
		}
	}
	if nodeText(header) != j.Title {
		return "", ErrFeed
	}
	return jobText(body), nil
}
