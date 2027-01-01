package find

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"net/http/cookiejar"
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// These are the parent IDs published by the funds' Consider directories.
// Both the host and the parent must agree before reading any companies.
var considerFunds = map[string]string{
	"a16z-jobs":     "andreessen-horowitz",
	"anthemis":      "anthemis-group",
	"atone":         "at-one-ventures",
	"balderton":     "balderton-capital",
	"costanoa":      "costanoa-ventures",
	"ctinnovations": "connecticut-innovations",
	"fin":           "fin-capital",
	"foothill":      "foothill-ventures",
	"gaingels":      "gaingels",
	"galvanize":     "galvanize-climate-solutions",
	"goodwater":     "goodwater-capital",
	"illuminate":    "illuminate-financial",
	"jetblue":       "jetblue-ventures",
	"lightrock":     "lightrock",
	"necessary":     "necessary-ventures",
	"panoramic":     "panoramic-ventures",
	"pantera":       "pantera-capital",
	"point72-jobs":  "point72-ventures",
	"qed":           "qed-investors",
	"radian":        "radian-capital",
	"sorenson":      "sorenson-capital",
	"surge":         "surge-ahead",
	"usv-jobs":      "union-square-ventures",
	"vuvp":          "vu-venture-partners",
}

type considerBoard struct {
	ID     string `json:"id"`
	Parent bool   `json:"isParent"`
}

type considerQuery struct {
	Search struct {
		Parent   string `json:"parent,omitempty"`
		Featured bool   `json:"promoteFeatured"`
	} `json:"query"`
	Meta struct {
		Size     int    `json:"size"`
		Sequence string `json:"sequence,omitempty"`
	} `json:"meta"`
	Board considerBoard `json:"board"`
}

type considerPage struct {
	Total  int              `json:"total"`
	Errors []jsontext.Value `json:"errors"`
	Meta   struct {
		Sequence string `json:"sequence"`
	} `json:"meta"`
	Companies []struct {
		Name    string `json:"name"`
		Slug    string `json:"slug"`
		Domain  string `json:"domain"`
		Jobs    int    `json:"numJobs"`
		Website struct {
			URL string `json:"url"`
		} `json:"website"`
		Parents   []string `json:"parentSlugs"`
		Investors []string `json:"investorSlugs"`
	} `json:"companies"`
}

type considerSession struct {
	visit              *visit
	origin, base, csrf string
}

func (v *visit) considerSession(id, base string) (considerSession, error) {
	origin := strings.TrimSuffix(investorURL(id), "/companies")
	slug := considerFunds[id]
	if slug == "" || !strings.HasPrefix(base, origin+"/") {
		return considerSession{}, ErrURL
	}
	// The anonymous page and its same-origin search use one short-lived
	// session. The jar is local to this visit, never shared with an employer.
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return considerSession{}, ErrFeed
	}
	v.client.Jar = jar
	data, err := v.get(base)
	if err != nil {
		return considerSession{}, err
	}
	var page struct {
		Host  string        `json:"hostname"`
		Fixed string        `json:"fixedBoard"`
		Board considerBoard `json:"board"`
		CSRF  string        `json:"csrfToken"`
	}
	if json.Unmarshal(literal(data, "window.serverInitialData = "), &page) != nil ||
		page.Host != strings.TrimPrefix(origin, "https://") || page.Fixed != slug ||
		page.Board.ID != slug || !page.Board.Parent || page.CSRF == "" || len(page.CSRF) > 1024 {
		return considerSession{}, ErrFeed
	}

	return considerSession{v, origin, base, page.CSRF}, nil
}

func (s considerSession) search(q considerQuery) ([]byte, error) {
	endpoint := "/api-boards/search-companies"
	if !q.Board.Parent {
		endpoint = "/api-boards/search-jobs"
	}
	body, err := json.Marshal(q)
	if err != nil || s.visit.pace() != nil {
		return nil, ErrFeed
	}
	req, err := http.NewRequestWithContext(s.visit.ctx, http.MethodPost, s.origin+endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, ErrURL
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", s.origin)
	req.Header.Set("Referer", s.base)
	req.Header.Set("X-CSRF-Token", s.csrf)
	return (&Client{Public: &s.visit.client}).readIndex(req, 5<<20)
}

func (v *visit) consider(id, slug string) (PortfolioFeed, error) {
	var out PortfolioFeed
	s, e := v.considerSession(id, investorURL(id))
	if e != nil {
		return out, e
	}
	q := considerQuery{Board: considerBoard{ID: slug, Parent: true}}
	q.Search.Parent, q.Search.Featured = slug, true
	q.Meta.Size = 23
	seen := map[string]bool{}
	sequences := map[string]bool{}
	for range 60 {

		data, err := s.search(q)
		if err != nil {
			return PortfolioFeed{}, err
		}
		var result considerPage
		if json.Unmarshal(data, &result) != nil || len(result.Errors) > 0 || result.Total < 1 || result.Total > 2700 || len(result.Companies) == 0 || len(result.Companies) > q.Meta.Size {
			return PortfolioFeed{}, ErrFeed
		}
		for _, co := range result.Companies {
			if co.Slug == "" || len(co.Slug) > 240 || strings.TrimSpace(co.Name) == "" || !slices.Contains(co.Parents, slug) && !slices.Contains(co.Investors, slug) {
				return PortfolioFeed{}, ErrFeed
			}
			if seen[co.Slug] {
				continue
			}
			seen[co.Slug] = true
			if m := out.addProfile(id, co.Slug, co.Name, cmp.Or(co.Website.URL, co.Domain), true); m == nil {
				fund := InvestorFund(id)
				out.Members = append(out.Members, Member{Key: "@" + fund + ":" + Hash(co.Slug)[:14], Name: Short(strings.Join(strings.Fields(co.Name), " "), 110), Funds: []string{fund}})
			} else if co.Jobs > 0 && m.Domain != "" && validProfile(id, co.Slug) {
				out.Profiles = append(out.Profiles, InvestorRef{Slug: co.Slug, Sample: m.Domain + "|" + m.Name})
			}
		}
		if len(seen) == result.Total {
			return out.normalized()
		}
		next := result.Meta.Sequence
		if len(seen) > result.Total || next == "" || len(next) > 2048 || sequences[next] {
			break
		}
		sequences[next] = true
		q.Meta.Size, q.Meta.Sequence = 45, next
	}
	return PortfolioFeed{}, ErrFeed
}

// A fund's job directory can reveal a public recruiting handle when
// the employer renders its careers page with JavaScript. Inspect only
// the first company-specific page and discard all job content.
func (v *visit) considerProfile(id, base string, r InvestorRef) (Member, error) {
	domain, name, ok := strings.Cut(r.Sample, "|")
	var out PortfolioFeed
	m := out.addProfile(id, r.Slug, name, domain, true)
	if !ok || m == nil || m.Domain == "" || m.Domain != employerSite(domain) {
		return Member{}, ErrFeed
	}
	s, e := v.considerSession(id, base)
	if e != nil {
		return Member{}, e
	}
	q := considerQuery{Board: considerBoard{ID: r.Slug}}
	q.Search.Featured, q.Meta.Size = true, 15
	data, e := s.search(q)
	if e != nil {
		return Member{}, e
	}
	var page struct {
		Total  *int             `json:"total"`
		Errors []jsontext.Value `json:"errors"`
		Jobs   []struct {
			Slug   string `json:"companySlug"`
			Domain string `json:"companyDomain"`
			URL    string `json:"url"`
			Apply  string `json:"applyUrl"`
		} `json:"jobs"`
	}
	if json.Unmarshal(data, &page) != nil || len(page.Errors) > 0 || page.Total == nil || page.Jobs == nil || len(page.Jobs) > q.Meta.Size || *page.Total < len(page.Jobs) || *page.Total > 0 && len(page.Jobs) == 0 {
		return Member{}, ErrFeed
	}
	for _, job := range page.Jobs {
		if job.Slug != r.Slug || profileDomain(id, r.Slug, name, job.Domain) != m.Domain {
			return Member{}, ErrFeed
		}
		m.recognize(job.URL)
		m.recognize(job.Apply)
	}
	v.client.Jar = nil
	v.resolveReferences(m)
	return *m, nil
}
