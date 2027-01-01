package find

import (
	"context"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/trapped/jobs/internal/core"
)

type Employer struct {
	Name  string     `json:"name"`
	Board core.Board `json:"board"`
}
type DirectoryQuery struct {
	Term string `json:"term" maxLength:"180"`
}
type Directory struct {
	Employers []Employer `json:"employers"`
	Size      int        `json:"size"`
}

type entry struct {
	employer  Employer
	key, name string
}

func flatten(s string) string { return strings.ReplaceAll(core.Fold(s), " ", "") }

// Adapter metadata lets people find a supported board by name without enrolling it.
func (c *catalog) addAdapters(seed bool) {
	add := func(b core.Board, name string) { c.addBoard(b, name, seed) }
	for _, key := range slices.Sorted(maps.Keys(feishuSites)) {
		b := core.Board{Provider: "feishu", Slug: key}
		name := feishuSites[key].name
		add(b, name)
	}
	for _, key := range slices.Sorted(maps.Keys(hiBobSites)) {
		b := core.Board{Provider: "hibob", Slug: key}
		name := hiBobSites[key].name
		add(b, name)
	}
	for _, host := range slices.Sorted(maps.Keys(icimsSites)) {
		b := core.Board{Provider: "icims", Slug: host}
		name := icimsSites[host].name
		add(b, name)
	}
	for _, handle := range slices.Sorted(maps.Keys(phenomSites)) {
		site := phenomSites[handle]
		name := site.employer
		if site.brand != "" {
			name = site.brand
		}
		b := core.Board{Provider: "phenom", Slug: handle}
		add(b, name)
	}
	for _, site := range techSites {
		b := core.Board{Provider: "tech", Slug: site.slug}
		add(b, site.name)
	}
}
func company(b core.Board) string {
	if s := strings.TrimSpace(b.Name); s != "" {
		return s
	}
	if s := registry.companies[core.Board{Provider: b.Provider, Slug: b.Slug}]; s != "" {
		return s
	}
	return b.Slug
}

// Recognize provider-owned URLs locally. Never forward a pasted address.
func fromURL(raw string) (core.Board, bool) {
	u, ok := parseBoardURL(raw)
	if !ok {
		return core.Board{}, false
	}
	return boardAt(u)
}

func parseBoardURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	// Localized titles can use lowercase UTF-8 percent escapes. Only
	// normalize hex case in the canonical spelling. Escaped separators,
	// dots and redundant encodings still fail the raw path check.
	if err == nil && u.RawPath != "" && strings.EqualFold(u.RawPath, (&url.URL{Path: u.Path}).EscapedPath()) {
		u.RawPath = ""
	}
	return u, err == nil && u.Scheme == "https" && u.User == nil && u.RawPath == "" && u.Port() == "" && !strings.ContainsAny(u.Path, "\\\t\r\n")
}

func boardAt(u *url.URL) (core.Board, bool) {
	// Only the handle survives. Reconstruct the feed in the reader, even
	// when the input itself was a provider API or embedded board URL.
	var provider string
	parts := strings.TrimPrefix(u.Path, "/")
	handle, _, _ := strings.Cut(parts, "/")
	segment := func(prefix string) string {
		path, ok := strings.CutPrefix(parts, prefix)
		if !ok {
			return ""
		}
		token, _, _ := strings.Cut(path, "/")
		return token
	}
	host := strings.ToLower(u.Host)
	switch host {
	case "europa.eu":
		if parts != "eures/portal/jv-se/home" && parts != "eures/portal/jv-se/search" && portalID(u) == "" {
			return core.Board{}, false
		}
		provider, handle = "eures", "portal"
	case "www.eures.sk":
		if strings.TrimSuffix(parts, "/") != "pracovne-ponuky" && !slovakLink.MatchString(u.String()) {
			return core.Board{}, false
		}
		provider, handle = "eures", "slovakia"
	case "europeanjobdays.eu":
		if parts != "en/jobs" && jobDaysLink(u.String()) == "" {
			return core.Board{}, false
		}
		provider, handle = "eures", "job-days"
	case "jobs.jobvite.com":
		provider = "jobvite"
		if handle == "careers" {
			handle = segment("careers/")
		}
	case "api.gem.com":
		handle = segment("job_board/v0/")
		if !strings.HasPrefix(parts+"/", "job_board/v0/"+handle+"/job_posts/") {
			return core.Board{}, false
		}
		provider = "gem"
	case "jobs.gem.com":
		provider = "gem"
	case "boards.greenhouse.io", "job-boards.greenhouse.io", "job-boards.eu.greenhouse.io":
		provider = "greenhouse"
		if handle == "embed" {
			handle = u.Query().Get("for")
		}
	case "boards-api.greenhouse.io":
		provider, handle = "greenhouse", segment("v1/boards/")
	case "jobs.lever.co":
		provider = "lever"
	case "jobs.eu.lever.co":
		provider = "lever-eu"
	case "api.lever.co", "api.eu.lever.co":
		provider, handle = "lever", segment("v0/postings/")
		if host == "api.eu.lever.co" {
			provider = "lever-eu"
		}
	case "jobs.ashbyhq.com":
		provider = "ashby"
	case "apply.workable.com":
		provider = "workable"
		if handle == "api" {
			handle = segment("api/v1/widget/accounts/")
		}
	case "careers.smartrecruiters.com", "jobs.smartrecruiters.com":
		provider = "smartrecruiters"
	case "api.smartrecruiters.com":
		provider, handle = "smartrecruiters", segment("v1/companies/")
	default:
		return customBoard(u)
	}
	b := core.Board{Provider: provider, Slug: handle}
	if !ValidBoard(b) || handle == "j" || handle == "embed" {
		return core.Board{}, false
	}
	return b, true
}

func Suggest(_ context.Context, in DirectoryQuery) (Directory, error) {
	out := Directory{Size: len(registry.entries)}
	raw := strings.TrimSpace(in.Term)
	if strings.Contains(raw, "://") {
		if b, ok := fromURL(raw); ok && b.Provider != "yc" {
			out.Employers = []Employer{{company(b), b}}
		}
		return out, nil
	}
	term := flatten(raw)
	if len(term) < 2 {
		return out, nil
	}
	const limit = 8
	for priority := range 4 {
		for _, e := range registry.entries {
			rank := 4
			switch {
			// An exact company name can also be another tenant's
			// case-insensitive handle. Keep both, preferring the typed name.
			case e.employer.Name == raw:
				rank = 0
			case e.name == term || e.key == term:
				rank = 1
			case strings.HasPrefix(e.name, term) || strings.HasPrefix(e.key, term):
				rank = 2
			case strings.Contains(e.name, term) || strings.Contains(e.key, term):
				rank = 3
			}
			if rank == priority && !slices.Contains(out.Employers, e.employer) {
				out.Employers = append(out.Employers, e.employer)
			}
			if len(out.Employers) == limit {
				return out, nil
			}
		}
	}
	return out, nil
}
