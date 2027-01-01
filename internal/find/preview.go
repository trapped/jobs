package find

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Preview inspects a single public destination, never a link nested in its markup.
func (c *Client) Preview(ctx context.Context, raw string) (core.Listing, bool, error) {
	link, e := Clean(raw)
	if e != nil {
		return core.Listing{}, false, e
	}
	if u, err := url.Parse(link); err == nil {
		if id := portalID(u); id != "" {
			j, gone, err := readPortalOffer(ctx, c.portalClient(), id)
			if gone || err != nil {
				return core.Listing{}, false, ErrFeed
			}
			return j, true, nil
		}
	}
	data, e := read(ctx, c.Public, link, 4<<20)
	if e != nil {
		return core.Listing{}, false, e
	}
	return parsePage(link, data)
}

type address struct {
	Locality string         `json:"addressLocality"`
	Region   string         `json:"addressRegion"`
	Country  jsontext.Value `json:"addressCountry"`
}
type place struct {
	Address address `json:"address"`
}
type named struct {
	Name   string         `json:"name"`
	SameAs jsontext.Value `json:"sameAs"`
}
type jobLD struct {
	Language       jsontext.Value   `json:"inLanguage"`
	Identifier     jsontext.Value   `json:"identifier"`
	Link           jsontext.Value   `json:"url"`
	Duties         jsontext.Value   `json:"responsibilities"`
	Qualifications jsontext.Value   `json:"qualifications"`
	Type           jsontext.Value   `json:"@type"`
	Graph          []jsontext.Value `json:"@graph"`
	Title          string           `json:"title"`
	Desc           string           `json:"description"`
	Date           string           `json:"datePosted"`
	Until          string           `json:"validThrough"`
	Employer       named            `json:"hiringOrganization"`
	Workplace      string           `json:"jobLocationType"`
	Eligible       jsontext.Value   `json:"applicantLocationRequirements"`
	Contract       jsontext.Value   `json:"employmentType"`
	Location       jsontext.Value   `json:"jobLocation"`
	Salary         struct {
		Currency string `json:"currency"`
		Value    struct {
			Low    jsontext.Value `json:"minValue"`
			High   jsontext.Value `json:"maxValue"`
			Amount jsontext.Value `json:"value"`
			Period string         `json:"unitText"`
		} `json:"value"`
	} `json:"baseSalary"`
}

func many[T any](v jsontext.Value) []T {
	var list []T
	if len(v) == 0 {
		return nil
	}
	if v.Kind() == '[' {
		if json.Unmarshal(v, &list) == nil {
			return list
		}
		return nil
	}
	var one T
	if json.Unmarshal(v, &one) != nil {
		return nil
	}
	return []T{one}
}
func extract(v jsontext.Value, depth int) []jobLD {
	if depth > 3 {
		return nil
	}
	var out []jobLD
	for _, item := range many[jsontext.Value](v) {
		var ld jobLD
		if json.Unmarshal(item, &ld) != nil {
			continue
		}
		for _, kind := range many[string](ld.Type) {
			if kind == "JobPosting" && ld.Title != "" {
				out = append(out, ld)
				break
			}
		}
		for _, nested := range ld.Graph {
			out = append(out, extract(nested, depth+1)...)
		}
	}
	return out
}
func amount(raw jsontext.Value) int {
	n, e := strconv.ParseFloat(strings.Trim(string(raw), "\""), 64)
	if e != nil || !(n > 0 && n <= 1e9) {
		return 0
	}
	return int(n)
}
func (ld jobLD) listing(raw string) core.Listing {
	j := core.Listing{URL: raw, Title: ld.Title, Company: ld.Employer.Name, Published: ld.Date, Description: text(ld.Desc), Work: status(ld.Workplace)}
	if t := many[string](ld.Contract); len(t) == 1 {
		j.Contract = contract(t[0])
	}
	var locations []string
	for _, p := range many[place](ld.Location) {
		a := p.Address
		var country string
		if json.Unmarshal(a.Country, &country) != nil {
			var name named
			if json.Unmarshal(a.Country, &name) == nil {
				country = name.Name
			}
		}
		var parts []string
		// Some structured addresses include the region in both fields.
		if a.Region != "" && (a.Locality == a.Region || strings.HasSuffix(a.Locality, ", "+a.Region)) {
			a.Region = ""
		}
		for _, s := range []string{a.Locality, a.Region, country} {
			if s != "" {
				parts = append(parts, s)
			}
		}
		if len(parts) > 0 {
			locations = append(locations, strings.Join(parts, ", "))
		}
	}
	j.Location = strings.Join(locations, " / ")
	for _, region := range many[named](ld.Eligible) {
		j.Areas = addArea(j.Areas, region.Name)
	}
	value := ld.Salary.Value
	period := strings.ToLower(value.Period)
	switch period {
	case "year", "month", "hour", "day", "week":
		if len(ld.Salary.Currency) == 3 {
			j.Pay = core.Pay{Low: amount(value.Low), High: amount(value.High), Currency: strings.ToUpper(ld.Salary.Currency), Period: period}
			if fixed := amount(value.Amount); fixed > 0 {
				j.Pay.Low = fixed
				j.Pay.High = fixed
			}
		}
	}
	return j
}
func parsePage(link string, data []byte) (core.Listing, bool, error) {
	z := html.NewTokenizer(bytes.NewReader(data))
	var jobs []jobLD
	var fallback core.Listing
	fallback.URL = link
	for {
		t := z.Next()
		if t == html.ErrorToken {
			break
		}
		if t != html.StartTagToken && t != html.SelfClosingTagToken {
			continue
		}
		tag := z.Token()
		switch tag.Data {
		case "title":
			if z.Next() == html.TextToken {
				fallback.Title = string(z.Text())
			}
		case "meta":
			var name, value string
			for _, a := range tag.Attr {
				if a.Key == "name" || a.Key == "property" {
					name = a.Val
				}
				if a.Key == "content" {
					value = a.Val
				}
			}
			if name == "description" || name == "og:description" {
				fallback.Description = value
			}
		case "script":
			for _, a := range tag.Attr {
				if a.Key == "type" && strings.EqualFold(a.Val, "application/ld+json") && z.Next() == html.TextToken {
					jobs = append(jobs, extract(z.Text(), 0)...)
					break
				}
			}
		}
	}
	if len(jobs) > 1 {
		return core.Listing{}, false, fmt.Errorf("multiple postings")
	}
	if len(jobs) == 1 {
		ld := jobs[0]
		if len(ld.Until) >= 10 {
			if until, e := time.Parse(time.DateOnly, ld.Until[:10]); e == nil && until.AddDate(0, 0, 1).Before(time.Now()) {
				return core.Listing{}, false, fmt.Errorf("expired posting")
			}
		}
		j, e := Validate(ld.listing(link))
		return j, true, e
	}
	j, e := Validate(fallback)
	return j, false, e
}

var greenhousePath = regexp.MustCompile(`^/([A-Za-z0-9_-]+)/jobs/([0-9]+)/?$`)

// Questions reads the public form schema only. No submitted answers or private values leave the server.
func (c *Client) Questions(ctx context.Context, raw string) ([]core.Answer, error) {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || (u.Host != "job-boards.greenhouse.io" && u.Host != "job-boards.eu.greenhouse.io" && u.Host != "boards.greenhouse.io") {
		return nil, ErrURL
	}
	m := greenhousePath.FindStringSubmatch(u.Path)
	if m == nil {
		return nil, ErrURL
	}
	data, e := read(ctx, c.Public, "https://boards-api.greenhouse.io/v1/boards/"+m[1]+"/jobs/"+m[2]+"?questions=true", 4<<20)
	if e != nil {
		return nil, e
	}
	type question struct {
		Label    string `json:"label"`
		Required bool   `json:"required"`
	}
	var form struct {
		Questions  []question `json:"questions"`
		Location   []question `json:"location_questions"`
		Compliance []question `json:"compliance"`
	}
	if json.Unmarshal(data, &form) != nil || len(form.Questions) == 0 {
		return nil, ErrFeed
	}
	qs := append(form.Questions, form.Location...)
	var out []core.Answer
	for _, q := range qs {
		if strings.TrimSpace(q.Label) == "" || len([]rune(q.Label)) > 600 || len(out) >= 80 {
			return nil, ErrFeed
		}
		out = append(out, core.Answer{Question: q.Label, Required: q.Required})
	}
	return out, nil
}
