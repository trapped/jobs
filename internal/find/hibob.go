package find

import (
	"context"
	"encoding/json/v2"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// Bind the public site to the employer it actually serves. A predecessor
// or acquired company may still point to the successor's recruiting site.
var hiBobSites = map[string]struct{ name, domain string }{
	"atticus":     {"Atticus", "atticus.tech"},
	"beautypie":   {"Beauty Pie", "beautypie.com"},
	"cloudnc":     {"CloudNC", "cloudnc.com"},
	"corlytics":   {"Corlytics", "corlytics.com"},
	"ecologi":     {"Ecologi", "ecologi.com"},
	"element":     {"Element", "element.io"},
	"fleetspace":  {"Fleet Space Technologies", "fleetspace.com"},
	"fundbox":     {"Fundbox", "fundbox.com"},
	"kiteworks":   {"Kiteworks", "kiteworks.com"},
	"meandu":      {"me&u", "meandu.com"},
	"otrium":      {"Otrium", "otrium.com"},
	"qogita":      {"Qogita", "qogita.com"},
	"stori":       {"Stori", "storicard.com"},
	"sustaincert": {"SustainCERT", "sustain-cert.com"},
	"valr":        {"VALR", "valr.com"},
	"xanadu":      {"Xanadu", "xanadu.ai"},
	"zepz":        {"Zepz", "zepzpay.com"},
}

const hiBobHost = ".careers.hibob.com"

func HiBobHome(b core.Board) string {
	if b.Provider != "hibob" || !ValidBoard(b) {
		return ""
	}
	return "https://" + b.Slug + hiBobHost + "/jobs"
}

func hiBobBoard(u *url.URL) (core.Board, bool) {
	slug, ok := strings.CutSuffix(u.Host, hiBobHost)
	path := strings.TrimSuffix(u.Path, "/")
	id, post := strings.CutPrefix(path, "/jobs/")
	b := core.Board{Provider: "hibob", Slug: slug}
	return b, ok && ValidBoard(b) && (path == "" || path == "/jobs" || post && postingUUID.MatchString(id))
}

// The public page shows part of the list at once. Check its displayed
// count, selected job and visible rows against the inventory in that visit.
type HiBobPage struct {
	Site      []byte   `json:"-"`
	Inventory []byte   `json:"-"`
	Titles    []string `json:"titles"`
	Total     []string `json:"total"`
	Heading   string   `json:"heading"`
	Apply     bool     `json:"apply"`
	Share     bool     `json:"share"`
}

type HiBobReader func(context.Context, core.Board) (HiBobPage, error)

type hiBobPost struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	Published        string `json:"publishedAt"`
	Description      string `json:"description"`
	Responsibilities string `json:"responsibilities"`
	Requirements     string `json:"requirements"`
	Benefits         string `json:"benefits"`
	Work             string `json:"workspaceType"`
	Contract         string `json:"employmentType"`
	HideLocation     bool   `json:"hideLocationInformation"`
	Site             string `json:"site"`
	Country          string `json:"country"`
	Places           []struct {
		Name    string `json:"displayValue"`
		Country string `json:"country"`
	} `json:"postingLocations"`
	Low      float64 `json:"payTransparencyMinSalary"`
	High     float64 `json:"payTransparencyMaxSalary"`
	Currency string  `json:"payTransparencySalaryCurrency"`
	Period   string  `json:"payTransparencySalaryPayPeriod"`
}

func (r hiBobPost) listing(name, home string, published time.Time) core.Listing {
	j := core.Listing{Title: r.Title, Company: name, URL: home + "/" + r.ID,
		Work: status(r.Work), Contract: contract(r.Contract), Published: published.UTC().Format(time.RFC3339),
		Description: text(strings.Join([]string{r.Description, r.Responsibilities, r.Requirements, r.Benefits}, "<br>"))}
	switch core.Fold(r.Contract) {
	case "temporary contract", "fixed term", "fixed term contract", "max term employee":
		j.Contract = "temporary"
	}
	var period string
	switch r.Period {
	case "Annual":
		period = "year"
	case "Monthly":
		period = "month"
	case "Hourly":
		period = "hour"
	}
	j.Pay = band(r.Low, r.High, r.Currency, period)
	if !r.HideLocation {
		for _, p := range r.Places {
			j.Location = addArea(j.Location, p.Name)
			j.Areas = addArea(j.Areas, p.Country)
		}
		if len(r.Places) == 0 {
			j.Location = strings.TrimSpace(r.Site)
			j.Areas = strings.TrimSpace(r.Country)
		}
		if j.Location == "" {
			j.Location = j.Areas
		}
	}
	return j
}

func (p HiBobPage) visible(rows []hiBobPost) bool {
	if len(rows) == 0 || len(rows) > 1000 || len(p.Total) != 1 || p.Total[0] != "Total: "+strconv.Itoa(len(rows)) || !p.Apply || !p.Share || len(p.Titles) == 0 || len(p.Titles) > len(rows) {
		return false
	}
	normalize := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	seen := make(map[string]bool, len(rows))
	titles := make(map[string]int, len(rows))
	for _, r := range rows {
		title := normalize(r.Title)
		if title == "" || !postingUUID.MatchString(r.ID) || seen[r.ID] {
			return false
		}
		seen[r.ID] = true
		titles[title]++
	}
	selected := false
	for _, s := range p.Titles {
		title := normalize(s)
		if titles[title] == 0 {
			return false
		}
		titles[title]--
		selected = selected || title == normalize(p.Heading)
	}
	return selected
}

func (c *Client) hiBob(ctx context.Context, b core.Board) (Batch, error) {
	home := HiBobHome(b)
	if c.HiBob == nil || home == "" {
		return Batch{}, ErrFeed
	}
	ctx, cancel := context.WithTimeout(ctx, 100*time.Second)
	defer cancel()
	p, err := c.HiBob(ctx, b)
	if err != nil {
		return Batch{}, err
	}
	var site struct {
		Name      string `json:"companyName"`
		Published bool   `json:"isPublished"`
	}
	var inventory struct {
		Rows []hiBobPost `json:"jobAdDetails"`
	}
	name := hiBobSites[b.Slug].name
	if len(p.Site) > 256<<10 || json.Unmarshal(p.Site, &site) != nil || !site.Published || strings.TrimSpace(site.Name) != name ||
		len(p.Inventory) > 5<<20 || json.Unmarshal(p.Inventory, &inventory) != nil || !p.visible(inventory.Rows) {
		return Batch{}, ErrFeed
	}
	dst := collect(b)
	now := time.Now()
	for _, r := range inventory.Rows {
		if core.Fold(r.Contract) == "internal" {
			continue
		}
		published, e := time.Parse(time.RFC3339Nano, r.Published)
		if e != nil || published.IsZero() || published.After(now) {
			dst.batch.Complete = false
			continue
		}
		j := r.listing(name, home, published)
		if len(j.Description) < 30 {
			dst.batch.Complete = false
			continue
		}
		dst.add(r.ID, j)
	}
	return dst.finish()
}
