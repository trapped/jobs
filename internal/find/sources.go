package find

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"html"
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
	xhtml "golang.org/x/net/html"
)

func text(s string) string {
	z := xhtml.NewTokenizer(strings.NewReader(html.UnescapeString(s)))
	var line strings.Builder
	var lines []string
	flush := func() {
		if t := strings.Join(strings.Fields(line.String()), " "); t != "" {
			lines = append(lines, t)
		}
		line.Reset()
	}
	skip := false
	for {
		token := z.Next()
		switch token {
		case xhtml.ErrorToken:
			flush()
			return strings.Join(lines, "\n")
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken, xhtml.EndTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "script", "style":
				skip = token == xhtml.StartTagToken
			case "p", "div", "section", "li", "ol", "ul", "br", "h1", "h2", "h3", "h4", "h5", "h6", "tr":
				flush()
			}
		case xhtml.TextToken:
			if !skip {
				line.Write(z.Text())
			}
		}
	}
}
func status(raw string) string {
	switch core.Fold(raw) {
	case "on site", "onsite", "office", "in office":
		return "onsite"
	case "hybrid":
		return "hybrid"
	case "remote", "telecommute", "fully remote":
		return "remote"
	}
	return "unknown"
}
func contract(raw string) string {
	switch core.Fold(raw) {
	case "fulltime", "full time", "plny uvazok":
		return "full-time"
	case "parttime", "part time", "ciastocny uvazok", "skrateny uvazok":
		return "part-time"
	case "intern", "internship":
		return "internship"
	case "contract", "contractor", "freelance":
		return "contract"
	case "temporary", "temp":
		return "temporary"
	}
	return "unknown"
}

type lever struct {
	ID    string `json:"id"`
	Title string `json:"text"`
	URL   string `json:"hostedUrl"`
	Desc  string `json:"descriptionPlain"`
	Work  string `json:"workplaceType"`
	Lists []struct {
		Content string `json:"content"`
	} `json:"lists"`
	Categories struct {
		Location string `json:"location"`
		Contract string `json:"commitment"`
	} `json:"categories"`
	Pay struct {
		Low      float64 `json:"min"`
		High     float64 `json:"max"`
		Currency string  `json:"currency"`
		Period   string  `json:"interval"`
	} `json:"salaryRange"`
}
type ashbyAddress struct {
	Postal struct {
		Country string `json:"addressCountry"`
	} `json:"postalAddress"`
}

type ashby struct {
	Jobs []struct {
		ID        string       `json:"id"`
		Title     string       `json:"title"`
		Location  string       `json:"location"`
		URL       string       `json:"jobUrl"`
		Address   ashbyAddress `json:"address"`
		Secondary []struct {
			Location string       `json:"location"`
			Address  ashbyAddress `json:"address"`
		} `json:"secondaryLocations"`
		Contract    string         `json:"employmentType"`
		Description string         `json:"descriptionPlain"`
		Work        string         `json:"workplaceType"`
		Remote      bool           `json:"isRemote"`
		Listed      *bool          `json:"isListed"`
		ShowPay     bool           `json:"shouldDisplayCompensationOnJobPostings"`
		Pay         jsontext.Value `json:"compensation"`
		Published   string         `json:"publishedAt"`
	} `json:"jobs"`
}

var slug = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,80}$`)

func (c *Client) Board(ctx context.Context, b core.Board) (Batch, error) {
	return c.BoardFrom(ctx, b, Cursor{})
}

// Cursor preserves a confirmed source position and whether the last
// observation ended at a provider limit. Only the scheduler can supply it.
type Cursor struct {
	Known      []string
	Portal     *PortalQuery
	Offset     int
	AfterLimit bool
}

func (c *Client) BoardFrom(ctx context.Context, b core.Board, cursor Cursor) (Batch, error) {
	batch, err := c.readProvider(ctx, b, cursor)
	// A failed continuation may retain positive records. Apply exactly the
	// same checks to those records as to a successful batch.
	// Some official feeds include evergreen application forms and employer
	// marketing. They are never a vacancy, even with a valid posting ID.
	filtered := batch.Ads[:0]
	for _, ad := range batch.Ads {
		if !vacancy(ad) {
			continue
		}
		filtered = append(filtered, ad)
	}
	clear(batch.Ads[len(filtered):])
	batch.Ads = filtered
	return batch, err
}

func (c *Client) readProvider(ctx context.Context, b core.Board, cursor Cursor) (Batch, error) {
	offset := cursor.Offset
	if !ValidBoard(b) || offset < 0 || offset > 1000000 {
		return Batch{}, ErrFeed
	}
	if b.Provider == "feishu" || (b.Provider == "tech" && b.Slug == "cider" && c.Feishu != nil) {
		return c.feishu(ctx, b)
	}
	if b.Provider == "hibob" {
		return c.hiBob(ctx, b)
	}
	var endpoint string
	switch b.Provider {
	case "tech", "yc", "careers", "rippling", "bamboohr", "comeet", "pinpoint", "jazzhr", "kula", "freshteam", "manatal", "deel", "recruiterflow", "paylocity", "trakstar", "screenloop", "join", "jobscore", "dover", "lucca", "pyjama", "omnihr", "moka", "talentio", "greeting", "werecruit", "homerun", "humi", "icims", "employmenthero", "keka", "zoho", "polymer", "trinethire", "adp", "inhire", "needle", "hiringthing", "ripplingats":
		return c.nativeBoard(ctx, b, cursor)
	case "eures":
		if b.Slug == "portal" {
			if cursor.Portal == nil {
				return c.portal(ctx, PortalQuery{Field: "latest", Page: 1})
			}
			return c.portal(ctx, *cursor.Portal)
		}
		return c.eures(ctx, b, offset)
	case "teamtailor":
		return c.teamtailor(ctx, b)
	case "phenom":
		if _, ok := phenomSites[b.Slug]; ok {
			return c.nativeBoard(ctx, b, cursor)
		}
		return c.requisitions(ctx, b, offset)
	case "employer":
		return c.structuredBoard(ctx, b, offset)
	case "successfactors":
		if locales := unifiedLocales(b.Slug); len(locales) != 0 {
			return c.unifiedSAP(ctx, b, locales)
		}
		if b.Slug == "basf.jobs" || b.Slug == "jobs.danfoss.com" {
			return c.structuredBoard(ctx, b, offset)
		}
		return c.requisitions(ctx, b, offset)
	case "oracle":
		return c.oracle(ctx, b, offset)
	case "prospective", "smartrecruiters":
		return c.requisitions(ctx, b, offset)
	case "gem":
		return c.gem(ctx, b)
	case "workday":
		return c.workday(ctx, b, cursor)
	case "jobvite":
		return c.jobvite(ctx, b)
	case "recruitee":
		return c.recruitee(ctx, b)
	case "factorial":
		if factorialHandle(b.Slug) != "" {
			return c.nativeBoard(ctx, b, cursor)
		}
		fallthrough
	case "personio", "atom", "breezy":
		return c.publicBoard(ctx, b)
	case "greenhouse":
		return c.greenhouse(ctx, b)
	case "ashby":
		return c.ashbyBoard(ctx, b, cursor)
	case "workable":
		endpoint = "https://apply.workable.com/api/v1/widget/accounts/" + b.Slug + "?details=true"
	case "lever-eu":
		endpoint = "https://api.eu.lever.co/v0/postings/" + b.Slug + "?mode=json"
	case "lever":
		endpoint = "https://api.lever.co/v0/postings/" + b.Slug + "?mode=json"
	default:
		return Batch{}, ErrFeed
	}
	data, e := read(ctx, c.Public, endpoint, 32<<20)
	if e != nil {
		return Batch{}, e
	}
	return decodeBoard(data, b)
}
func decodeBoard(data []byte, b core.Board) (Batch, error) {
	out := Batch{Complete: true}
	seen := map[string]bool{}
	add := func(id string, j core.Listing) {
		j, e := Validate(j)
		if e != nil || strings.TrimSpace(id) == "" || len(id) > 2048 || strings.ContainsRune(id, 0) || id == "0" || seen[id] {
			out.Complete = false
			return
		}
		seen[id] = true
		if j.Company == "" {
			j.Company = company(b)
		}
		out.Ads = append(out.Ads, Ad{j, b.Provider + ":" + b.Slug, id, 3})
	}
	switch b.Provider {
	case "greenhouse":
		return streamGreenhouse(bytes.NewReader(data), b)
	case "workable":
		if err := addWorkable(data, b, add); err != nil {
			return Batch{}, err
		}
	case "lever", "lever-eu":
		var r []lever
		if json.Unmarshal(data, &r) != nil || r == nil {
			return Batch{}, ErrFeed
		}
		for _, j := range r {
			desc := j.Desc
			for _, l := range j.Lists {
				desc += "\n" + text(l.Content)
			}
			pay := band(j.Pay.Low, j.Pay.High, j.Pay.Currency, interval(j.Pay.Period))
			add(j.ID, core.Listing{Title: j.Title, URL: j.URL, Location: j.Categories.Location, Description: desc, Work: status(j.Work), Contract: contract(j.Categories.Contract), Pay: pay})
		}
	case "ashby":
		var r ashby
		if json.Unmarshal(data, &r) != nil || r.Jobs == nil {
			return Batch{}, ErrFeed
		}
		for _, j := range r.Jobs {
			if j.Listed != nil && !*j.Listed {
				continue
			}
			var pay core.Pay
			var bands []core.SalaryBand
			if j.ShowPay {
				bands = ashbyBands(j.Pay)
				pay = ashbyPay(j.Pay)
			}
			w := status(j.Work)
			if w == "unknown" && j.Remote {
				w = "remote"
			}
			areas := ""
			if country := j.Address.Postal.Country; !strings.EqualFold(country, j.Location) {
				areas = addArea(areas, country)
			}
			for _, l := range j.Secondary {
				areas = addArea(areas, l.Location)
				areas = addArea(areas, l.Address.Postal.Country)
			}
			add(j.ID, core.Listing{Title: j.Title, URL: j.URL, Location: j.Location, Areas: areas, Bands: bands, Description: j.Description, Published: j.Published, Work: w, Pay: pay, Contract: contract(j.Contract)})
		}
	default:
		return Batch{}, ErrFeed
	}
	if !out.Complete {
		out.Warning = "Incomplete board. Previous listings retained."
	}
	return out, nil
}
