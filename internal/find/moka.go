package find

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"net/http/cookiejar"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
	"golang.org/x/net/publicsuffix"
)

const mokaHost = "app.mokahr.com"

var mokaHandle = regexp.MustCompile(`^([a-z0-9][a-z0-9_-]{0,62})\.(social|campus)\.([1-9][0-9]{0,8})$`)
var mokaNumber = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{1,39}$`)

type mokaIndex struct {
	Org struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Label string `json:"displayName"`
		Type  string `json:"type"`
		Site  int    `json:"siteId"`
	} `json:"org"`
	Stats struct {
		Org   string `json:"orgId"`
		Total *int   `json:"total"`
	} `json:"jobStats"`
	Jobs []mokaRole `json:"jobs"`
}

type mokaRole struct {
	ID       string `json:"id"`
	Org      string `json:"orgId"`
	Title    string `json:"title"`
	Code     string `json:"mjCode"`
	Status   string `json:"status"`
	Open     string `json:"openedAt"`
	Close    string `json:"closedAt"`
	Category struct {
		Name string `json:"name"`
	} `json:"zhineng"`
	Department struct {
		Name string `json:"name"`
	} `json:"department"`
	Locations []struct {
		Country string `json:"country"`
	} `json:"locations"`
	Fields map[string]struct {
		Name  string         `json:"name"`
		Value jsontext.Value `json:"value"`
	} `json:"customFields"`
}

// Moka publishes a typed inventory on each career page. It can be a
// subset of the advertised total. The browser's hash routes identify
// postings but never provide proof that another page was read.
func (v *visit) moka() error {
	address := BoardURL(v.board)
	jar, e := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if e != nil {
		return e
	}
	client := v.client
	client.Jar = jar
	client.CheckRedirect = func(r *http.Request, prev []*http.Request) error {
		// One anonymous, same-URL redirect establishes a visitor session.
		if len(prev) != 1 || r.Method != http.MethodGet || r.URL.String() != address || r.Host != "" && r.Host != mokaHost {
			return http.ErrUseLastResponse
		}
		return nil
	}
	data, e := readAs(v.ctx, &client, address, "text/html", 5<<20)
	if e != nil {
		return e
	}
	return v.mokaIndex(data)
}

func (v *visit) mokaIndex(data []byte) error {
	parts := mokaHandle.FindStringSubmatch(v.board.Slug)
	if parts == nil {
		return ErrURL
	}
	kind := parts[2]
	if kind == "campus" {
		kind = "camp"
	}
	z := html.NewTokenizer(bytes.NewReader(data))
	z.SetMaxBuf(5 << 20)
	var index mokaIndex
	found := false
	for {
		t := z.Next()
		if t == html.ErrorToken {
			break
		}
		if t != html.StartTagToken && t != html.SelfClosingTagToken {
			continue
		}
		name, attr := z.TagName()
		if string(name) != "input" {
			continue
		}
		var id, typ, value string
		for attr {
			k, val, more := z.TagAttr()
			attr = more
			switch string(k) {
			case "id":
				id = string(val)
			case "type":
				typ = string(val)
			case "value":
				value = string(val)
			}
		}
		if id != "init-data" {
			continue
		}
		if found || typ != "hidden" || json.Unmarshal([]byte(value), &index) != nil {
			return ErrFeed
		}
		found = true
	}
	org := index.Org
	n := index.Stats.Total
	if !found || org.Type != kind || org.ID != parts[1] || org.ID != index.Stats.Org || strconv.Itoa(org.Site) != parts[3] ||
		org.Name == "" || n == nil || *n < 0 || *n > 1000000 || index.Jobs == nil || len(index.Jobs) > *n || len(index.Jobs) > 500 ||
		*n > 0 && len(index.Jobs) == 0 {
		return ErrFeed
	}
	company := org.Label
	if company == "" {
		company = org.Name
	}
	v.batch.Page.Total = *n
	v.batch.Page.Sample = true
	seen := map[string]bool{}
	for _, r := range index.Jobs {
		if r.Org != org.ID || !postingUUID.MatchString(r.ID) || seen[r.ID] {
			return ErrFeed
		}
		seen[r.ID] = true
	}
	for _, r := range index.Jobs {
		j, ok := r.listing(company, BoardURL(v.board))
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(r.ID, j)
	}
	return nil
}

func (r mokaRole) listing(company, board string) (core.Listing, bool) {
	opened, e := time.Parse(time.RFC3339, r.Open)
	if e != nil || opened.IsZero() || time.Now().Before(opened) || r.Status != "open" || r.Title == "" || !mokaNumber.MatchString(r.Code) {
		return core.Listing{}, false
	}
	if r.Close != "" {
		closed, err := time.Parse(time.RFC3339, r.Close)
		if err != nil || !closed.Before(opened) {
			return core.Listing{}, false
		}
	}
	var places []string
	for _, p := range r.Locations {
		country := strings.TrimSpace(p.Country)
		if country == "中国" {
			country = "China"
		}
		if country == "" {
			return core.Listing{}, false
		}
		if !slices.Contains(places, country) {
			places = append(places, country)
		}
	}
	if len(places) == 0 {
		return core.Listing{}, false
	}
	// Keep the published city when given. A numeric city ID and a street
	// address alone do not identify a city for a location-sensitive search.
	if len(r.Locations) == 1 {
		var city string
		for _, f := range r.Fields {
			if f.Name != "工作地所在城市" {
				continue
			}
			var s string
			if json.Unmarshal(f.Value, &s) == nil && s != "" {
				if city != "" && s != city {
					return core.Listing{}, false
				}
				city = s
			}
		}
		if city != "" {
			places = slices.Insert(places, 0, city)
		}
	}
	facts := []string{"Requisition · " + r.Code}
	if r.Category.Name != "" {
		facts = append(facts, "Job category · "+r.Category.Name)
	}
	if r.Department.Name != "" {
		facts = append(facts, "Department · "+r.Department.Name)
	}
	if len(facts) < 2 {
		return core.Listing{}, false
	}
	return core.Listing{URL: board + "#/job/" + r.ID, Title: r.Title, Company: company, Location: strings.Join(places, ", "), Published: opened.UTC().Format(time.RFC3339), Description: strings.Join(facts, "\n")}, true
}
