package find

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// Getro publishes either a single sitemap or an index. Only read fixed
// company and job map names on the configured host. One sample per company
// is enough to find a public ATS link, even for a very large hiring board.
var (
	getroJobMap = regexp.MustCompile(`^/sitemap_jobs[0-9]{0,2}\.xml$`)
	getroSample = regexp.MustCompile(`^[0-9]{1,14}-[a-zA-Z0-9_.~-]{1,450}$`)
)

func (v *visit) getroDirectory(base string) (PortfolioFeed, error) {
	origin := strings.TrimSuffix(base, "/companies")
	data, err := v.get(origin + "/sitemap.xml")
	if err != nil {
		return PortfolioFeed{}, err
	}
	var companies string
	var parts []string
	err = sitemap(data, "index", func(link string) {
		path, ok := strings.CutPrefix(link, origin)
		if !ok {
			return
		}
		if path == "/sitemap_companies.xml" {
			companies = link
		}
		if getroJobMap.MatchString(path) {
			parts = append(parts, link)
		}
	})
	if err == nil {
		if companies == "" || len(parts) > 16 {
			return PortfolioFeed{}, ErrFeed
		}
		data, err = v.get(companies)
		if err != nil {
			return PortfolioFeed{}, err
		}
	}
	refs := map[string]InvestorRef{}
	var slugs []string
	parse := func(b []byte, allowNew bool) error {
		return sitemap(b, "", func(link string) {
			path, ok := strings.CutPrefix(strings.TrimSuffix(link, "/"), base+"/")
			if !ok {
				return
			}
			slug, sample, job := strings.Cut(path, "/jobs/")
			if !validProfile("", slug) {
				return
			}
			old, known := refs[slug]
			if !known {
				if !allowNew || len(slugs) >= 20000 {
					return
				}
				old.Slug = slug
				slugs = append(slugs, slug)
				refs[slug] = old
			}
			if !job || !getroSample.MatchString(sample) || strings.Contains(sample, "..") {
				return
			}
			prev, _, _ := strings.Cut(old.Sample, "-")
			cur, _, _ := strings.Cut(sample, "-")
			if len(cur) > len(prev) || len(cur) == len(prev) && cur > prev {
				refs[slug] = InvestorRef{Slug: slug, Sample: sample}
			}
		})
	}
	if parse(data, true) != nil {
		return PortfolioFeed{}, ErrFeed
	}
	for _, link := range parts {
		page, err := v.get(link)
		if err != nil {
			return PortfolioFeed{}, err
		}
		if parse(page, false) != nil {
			return PortfolioFeed{}, ErrFeed
		}
	}
	out := PortfolioFeed{}
	for _, slug := range slugs {
		out.Profiles = append(out.Profiles, refs[slug])
	}
	return out.normalized()
}

func investorProfileLink(id string, r InvestorRef) string {
	if !validProfile(id, r.Slug) {
		return ""
	}
	if source, ok := investmentMaps[id]; ok {
		return source.origin + source.profile + r.Slug + "/"
	}
	switch id {
	case "yc":
		return ycSite + "/companies/" + r.Slug
	case "a16z-hiring":
		return "https://jobs.a16z.com/jobs/" + r.Slug
	case "sosv":
		return "https://sosv.com/company/" + r.Slug + "/"
	case "workdayventures":
		return "https://ventures.workday.com/en-us/partner-companies/" + r.Slug + ".html"
	case "blume":
		return "https://blume.vc/" + r.Slug
	case "canaan", "ciscoinvest", "walden", "nexusvp", "mventures", "bivfund", "kalaari", "stellaris":
		return investorURL(id) + "/" + r.Slug
	case "kaszek":
		return "https://kaszek.com/company/" + r.Slug + "/"
	case "sofinnova":
		return investorURL(id) + "/" + r.Slug
	case "peakxv":
		return "https://www.peakxv.com/companies/" + r.Slug
	case "flagship":
		return investorURL(id) + "/" + r.Slug
	case "salesforce", "asabys", "greylock", "ivp", "index", "capitalg":
		return investorURL(id) + r.Slug + "/"
	case "redpoint":
		return "https://www.redpoint.com/companies/" + r.Slug + "/"
	case "speedrun", "racapital", "bvp", "northzone", "nea", "softbank":
		return investorURL(id) + "/" + r.Slug
	}
	if considerFunds[id] != "" {
		return strings.TrimSuffix(investorURL(id), "/companies") + "/jobs/" + r.Slug
	}
	if !isGetro(id) {
		return ""
	}
	path := investorURL(id) + "/" + r.Slug
	if r.Sample != "" {
		if !getroSample.MatchString(r.Sample) || strings.Contains(r.Sample, "..") {
			return ""
		}
		path += "/jobs/" + r.Sample
	}
	return path
}

func (c *Client) InvestorProfile(ctx context.Context, id string, r InvestorRef) (Member, error) {
	ctx, cancel := context.WithTimeout(ctx, 24*time.Second)
	defer cancel()
	v := visit{ctx: ctx, client: *c.Public}
	v.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	link := investorProfileLink(id, r)
	if link == "" {
		return Member{}, ErrURL
	}
	if considerFunds[id] != "" {
		return v.considerProfile(id, link, r)
	}
	data, err := v.get(link)
	var status *statusError
	if isGetro(id) && r.Sample != "" && errors.As(err, &status) && (status.code == 404 || status.code == 410) {
		r.Sample = ""
		data, err = v.get(investorProfileLink(id, r))
	}
	if err != nil {
		return Member{}, err
	}
	m, err := investorProfile(id, r, data)
	if err == nil {
		v.resolveReferences(&m)
	}
	return m, err
}

func (v *visit) resolveReferences(m *Member) {
	if m.doverID != "" && len(m.Boards) == 0 {
		v.resolveDover(m)
	}
	if m.paylocityID != "" && len(m.Boards) == 0 {
		// A portfolio often supplies a numeric posting ID instead of the
		// public board UUID. Resolve only on the provider's fixed public host.
		if d, e := v.get(paylocityDetailURL(m.paylocityID)); e == nil {
			m.resolvePaylocity(d)
		}
	}
}

func investorProfile(id string, r InvestorRef, data []byte) (Member, error) {
	var out PortfolioFeed
	if _, ok := investmentMaps[id]; ok {
		return investmentProfile(id, r, data)
	}
	switch id {
	case "blume", "nexusvp", "mventures", "bivfund", "kalaari", "stellaris":
		return holdingCompany(id, r, data)
	case "walden":
		return waldenCompany(r, data)
	case "workdayventures", "ciscoinvest", "canaan":
		return corporateInvestmentProfile(id, r, data)
	case "kaszek":
		return kaszekProfile(r, data)
	case "sofinnova":
		return sofinnovaProfile(r, data)
	case "speedrun":
		var response struct {
			Props struct {
				Page struct {
					Company speedCompany `json:"company"`
				} `json:"pageProps"`
			} `json:"props"`
		}
		if json.Unmarshal(scriptID(data, "__NEXT_DATA__"), &response) != nil {
			return Member{}, ErrFeed
		}
		company := response.Props.Page.Company
		if company.Slug != r.Slug || !speedCohort.MatchString(r.Sample) || company.Cohort != r.Sample {
			return Member{}, ErrFeed
		}
		if company.Site == "" && strings.TrimSpace(company.Name) != "" {
			return Member{Key: "@speedrun:" + company.Slug, Name: Short(company.Name, 110), Funds: []string{"speedrun", "a16z"}}, nil
		}
		m := out.add(id, company.Name, company.Site, true)
		if m == nil {
			return Member{}, ErrFeed
		}
		m.Funds = append(m.Funds, "a16z")
		return *m, nil
	case "softbank":
		entry, err := visionPage(data)
		if err != nil || entry.Slug != r.Slug {
			return Member{}, ErrFeed
		}
		status := entry.Status.Title
		m := out.add(id, entry.Name, entry.Link, status != "Acquired" && status != "Exited" && status != "Defunct")
		if m == nil {
			return Member{}, ErrFeed
		}
		return *m, nil
	case "yc":
		p, err := ycPage(data, r.Slug)
		if err != nil {
			return Member{}, err
		}
		co := p.Props.Company
		// Some YC alumni now link to an acquirer. Keep those YC
		// profiles distinct from the purchaser's current board.
		switch {
		case r.Slug == "humi" && companyDomain(co.Website) == "employmenthero.com":
			co.Website = "humi.ca"
		case r.Slug == "1000memories" && companyDomain(co.Website) == "ancestry.com":
			co.Website = ""
		}
		m := out.addProfile(id, r.Slug, co.Name, co.Website, co.Status == "Active")
		if m == nil {
			return Member{Key: "@yc:" + r.Slug, Name: Short(co.Name, 110), YC: r.Slug, Funds: []string{"yc"}}, nil
		}
		m.YC = r.Slug
		return *m, nil
	case "a16z-hiring":
		key, rest, _ := strings.Cut(r.Sample, "|")
		domain, name, _ := strings.Cut(rest, "|")
		m := out.add(id, name, domain, true)
		if m == nil || m.Domain != employerSite(domain) || !validProfile(id, key) {
			return Member{}, ErrFeed
		}
		var jobs []struct {
			Company string `json:"company_id"`
			Link    string `json:"apply_url"`
		}
		if json.Unmarshal(firstArray(flightData(data), "jobs"), &jobs) != nil {
			return Member{}, ErrFeed
		}
		matched := false
		for _, j := range jobs {
			if j.Company == key {
				m.recognize(j.Link)
				matched = true
			}
		}
		if !matched {
			return Member{}, ErrFeed
		}
		return *m, nil
	}
	if isGetro(id) {
		type company struct {
			ID     int64  `json:"id"`
			Slug   string `json:"slug"`
			Name   string `json:"name"`
			Domain string `json:"domain"`
		}
		var state struct {
			Props struct {
				Page struct {
					Company company `json:"company"`
					Initial struct {
						Jobs struct {
							Current struct {
								Slug    string  `json:"slug"`
								ID      int64   `json:"id"`
								Link    string  `json:"url"`
								Company company `json:"organization"`
							} `json:"currentJob"`
						} `json:"jobs"`
					} `json:"initialState"`
				} `json:"pageProps"`
			} `json:"props"`
		}
		if json.Unmarshal(scriptID(data, "__NEXT_DATA__"), &state) != nil {
			return Member{}, ErrFeed
		}
		co := state.Props.Page.Company
		var link string
		if r.Sample != "" {
			job := state.Props.Page.Initial.Jobs.Current
			if job.Slug != r.Sample || !strings.HasPrefix(job.Slug, strconv.FormatInt(job.ID, 10)+"-") {
				return Member{}, ErrFeed
			}
			co, link = job.Company, job.Link
		}
		if co.ID <= 0 || co.Slug != r.Slug {
			return Member{}, ErrFeed
		}
		m := out.add(id, co.Name, co.Domain, true)
		if m == nil {
			return Member{}, ErrFeed
		}
		if link != "" {
			m.recognize(link)
		}
		return *m, nil
	}
	return portfolioWebsite(id, data)
}

func portfolioWebsite(id string, data []byte) (Member, error) {
	doc, e := html.Parse(bytes.NewReader(data))
	if e != nil {
		return Member{}, ErrFeed
	}
	var title, site string
	for a := range doc.Descendants() {
		if a.Type != html.ElementNode {
			continue
		}
		if a.Data == "title" && title == "" {
			title, _, _ = strings.Cut(nodeText(a), " |")
			title, _, _ = strings.Cut(title, " - IVP")
			title = strings.TrimSuffix(strings.TrimPrefix(title, "NEA Portfolio: "), " - Northzone")
			if id == "asabys" {
				title = strings.TrimSuffix(title, " - Asabys Partners")
			}
		}
		if a.Data == "h1" && (id == "sosv" || id == "peakxv" || id == "capitalg" || id == "flagship") {
			title = nodeText(a)
		}
		if a.Data != "a" || site != "" {
			continue
		}
		href := attr(a, "href")
		if !strings.HasPrefix(href, "http") {
			continue
		}
		good := false
		switch id {
		case "salesforce":
			good = class(a, "profile__link")
		case "racapital":
			good = strings.EqualFold(strings.TrimSpace(nodeText(a)), "Website")
		case "asabys":
			good = a.Parent != nil && a.Parent.Data == "p" && attr(a, "data-wpel-link") == "external" && strings.Contains(strings.ToLower(nodeText(a)), companyDomain(href))
		case "sosv":
			good = class(a.Parent, "single-company-header__website")
		case "capitalg":
			good = strings.HasPrefix(attr(a, "aria-label"), "Visit the ") && strings.HasSuffix(attr(a, "aria-label"), " website")
		case "flagship":
			good = class(a, "company__logo-link")
		case "peakxv":
			good = class(a, "client-info_link")
		case "greylock":
			good = strings.HasSuffix(attr(a, "aria-label"), " website")
		case "index":
			good = class(a, "company-description__link--external")
		case "bvp":
			good = strings.Contains(strings.ToLower(nodeText(a)), "visit website")
		case "ivp":
			good = class(a, "base_link") && attr(a, "target") == "_blank"
		case "northzone":
			good = strings.EqualFold(nodeText(a), "company website")
		case "nea":
			for p := range a.Ancestors() {
				cl := attr(p, "class")
				if strings.Contains(cl, "_logoContainer") || strings.Contains(cl, "_itemWrapper") {
					good = true
					break
				}
			}
		case "redpoint":
			h := companyDomain(href)
			good = h != "" && strings.Contains(strings.ToLower(nodeText(a)), h)
		}
		if good && companyDomain(href) != "" {
			site = href
		}
	}
	var out PortfolioFeed
	m := out.add(id, title, site, true)
	if m == nil || strings.Contains(strings.ToLower(m.Name), "not found") {
		return Member{}, ErrFeed
	}
	return *m, nil
}
