package find

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Directory readers have no way to return a vacancy. A URL advertised by
// an investor can only identify a supported tenant. The regular board reader
// must obtain the actual job from the hiring system.
type PortfolioFeed struct {
	Members  []Member
	Profiles []InvestorRef
}

type InvestorRef struct{ Slug, Sample string }

func InvestorFeeds() []string {
	ids := []string{"a16z-hiring", "accel-investments", "coatue-private", "redpoint-jobs", "antler-jobs", "racapital-jobs", "htgf-jobs", "usv-jobs", "point72-jobs", "a16z-jobs", "comcast-jobs", "index-jobs", "theventurecity-jobs"}
	for _, n := range Networks {
		if n.Directory != "" {
			ids = append(ids, n.ID)
		}
	}
	return ids
}

func InvestorFund(id string) string {
	switch id {
	case "a16z-hiring":
		return "a16z"
	case "accel-investments":
		return "accel"
	case "redpoint-jobs", "antler-jobs", "racapital-jobs", "htgf-jobs", "usv-jobs", "point72-jobs", "a16z-jobs", "comcast-jobs", "index-jobs", "theventurecity-jobs":
		return strings.TrimSuffix(id, "-jobs")
	case "coatue-private":
		return "coatue"
	}
	return id
}

func investorURL(id string) string {
	switch id {
	case "a16z-hiring":
		return "https://jobs.a16z.com/companies"
	case "accel-investments":
		return "https://www.accel.com/companies"
	case "coatue-private":
		return "https://www.coatue.com/privates-portfolio"
	case "yc":
		return ycSite + "/companies/sitemap"
	case "freestyle":
		return "https://freestyle.vc/api/trpc/companies.list"
	case "fivehundred":
		return "https://500.co/api/startups"
	case "antler-jobs":
		return "https://careers.antler.co/companies"
	case "sosv":
		return "https://sosv.com/company-sitemap.xml"
	case "comcast-jobs":
		return "https://portfoliojobs.comcastventures.com/companies"
	case "index-jobs":
		return "https://indexventures.getro.com/companies"
	case "theventurecity-jobs":
		return "https://careers.theventure.city/companies"
	case "a16z-jobs":
		return "https://portfoliojobs.a16z.com/companies"
	case "point72-jobs":
		return "https://jobs.p72.vc/companies"
	case "usv-jobs":
		return "https://jobs.usv.com/companies"
	case "htgf-jobs":
		return "https://startupjobs.htgf.de/companies"
	case "racapital-jobs":
		return "https://open-positions.racap.com/companies"
	case "redpoint-jobs":
		return "https://careers.redpoint.com/companies"
	case "redpoint":
		return "https://www.redpoint.com/sitemap.xml"
	case "nventures":
		return "https://www.nventures.ai/content/dam/en-zz/nvidiaweb/startups/nventures/portfolio/companies.json"
	case "sequoia":
		return "https://sequoiacap.com/our-companies"
	}
	n, _ := LookupNetwork(id)
	return n.Directory
}

func isGetro(id string) bool {
	s := investorURL(id)
	if !strings.HasSuffix(s, "/companies") || id == "a16z-hiring" || considerFunds[id] != "" {
		return false
	}
	return strings.HasPrefix(s, "https://jobs.") || strings.HasPrefix(s, "https://talent.") ||
		strings.HasPrefix(s, "https://careers.") || strings.HasPrefix(s, "https://portfoliojobs.") ||
		strings.HasSuffix(s, ".getro.com/companies") || id == "efstartup" || id == "bev" || id == "racapital-jobs" || id == "htgf-jobs"
}

func (c *Client) InvestorFeed(ctx context.Context, id string) (PortfolioFeed, error) {
	budget := 44 * time.Second
	if considerFunds[id] != "" {
		budget = 110 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	v := visit{ctx: ctx, client: *c.Public}
	v.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	var out PortfolioFeed
	base := investorURL(id)
	if base == "" {
		return out, ErrURL
	}
	if origin, ok := investmentMaps[id]; ok {
		return v.investmentProfiles(id, origin)
	}
	if slug := considerFunds[id]; slug != "" {
		return v.consider(id, slug)
	}
	if id == "nexusvp" {
		return v.nexusPortfolio(base)
	}
	if id == "qualcommventures" {
		return v.qualcommVentures()
	}
	if id == "csx" {
		return v.csx()
	}
	if isGetro(id) {
		return v.getroDirectory(base)
	}
	data, err := v.get(base)
	if err != nil {
		return out, err
	}
	if id == "speedrun" {
		return v.speedrun(base, data)
	}
	if id == "sequoia" {
		return v.sequoia(data)
	}
	if id == "samsungnext" {
		return v.samsungNext(data)
	}
	if id == "theventurecity" || id == "dellcapital" || id == "jme" || id == "nauta" || id == "m12" || id == "notable" || id == "matrix" {
		return v.pagedCompanies(id, base, data)
	}
	return directoryPage(id, data)
}

func directoryPage(id string, data []byte) (PortfolioFeed, error) {
	var out PortfolioFeed
	switch id {
	case "yc", "redpoint", "sosv":
		prefix := ycSite + "/companies/"
		if id == "sosv" {
			prefix = "https://sosv.com/company/"
		}
		if id == "redpoint" {
			prefix = "https://www.redpoint.com/companies/"
		}
		if sitemap(data, "", func(link string) {
			slug, ok := strings.CutPrefix(strings.TrimSuffix(link, "/"), prefix)
			if ok && validProfile(id, slug) {
				out.Profiles = append(out.Profiles, InvestorRef{Slug: slug})
			}
		}) != nil {
			return PortfolioFeed{}, ErrFeed
		}
	case "freestyle":
		var feed struct {
			Result struct {
				Data struct {
					Companies []struct {
						Name   string `json:"name"`
						URL    string `json:"websiteUrl"`
						Status string `json:"status"`
					} `json:"json"`
				} `json:"data"`
			} `json:"result"`
		}
		if json.Unmarshal(data, &feed) != nil {
			return out, ErrFeed
		}
		for _, c := range feed.Result.Data.Companies {
			out.add(id, c.Name, c.URL, c.Status == "Current")
		}
	case "fivehundred":
		var feed struct {
			Status    int `json:"status"`
			Companies []struct {
				Company struct {
					Brand string `json:"businessName"`
					Name  string `json:"name"`
					URL   string `json:"companyUrl"`
				} `json:"organization"`
			} `json:"res"`
		}
		if json.Unmarshal(data, &feed) != nil || feed.Status != http.StatusOK {
			return out, ErrFeed
		}
		for _, row := range feed.Companies {
			c := row.Company
			out.add(id, cmp.Or(strings.TrimSpace(c.Brand), c.Name), c.URL, true)
		}
	case "a16z":
		var rows []struct {
			Name   string `json:"name"`
			Link   string `json:"external_url"`
			Status string `json:"status"`
		}
		if json.Unmarshal(directoryAttr(data, "data-companies"), &rows) != nil {
			return out, ErrFeed
		}
		for _, r := range rows {
			out.add(id, r.Name, r.Link, r.Status != "Exits")
		}
	case "gv":
		var ld struct {
			Items []struct {
				Item struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				} `json:"item"`
			} `json:"itemListElement"`
		}
		if json.Unmarshal(scriptID(data, "schema-itemlist-/portfolio"), &ld) != nil {
			return out, ErrFeed
		}
		for _, r := range ld.Items {
			out.add(id, r.Item.Name, r.Item.URL, true)
		}
	case "capone", "crv", "a16z-hiring", "usv", "lightspeed", "first-round", "felicis", "accel-investments", "bain", "bvp", "nea":
		if err := out.flightDirectory(id, flightData(data)); err != nil {
			return PortfolioFeed{}, err
		}
	case "nventures", "samsungnext":
		return corporateInvestmentList(id, data)
	case "sofinnova":
		return sofinnovaDirectory(data)
	case "rocheventures", "sanofiventures", "z47":
		return holdingCards(id, data)
	case "blume", "nexusvp", "mventures", "bivfund", "kalaari", "stellaris":
		return holdingProfiles(id, data)
	case "walden":
		return waldenCompanies(data)
	case "intelcapital", "inveready", "canaan", "ciscoinvest", "workdayventures", "openaifund", "passion", "kaszek", "silverlake", "meritech", "salesforce", "asabys", "racapital", "flagship", "peakxv", "capitalg", "kfund", "fiveam", "initialized", "antler", "softbank", "coatue", "coatue-private", "kleiner", "forerunner", "founders-fund", "index", "ivp", "greylock", "northzone":
		if err := out.companyDirectory(id, data); err != nil {
			return PortfolioFeed{}, err
		}
	default:
		if _, ok := investmentCards[id]; !ok {
			return out, ErrURL
		}
		if err := out.companyDirectory(id, data); err != nil {
			return PortfolioFeed{}, err
		}
	}
	return out.normalized()
}

// A queued profile can predate an employer move. Apply the same reviewed
// mapping to the saved domain and the domain returned by the directory.
// Do not alter request URLs, slugs or the provider's requisition IDs.
func employerSite(site string) string {
	return cmp.Or(registry.aliases[site], site)
}

// These firms hire on domains that also host unrelated publications
// or portfolios. Only the exact owner profile can claim the domain.
var sharedOwners = [...]struct{ slug, name, domain string }{
	{"substack", "Substack", "substack.com"},
	{"andreessen-horowitz", "Andreessen Horowitz", "a16z.com"},
}

// A16ZOwners maps the old domainless Consider profiles to the same
// reviewed identities used when reading the next directory snapshot.
func A16ZOwners() map[string]string {
	owners := map[string]string{}
	for _, o := range sharedOwners {
		owners["@a16z:"+Hash(o.slug)[:14]] = o.domain
	}
	return owners
}

func profileDomain(fund, slug, name, website string) string {
	for _, o := range sharedOwners {
		if name != o.name || (website != o.domain && website != "https://"+o.domain && website != "https://"+o.domain+"/") {
			continue
		}
		if fund == "a16z-hiring" && website == o.domain || slug == o.slug && (fund == "a16z-jobs" || fund == "yc" && slug == "substack") {
			return o.domain
		}
	}
	return employerSite(companyDomain(website))
}

func (out *PortfolioFeed) add(fund, name, website string, active bool) *Member {
	return out.addProfile(fund, "", name, website, active)
}

func (out *PortfolioFeed) addProfile(fund, slug, name, website string, active bool) *Member {
	name = Short(strings.Join(strings.Fields(html.UnescapeString(name)), " "), 110)
	site := profileDomain(fund, slug, name, website)
	if name == "" || site == "" {
		return nil
	}
	m := Member{Key: site, Domain: site, Name: name, Funds: []string{InvestorFund(fund)}, Probe: active}
	if key := registry.former[site+"\t"+flatten(name)]; key != "" {
		m.Key, m.Domain, m.Probe = key, "", false
	}
	out.Members = append(out.Members, m)
	return &out.Members[len(out.Members)-1]
}

// A portfolio may point at a parent, an acquirer, or even a different
// company altogether. Register the tenant for discovery, but withhold
// attribution unless its brand agrees with the directory. A link from
// the employer's own site is independent evidence.
func (m Member) matchesBoard(b core.Board) bool {
	if b.Provider == "tech" {
		if site, ok := naverCompany(b.Slug); ok {
			return m.Domain == site.domain
		}
	}
	if b.Provider == "talentio" {
		site, ok := talentioLookup(b.Slug)
		if !ok {
			return false
		}
		if site.domain != "" {
			return m.Domain == site.domain
		}
		return m.matchesCompany(site.tenant)
	}
	if b.Provider == "werecruit" {
		if b.Slug == "naver-labs-europe.en" {
			return m.Domain == "europe.naverlabs.com"
		}
		site, ok := werecruitLookup(b.Slug)
		return ok && m.matchesCompany(site.tenant)
	}
	if b.Provider == "greeting" {
		site, ok := greetingSites[b.Slug]
		return ok && m.Domain == site.domain
	}
	if b.Provider == "phenom" {
		if site, ok := phenomSites[b.Slug]; ok {
			return m.Domain == site.domain
		}
	}
	// Some unrelated employers have the same brand or share a prefix.
	// Their own careers pages identify the corresponding accounts.
	// Recheck these bindings on investor and employer refreshes too.
	// The Australian payments company and the Indian delivery company
	// are both named Zepto. Only the former publishes this BambooHR board.
	// The advertising business uses upscale.ai. Only the networking
	// company at upscale.com recruits through this Lever account.
	if b.Provider == "lever" && b.Slug == "upscale-ai" {
		return m.Domain == "upscale.com"
	}
	if b.Provider == "employmenthero" {
		_, slug, _ := strings.Cut(b.Slug, ".")
		return m.matchesCompany(slug)
	}
	if b.Provider == "keka" {
		switch b.Slug {
		case "loop":
			return m.Domain == "loophealth.com"
		case "teaxpress":
			return m.Domain == "teabox.com"
		case "exploringinfinities":
			return m.Domain == "bhanzu.com"
		}
	}
	if b.Provider == "polymer" && b.Slug == "pascal" {
		return m.Domain == "pascaltechnology.com" || m.Domain == "pascal.cool"
	}
	if b.Provider == "careers" {
		return m.Domain != "" && (m.Domain == b.Slug || "www."+m.Domain == b.Slug)
	}
	// The energy software company and the exercise equipment
	// manufacturer use different boards. The two Relativity firms
	// likewise recruit on independent systems.
	if b.Provider == "greenhouse" {
		switch b.Slug {
		case "peloton":
			return m.Domain == "pelotoncycle.com" || m.Domain == "onepeloton.com"
		case "relativity":
			return m.Domain == "relativityspace.com"
		}
	}
	if b.Provider == "workday" && b.Slug == "kcura.wd1.External_Career_Site" {
		return m.Domain == "relativity.com"
	}
	if b.Provider == "bamboohr" && b.Slug == "pelotonwellfocused" {
		return m.Domain == "peloton.com"
	}
	if b.Provider == "bamboohr" && b.Slug == "zepto" {
		return m.Domain == "zepto.com.au"
	}
	if b.Provider == "ashby" {
		switch strings.ToLower(b.Slug) {
		case "cantina":
			return m.Domain == "cantina.com"
		case "eon":
			return m.Domain == "endeavornetworks.com"
		case "eon systems":
			return m.Domain == "eon.systems"
		case "applied":
			return m.Domain == "appliedintuition.com"
		case "applied compute":
			return m.Domain == "appliedcompute.com"
		case "runway":
			return m.Domain == "runway.cfo.ai" || m.Domain == "cfo.ai"
		case "runway-ml":
			return m.Domain == "runway.com" || m.Domain == "runwayml.com"
		}
	}
	if b.Provider == "hibob" {
		site, ok := hiBobSites[b.Slug]
		return ok && site.domain == m.Domain
	}
	if b.Provider == "feishu" {
		site, ok := feishuSites[b.Slug]
		return ok && site.domain == m.Domain
	}
	if b.Provider == "icims" {
		site, ok := icimsSites[b.Slug]
		return ok && site.domain == m.Domain
	}
	if b.Provider == "adp" {
		site, ok := adpSites[b.Slug]
		return ok && site.domain == m.Domain
	}
	if b.Provider == "trinethire" {
		_, tenant, _ := strings.Cut(b.Slug, "-")
		return m.matchesCompany(tenant)
	}
	tenant, _, _ := strings.Cut(strings.TrimPrefix(b.Slug, "careers."), ".")
	return m.matchesCompany(tenant)
}

func (m Member) matchesCompany(tenant string) bool {
	token := flatten(tenant)
	if token == "" {
		return false
	}
	domain, _, _ := strings.Cut(m.Domain, ".")
	for _, ref := range []string{domain, m.Name, m.Domain} {
		label := flatten(ref)
		if label == token {
			return true
		}
		if len(label) >= 2 {
			switch strings.TrimPrefix(token, label) {
			case "inc", "llc", "gmbh", "hq", "ai", "careers", "jobs", "labs", "group", "technologies", "technology", "energy":
				if strings.HasPrefix(token, label) {
					return true
				}
			}
		}
		if len(token) >= 4 && len(label) >= 4 && (strings.HasPrefix(label, token) || strings.HasPrefix(token, label) || strings.HasSuffix(token, label)) {
			return true
		}
	}
	return false
}

// A careers link can lead to all of a parent's vacancies or, for a VC,
// other companies' jobs. Keep unrelated boards in the registry without
// attaching those jobs to this portfolio company.
func (m *Member) Attach(boards []core.Board) {
	for _, b := range boards {
		switch b.Provider {
		case "yc":
			if b.Slug == m.YC {
				m.addBoard(b, true)
			}
		case "paylocity", "oracle", "prospective":
			// These providers use opaque tenant IDs. An explicit link from
			// the employer's own site is stronger than an investor's link.
			m.addBoard(b, true)
		default:
			m.addBoard(b, m.matchesBoard(b))
		}
	}
}

func (m *Member) recognize(raw string) {
	if m.FormerSite() != "" {
		return
	}
	if b, ok := discoveredBoard(raw); ok && b.Provider != "yc" {
		m.addBoard(b, m.matchesBoard(b))
	} else if id := doverPostingID(raw); id != "" {
		if m.doverID == "" {
			m.doverID = id
		}
	} else if m.paylocityID == "" {
		m.paylocityID = paylocityDetailID(raw)
	}
}

func (m *Member) addBoard(b core.Board, attributed bool) {
	if !attributed {
		if len(m.Unassigned) < 4 && !slices.Contains(m.Unassigned, b) {
			m.Unassigned = append(m.Unassigned, b)
		}
		return
	}
	b.Name = m.Name
	if len(m.Boards) < employerBoardLimit && !slices.Contains(m.Boards, b) {
		m.Boards = append(m.Boards, b)
	}
}

// Several investments, rebrands or copies of a company can share the
// same website. An upsert must see each domain and profile only once.
func (out PortfolioFeed) normalized() (PortfolioFeed, error) {
	if len(out.Members)+len(out.Profiles) == 0 || len(out.Members) > 20000 || len(out.Profiles) > 20000 {
		return PortfolioFeed{}, ErrFeed
	}
	var unique PortfolioFeed
	members := map[string]int{}
	refs := map[string]bool{}
	for _, m := range out.Members {
		if i, ok := members[m.Key]; ok {
			prior := &unique.Members[i]
			prior.Probe = prior.Probe || m.Probe
			for _, b := range m.Boards {
				prior.addBoard(b, true)
			}
			for _, b := range m.Unassigned {
				prior.addBoard(b, false)
			}
			if prior.paylocityID == "" {
				prior.paylocityID = m.paylocityID
			}
			if prior.doverID == "" {
				prior.doverID = m.doverID
			}
			continue
		}
		members[m.Key] = len(unique.Members)
		unique.Members = append(unique.Members, m)
	}
	for _, ref := range out.Profiles {
		if refs[ref.Slug] {
			continue
		}
		refs[ref.Slug] = true
		unique.Profiles = append(unique.Profiles, ref)
	}
	return unique, nil
}

// Reject directories, social media and link shorteners as employer domains.
// URL paths and query strings supplied by a directory never become targets.
func companyDomain(raw string) string {
	raw = strings.TrimSpace(html.UnescapeString(raw))
	if len(raw) == 0 || len(raw) > 2048 {
		return ""
	}
	raw = strings.Replace(raw, "http:///", "http://", 1)
	if !strings.Contains(raw, "://") {
		raw = "https://" + strings.TrimPrefix(raw, "//")
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Port() != "" || u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	site := strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(u.Hostname()), "."), "www.")
	if len(site) > 110 || !sameEmployer(site, site) {
		return ""
	}
	if _, e := Clean("https://" + site + "/"); e != nil {
		return ""
	}
	for _, s := range []string{"facebook.com", "a16z.com", "instagram.com", "linkedin.com", "twitter.com", "youtube.com", "notion.so", "usv.com", "github.com", "angel.co", "medium.com", "x.com", "linktr.ee", "ycombinator.com", "wixsite.com", "amazon.com", "producthunt.com", "google.com", "behance.net", "apple.com", "crunchbase.com", "jobs.lever.co", "substack.com", "gmail.com", "bvp.com", "wa.me", "about.me", "web.archive.org", "notion.site", "lsvp.com", "sequoiacap.com", "sharesecurely.com", "ivp.com", "redpoint.com", "bit.ly", "t.co", "ashbyhq.com", "greenhouse.io", "myworkdayjobs.com", "workable.com", "smartrecruiters.com"} {
		if site == s || strings.HasSuffix(site, "."+s) {
			return ""
		}
	}
	switch site {
	case "about.google", "abc.xyz":
		return "google.com"
	case "nodthera.com":
		return "rezera.com"
	case "us.nothing.tech":
		return "nothing.tech"
	case "figma.design":
		return "figma.com"
	case "toasttab.com":
		return "pos.toasttab.com"
	}
	return site
}

func directoryAttr(data []byte, key string) []byte {
	z := html.NewTokenizer(bytes.NewReader(data))
	for {
		t := z.Next()
		if t == html.ErrorToken {
			return nil
		}
		if t != html.StartTagToken && t != html.SelfClosingTagToken {
			continue
		}
		for _, a := range z.Token().Attr {
			if a.Key == key {
				return []byte(a.Val)
			}
		}
	}
}

func scriptID(data []byte, id string) []byte {
	z := html.NewTokenizer(bytes.NewReader(data))
	for {
		t := z.Next()
		if t == html.ErrorToken {
			return nil
		}
		if t != html.StartTagToken {
			continue
		}
		token := z.Token()
		if token.Data != "script" {
			continue
		}
		for _, a := range token.Attr {
			if a.Key == "id" && a.Val == id && z.Next() == html.TextToken {
				return bytes.Clone(z.Text())
			}
		}
	}
}

// Read only JSON string segments. Never run a script or dereference a
// component reference. A value may be split across multiple script tags.
func flightData(data []byte) []byte {
	var payload bytes.Buffer
	z := html.NewTokenizer(bytes.NewReader(data))
	for {
		t := z.Next()
		if t == html.ErrorToken {
			return payload.Bytes()
		}
		if t != html.StartTagToken {
			continue
		}
		tag, _ := z.TagName()
		if string(tag) != "script" || z.Next() != html.TextToken {
			continue
		}
		line, ok := bytes.CutPrefix(bytes.TrimSpace(z.Text()), []byte("self.__next_f.push([1,"))
		if !ok {
			continue
		}
		line, ok = bytes.CutSuffix(bytes.TrimSuffix(line, []byte(";")), []byte("])"))
		var fragment string
		if ok && json.Unmarshal(line, &fragment) == nil {
			payload.WriteString(fragment)
		}
	}
}

var profileToken = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._~-]{0,179}$`)

func validProfile(id, slug string) bool {
	if id == "yc" {
		return ycSlug.MatchString(slug)
	}
	return profileToken.MatchString(slug) && !strings.Contains(slug, "..")
}

func firstArray(data []byte, key string) jsontext.Value {
	return firstValue(data, key, "[")
}

func firstValue(data []byte, key, opening string) jsontext.Value {
	_, s, ok := bytes.Cut(data, []byte(`"`+key+`":`+opening))
	if !ok {
		return nil
	}
	val, err := jsontext.NewDecoder(bytes.NewReader(data[len(data)-len(s)-len(opening):])).ReadValue()
	if err != nil {
		return nil
	}
	return val
}
