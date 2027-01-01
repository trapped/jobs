package find

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Read only literal JSON in the public search page. No page code runs.
// Job URLs must also appear as a link on that page.
func searchData(raw []byte, prefix string) (string, map[string]string) {
	var payload string
	anchors := map[string]string{}
	z := html.NewTokenizer(bytes.NewReader(raw))
	for {
		t := z.Next()
		if t == html.ErrorToken {
			break
		}
		if t != html.StartTagToken {
			continue
		}
		tag := z.Token()
		switch tag.Data {
		case "a":
			for _, a := range tag.Attr {
				if a.Key == "href" {
					if u, e := url.Parse(a.Val); e == nil && !u.IsAbs() && u.Host == "" && u.RawPath == "" && !strings.ContainsAny(u.Path, "\\\t\r\n") {
						anchors[u.Path] = a.Val
					}
				}
			}
		case "script":
			if z.Next() != html.TextToken {
				continue
			}
			script := strings.TrimSpace(string(z.Text()))
			if strings.HasPrefix(script, prefix) {
				if payload != "" {
					return "", nil
				}
				payload = script[len(prefix):]
			}
		}
	}
	return payload, anchors
}

// Google's public results include a tuple for each job and a matching
// relative detail link. Keep positional fields inside this decoder.
var googlePath = regexp.MustCompile(`^jobs/results/([1-9][0-9]{7,24})-[^/?#]+$`)

func googleRows(raw []byte) ([][]jsontext.Value, map[string]string, int, int, error) {
	s, anchors := searchData(raw, "AF_initDataCallback({key: 'ds:1',")
	_, s, ok := strings.Cut(s, ", data:")
	body, _, end := strings.Cut(s, ", sideChannel:")
	var fields []jsontext.Value
	var rows [][]jsontext.Value
	var total, size int
	if !ok || !end || json.Unmarshal([]byte(body), &fields) != nil || len(fields) < 4 ||
		json.Unmarshal(fields[0], &rows) != nil || rows == nil || json.Unmarshal(fields[2], &total) != nil ||
		json.Unmarshal(fields[3], &size) != nil || size < 1 || size > 100 || len(rows) > size || total < 1 || total > 50000 {
		return nil, nil, 0, 0, ErrFeed
	}
	links := map[string]string{}
	for p := range anchors {
		if m := googlePath.FindStringSubmatch(p); m != nil {
			links[m[1]] = "https://www.google.com/about/careers/applications/" + p
		}
	}
	return rows, links, total, size, nil
}

func googleJob(row []jsontext.Value, links map[string]string) (string, core.Listing) {
	var j core.Listing
	var id string
	if len(row) < 11 || json.Unmarshal(row[0], &id) != nil || links[id] == "" || json.Unmarshal(row[1], &j.Title) != nil ||
		json.Unmarshal(row[7], &j.Company) != nil || j.Company == "" {
		return "", j
	}
	j.URL = links[id]
	var places [][]jsontext.Value
	if json.Unmarshal(row[9], &places) != nil {
		return "", core.Listing{}
	}
	for _, loc := range places {
		var name string
		if len(loc) > 0 && json.Unmarshal(loc[0], &name) == nil {
			j.Areas = addArea(j.Areas, name)
		}
	}
	j.Location = j.Areas
	var parts []string
	for _, i := range []int{18, 10, 3, 4} {
		var section []jsontext.Value
		var s string
		if len(row) > i && json.Unmarshal(row[i], &section) == nil && len(section) >= 2 &&
			json.Unmarshal(section[1], &s) == nil && s != "" {
			parts = append(parts, text(s))
		}
	}
	j.Description = strings.Join(parts, "\n\n")
	if len(row) > 12 {
		var stamp []int64
		if json.Unmarshal(row[12], &stamp) == nil && len(stamp) > 0 && stamp[0] > 1_000_000_000 && stamp[0] < 10_000_000_000 {
			j.Published = time.Unix(stamp[0], 0).UTC().Format(time.DateOnly)
		}
	}
	return id, j
}

func (v *visit) google(offset int) error {
	for i := range 5 {
		raw, err := v.get(technologySite("google").url + "?page=" + strconv.Itoa(offset+1))
		if err != nil {
			return err
		}
		rows, links, total, size, err := googleRows(raw)
		if err != nil {
			return err
		}
		p := v.batch.Page
		if i > 0 && p.Total != total || len(rows) != min(total-offset*size, size) {
			p.Partial = true
		}
		if len(rows) == 0 && offset*size < total {
			return ErrFeed
		}
		p.Total = total
		for _, row := range rows {
			id, j := googleJob(row, links)
			v.record(id, j)
		}
		offset++
		if offset*size >= total {
			return nil
		}
	}
	v.batch.NextOffset = offset
	return nil
}

var (
	regexpApplePath = regexp.MustCompile(`^/[a-z]{2}-[a-z]{2}/(?:search|details/[^/]+/[^/]+)$`)
	appleID         = regexp.MustCompile(`^(?:PIPE-)?[0-9]{6,12}(?:-[a-zA-Z0-9]{1,14})?$`)
)

type appleText struct {
	Title       string `json:"postingTitle"`
	Summary     string `json:"jobSummary"`
	Description string `json:"description"`
	Duties      string `json:"responsibilities"`
	Minimum     string `json:"minimumQualifications"`
	Preferred   string `json:"preferredQualifications"`
}

type appleOpening struct {
	appleText
	ID       string `json:"id"`
	Type     string `json:"type"`
	Position string `json:"positionId"`
	Slug     string `json:"transformedPostingTitle"`
	Posting  string `json:"postDateInGMT"`
	External bool   `json:"postExternal"`
	Managed  bool   `json:"managedPipelineRole"`
	Home     bool   `json:"homeOffice"`
	Multi    bool   `json:"isMultiLocation"`
	Number   string `json:"jobNumber"`
	Locale   struct {
		Language string `json:"languageCode"`
	} `json:"localeInfo"`
	Selected      string `json:"selectedLocale"`
	Localizations map[string]struct {
		Posting appleText `json:"posting"`
	} `json:"localizations"`
	Locations []struct {
		Name       string `json:"name"`
		Country    string `json:"countryName"`
		CountryID  string `json:"countryID"`
		Reference  string `json:"postLocationId"`
		ID         string `json:"id"`
		Identifier string `json:"postingIdentifier"`
		Active     bool   `json:"active"`
	} `json:"locations"`
}

// One Apple requisition can occupy most of a results page. Only the
// language-specific text is shared. Each location must have its own
// external index record, detail link and active posting identifier.
func (d *appleOpening) covers(r appleOpening) bool {
	if d == nil || !r.Multi || len(r.Locations) != 1 || r.Position != d.Position ||
		r.Title != d.Title || r.Slug != d.Slug || r.Summary == "" || r.Summary != d.Summary || r.Home != d.Home ||
		r.Locale.Language == "" || r.Locale.Language != d.Selected || d.Localizations[d.Selected].Posting != d.appleText {
		return false
	}
	at, err := time.Parse(time.RFC3339, r.Posting)
	posted, e := time.Parse(time.RFC3339, d.Posting)
	if err != nil || e != nil || !at.Equal(posted) {
		return false
	}
	place := r.Locations[0]
	if place.Reference == "" || place.CountryID == "" || place.Name == "" {
		return false
	}
	for _, location := range d.Locations {
		if location.ID == place.Reference && location.Active && location.CountryID == place.CountryID &&
			location.Name == place.Name && r.ID == r.Position+"-"+location.Identifier {
			return true
		}
	}
	return false
}

type appleData struct {
	Data struct {
		Search struct {
			Rows  []appleOpening `json:"searchResults"`
			Total int            `json:"totalRecords"`
			Page  int            `json:"page"`
		} `json:"search"`
		Detail struct {
			Job appleOpening `json:"jobsData"`
		} `json:"jobDetails"`
	} `json:"loaderData"`
}

func applePage(raw []byte) (appleData, map[string]string, error) {
	payload, links := searchData(raw, "window.__staticRouterHydrationData = JSON.parse(")
	var wrapper appleData
	var value string
	s, ok := strings.CutSuffix(payload, ");")
	if !ok || json.Unmarshal([]byte(s), &value) != nil || json.Unmarshal([]byte(value), &wrapper) != nil {
		return wrapper, nil, ErrFeed
	}
	return wrapper, links, nil
}

func (v *visit) apple(offset int) error {
	raw, err := v.get(technologySite("apple").url + "&page=" + strconv.Itoa(offset+1))
	if err != nil {
		return err
	}
	wrapper, links, err := applePage(raw)
	if err != nil {
		return err
	}
	page := wrapper.Data.Search
	if page.Page != offset+1 || page.Total < 1 || page.Total > 50000 || len(page.Rows) == 0 || len(page.Rows) > 20 {
		return ErrFeed
	}
	p := v.batch.Page
	p.Total = page.Total
	if len(page.Rows) != min(20, page.Total-offset*20) {
		p.Partial = true
	}
	var previous *appleOpening
	for _, r := range page.Rows {
		if !appleID.MatchString(r.ID) || !jobNumber.MatchString(r.Position) {
			p.Partial = true
			continue
		}
		// Apple explicitly separates pipelines for future consideration (PIPE)
		// from posted requisitions (REQ).
		if r.Type == "PIPE" || r.Managed {
			v.record(r.ID, core.Listing{})
			continue
		}
		path := "/en-us/details/" + r.ID + "/" + r.Slug
		if r.Type != "REQ" || !r.External || !strings.HasPrefix(r.ID, r.Position) || links[path] == "" || strings.ContainsAny(r.Slug, "/#?%\\") || r.Slug == "." || r.Slug == ".." {
			p.Partial = true
			continue
		}
		link := "https://jobs.apple.com" + links[path]
		d := previous
		if !d.covers(r) {
			data, err := v.detail(link)
			if err != nil {
				return err
			}
			detail, _, err := applePage(data)
			d = &detail.Data.Detail.Job
			if err != nil || d.Type != "REQ" || d.Managed || d.Position != r.Position || d.ID != "REQ-"+r.Position || d.Title == "" || d.Title != r.Title || (d.Number != "" && d.Number != r.ID) {
				p.Partial = true
				continue
			}
			previous = nil
			if d.Number == r.ID && d.covers(r) {
				previous = d
			}
		}
		j := core.Listing{URL: link, Company: "Apple", Title: d.Title, Published: datePart(d.Posting)}
		for _, l := range r.Locations {
			place := l.Name
			if l.Country != "" && place != l.Country {
				if place != "" {
					place += ", "
				}
				place += l.Country
			}
			j.Areas = addArea(j.Areas, place)
		}
		j.Location = j.Areas
		if r.Home {
			j.Work = "remote"
		}
		j.Description = text(strings.Join([]string{d.Summary, d.Description, d.Duties, d.Minimum, d.Preferred}, "<br><br>"))
		v.record(r.ID, j)
	}
	if (offset+1)*20 < page.Total {
		v.batch.NextOffset = offset + 1
	}
	return nil
}
