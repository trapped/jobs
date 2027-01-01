package find

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

var srgUnits = map[string]string{
	"srg": "SRG SSR",
	"srf": "SRF - Schweizer Radio und Fernsehen",
	"rts": "RTS - Radio Télévision Suisse",
	"rsi": "RSI Radiotelevisione svizzera di lingua italiana",
	"rtr": "RTR Radiotelevisiun Svizra Rumantscha",
}
var srgPath = regexp.MustCompile(`^https://jobs\.srgssr\.ch/([a-z]{3})/offene-stellen/[a-z0-9-]{1,250}/([a-f0-9-]{36})$`)

// SRG repeats the cards in the compact layout. Read only the full list and
// require the title and detail links to identify the same vacancy.
func srgLinks(data []byte) ([]jobLink, error) {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFeed
	}
	var refs []jobLink
	seen := map[string]bool{}
	for card := range root.Descendants() {
		if card.Data != "div" || !class(card, "countJobRecords") || !inCollection(card, "id", "jobResults") {
			continue
		}
		var ref jobLink
		var more string
		for n := range card.Descendants() {
			switch {
			case n.Data == "h1" && n.Parent.Data == "a":
				if ref.url != "" {
					return nil, ErrFeed
				}
				ref.url, ref.title = attr(n.Parent, "href"), nodeText(n)
			case n.Data == "a" && class(n, "readMore"):
				if more != "" {
					return nil, ErrFeed
				}
				more = attr(n, "href")
			case n.Data == "small":
				if ref.location != "" {
					return nil, ErrFeed
				}
				_, ref.location, _ = strings.Cut(nodeText(n), ", ")
			}
		}
		path := srgPath.FindStringSubmatch(ref.url)
		if path == nil || srgUnits[path[1]] == "" || !postingUUID.MatchString(path[2]) || seen[path[2]] ||
			len(refs) >= 1000 || more != ref.url || ref.title == "" || ref.location == "" {
			return nil, ErrFeed
		}
		ref.id = path[2]
		seen[ref.id] = true
		refs = append(refs, ref)
	}
	if len(refs) == 0 {
		return nil, ErrFeed
	}
	return refs, nil
}

// The card gives the actual workplace, while the structured address
// sometimes points to a different office.
func srgPosting(data []byte, ref jobLink) (core.Listing, bool) {
	j, ok := prospectivePosting(data, ref)
	path := srgPath.FindStringSubmatch(ref.url)
	if !ok || path == nil || path[2] != ref.id || srgUnits[path[1]] == "" || j.Company != srgUnits[path[1]] || j.Title != ref.title {
		return core.Listing{}, false
	}
	if pos := strings.LastIndex(j.Location, ", "); pos >= 0 {
		switch country := j.Location[pos+2:]; country {
		case "Schweiz", "Suisse", "Svizzera", "Switzerland", "CH":
			j.Location = ref.location + ", " + country
			return j, true
		}
	}
	return core.Listing{}, false
}
