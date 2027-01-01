package find

import (
	"context"
	"encoding/json/v2"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
)

// The search service sees public platform names and any configured terms.
// Search hits cannot construct an Ad or enter the catalog.
var discoverySites = []string{
	"job-boards.greenhouse.io", "boards.greenhouse.io", "jobs.ashbyhq.com",
	"jobs.lever.co", "apply.workable.com", "myworkdayjobs.com", "jobs.smartrecruiters.com",
	"job-boards.eu.greenhouse.io", "boards-api.greenhouse.io", "jobs.eu.lever.co", "jobs.gem.com",
	"jobs.personio.com", "jobs.personio.de", "teamtailor.com", "oraclecloud.com",
	"careers.smartrecruiters.com", "factorialhr.com", "factorial.es", "factorial.com",
	"api.ashbyhq.com", "api.smartrecruiters.com", "api.lever.co", "api.eu.lever.co", "ohws.prospective.ch",
	"recruitee.com", "breezy.hr", "jobs.jobvite.com", "api.gem.com",
	"ats.rippling.com", "bamboohr.com", "www.comeet.com", "pinpointhq.com", "applytojob.com", "careers.kula.ai", "freshteam.com", "www.careers-page.com", "jobs.deel.com", "recruiterflow.com", "recruiting.paylocity.com", "hire.trakstar.com", "app.screenloop.com", "join.com", "careers.jobscore.com", "jobs.dover.com", "app.dover.com", "jobs.world.luccasoftware.com", "jobs.pyjamahr.com", "recruit.omnihr.co", mokaHost, talentioHost, "careers.upstage.ai", werecruitHost, "homerun.co", "applytojobs.ca", "app.careerpuck.com", "careers.hibob.com", "employmenthero.com", "keka.com", "zohorecruit.com", "zohorecruit.eu", "zohorecruit.in", "jobs.polymer.co", "app.trinethire.com", "workforcenow.adp.com", "inhire.app", "jobs.needle.so", "hiringthing.com", "rippling-ats.com", "prismhr-hire.com", "primepay-recruit.com", "viewpointhr-ats.com", "octbr.ai",
}

func DiscoveryQuery(seq int64) (string, int) {
	n := int64(len(discoverySites))
	if seq < 0 {
		seq = 0
	}
	host := discoverySites[seq%n]
	part := seq / n
	discoveryTerms := registry.discovery
	term := discoveryTerms[part%int64(len(discoveryTerms))]
	page := 1 + int((part/int64(len(discoveryTerms)))%5)
	return strings.TrimSpace("site:" + host + " " + term), page
}
func (c *Client) Discover(ctx context.Context, seq int64) ([]core.Board, error) {
	if c.Searx == "" {
		return nil, ErrFeed
	}
	term, page := DiscoveryQuery(seq)
	query := url.Values{"q": {term}, "pageno": {strconv.Itoa(page)}, "format": {"json"}, "categories": {"general"}}
	data, e := read(ctx, c.Search, c.Searx+"?"+query.Encode(), 3<<20)
	if e != nil {
		return nil, e
	}
	var response struct {
		Results []struct {
			URL string `json:"url"`
		} `json:"results"`
	}
	if json.Unmarshal(data, &response) != nil || response.Results == nil {
		return nil, ErrFeed
	}
	seen := map[core.Board]bool{}
	var boards []core.Board
	for _, r := range response.Results {
		b, ok := discoveredBoard(r.URL)
		if !ok || seen[b] {
			continue
		}
		seen[b] = true
		boards = append(boards, b)
		if len(boards) == 60 {
			break
		}
	}
	return boards, nil
}

// Automatic discovery allows provider-controlled hosts and fixed read
// endpoints only. A pasted custom host is a separate operator action.
func discoveredBoard(raw string) (core.Board, bool) {
	if len(raw) > 2048 {
		return core.Board{}, false
	}
	u, ok := parseBoardURL(raw)
	if !ok {
		return core.Board{}, false
	}
	host := strings.ToLower(u.Host)
	// This shared script renders an embedded board for an arbitrary company.
	if host == "jobs.gem.com" && strings.TrimSuffix(u.Path, "/") == "/gem/embed" {
		return core.Board{}, false
	}
	b, ok := boardAt(u)
	if !ok {
		return core.Board{}, false
	}
	switch b.Provider {
	case "tech", "yc", "rippling", "bamboohr", "comeet", "pinpoint", "jazzhr", "kula", "freshteam", "manatal", "deel", "recruiterflow", "paylocity", "trakstar", "screenloop", "join", "jobscore", "dover", "lucca", "pyjama", "omnihr", "moka", "talentio", "greeting", "werecruit", "homerun", "humi", "feishu", "hibob", "icims", "employmenthero", "keka", "zoho", "polymer", "trinethire", "adp", "inhire", "needle", "hiringthing", "ripplingats", "greenhouse", "ashby", "lever", "lever-eu", "smartrecruiters", "workable", "gem", "workday", "personio", "oracle", "prospective", "recruitee", "breezy", "jobvite":
	case "phenom":
		site, known := phenomSites[b.Slug]
		return b, known && strings.HasPrefix(u.String(), site.root)
	case "careers":
		if host != "careers.visoid.com" && host != "visoid"+homerunHost && !octbrHost(host) {
			return core.Board{}, false
		}
	case "teamtailor":
		if teamtailorSite(host) {
			return b, true
		}
		if !strings.HasSuffix(host, ".teamtailor.com") {
			return core.Board{}, false
		}
	case "factorial":
		if host == "careers.factorial.com" {
			return b, true
		}
		path := strings.TrimPrefix(u.Path, "/")
		if path != "" && !(strings.HasPrefix(path, "job_posting/") || strings.HasPrefix(path, "apply/")) {
			return core.Board{}, false
		}
	default:
		return core.Board{}, false
	}
	tenant := strings.ToLower(b.Slug)
	if b.Provider == "teamtailor" || b.Provider == "factorial" || b.Provider == "zoho" || b.Provider == "careers" && octbrHost(host) {
		tenant, _, _ = strings.Cut(tenant, ".")
	}
	switch tenant {
	case "www", "support", "app", "docs", "blog", "developer", "apply", "job", "jobs", "careers", "embed", "application", "api", "search", "login", "register", "help", "privacy", "terms", "en", "en-us", "en-gb", "assets", "assets-cdn", "cdn", "static", "about", "candidate", "companies", "j":
		return core.Board{}, false
	}
	return b, true
}

// Seeds are explicitly enrolled handles. The crawler must read the real
// provider endpoint before labeling any seed as a verified board.
func Seeds() []core.Board { return slices.Clone(registry.seeds) }
