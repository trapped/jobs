package find

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// Directory slugs can differ from the hiring team handles. All links from
// these pages are also checked against the directory's opaque company ID.
func hiringHandle(slug string) string {
	switch slug {
	case "anduril-industries":
		return "anduril"
	case "base-power-company":
		return "base-power"
	case "valon-labs":
		return "valon"
	case "ekarobotics":
		return "eka-robotics"
	case "lassie-ai":
		return "lassie"
	case "andreessen-horowitz":
		return "a16z"
	}
	return slug
}

func (out *PortfolioFeed) flightDirectory(id string, data []byte) error {
	switch id {
	case "capone":
		return out.capitalOne(data)
	case "a16z-hiring":
		var rows []struct {
			ID     string `json:"id"`
			Slug   string `json:"slug"`
			Domain string `json:"domain"`
			Name   string `json:"name"`
			Count  int    `json:"jobCount"`
		}
		if json.Unmarshal(firstArray(data, "companies"), &rows) != nil {
			return ErrFeed
		}
		for _, row := range rows {
			m := out.add(id, row.Name, row.Domain, true)
			if m != nil && row.Count > 0 && validProfile(id, row.Slug) && validProfile(id, row.ID) {
				out.Profiles = append(out.Profiles, InvestorRef{Slug: hiringHandle(row.Slug), Sample: row.ID + "|" + m.Domain + "|" + m.Name})
			}
		}
	case "bvp":
		var rows []struct {
			Slug string `json:"slug"`
		}
		if json.Unmarshal(firstArray(data, "companies"), &rows) != nil {
			return ErrFeed
		}
		for _, r := range rows {
			if validProfile(id, r.Slug) {
				out.Profiles = append(out.Profiles, InvestorRef{Slug: r.Slug})
			}
		}
	case "nea":
		var rows []struct {
			URL    string `json:"url"`
			Status struct {
				Value string `json:"value"`
			} `json:"company_status_value"`
		}
		if json.Unmarshal(firstArray(data, "allCompanies"), &rows) != nil {
			return ErrFeed
		}
		for _, r := range rows {
			if r.Status.Value == "ipo" || r.Status.Value == "private" {
				out.pathRef(id, r.URL, "/portfolio/")
			}
		}
	case "bain":
		for range 24 {
			_, s, ok := bytes.Cut(data, []byte(`"portfolio":[`))
			if !ok {
				break
			}
			d := jsontext.NewDecoder(bytes.NewReader(data[len(data)-len(s)-1:]))
			value, err := d.ReadValue()
			var rows []struct {
				Name  string `json:"name"`
				Title string `json:"title"`
				Site  string `json:"company_website"`
			}
			if err != nil || json.Unmarshal(value, &rows) != nil {
				return ErrFeed
			}
			for _, r := range rows {
				if r.Title != "" {
					r.Name = r.Title
				}
				out.add(id, r.Name, r.Site, true)
			}
			data = s[d.InputOffset()-1:]
		}
	default:
		keys := []string{"companies"}
		if id == "felicis" {
			keys = []string{"all"}
		}
		if id == "accel-investments" {
			keys = []string{"initialCompanies", "exitedCompanies"}
		}
		for _, key := range keys {
			var rows []struct {
				Name    string `json:"name"`
				Title   string `json:"title"`
				Website string `json:"website"`
				Web     string `json:"web"`
				URL     string `json:"websiteUrl"`
				Status  string `json:"status"`
				Stage   string `json:"currentStage"`
			}
			if json.Unmarshal(firstArray(data, key), &rows) != nil {
				return ErrFeed
			}
			for _, r := range rows {
				if r.Name == "" {
					r.Name = r.Title
				}
				if r.Website == "" {
					r.Website = r.Web
				}
				if r.Website == "" {
					r.Website = r.URL
				}
				if r.Status == "" {
					r.Status = r.Stage
				}
				active := key != "exitedCompanies"
				switch strings.ToLower(r.Status) {
				case "acquired", "exited", "inactive", "defunct":
					active = false
				}
				out.add(id, r.Name, r.Website, active)
			}
		}
	}
	return nil
}

func (out *PortfolioFeed) pathRef(id, path, prefix string) {
	slug, ok := strings.CutPrefix(strings.TrimSuffix(path, "/"), prefix)
	if ok && validProfile(id, slug) {
		out.Profiles = append(out.Profiles, InvestorRef{Slug: slug})
	}
}

type visionCompany struct {
	Slug      string `json:"slug"`
	Name      string `json:"title"`
	Link      string `json:"link"`
	Published bool   `json:"published_to_prod"`
	Status    struct {
		Title string `json:"title"`
	} `json:"company_status"`
}

type visionEntry struct {
	visionCompany
	Modules []struct {
		Companies struct {
			Items []visionCompany `json:"data"`
		} `json:"portfolio_companies"`
	} `json:"modules"`
}

func visionPage(data []byte) (visionEntry, error) {
	var state struct {
		Props struct {
			Page struct {
				Entry visionEntry `json:"entry"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if json.Unmarshal(scriptID(data, "__NEXT_DATA__"), &state) != nil {
		return visionEntry{}, ErrFeed
	}
	return state.Props.Page.Entry, nil
}

func (out *PortfolioFeed) companyDirectory(id string, data []byte) error {
	switch id {
	case "softbank":
		entry, e := visionPage(data)
		if e != nil {
			return e
		}
		for _, mod := range entry.Modules {
			for _, co := range mod.Companies.Items {
				if co.Published && validProfile(id, co.Slug) {
					out.Profiles = append(out.Profiles, InvestorRef{Slug: co.Slug})
				}
			}
		}
	case "coatue", "coatue-private":
		type grid struct {
			Items []struct {
				Name   string `json:"name"`
				URL    string `json:"url"`
				Status string `json:"status"`
			} `json:"items"`
		}
		var state struct {
			Props struct {
				PageProps struct {
					Page struct {
						Sections struct {
							Items []struct {
								Public  grid `json:"portfolioGridItemCollection"`
								Private grid `json:"itemsCollection"`
							} `json:"items"`
						} `json:"sectionsCollection"`
					} `json:"page"`
				} `json:"pageProps"`
			} `json:"props"`
		}
		if json.Unmarshal(scriptID(data, "__NEXT_DATA__"), &state) != nil {
			return ErrFeed
		}
		for _, s := range state.Props.PageProps.Page.Sections.Items {
			for _, r := range append(s.Public.Items, s.Private.Items...) {
				out.add(id, r.Name, r.URL, r.Status != "Exited")
			}
		}
	case "founders-fund":
		var state struct {
			Companies []struct {
				Title struct {
					Name string `json:"rendered"`
				} `json:"title"`
				Profiles string `json:"profiles"`
			} `json:"companies"`
		}
		if json.Unmarshal(literal(data, "window.__data = "), &state) != nil {
			return ErrFeed
		}
		for _, r := range state.Companies {
			tree, e := html.Parse(strings.NewReader(r.Profiles))
			if e == nil {
				for a := range tree.Descendants() {
					if a.Data == "a" && strings.EqualFold(nodeText(a), "Website") {
						out.add(id, r.Title.Name, attr(a, "href"), true)
						break
					}
				}
			}
		}
	default:
		doc, e := html.Parse(bytes.NewReader(data))
		if e != nil {
			return ErrFeed
		}
		for n := range doc.Descendants() {
			if n.Type != html.ElementNode {
				continue
			}
			switch id {
			case "peakxv", "capitalg", "flagship":
				if n.Data != "a" {
					continue
				}
				href := attr(n, "href")
				switch {
				case id == "peakxv" && class(n, "com-header_inline-arrow-link"):
					out.pathRef(id, href, "/companies/")
				case id == "capitalg":
					out.pathRef(id, href, "/portfolio/")
				case id == "flagship" && class(n, "companies__grid-link"):
					out.pathRef(id, href, investorURL(id)+"/")
				}
			case "fiveam":
				if n.Data == "li" && class(n, "company-click") {
					out.add(id, attr(n, "data-title"), attr(n, "data-website"), !strings.Contains(attr(n, "data-groups"), "acquired"))
				}
			case "salesforce", "asabys", "racapital":
				if n.Data == "a" && (id != "salesforce" || class(n, "companies")) {
					out.pathRef(id, attr(n, "href"), strings.TrimSuffix(investorURL(id), "/")+"/")
				}
			case "silverlake", "meritech":
				out.investmentLink(id, n)
			case "passion":
				if n.Data == "a" && class(n, "portfolio-link") && strings.EqualFold(attr(n, "data-status"), "active") && n.Parent != nil && class(n.Parent, "portfolio-item") && strings.EqualFold(attr(n.Parent, "data-status"), "active") {
					out.add(id, attr(n, "data-title"), attr(n, "data-website-link"), true)
				}
			case "ciscoinvest", "workdayventures", "canaan":
				out.corporateProfileRef(id, n)
			case "intelcapital":
				out.intelInvestment(n)
			case "inveready":
				out.inveready(n)
			case "openaifund":
				out.startupFund(n)
			case "kaszek":
				if n.Data == "a" && class(n, "js-ajax-content") && n.Parent != nil && class(n.Parent, "c-company-list__item") {
					out.pathRef(id, attr(n, "href"), "https://kaszek.com/company/")
				}
			default:
				out.card(id, n)
			case "initialized":
				if n.Data == "a" && class(n, "logo-item") {
					out.add(id, attr(n, "title"), attr(n, "href"), true)
				}
			case "antler":
				if n.Data != "article" || !class(n, "company_wrap") {
					continue
				}
				var name, link string
				for ch := range n.Descendants() {
					if ch.Type != html.ElementNode {
						continue
					}
					if ch.Data == "h3" {
						name = nodeText(ch)
					}
					if ch.Data == "a" && class(ch, "company_visual") {
						link = attr(ch, "href")
					}
				}
				out.add(id, name, link, true)
			case "index":
				if n.Data != "script" || attr(n, "type") != "application/ld+json" || n.FirstChild == nil {
					continue
				}
				var ld struct {
					Graph []struct {
						Entity struct {
							Items []struct {
								URL string `json:"url"`
							} `json:"itemListElement"`
						} `json:"mainEntity"`
					} `json:"@graph"`
				}
				if json.Unmarshal([]byte(n.FirstChild.Data), &ld) == nil {
					for _, g := range ld.Graph {
						for _, r := range g.Entity.Items {
							out.pathRef(id, r.URL, investorURL(id))
						}
					}
				}
			case "greylock", "ivp", "northzone":
				if n.Data == "a" {
					out.pathRef(id, attr(n, "href"), "/portfolio/")
				}
			case "kleiner", "forerunner":
				if id == "kleiner" && (attr(n, "data-id") == "" || !class(n, "js-companies")) || id == "forerunner" && n.Data != "header" {
					continue
				}
				var name, link string
				for ch := range n.Descendants() {
					if ch.Type != html.ElementNode {
						continue
					}
					if ch.Data == "h2" && id == "kleiner" || class(ch, "invest__name") {
						name = nodeText(ch)
					}
					if ch.Data == "a" && (nodeText(ch) == "Website" || class(ch, "invest__visit")) {
						link = attr(ch, "href")
						break
					}
				}
				out.add(id, name, link, id != "kleiner" || attr(n, "data-current") == "1")
			}
		}
	}
	return nil
}

// Sequoia publishes a search index for its company pages. Only consume
// the exact asset declared on that page, hosted under its own site ID.
var sequoiaIndex = regexp.MustCompile(`^https://framerusercontent\.com/sites/1b1QJ6Gr5B06KwaurpRpvu/searchIndex-[a-zA-Z0-9_-]+\.json$`)

func (v *visit) sequoia(data []byte) (PortfolioFeed, error) {
	var out PortfolioFeed
	doc, e := html.Parse(bytes.NewReader(data))
	if e != nil {
		return out, ErrFeed
	}
	for n := range doc.Descendants() {
		if n.Data != "meta" || attr(n, "name") != "framer-search-index" {
			continue
		}
		link := attr(n, "content")
		if !sequoiaIndex.MatchString(link) {
			return out, ErrFeed
		}
		raw, e := read(v.ctx, &v.client, link, 18<<20)
		if e != nil {
			return out, e
		}
		return sequoiaDirectory(raw)
	}
	return out, ErrFeed
}

func sequoiaDirectory(data []byte) (PortfolioFeed, error) {
	var out PortfolioFeed
	d := jsontext.NewDecoder(bytes.NewReader(data))
	if t, e := d.ReadToken(); e != nil || t.Kind() != '{' {
		return out, ErrFeed
	}
	for d.PeekKind() != '}' {
		key, e := d.ReadToken()
		if e != nil {
			return out, ErrFeed
		}
		if !strings.HasPrefix(key.String(), "/companies/") {
			if d.SkipValue() != nil {
				return out, ErrFeed
			}
			continue
		}
		var entry struct {
			Title      string   `json:"title"`
			Paragraphs []string `json:"p"`
		}
		if json.UnmarshalDecode(d, &entry) != nil {
			return out, ErrFeed
		}
		title, _, _ := strings.Cut(entry.Title, " |")
		for i, s := range entry.Paragraphs {
			if i >= 5 && i <= 8 && domain.MatchString(strings.ToLower(s)) {
				out.add("sequoia", title, s, true)
				break
			}
		}
	}
	if _, e := d.ReadToken(); e != nil || d.PeekKind() != 0 {
		return PortfolioFeed{}, ErrFeed
	}
	return out.normalized()
}

// Speedrun's default page is a single cohort. Enumerate only the public
// cohort choices it lists and stop on incomplete or mismatched pages.
var speedCohort = regexp.MustCompile(`^SR[0-9]{3}$`)

type speedCompany struct {
	Slug   string `json:"slug"`
	Cohort string `json:"cohort"`
	Name   string `json:"name"`
	Site   string `json:"websiteUrl"`
}
type speedList struct {
	List struct {
		Total     int            `json:"total"`
		Companies []speedCompany `json:"companies"`
	} `json:"list"`
	Filters struct {
		Cohorts []string `json:"cohorts"`
	} `json:"filters"`
	Options struct {
		Cohorts []string `json:"cohorts"`
	} `json:"options"`
}

func speedPage(data []byte) (speedList, error) {
	var response struct {
		Props struct {
			Page speedList `json:"pageProps"`
		} `json:"props"`
	}
	if json.Unmarshal(scriptID(data, "__NEXT_DATA__"), &response) != nil {
		return speedList{}, ErrFeed
	}
	p := response.Props.Page
	if len(p.Filters.Cohorts) != 1 || !speedCohort.MatchString(p.Filters.Cohorts[0]) || p.List.Companies == nil || p.List.Total != len(p.List.Companies) || p.List.Total > 1000 {
		return speedList{}, ErrFeed
	}
	return p, nil
}
func (v *visit) speedrun(base string, data []byte) (PortfolioFeed, error) {
	first, e := speedPage(data)
	if e != nil || len(first.Options.Cohorts) == 0 || len(first.Options.Cohorts) > 24 {
		return PortfolioFeed{}, ErrFeed
	}
	var out PortfolioFeed
	seen := map[string]bool{}
	for _, cohort := range first.Options.Cohorts {
		if seen[cohort] || !speedCohort.MatchString(cohort) {
			return PortfolioFeed{}, ErrFeed
		}
		seen[cohort] = true
		page := first
		if cohort != first.Filters.Cohorts[0] {
			raw, err := v.get(base + "?cohort=" + cohort)
			if err != nil {
				return PortfolioFeed{}, err
			}
			page, err = speedPage(raw)
			if err != nil || page.Filters.Cohorts[0] != cohort {
				return PortfolioFeed{}, ErrFeed
			}
		}
		for _, co := range page.List.Companies {
			if !validProfile("speedrun", co.Slug) || co.Cohort != cohort || co.Name == "" {
				return PortfolioFeed{}, ErrFeed
			}
			out.Profiles = append(out.Profiles, InvestorRef{Slug: co.Slug, Sample: cohort})
		}
	}
	if !seen[first.Filters.Cohorts[0]] {
		return PortfolioFeed{}, ErrFeed
	}
	return out.normalized()
}
