package find

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

var (
	// Match demonstration accounts by provider and handle, never by job
	// keywords like "test engineer" or by a substring of the employer's name.
	nonproduction  = regexp.MustCompile(`(?i)^(smartrecruiters:clientdemosandbox[0-9]*|lever(-eu)?:leverdemo|greenhouse:(edobest|ekoexcel|examplecorp|newglobe|sei)sandbox)$`)
	providerTenant = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	ashbyTenant    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*([. ][a-zA-Z0-9][a-zA-Z0-9_-]*)*$`)
	workdayHandle  = regexp.MustCompile(`^([a-z0-9][a-z0-9-]{0,62})\.(wd[0-9]{1,3})\.([a-zA-Z0-9][a-zA-Z0-9_-]{0,80})$`)
	locale         = regexp.MustCompile(`^[a-z]{2}-(?:[A-Z]{2}|[a-z]{2})$`)
)

func ValidBoard(b core.Board) bool {
	if len(b.Slug) > 120 || len(b.Slug) == 0 || nonproduction.MatchString(b.Provider+":"+b.Slug) {
		return false
	}
	switch b.Provider {
	case "tech":
		return technologySite(b.Slug).slug != ""
	case "yc":
		return ycSlug.MatchString(b.Slug)
	case "eures":
		return b.Slug == "job-days" || b.Slug == "slovakia" || b.Slug == "portal"
	case "comeet":
		return comeetBoard.MatchString(b.Slug)
	case "hibob":
		_, ok := hiBobSites[b.Slug]
		return ok
	case "feishu":
		_, ok := feishuSites[b.Slug]
		return ok
	case "icims":
		_, ok := icimsSites[b.Slug]
		return ok
	case "adp":
		_, ok := adpSites[b.Slug]
		return ok
	case "trinethire":
		return triNetTenant.MatchString(b.Slug)
	case "paylocity":
		return postingUUID.MatchString(b.Slug)
	case "pinpoint":
		return b.Slug == "careers.fenris.com" || providerTenant.MatchString(b.Slug)
	case "dover", "rippling", "kula", "manatal", "deel", "recruiterflow":
		return slug.MatchString(b.Slug)
	case "employmenthero":
		return heroTenant.MatchString(b.Slug)
	case "zoho":
		m := zohoHandle.FindStringSubmatch(b.Slug)
		return m != nil && providerTenant.MatchString(m[1])
	case "humi":
		return b.Slug != "www" && b.Slug != "app" && b.Slug != "api" && providerTenant.MatchString(b.Slug)
	case "homerun":
		switch b.Slug {
		case "www", "app", "api", "careers", "help", "static", "jobs", "visoid":
			return false
		}
		return providerTenant.MatchString(b.Slug)
	case "talentio":
		_, ok := talentioLookup(b.Slug)
		return ok
	case "werecruit":
		_, ok := werecruitLookup(b.Slug)
		return ok
	case "greeting":
		_, ok := greetingSites[b.Slug]
		return ok
	case "moka":
		return mokaHandle.MatchString(b.Slug)
	case "omnihr":
		return b.Slug != "jobs" && b.Slug != "api" && b.Slug != "www" && providerTenant.MatchString(b.Slug)
	case "lucca", "pyjama", "keka", "polymer", "bamboohr", "jazzhr", "trakstar", "screenloop", "join", "jobscore", "inhire", "needle", "hiringthing", "ripplingats", "freshteam", "recruitee", "breezy":
		return providerTenant.MatchString(b.Slug)
	case "ashby":
		return ashbyTenant.MatchString(b.Slug)
	case "oracle":
		return oracleHandle.MatchString(b.Slug)
	case "employer":
		return b.Slug == "jobs.bayer.com"
	case "prospective":
		return mediumID.MatchString(b.Slug)
	case "workday":
		return workdayHandle.MatchString(b.Slug)
	case "personio":
		return slug.MatchString(strings.TrimSuffix(b.Slug, ".de")) && !strings.Contains(b.Slug, "_")
	case "phenom":
		if _, ok := phenomSites[b.Slug]; ok {
			return true
		}
		p := phenomHandle.FindStringSubmatch(b.Slug)
		if p == nil {
			return false
		}
		_, e := Clean("https://" + p[1] + "/")
		return e == nil
	case "factorial":
		if b.Slug != "careers.factorial.com" && factorialHandle(b.Slug) != "" {
			tenant, _, _ := strings.Cut(b.Slug, ".")
			switch tenant {
			case "careers", "apidoc", "labs", "code", "preproduction", "status", "id", "it", "accounts", "admin", "developers", "app", "www", "assets", "help", "api", "docs", "support":
				return false
			}
		}
		fallthrough
	case "atom", "careers", "successfactors", "teamtailor":
		_, e := Clean("https://" + b.Slug + "/")
		return domain.MatchString(b.Slug) && e == nil
	case "greenhouse", "jobvite", "lever", "lever-eu", "smartrecruiters", "workable", "gem":
		return slug.MatchString(b.Slug)
	}
	return false
}

func personioHost(handle string) string {
	if name, ok := strings.CutSuffix(handle, ".de"); ok {
		return name + ".jobs.personio.de"
	}
	return handle + ".jobs.personio.com"
}

// Workday's public host can change independently of the board's identity.
// Keep the original wd3 key for NXP's crawl cursor and shared request limits.
const nxpWorkday = "nxp.wd3.careers"

// Workday also hosts boards on a shared shard. Pin their published
// tenant, public locale and canonical site spelling. A bare canonical
// URL omits the tenant and must never be used to discover a board.
type sharedWorkday struct {
	language, canonical, brand string
}

var sharedWorkdaySites = map[string]sharedWorkday{
	"almirall.wd3.external":      {language: "en-us", canonical: "en-US/External", brand: "ALMIRALL"},
	"magna.wd3.Magna":            {language: "en-US", canonical: "en-US/Magna"},
	"swisskrono.wd3.SWISS_KRONO": {language: "de-DE", canonical: "de-DE/SWISS_KRONO", brand: "SWISS KRONO"},
}

type workdaySite struct {
	host, tenant, shard, name string
	shared                    sharedWorkday
}

func sharedWorkdayBoard(host string, path []string) (core.Board, bool) {
	var tenant, site string
	switch {
	case len(path) == 5 && path[0] == "wday" && path[1] == "cxs" && path[4] == "jobs":
		tenant, site = path[2], path[3]
	case len(path) >= 4 && locale.MatchString(path[0]) && path[1] == "recruiting" && (len(path) == 4 || (len(path) == 6 || len(path) == 7) && path[4] == "job"):
		tenant, site = path[2], path[3]
	default:
		return core.Board{}, false
	}
	b := core.Board{Provider: "workday", Slug: tenant + "." + strings.TrimSuffix(host, ".myworkdaysite.com") + "." + site}
	_, ok := sharedWorkdaySites[b.Slug]
	return b, ok
}

func workdayOrigin(b core.Board) workdaySite {
	p := workdayHandle.FindStringSubmatch(b.Slug)
	host := p[1] + "." + p[2] + ".myworkdayjobs.com"
	if b.Slug == nxpWorkday {
		host = "nxp.myworkdayjobs.com"
	}
	shared := sharedWorkdaySites[b.Slug]
	if shared.language != "" {
		host = p[2] + ".myworkdaysite.com"
	}
	return workdaySite{host: host, tenant: p[1], shard: p[2], name: p[3], shared: shared}
}

// BoardURL returns a link to the public provider board for this tenant.
func BoardURL(b core.Board) string {
	if !ValidBoard(b) {
		return ""
	}
	switch b.Provider {
	case "tech":
		return technologySite(b.Slug).url
	case "yc":
		return ycSite + "/companies/" + b.Slug + "/jobs"
	case "eures":
		if b.Slug == "portal" {
			return portalHome
		}
		if b.Slug == "slovakia" {
			return slovakBoardURL
		}
		return jobDaysURL
	case "comeet":
		return "https://www.comeet.com/jobs/" + strings.Replace(b.Slug, ".", "/", 1)
	case "rippling":
		return "https://ats.rippling.com/" + b.Slug + "/jobs"
	case "join":
		return "https://join.com/companies/" + b.Slug
	case "screenloop":
		return "https://app.screenloop.com/careers/" + b.Slug + "/"
	case "hibob":
		return HiBobHome(b)
	case "feishu":
		return FeishuHome(b)
	case "icims":
		return "https://" + b.Slug + icimsSites[b.Slug].path
	case "adp":
		return adpSites[b.Slug].listingURL("")
	case "trinethire":
		return triNetURL(b.Slug) + "/embed"
	case "dover":
		return "https://jobs.dover.com/" + b.Slug
	case "inhire":
		return "https://" + b.Slug + ".inhire.app/vagas"
	case "hiringthing":
		return "https://" + b.Slug + ".hiringthing.com"
	case "ripplingats":
		return "https://" + b.Slug + ".rippling-ats.com"
	case "needle":
		return "https://jobs.needle.so/" + b.Slug
	case "lucca":
		return luccaBase + b.Slug
	case "talentio":
		site, _ := talentioLookup(b.Slug)
		return site.root() + "homes/" + site.homes[0]
	case "werecruit":
		site, _ := werecruitLookup(b.Slug)
		return site.root() + "/site-map"
	case "greeting":
		return greetingSites[b.Slug].index()
	case "moka":
		m := mokaHandle.FindStringSubmatch(b.Slug)
		return "https://" + mokaHost + "/" + m[2] + "-recruitment/" + m[1] + "/" + m[3]
	case "omnihr":
		return "https://" + b.Slug + omniHost + "/careers"
	case "humi":
		return "https://" + b.Slug + humiHost + "/"
	case "homerun":
		return "https://" + b.Slug + homerunHost + "/"
	case "pyjama":
		return pyjamaBase + b.Slug
	case "employmenthero":
		region, slug, _ := strings.Cut(b.Slug, ".")
		return heroHome(region) + "organisations/" + slug + "/"
	case "keka":
		return "https://" + b.Slug + ".keka.com/careers/"
	case "zoho":
		p := zohoHandle.FindStringSubmatch(b.Slug)
		return "https://" + p[1] + ".zohorecruit." + p[2] + "/jobs/" + p[3]
	case "polymer":
		if host := polymerHosts[b.Slug]; host != "" {
			return "https://" + host
		}
		return "https://jobs.polymer.co/" + b.Slug
	case "jobscore":
		return "https://careers.jobscore.com/careers/" + b.Slug
	case "trakstar":
		return "https://" + b.Slug + ".hire.trakstar.com/"
	case "bamboohr":
		return "https://" + b.Slug + ".bamboohr.com/careers"
	case "pinpoint":
		if b.Slug == "honeyhomes" {
			return "https://careers.honeyhomes.com/"
		}
		if b.Slug == "careers.fenris.com" {
			return "https://careers.fenris.com/"
		}
		return "https://" + b.Slug + ".pinpointhq.com/"
	case "deel":
		return "https://jobs.deel.com/" + b.Slug
	case "recruiterflow":
		return "https://recruiterflow.com/" + b.Slug + "/jobs"
	case "paylocity":
		return paylocityList + b.Slug
	case "jazzhr":
		return "https://" + b.Slug + ".applytojob.com/apply"
	case "kula":
		return "https://careers.kula.ai/" + b.Slug
	case "freshteam":
		return "https://" + b.Slug + ".freshteam.com/jobs"
	case "manatal":
		return "https://www.careers-page.com/" + b.Slug
	case "recruitee":
		return "https://" + recruiteeSite(b.Slug) + "/"
	case "breezy":
		return "https://" + b.Slug + ".breezy.hr/"
	case "jobvite":
		return "https://jobs.jobvite.com/" + b.Slug + "/jobs"
	case "employer":
		return "https://" + b.Slug + "/"
	case "prospective":
		if b.Slug == "1008005" {
			return "https://jobs.buhlergroup.com/"
		}
		return "https://ohws.prospective.ch/public/v1/medium/" + b.Slug + "/jobs?lang=en&offset=0&limit=10"
	case "oracle":
		host, site := oracleSite(b)
		return host + "/hcmUI/CandidateExperience/en/sites/" + site + "/jobs"
	case "phenom":
		if s, ok := phenomSites[b.Slug]; ok {
			return s.root + "search-results"
		}
		p := phenomHandle.FindStringSubmatch(b.Slug)
		return "https://" + p[1] + "/" + p[2] + "/" + p[3] + "/search-results"
	case "teamtailor":
		return "https://" + b.Slug + "/jobs"
	case "successfactors":
		return "https://" + b.Slug + "/search/"
	case "workday":
		s := workdayOrigin(b)
		if s.shared.language != "" {
			return "https://" + s.host + "/" + s.shared.language + "/recruiting/" + s.tenant + "/" + s.name
		}
		return "https://" + s.host + "/" + s.name
	case "gem":
		return "https://jobs.gem.com/" + b.Slug
	case "greenhouse":
		return "https://job-boards.greenhouse.io/" + b.Slug
	case "ashby":
		return "https://jobs.ashbyhq.com/" + url.PathEscape(b.Slug)
	case "workable":
		return "https://apply.workable.com/" + b.Slug + "/"
	case "smartrecruiters":
		return "https://jobs.smartrecruiters.com/" + b.Slug
	case "lever":
		return "https://jobs.lever.co/" + b.Slug
	case "lever-eu":
		return "https://jobs.eu.lever.co/" + b.Slug
	case "personio":
		return "https://" + personioHost(b.Slug) + "/"
	case "factorial":
		return "https://" + factorialHost(b.Slug) + "/"
	case "atom":
		return "https://" + b.Slug + "/jobs/"
	case "careers":
		if b.Slug == "careers.visoid.com" || octbrHost(b.Slug) {
			return "https://" + b.Slug + "/"
		}
		if b.Slug == "lunnoa.com" {
			return "https://lunnoa.com/careers/"
		}
		return "https://" + b.Slug + "/careers"
	}
	return ""
}

// These paired hosts published matching Teamtailor channel titles,
// posting IDs, job titles, dates and links. Keep one provider identity.
// Discovery never fetches a host supplied by a feed.
var teamSites = map[string]string{
	"actemium.teamtailor.com":             "karriar.actemium.se",
	"actemiumuk.teamtailor.com":           "careers.actemium.co.uk",
	"aireancientbath.teamtailor.com":      "careers.beaire.com",
	"anicuranl.teamtailor.com":            "werkenbij.anicura.nl",
	"bokio.teamtailor.com":                "jobs.bokio.se",
	"emillundgren.teamtailor.com":         "karriar.emillundgren.se",
	"mdpithailand.teamtailor.com":         "careers.th.mdpi.com",
	"pharmanovia.teamtailor.com":          "careers.pharmanovia.com",
	"printfulinc.teamtailor.com":          "careers.fyul.com",
	"severpharmasolutions.teamtailor.com": "career.qpharma.com",
	"svevia.teamtailor.com":               "jobb.svevia.se",
}

func teamTenant(host string) string {
	for tenant, branded := range teamSites {
		if host == branded {
			return tenant
		}
	}
	return host
}

// Only explicitly identified employer domains may opt into automatic
// Teamtailor discovery without a provider subdomain.
func teamtailorSite(host string) bool {
	return host == "careers.veringer.com" || host == "careers.stoik.io" || teamTenant(host) != host
}

func customBoard(u *url.URL) (core.Board, bool) {
	if u.Host == werecruitHost {
		return werecruitBoard(u)
	}
	if u.Host == talentioHost {
		return talentioBoard(u)
	}
	for key, site := range greetingSites {
		if u.Host == site.host && site.accept(u) {
			return core.Board{Provider: "greeting", Slug: key}, true
		}
	}
	if site, ok := icimsSites[u.Host]; ok && u.RawPath == "" && site.match(u.Path) {
		return core.Board{Provider: "icims", Slug: u.Host}, true
	}
	if strings.HasSuffix(u.Host, hiBobHost) {
		return hiBobBoard(u)
	}
	if strings.HasSuffix(u.Host, ".jobs.feishu.cn") && u.Host != "ciderglobal.jobs.feishu.cn" {
		return feishuBoard(u)
	}
	if tech, ok := techBoard(u); ok {
		return tech, true
	}
	host := strings.ToLower(u.Host)
	slug := strings.Trim(u.Path, "/")
	if strings.HasSuffix(host, octbrSuffix) {
		if octbrHost(host) && u.RawPath == "" && (u.Path == "" || u.Path == "/" || octbrPath.MatchString(u.Path)) {
			return core.Board{Provider: "careers", Slug: host}, true
		}
		return core.Board{}, false
	}
	if u.RawPath == "" && (slug == "" || strings.HasPrefix(slug, "o/") && pagePath.MatchString(slug[2:])) {
		for tenant, site := range recruiteeDomains {
			if host == site {
				return core.Board{Provider: "recruitee", Slug: tenant}, true
			}
		}
	}
	if slug == "" || postingNumber.MatchString(slug) {
		for tenant, site := range polymerHosts {
			if host == site {
				return core.Board{Provider: "polymer", Slug: tenant}, true
			}
		}
	}
	path := strings.Split(slug, "/")
	if tenant := hiringThingTenant(host); tenant != "" && u.RawPath == "" {
		shortLink := len(path) == 2 && path[0] == "job" && postingNumber.MatchString(path[1])
		if slug == "" || shortLink || hiringThingPath.MatchString(slug) {
			return core.Board{Provider: "hiringthing", Slug: tenant}, true
		}
		return core.Board{}, false
	}
	var b core.Board
	switch {
	case host == "www.ycombinator.com" && len(path) >= 2 && path[0] == "companies" && (len(path) == 2 || path[2] == "jobs") && path[1] != "sitemap":
		b = core.Board{Provider: "yc", Slug: path[1]}
	case host == "www.comeet.com" && len(path) >= 3 && path[0] == "jobs":
		b = core.Board{Provider: "comeet", Slug: path[1] + "." + path[2]}
	case host == "ats.rippling.com" && (len(path) == 1 || path[1] == "jobs"):
		b = core.Board{Provider: "rippling", Slug: path[0]}
	case host == "api.rippling.com" && len(path) >= 7 && strings.Join(path[:5], "/") == "platform/api/ats/v1/board" && path[6] == "jobs":
		b = core.Board{Provider: "rippling", Slug: path[5]}
	case host == "workforcenow.adp.com" && u.Path == adpBoardPath:
		return adpBoard(u)
	case host == "app.trinethire.com" && len(path) >= 3 && path[0] == "companies" && path[2] == "jobs":
		b = core.Board{Provider: "trinethire", Slug: path[1]}
	case host == "jobs.needle.so" && (len(path) == 1 || postingUUID.MatchString(path[1])):
		b = core.Board{Provider: "needle", Slug: path[0]}
	case strings.HasSuffix(host, ".inhire.app") && path[0] == "vagas":
		b = core.Board{Provider: "inhire", Slug: strings.TrimSuffix(host, ".inhire.app")}
	case strings.HasSuffix(host, ".rippling-ats.com") && (slug == "" || path[0] == "job"):
		b = core.Board{Provider: "ripplingats", Slug: strings.TrimSuffix(host, ".rippling-ats.com")}
	case host == "app.dover.com" && len(path) == 2 && path[0] == "jobs" && !postingUUID.MatchString(path[1]):
		b = core.Board{Provider: "dover", Slug: path[1]}
	case host == "jobs.dover.com" && len(path) == 1 && !postingUUID.MatchString(slug):
		b = core.Board{Provider: "dover", Slug: slug}
	case host == "join.com" && len(path) >= 2 && path[0] == "companies":
		b = core.Board{Provider: "join", Slug: path[1]}
	case host == "app.screenloop.com" && len(path) >= 2 && path[0] == "careers":
		b = core.Board{Provider: "screenloop", Slug: path[1]}
	case host == "jobs.world.luccasoftware.com" && (len(path) == 1 || len(path) == 2 && luccaJob.MatchString(path[1])):
		b = core.Board{Provider: "lucca", Slug: path[0]}
	case host == mokaHost && len(path) == 3 && u.RawPath == "" && (path[0] == "social-recruitment" || path[0] == "campus-recruitment"):
		b = core.Board{Provider: "moka", Slug: path[1] + "." + strings.TrimSuffix(path[0], "-recruitment") + "." + path[2]}
	case strings.HasSuffix(host, humiHost) && (slug == "" || humiPath.MatchString(u.EscapedPath())):
		b = core.Board{Provider: "humi", Slug: strings.TrimSuffix(host, humiHost)}
	case strings.HasSuffix(host, homerunHost) && (slug == "" || homerunPath.MatchString(slug)):
		if host == "visoid"+homerunHost {
			// Visoid also publishes these jobs under a custom domain.
			// Retain that board's source and posting history.
			return core.Board{Provider: "careers", Slug: "careers.visoid.com"}, true
		}
		b = core.Board{Provider: "homerun", Slug: strings.TrimSuffix(host, homerunHost)}
	case host == "jobs"+omniHost && len(path) == 3 && path[2] == "view-job" && omniPosition.MatchString(path[1]):
		b = core.Board{Provider: "omnihr", Slug: path[0]}
	case strings.HasSuffix(host, omniHost) && (path[0] == "careers" || path[0] == "job-openings") && (len(path) == 1 || len(path) == 2 && omniPosition.MatchString(path[1])):
		b = core.Board{Provider: "omnihr", Slug: strings.TrimSuffix(host, omniHost)}
	case host == "app.careerpuck.com" && path[0] == "job-board" && (len(path) == 2 || len(path) == 4 && path[2] == "job" && (postingUUID.MatchString(path[3]) || postingNumber.MatchString(path[3]))):
		// CareerPuck renders a separate hiring platform's requisitions.
		// These mappings come from the public jobBoard.atsSourceId field.
		switch path[1] {
		case "academia", "color-health", "healthsherpa":
			b = core.Board{Provider: "ashby", Slug: path[1]}
		case "SKIMS":
			b = core.Board{Provider: "pinpoint", Slug: "skims"}
		case "lyft":
			b = core.Board{Provider: "greenhouse", Slug: "lyft"}
		}
	case host == "jobs.pyjamahr.com" && (len(path) == 1 || len(path) == 2 && pyjamaSlug.MatchString(path[1])):
		b = core.Board{Provider: "pyjama", Slug: path[0]}
	case host == "employmenthero.com":
		if m := heroPage.FindStringSubmatch(slug); m != nil {
			region := strings.TrimSuffix(m[1], "/")
			if region == "" {
				region = "au"
			}
			b = core.Board{Provider: "employmenthero", Slug: region + "." + m[2]}
		}
	case host == "paypal.eightfold.ai" && path[0] == "careers":
		// This is a second front end for the same PayPal requisitions.
		b = core.Board{Provider: "workday", Slug: "paypal.wd1.jobs"}
	case host == "careers.visoid.com" && (slug == "" || path[0] == "jobs"):
		b = core.Board{Provider: "careers", Slug: host}
	case strings.HasSuffix(host, ".keka.com"):
		if path[0] == "careers" && (len(path) == 1 || len(path) == 3 && path[1] == "jobdetails" && postingNumber.MatchString(path[2])) {
			b = core.Board{Provider: "keka", Slug: strings.TrimSuffix(host, ".keka.com")}
		}
	case strings.Contains(host, ".zohorecruit."):
		tenant, region, _ := strings.Cut(host, ".zohorecruit.")
		if path[0] == "jobs" && (len(path) == 2 || (len(path) == 3 || len(path) == 4) && postingNumber.MatchString(path[2])) {
			b = core.Board{Provider: "zoho", Slug: tenant + "." + region + "." + path[1]}
		}
	case host == "jobs.polymer.co" && (len(path) == 1 || len(path) == 2 && postingNumber.MatchString(path[1])):
		b = core.Board{Provider: "polymer", Slug: path[0]}
	case host == "api.polymer.co" && (len(path) == 5 || len(path) == 6 && postingNumber.MatchString(path[5])) && strings.Join(path[:3], "/") == "v1/hire/organizations" && path[4] == "jobs":
		b = core.Board{Provider: "polymer", Slug: path[3]}
	case host == "careers.jobscore.com" && len(path) >= 2 && path[0] == "careers":
		b = core.Board{Provider: "jobscore", Slug: path[1]}
	case strings.HasSuffix(host, ".hire.trakstar.com") && (slug == "" || path[0] == "jobs"):
		b = core.Board{Provider: "trakstar", Slug: strings.TrimSuffix(host, ".hire.trakstar.com")}
	case strings.HasSuffix(host, ".bamboohr.com") && path[0] == "careers":
		b = core.Board{Provider: "bamboohr", Slug: strings.TrimSuffix(host, ".bamboohr.com")}
	case host == "jobs.deel.com" && (len(path) == 1 || path[1] == "job-details"):
		b = core.Board{Provider: "deel", Slug: path[0]}
	case host == "recruiterflow.com" && len(path) >= 2 && path[1] == "jobs":
		b = core.Board{Provider: "recruiterflow", Slug: path[0]}
	case host == "recruiting.paylocity.com":
		b = core.Board{Provider: "paylocity", Slug: paylocityTenant(u.String())}
	case host == "careers.honeyhomes.com":
		b = core.Board{Provider: "pinpoint", Slug: "honeyhomes"}
	case host == "careers.fenris.com":
		b = core.Board{Provider: "pinpoint", Slug: host}
	case strings.HasSuffix(host, ".pinpointhq.com"):
		b = core.Board{Provider: "pinpoint", Slug: strings.TrimSuffix(host, ".pinpointhq.com")}
	case strings.HasSuffix(host, ".applytojob.com") && path[0] == "apply":
		b = core.Board{Provider: "jazzhr", Slug: strings.TrimSuffix(host, ".applytojob.com")}
	case host == "careers.kula.ai":
		b = core.Board{Provider: "kula", Slug: path[0]}
	case strings.HasSuffix(host, ".freshteam.com") && path[0] == "jobs":
		b = core.Board{Provider: "freshteam", Slug: strings.TrimSuffix(host, ".freshteam.com")}
	case host == "www.careers-page.com" && (len(path) == 1 || path[1] == "job"):
		b = core.Board{Provider: "manatal", Slug: path[0]}
	case host == "momomedical.recruitee.com":
		b = core.Board{Provider: "recruitee", Slug: "momomedicalbv"}
	case strings.HasSuffix(host, ".recruitee.com"):
		b = core.Board{Provider: "recruitee", Slug: strings.TrimSuffix(host, ".recruitee.com")}
	case strings.HasSuffix(host, ".breezy.hr"):
		b = core.Board{Provider: "breezy", Slug: strings.TrimSuffix(host, ".breezy.hr")}
	case host == "jobs.bayer.com":
		b = core.Board{Provider: "employer", Slug: host}
	case host == "www.careers.jnj.com":
		b = core.Board{Provider: "workday", Slug: "jj.wd5.JJ"}
	case prospectiveHosts[host] != "":
		b = core.Board{Provider: "prospective", Slug: prospectiveHosts[host]}
	case host == "ohws.prospective.ch" && len(path) == 5 && strings.Join(path[:3], "/") == "public/v1/medium" && path[4] == "jobs":
		b = core.Board{Provider: "prospective", Slug: path[3]}
	case strings.HasSuffix(host, ".oraclecloud.com") && len(path) >= 5 && path[0] == "hcmUI" && path[1] == "CandidateExperience" && path[3] == "sites":
		b = core.Board{Provider: "oracle", Slug: strings.TrimSuffix(host, ".oraclecloud.com") + "." + path[4]}
	case host == "api.ashbyhq.com" && len(path) == 3 && path[0] == "posting-api" && path[1] == "job-board":
		b = core.Board{Provider: "ashby", Slug: path[2]}
	case strings.HasSuffix(host, ".myworkdaysite.com"):
		return sharedWorkdayBoard(host, path)
	case strings.HasSuffix(host, ".myworkdayjobs.com"):
		site := strings.TrimSuffix(host, ".myworkdayjobs.com")
		if path[0] == "wday" {
			tenant, _, _ := strings.Cut(site, ".")
			if len(path) < 5 || path[1] != "cxs" || path[2] != tenant || (path[4] != "job" && path[4] != "jobs") {
				return core.Board{}, false
			}
			path = path[3:]
		} else if locale.MatchString(path[0]) {
			path = path[1:]
		}
		if len(path) == 0 || path[0] == "job" {
			return core.Board{}, false
		}
		if site == "nxp" && path[0] == "careers" {
			b = core.Board{Provider: "workday", Slug: nxpWorkday}
		} else if strings.Contains(site, ".") && !strings.Contains(path[0], ".") {
			b = core.Board{Provider: "workday", Slug: site + "." + path[0]}
		}
	case strings.HasSuffix(host, ".jobs.personio.com"):
		b = core.Board{Provider: "personio", Slug: strings.TrimSuffix(host, ".jobs.personio.com")}
	case strings.HasSuffix(host, ".jobs.personio.de"):
		b = core.Board{Provider: "personio", Slug: strings.TrimSuffix(host, ".jobs.personio.de") + ".de"}
	case factorialHandle(host) != "":
		b = core.Board{Provider: "factorial", Slug: factorialHandle(host)}
	case strings.HasSuffix(host, ".teamtailor.com") || teamtailorSite(host) || slug == "jobs.rss":
		b = core.Board{Provider: "teamtailor", Slug: teamTenant(host)}
	case host == "careers.activision.com" && (u.Path == "/search-results" || len(path) == 3 && path[0] == "job"):
		b = core.Board{Provider: "phenom", Slug: "careers.activision.com.us.en"}
	case host == "careers.g42.ai" && len(path) >= 4 && strings.HasPrefix(u.Path, "/inception/global/en/") && (path[3] == "search-results" || path[3] == "job" && len(path) >= 6):
		b = core.Board{Provider: "phenom", Slug: inceptionPhenom}
	case len(path) >= 3 && (path[2] == "search-results" || (path[2] == "job" && len(path) >= 5)):
		b = core.Board{Provider: "phenom", Slug: host + "." + path[0] + "." + path[1]}
	case host == "jobs.postfinance.ch":
		b = core.Board{Provider: "successfactors", Slug: "job.post.ch"}
	case sapHost(host) || strings.HasSuffix(host, ".successfactors.com") || sapPath.MatchString(u.Path):
		b = core.Board{Provider: "successfactors", Slug: host}
	case slug == "jobs/feed.xml" || (host == "fly.io" && slug == "jobs"):
		b = core.Board{Provider: "atom", Slug: host}
	case slug == "careers":
		b = core.Board{Provider: "careers", Slug: host}
	}
	return b, ValidBoard(b)
}

func addArea(areas, s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" || len(areas) > 2500 {
		return areas
	}
	if len(s) == 2 && strings.ToUpper(s) == s {
		if r, err := language.ParseRegion(s); err == nil && r.IsCountry() {
			s = display.English.Regions().Name(r)
		}
	}
	if strings.Contains(" · "+areas+" · ", " · "+s+" · ") {
		return areas
	}
	if areas == "" {
		return s
	}
	return areas + " · " + s
}

func BoardName(b core.Board) string { return company(b) }

// Greenhouse and Rippling can put the work arrangement in the location field.
// Only accept a stand-alone arrangement or an unambiguous geographic label.
var geographicLabels = func() map[string]bool {
	labels := map[string]bool{"us": true, "usa": true, "uk": true, "eu": true, "emea": true, "apac": true, "latam": true}
	names := display.English.Regions()
	for _, r := range language.Supported.Regions() {
		if r.IsCountry() || r.IsGroup() {
			labels[core.Fold(names.Name(r))] = true
		}
	}
	delete(labels, "")
	return labels
}()

func workFromLocation(location string) string {
	if s := status(location); s != "unknown" {
		return s
	}
	for term := range strings.SplitSeq(location, ";") {
		t := core.Fold(term)
		name, ok := strings.CutPrefix(t, "remote ")
		if !ok {
			name, ok = strings.CutSuffix(t, " remote")
		}
		if !ok || !geographicLabels[name] {
			return "unknown"
		}
	}
	return "remote"
}
