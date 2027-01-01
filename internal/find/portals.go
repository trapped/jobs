package find

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"encoding/xml"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

var (
	phenomHandle = regexp.MustCompile(`^([a-z0-9.-]+)\.([a-z]{2}|global)\.([a-z]{2})$`)

	teamJob = regexp.MustCompile(`^/jobs/([0-9]+)-([^/]+)/?$`)
)

type teamFeed struct {
	XMLName    xml.Name      `xml:"rss"`
	Version    string        `xml:"version,attr"`
	Attributes []xml.Attr    `xml:",any,attr"`
	Channels   []teamChannel `xml:"channel"`
	Text       string        `xml:",chardata"`
	Other      []struct{}    `xml:",any"`
}

type teamChannel struct {
	Attributes   []xml.Attr `xml:",any,attr"`
	Titles       []string   `xml:"title"`
	Links        []string   `xml:"link"`
	Descriptions []string   `xml:"description"`
	Text         string     `xml:",chardata"`
	Other        []struct{} `xml:",any"`
	Items        []struct {
		Title       string `xml:"title"`
		Link        string `xml:"link"`
		Description string `xml:"description"`
		Published   string `xml:"pubDate"`
		Remote      string `xml:"remoteStatus"`
		Places      []struct {
			Name    string `xml:"name"`
			City    string `xml:"city"`
			Country string `xml:"country"`
		} `xml:"locations>location"`
	} `xml:"item"`
}

// A blank or generic RSS response cannot retire any jobs. Require
// the provider namespace and the exact channel identity for zero jobs
// and for listings on a second, explicitly paired employer host.
func (f teamFeed) company(b core.Board) string {
	ch := f.Channels[0]
	if f.Version != "2.0" || f.XMLName.Space != "" || len(f.Other)+len(ch.Other)+len(ch.Attributes) > 0 || strings.TrimSpace(f.Text+ch.Text) != "" ||
		len(ch.Titles) != 1 || len(ch.Links) != 1 || len(ch.Descriptions) != 1 || ch.Links[0] != BoardURL(b) {
		return ""
	}
	if len(f.Attributes) == 1 {
		if a := f.Attributes[0]; a.Name.Space == "xmlns" && a.Value == "https://teamtailor.com/locations" {
			return strings.TrimSpace(ch.Titles[0])
		}
	}
	return ""
}

func (c *Client) teamtailor(ctx context.Context, b core.Board) (Batch, error) {
	data, err := read(ctx, c.inventoryClient(), BoardURL(b)+".rss", 8<<20)
	if err != nil {
		return Batch{}, err
	}
	var feed teamFeed
	if !singleFeed(data, &feed) || len(feed.Channels) != 1 {
		return Batch{}, ErrFeed
	}
	name := feed.company(b)
	items := feed.Channels[0].Items
	if len(items) == 0 && name == "" {
		return Batch{}, ErrFeed
	}
	if name != "" && b.Name == "" {
		b.Name = name
	}
	dst := collect(b)
	for _, x := range items {
		u := employerURL(b.Slug, x.Link)
		if paired := teamSites[b.Slug]; u == nil && paired != "" && name != "" && strings.HasPrefix(x.Link, "https://"+paired+"/jobs/") {
			u = employerURL(paired, x.Link)
		}
		if u == nil {
			dst.batch.Complete = false
			continue
		}
		m := teamJob.FindStringSubmatch(u.Path)
		if m == nil {
			dst.batch.Complete = false
			continue
		}
		j := core.Listing{Title: x.Title, URL: u.String(), Description: text(x.Description), Work: status(x.Remote)}
		if d, e := mail.ParseDate(x.Published); e == nil {
			j.Published = d.Format(time.RFC3339)
		}
		for _, place := range x.Places {
			// Named offices are optional. Some feeds supply only a city.
			name := place.Name
			if strings.TrimSpace(name) == "" {
				name = place.City
			}
			j.Location = addArea(j.Location, name)
			j.Areas = addArea(j.Areas, place.Country)
		}
		dst.add(m[1], j)
	}
	// A full RSS window can omit older jobs. It cannot close earlier postings.
	if len(items) >= 100 {
		dst.batch.Complete = false
		dst.batch.Warning = "RSS window reached. Older listings retained."
	}
	return dst.finish()
}

// Phenom publishes the first screen of each search page as JSON. Use
// sitemaps only to resolve IDs to canonical URLs. No slug becomes a title.
func (c *Client) phenomLinks(ctx context.Context, b core.Board) (map[string]string, error) {
	// These employers supply the full Workday address with each result.
	if b.Slug == "jobs.thermofisher.com.global.en" || b.Slug == "careers.adobe.com.us.en" || b.Slug == "careers.cisco.com.global.en" {
		return nil, nil
	}
	board, _ := url.Parse(BoardURL(b))
	path := strings.TrimSuffix(board.Path, "search-results")
	data, err := read(ctx, c.Public, "https://"+board.Host+path+"sitemap.xml", 4<<20)
	if err != nil {
		return nil, err
	}
	links := map[string]string{}
	err = addPhenomURLs(data, board.Host, path, links)
	if err != nil || len(links) == 0 {
		return nil, ErrFeed
	}
	return links, nil
}

func addPhenomURLs(data []byte, host, path string, links map[string]string) error {
	return sitemap(data, "jobs", func(s string) {
		u := employerURL(host, s)
		if u == nil {
			return
		}
		job, ok := strings.CutPrefix(u.Path, path+"job/")
		if !ok {
			return
		}
		id, title, ok := strings.Cut(strings.TrimSuffix(job, "/"), "/")
		if ok && slug.MatchString(id) && title != "" && !strings.Contains(title, "/") {
			links[id] = u.String()
		}
	})
}

// Expose the public job details. Never request the application endpoint.
func thermoJob(id, raw string) string {
	return workdayDetail("thermofisher.wd5.myworkdayjobs.com", "ThermoFisherCareers", id, raw)
}

func workdayDetail(host, site, id, raw string) string {
	u := employerURL(host, raw)
	if u == nil || !strings.HasPrefix(u.Path, "/"+site+"/job/") {
		return ""
	}
	path, ok := strings.CutSuffix(u.Path, "/apply")
	if !ok {
		return ""
	}
	_, suffix, ok := strings.Cut(path[strings.LastIndex(path, "/")+1:], "_"+id)
	if !ok {
		return ""
	}
	if suffix != "" {
		if !strings.HasPrefix(suffix, "-") {
			return ""
		}
		if _, err := strconv.ParseUint(suffix[1:], 10, 32); err != nil {
			return ""
		}
	}
	u.Path = path
	u.RawPath = ""
	return u.String()
}

type phenomRow struct {
	ID            string         `json:"jobId"`
	Apply         string         `json:"applyUrl"`
	Seq           string         `json:"jobSeqNo"`
	Title         string         `json:"title"`
	Location      string         `json:"location"`
	Places        []string       `json:"multi_location"`
	Description   string         `json:"descriptionTeaser"`
	Date          string         `json:"postedDate"`
	Brand         string         `json:"brand"`
	SiteType      string         `json:"siteType"`
	Visibility    string         `json:"visibilityType"`
	JobVisibility jsontext.Value `json:"jobVisibility"`
	Locale        string         `json:"locale"`
	Requisition   jsontext.Value `json:"reqId"`
}

type phenomResult struct {
	Status int  `json:"status"`
	Total  *int `json:"totalHits"`
	Data   struct {
		Jobs []phenomRow `json:"jobs"`
	} `json:"data"`
}

func (c *Client) phenomPage(ctx context.Context, b core.Board, offset int, links map[string]string) (jobPage, error) {
	d, err := c.phenomRows(ctx, b, offset)
	if err != nil {
		return jobPage{}, err
	}
	p := jobPage{total: *d.Total}
	for _, r := range d.Data.Jobs {
		link := links[r.Seq]
		if link == "" {
			link = links[r.ID]
		}
		if b.Slug == "jobs.thermofisher.com.global.en" {
			link = thermoJob(r.ID, r.Apply)
		} else if b.Slug == "careers.adobe.com.us.en" {
			link = workdayDetail("adobe.wd5.myworkdayjobs.com", "external_experienced", r.ID, r.Apply)
		} else if b.Slug == "careers.cisco.com.global.en" {
			link = workdayDetail("cisco.wd5.myworkdayjobs.com", "Cisco_Careers", r.ID, r.Apply)
		}
		if link == "" || !slug.MatchString(r.ID) {
			p.rows = append(p.rows, record{})
			continue
		}
		p.rows = append(p.rows, record{r.ID, core.Listing{URL: link, Title: r.Title, Location: r.Location, Areas: strings.Join(r.Places, " · "), Description: text(r.Description), Published: r.Date}})
	}
	return p, nil
}

func (c *Client) phenomRows(ctx context.Context, b core.Board, offset int) (phenomResult, error) {
	data, err := read(ctx, c.Public, BoardURL(b)+"?from="+strconv.Itoa(offset)+"&s=1", 4<<20)
	if err != nil {
		return phenomResult{}, err
	}
	return phenomResultPage(data)
}

func phenomResultPage(data []byte) (phenomResult, error) {
	_, payload, ok := bytes.Cut(data, []byte(`"eagerLoadRefineSearch":`))
	if !ok {
		return phenomResult{}, ErrFeed
	}
	raw, err := jsontext.NewDecoder(bytes.NewReader(payload)).ReadValue()
	var d phenomResult
	if err != nil || json.Unmarshal(raw, &d) != nil || d.Status != 200 || d.Total == nil || d.Data.Jobs == nil {
		return phenomResult{}, ErrFeed
	}
	return d, nil
}
