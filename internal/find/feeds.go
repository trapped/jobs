package find

import (
	"bytes"
	"context"
	"encoding/xml"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Keep valid listings from a partial response. Never use an ambiguous snapshot
// as evidence that an opening has closed.
type collection struct {
	board core.Board
	batch Batch
	ids   map[string]bool
}

func collect(b core.Board) *collection {
	return &collection{board: b, batch: Batch{Complete: true}, ids: make(map[string]bool)}
}

func (c *collection) add(id string, job core.Listing) {
	if job.Company == "" {
		job.Company = company(c.board)
	}
	j, e := Validate(job)
	if e != nil || strings.TrimSpace(id) == "" || strings.ContainsRune(id, 0) || len(id) > 2048 || c.ids[id] || len(c.batch.Ads) >= 4000 && c.board.Provider != "greenhouse" {
		c.batch.Complete = false
		return
	}
	c.ids[id] = true
	c.batch.Ads = append(c.batch.Ads, Ad{j, c.board.Provider + ":" + c.board.Slug, id, 3})
}
func (c *collection) finish() (Batch, error) {
	if !c.batch.Complete {
		if len(c.batch.Ads) == 0 {
			return Batch{}, ErrFeed
		}
		if c.batch.Warning == "" {
			c.batch.Warning = "Partial board. Missing listings kept."
		}
	}
	return c.batch, nil
}

// Do not accept another tenant's document as evidence for a board,
// especially when a provider reports an empty inventory.
func (c *Client) inventoryClient() *http.Client {
	client := *c.Public
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &client
}

func (c *Client) publicBoard(ctx context.Context, b core.Board) (Batch, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	endpoint := BoardURL(b)
	client := c.Public
	switch b.Provider {
	case "breezy":
		endpoint += "json"
	case "personio":
		client = c.inventoryClient()
		endpoint += "xml?language=en"
	case "atom":
		endpoint += "feed.xml"
	}
	data, err := read(ctx, client, endpoint, 8<<20)
	if err != nil {
		return Batch{}, err
	}
	dst := collect(b)
	switch b.Provider {
	case "breezy":
		dst.breezy(data)
	case "personio":
		dst.personio(data)
	case "atom":
		dst.atom(data)
	case "factorial":
		root, err := html.Parse(bytes.NewReader(data))
		if err != nil {
			return Batch{}, ErrFeed
		}
		dst.factorial(root)
		if len(dst.batch.Ads) == 0 {
			return Batch{}, ErrFeed
		}
	default:
		return Batch{}, ErrFeed
	}
	return dst.finish()
}

// XML decoding alone accepts another document after the closing tag.
// Only an intact inventory can establish that a board is empty.
func singleFeed[T any](data []byte, target *T) bool {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	return decoder.Decode(target) == nil && len(bytes.TrimSpace(data[decoder.InputOffset():])) == 0
}

func (c *collection) personio(data []byte) {
	var feed struct {
		XMLName    xml.Name   `xml:"workzag-jobs"`
		Attributes []xml.Attr `xml:",any,attr"`
		Text       string     `xml:",chardata"`
		Other      []struct{} `xml:",any"`
		Positions  []struct {
			ID       string   `xml:"id"`
			Title    string   `xml:"name"`
			Company  string   `xml:"subcompany"`
			Office   string   `xml:"office"`
			Other    []string `xml:"additionalOffices>office"`
			Created  string   `xml:"createdAt"`
			Schedule string   `xml:"schedule"`
			Sections []struct {
				Name  string `xml:"name"`
				Value string `xml:"value"`
			} `xml:"jobDescriptions>jobDescription"`
		} `xml:"position"`
	}
	if !singleFeed(data, &feed) || feed.XMLName.Space != "" {
		c.batch.Complete = false
		return
	}
	if len(feed.Other) > 0 || strings.TrimSpace(feed.Text) != "" || (len(feed.Positions) == 0 && len(feed.Attributes) != 0) {
		c.batch.Complete = false
	}
	for _, p := range feed.Positions {
		if !slug.MatchString(p.ID) {
			c.batch.Complete = false
			continue
		}
		var parts []string
		for _, s := range p.Sections {
			parts = append(parts, text(s.Name), text(s.Value))
		}
		j := core.Listing{URL: BoardURL(c.board) + "job/" + p.ID, Company: p.Company, Title: p.Title, Description: strings.Join(parts, "\n"), Location: p.Office, Areas: strings.Join(p.Other, " · "), Contract: contract(p.Schedule), Published: p.Created}
		c.add(p.ID, j)
	}
}

func (c *collection) atom(data []byte) {
	var feed struct {
		XMLName xml.Name `xml:"http://www.w3.org/2005/Atom feed"`
		Entries []struct {
			ID    string `xml:"id"`
			Title string `xml:"title"`
			Links []struct {
				Rel  string `xml:"rel,attr"`
				Href string `xml:"href,attr"`
			} `xml:"link"`
			Content   string `xml:"content"`
			Summary   string `xml:"summary"`
			Published string `xml:"published"`
		} `xml:"entry"`
	}
	if xml.Unmarshal(data, &feed) != nil || feed.Entries == nil {
		c.batch.Complete = false
		return
	}
	for _, p := range feed.Entries {
		var link string
		for _, l := range p.Links {
			if l.Rel == "" || l.Rel == "alternate" {
				link = localLink(c.board.Slug, l.Href, "/jobs/")
				if link != "" {
					break
				}
			}
		}
		desc := p.Content
		if desc == "" {
			desc = p.Summary
		}
		c.add(p.ID, core.Listing{Title: p.Title, URL: link, Published: p.Published, Description: text(desc)})
	}
}

func attr(n *html.Node, k string) string {
	for _, a := range n.Attr {
		if a.Key == k {
			return a.Val
		}
	}
	return ""
}
func nodeText(n *html.Node) string {
	var words []string
	for child := range n.Descendants() {
		if child.Type == html.TextNode {
			words = append(words, strings.Fields(child.Data)...)
		}
	}
	return strings.Join(words, " ")
}

var pagePath = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,350}/?$`)

func localLink(host, raw, prefix string) string {
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		raw = "https://" + host + raw
	}
	clean, e := Clean(raw)
	if e != nil {
		return ""
	}
	u, e := url.Parse(clean)
	if e != nil || u.Host != host || u.RawPath != "" || !strings.HasPrefix(u.Path, prefix) || !pagePath.MatchString(strings.TrimPrefix(u.Path, prefix)) {
		return ""
	}
	return "https://" + host + u.Path
}

// Operator-supplied custom Factorial sites may expose only the list.
func (c *collection) factorial(root *html.Node) {
	for n := range root.Descendants() {
		if n.Type != html.ElementNode || n.Data != "li" || !class(n, "job-offer-item") && attr(n, "data-job-postings-url") == "" {
			continue
		}
		r, ok := factorialCard(n, c.board.Slug, false)
		if !ok {
			c.batch.Complete = false
			continue
		}
		c.add(r.id, core.Listing{URL: r.url, Title: r.title, Location: r.location, Work: r.work})
	}
}

// A careers page is only an index. Follow explicit same-host links,
// deduplicated and bounded to the first path segment. A redirect, list
// page, cross-host link or response without a single verified JobPosting
// cannot supply an ad. Preserve the existing URL identity across upgrades.
func careerPaths(host, prefix string, data []byte) []string {
	seen := map[string]bool{}
	var links []string
	z := html.NewTokenizer(bytes.NewReader(data))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return links
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			if t.Data != "a" {
				continue
			}
			for _, a := range t.Attr {
				if a.Key != "href" {
					continue
				}
				if strings.ContainsAny(a.Val, "?#") {
					continue
				}
				link := localLink(host, a.Val, prefix)
				if link == "" || seen[link] {
					continue
				}
				seen[link] = true
				links = append(links, link)
				if len(links) > 5000 {
					return nil
				}
			}
		}
	}
}

func (v *visit) careers(offset int) error {
	if octbrHost(v.board.Slug) {
		return v.hosted(offset)
	}
	data, err := v.get(BoardURL(v.board))
	if err != nil {
		return err
	}
	prefix := "/careers/"
	if v.board.Slug == "careers.visoid.com" {
		prefix = "/jobs/"
	}
	links := careerPaths(v.board.Slug, prefix, data)
	if v.board.Slug == "lunnoa.com" {
		// Its general contact form is not an advertised vacancy.
		links = slices.DeleteFunc(links, func(link string) bool { return link == "https://lunnoa.com/careers/open-application/" })
	}
	if len(links) == 0 {
		return ErrFeed
	}
	start, end := v.window(offset, len(links))
	for _, link := range links[start:end] {
		data, err := v.detail(link)
		if err != nil {
			return err
		}
		j, ok := officialPosting(data, link, false)
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		if v.board.Slug == "zeroeyes.com" && j.Location == "" && j.Company == "ZeroEyes" && postingUUID.MatchString(strings.TrimPrefix(link, "https://zeroeyes.com/careers/")) {
			j.Location = zeroEyesLocation(data, j.Title)
		}
		v.record(Identity(link), j)
	}
	return nil
}

// ZeroEyes leaves jobLocation empty in its JobPosting. Only use the
// labeled metadata block next to the identical vacancy title, never the
// office address in the footer or a location from the body text.
func zeroEyesLocation(data []byte, title string) string {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	var meta *html.Node
	for n := range root.Descendants() {
		if n.Type == html.ElementNode && n.Data == "h1" {
			if meta != nil || core.Fold(nodeText(n)) != core.Fold(title) {
				return ""
			}
			meta = nextElement(n)
			if meta == nil || meta.Data != "div" {
				return ""
			}
		}
	}
	if meta == nil {
		return ""
	}
	fields := map[string]string{}
	for row := range meta.ChildNodes() {
		if row.Type != html.ElementNode || row.Data != "div" {
			continue
		}
		var pair []string
		for cell := range row.ChildNodes() {
			if cell.Type == html.ElementNode && cell.Data == "span" {
				pair = append(pair, nodeText(cell))
			}
		}
		if len(pair) != 2 || fields[pair[0]] != "" {
			return ""
		}
		fields[pair[0]] = pair[1]
	}
	if fields["Department"] == "" || fields["Employment Type"] == "" {
		return ""
	}
	return fields["Location"]
}
