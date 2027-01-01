package find

import (
	"bytes"
	"encoding/json/v2"
	"golang.org/x/net/html"
	"strings"
)

// Each CSX announcement publishes the class as a list, followed by
// unrelated navigation and investor links. Bind only the announced class.
type csxClass struct {
	Article, Lead string
	Size          int
}

var csxClasses = []csxClass{
	{"crypto-startup-accelerator-csx-spring-2024-cohort", "Here are the CSX Spring 2024 participants:", 25},
	{"announcing-the-csx-fall-2024-cohort", "Learn more about the Fall 2024 teams below:", 21},
	{"announcing-the-csx-04-cohort-in-san-francisco", "Here are the companies participating in CSX 04:", 11},
}

func (v *visit) csx() (PortfolioFeed, error) {
	var out PortfolioFeed
	for _, cohort := range csxClasses {
		data, e := v.get("https://a16zfrontier.com/posts/article/" + cohort.Article + "/")
		if e != nil {
			return PortfolioFeed{}, e
		}
		if err := out.csxMembers(cohort, data); err != nil {
			return PortfolioFeed{}, err
		}
	}
	return out.normalized()
}

func (out *PortfolioFeed) csxMembers(cohort csxClass, data []byte) error {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return ErrFeed
	}
	seen := map[string]bool{}
	for p := range root.Descendants() {
		if p.Type != html.ElementNode || p.Data != "p" || nodeText(p) != cohort.Lead {
			continue
		}
		list := p.NextSibling
		for list != nil && list.Type != html.ElementNode {
			list = list.NextSibling
		}
		if list == nil || list.Data != "ul" {
			return ErrFeed
		}
		for li := range list.ChildNodes() {
			if li.Type != html.ElementNode {
				continue
			}
			if li.Data != "li" {
				return ErrFeed
			}
			var m *Member
			for a := range li.ChildNodes() {
				if a.Type != html.ElementNode || a.Data != "a" {
					continue
				}
				if m != nil {
					return ErrFeed
				}
				m = out.add("csx", nodeText(a), attr(a, "href"), true)
				if m == nil || seen[m.Key] {
					return ErrFeed
				}
				seen[m.Key] = true
				m.Funds = append(m.Funds, "a16z")
			}
			if m == nil {
				return ErrFeed
			}
		}
	}
	if len(seen) != cohort.Size {
		return ErrFeed
	}
	return nil
}

func kaszekProfile(ref InvestorRef, data []byte) (Member, error) {
	root, err := html.Parse(bytes.NewReader(data))
	expected := investorProfileLink("kaszek", ref)
	if err != nil || expected == "" {
		return Member{}, ErrFeed
	}
	var name, link string
	var canonical bool
	for a := range root.Descendants() {
		if a.Type != html.ElementNode {
			continue
		}
		if a.Data == "title" && a.Parent != nil && a.Parent.Data == "head" {
			var signed bool
			name, signed = strings.CutSuffix(nodeText(a), " - Kaszek")
			if !signed || name == "" {
				return Member{}, ErrFeed
			}
		}
		if a.Data == "link" && attr(a, "rel") == "canonical" {
			if attr(a, "href") != expected && attr(a, "href") != strings.Replace(expected, "https://kaszek.com/", "https://www.kaszek.com/", 1) {
				return Member{}, ErrFeed
			}
			canonical = true
		}
		if a.Data == "a" && class(a, "o-link") && a.Parent != nil && class(a.Parent, "single-company__links") {
			label := nodeText(a)
			if !strings.EqualFold(label, "Website") && !(ref.Slug == "nubank" && name == "Nubank" && label == "Website Br") && !(ref.Slug == "docket" && name == "Docket" && label == "Docket") {
				continue
			}
			if link != "" {
				return Member{}, ErrFeed
			}
			link = strings.TrimSuffix(attr(a, "href"), "%20")
		}
	}
	if !canonical || name == "" || companyDomain(link) == "kaszek.com" {
		return Member{}, ErrFeed
	}
	return investmentCompany("kaszek", ref.Slug, name, link)
}

type sofinnovaPage struct {
	Props struct {
		Page struct {
			Kind    string `json:"_type"`
			Preview *bool  `json:"preview"`
			Slug    struct {
				Current string `json:"current"`
			} `json:"slug"`
			Title  string `json:"title"`
			Status struct {
				Title string `json:"title"`
			} `json:"status"`
			Website struct {
				URL string `json:"url"`
			} `json:"website"`
			Filters struct {
				Status []struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				} `json:"status"`
			} `json:"filters"`
			Companies []struct {
				Slug   string `json:"slug"`
				Status struct {
					ID string `json:"_id"`
				} `json:"status"`
			} `json:"companies"`
		} `json:"pageProps"`
	} `json:"props"`
}

func sofinnovaDirectory(data []byte) (PortfolioFeed, error) {
	var out PortfolioFeed
	var doc sofinnovaPage
	if json.Unmarshal(scriptID(data, "__NEXT_DATA__"), &doc) != nil {
		return out, ErrFeed
	}
	p := doc.Props.Page
	if p.Kind != "pageCompanies" || p.Preview == nil || *p.Preview || p.Slug.Current != "portfolio" {
		return out, ErrFeed
	}
	var live string
	for _, s := range p.Filters.Status {
		if s.Name == "Live" {
			if live != "" || s.Value == "" {
				return out, ErrFeed
			}
			live = s.Value
		}
	}
	if live == "" {
		return out, ErrFeed
	}
	for _, co := range p.Companies {
		if co.Status.ID != live {
			continue
		}
		if !validProfile("sofinnova", co.Slug) {
			return PortfolioFeed{}, ErrFeed
		}
		out.Profiles = append(out.Profiles, InvestorRef{Slug: co.Slug})
	}
	return out.normalized()
}

func sofinnovaProfile(ref InvestorRef, data []byte) (Member, error) {
	var doc sofinnovaPage
	if json.Unmarshal(scriptID(data, "__NEXT_DATA__"), &doc) != nil {
		return Member{}, ErrFeed
	}
	p := doc.Props.Page
	if p.Kind != "company" || p.Preview == nil || *p.Preview || p.Slug.Current != ref.Slug || p.Status.Title != "Live" {
		return Member{}, ErrFeed
	}
	if companyDomain(p.Website.URL) == "sofinnovapartners.com" {
		return Member{}, ErrFeed
	}
	return investmentCompany("sofinnova", ref.Slug, p.Title, p.Website.URL)
}

// Some profiles omit a homepage. Pin only reviewed identities with both
// the original slug and display name. Otherwise retain just the membership.
func investmentCompany(id, slug, name, site string) (Member, error) {
	name = Short(strings.Join(strings.Fields(name), " "), 110)
	if name == "" || !validProfile(id, slug) {
		return Member{}, ErrFeed
	}
	if site == "" {
		key := id + "/" + slug + "/" + name
		site = investmentSites[key]
		switch key {
		case "walden/neocognition/Neocognition":
			site = "neocognition.io"
		case "inveready/coperniconetworks/Copérnico Networks":
			site = "copernico.net"
		case "inveready/dares-technology/Dares Technology":
			site = "dares.tech"
		case "inveready/orgoa/Orgoa":
			site = "orgoa.es"
		case "kaszek/arq/ARQ":
			site = "arqfinance.com"
		case "kaszek/lemon-energy/Lemon Energy":
			site = "energialemon.com.br"
		case "kaszek/pomelo/Pomelo":
			site = "pomelo.la"
		case "kaszek/zatlas/Zatlas":
			site = "zatlas.com"
		case "sofinnova/hepta-medical/HEPTA Medical":
			site = "heptamed.com"
		}
	}
	var out PortfolioFeed
	if m := out.add(id, name, site, true); m != nil {
		return *m, nil
	}
	return Member{Key: "@" + id + ":" + Hash(slug)[:14], Name: name, Funds: []string{id}}, nil
}
