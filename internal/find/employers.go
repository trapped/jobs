package find

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
	"golang.org/x/net/publicsuffix"
)

// A portfolio website is a starting point for finding hiring software.
// Never use the page title, surrounding text, or URL as a job description.
var careersPath = regexp.MustCompile(`(?i)^/(?:[a-z]{2}(?:-[a-z]{2})?/)?(?:(?:our-)?(?:about|about-us|company|team|people|en|s|about-enzo|corporate|people-culture)/)?(?:careers?|jobs|current-openings|job-openings|open-roles|career-opportunities|open-positions|work-with-us|working-at|join(?:-us|-the-team|-our-team)?|hiring|vacancies|karriere|stellenangebote|empleos?|ofertas-de-empleo|trabaja-con-nosotros|trabaja-con-nosotras|carreiras|trabalhe-conosco|vagas|lavora-con-noi|recrutement|nous-rejoindre|carrieres?|werken-bij)/?$`)

// A careers page may link to a second index for the employer's divisions.
var openingsPath = regexp.MustCompile(`(?i)^/(?:[a-z]{2}(?:-[a-z]{2})?/)?(?:careers?/|jobs/)?(?:current-openings|job-openings|openings|open-roles|open-positions|join-our-team|join-the-team|vacancies|search-jobs|jobs)/?$`)

const employerBoardLimit = 8

var gemEmbed = regexp.MustCompile(`^\s*window\.__gemJobBoardUrl\s*=\s*["'](https://jobs\.gem\.com/[a-zA-Z0-9_-]+/?)["']\s*;?\s*$`)

func sameEmployer(host, site string) bool {
	if !domain.MatchString(site) || !domain.MatchString(host) {
		return false
	}
	root, e := publicsuffix.EffectiveTLDPlusOne(host)
	base, err := publicsuffix.EffectiveTLDPlusOne(site)
	return e == nil && err == nil && root == base
}

// Parse only explicit links, provider embeds and advertised redirect
// destinations. Do not fetch a job, application form, script or iframe.
func employerLinks(data []byte, base *url.URL) ([]core.Board, string, string) {
	var results []core.Board
	var careers, openings string
	z := html.NewTokenizer(bytes.NewReader(data))
	for {
		t := z.Next()
		if t == html.ErrorToken {
			return results, careers, openings
		}
		if t != html.StartTagToken && t != html.SelfClosingTagToken {
			continue
		}
		tag := z.Token()
		if tag.Data == "recruitment-current-openings" {
			q := url.Values{}
			for _, a := range tag.Attr {
				switch a.Key {
				case "cid":
					q.Add("cid", a.Val)
				case "ccid":
					q.Add("ccId", a.Val)
				}
			}
			if b, ok := adpBoard(&url.URL{RawQuery: q.Encode()}); ok && !slices.Contains(results, b) && len(results) < employerBoardLimit {
				results = append(results, b)
			}
		}
		if tag.Data == "script" && t == html.StartTagToken && z.Next() == html.TextToken {
			body := z.Text()
			if bytes.Contains(body, []byte(`window.APP_JOBBOARD_ROOT_URL = "https://jobs.polymer.co";`)) {
				if m := polymerSlug.FindSubmatch(body); m != nil {
					b := core.Board{Provider: "polymer", Slug: string(m[1])}
					if ValidBoard(b) && !slices.Contains(results, b) && len(results) < employerBoardLimit {
						results = append(results, b)
					}
				}
			}
			if m := gemEmbed.FindSubmatch(body); m != nil {
				if b, ok := discoveredBoard(string(m[1])); ok && !slices.Contains(results, b) && len(results) < employerBoardLimit {
					results = append(results, b)
				}
			}
		}
		for _, a := range tag.Attr {
			if !(tag.Data == "a" && a.Key == "href" || (tag.Data == "script" || tag.Data == "iframe") && a.Key == "src") {
				continue
			}
			raw := strings.TrimSpace(a.Val)
			if raw == "" || len(raw) > 2048 {
				continue
			}
			u, e := base.Parse(raw)
			if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.RawPath != "" {
				continue
			}
			if b, ok := discoveredBoard(u.String()); ok {
				if !slices.Contains(results, b) && len(results) < employerBoardLimit {
					results = append(results, b)
				}
				continue
			}
			if tag.Data != "a" || (careers != "" && openings != "") || !sameEmployer(u.Host, base.Host) {
				continue
			}
			if openings == "" && u.Host == base.Host && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" &&
				strings.TrimSuffix(u.Path, "/") != strings.TrimSuffix(base.Path, "/") && openingsPath.MatchString(u.Path) {
				openings = u.String()
			}
			if careers != "" {
				continue
			}
			if careersPath.MatchString(u.Path) || ((strings.HasPrefix(u.Host, "jobs.") || strings.HasPrefix(u.Host, "careers.")) && (u.Path == "" || u.Path == "/")) {
				u.RawQuery, u.Fragment = "", ""
				careers = u.String()
			}
		}
	}
}

// EmployerURL returns the same validated public homepage for the
// operator link and the automatic board finder.
func EmployerURL(domainName string) (string, error) {
	if !sameEmployer(domainName, domainName) {
		return "", ErrURL
	}
	return Clean("https://" + domainName + "/")
}

// Read the homepage, one linked careers page and at most one same-host
// index or sample page. Moves to unrelated domains need fresh evidence.
// The public transport rechecks every IP.
func (c *Client) EmployerBoards(ctx context.Context, domainName string) ([]core.Board, error) {
	raw, e := EmployerURL(domainName)
	if e != nil {
		return nil, e
	}
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	client := *c.Public
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	var seen []string
	var boards []core.Board
	page := 0
	for range 5 {
		if slices.Contains(seen, raw) {
			break
		}
		seen = append(seen, raw)
		if b, ok := discoveredBoard(raw); ok {
			if !slices.Contains(boards, b) {
				boards = append(boards, b)
			}
			break
		}
		u, err := url.Parse(raw)
		if err != nil || !sameEmployer(u.Host, domainName) {
			break
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
		if err != nil {
			return boards, ErrURL
		}
		req.Header.Set("Accept", "text/html")
		req.Header.Set("User-Agent", "Jobs/1.0 (personal job search)")
		res, err := client.Do(req)
		if err != nil {
			return boards, feedFailure(err)
		}
		if res.StatusCode >= 300 && res.StatusCode < 400 {
			res.Body.Close()
			dest, err := res.Location()
			if err != nil {
				return boards, ErrFeed
			}
			if b, ok := discoveredBoard(dest.String()); ok {
				if !slices.Contains(boards, b) {
					boards = append(boards, b)
				}
				break
			}
			if !sameEmployer(dest.Host, domainName) || dest.User != nil || dest.Scheme != "https" || dest.Port() != "" ||
				(page == 2 && (dest.Host != u.Host || dest.RawPath != "" || !openingsPath.MatchString(dest.Path))) {
				break
			}
			dest.RawQuery, dest.Fragment = "", ""
			raw, err = Clean(dest.String())
			if err != nil {
				return boards, ErrURL
			}
			continue
		}
		if res.StatusCode != http.StatusOK || !strings.HasPrefix(strings.ToLower(res.Header.Get("Content-Type")), "text/html") {
			res.Body.Close()
			return boards, providerError(res)
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, 3<<20))
		res.Body.Close()
		if err != nil {
			return boards, feedFailure(err)
		}
		found, next, openings := employerLinks(data, u)
		// The last read can inspect one linked index or one example role.
		// Never spend both and never follow a recursive list of indexes.
		follow := page == 1 && len(boards) == 0 && len(found) == 0 && openings != "" && !slices.Contains(seen, openings)
		if follow || (page == 0 && next == "" && openings != "") {
			next = openings
		} else if page < 2 && len(found) == 0 && len(boards) < employerBoardLimit && (u.Path == "/careers" || u.Path == "/careers/" || u.Path == "/jobs" || u.Path == "/jobs/") {
			v := visit{ctx: ctx, client: client, reads: 1}
			found = v.sampleEmployer(u, data)
		}
		for _, b := range found {
			if len(boards) < employerBoardLimit && !slices.Contains(boards, b) {
				boards = append(boards, b)
			}
		}
		page++
		// A homepage may link to YC or a partner board as well as a
		// separate first-party career page. Read that page once too.
		if page >= 2 && !follow || len(boards) >= employerBoardLimit || next == "" {
			break
		}
		select {
		case <-ctx.Done():
			return boards, ErrFeed
		case <-time.After(time.Second):
		}
		raw = next
	}
	return boards, nil
}

// Employers sometimes embed their ATS link only inside a single role.
// Read a public same-host detail page from the advertised index. Never
// request its application link. Known hosts can resolve tenant metadata,
// or a matching JobPosting can identify the employer's own board.
func (v *visit) sampleEmployer(index *url.URL, data []byte) []core.Board {
	prefix := strings.TrimSuffix(index.Path, "/") + "/"
	var sample string
	for _, link := range careerPaths(index.Host, prefix, data) {
		slug := strings.TrimSuffix(strings.TrimPrefix(link, "https://"+index.Host+prefix), "/")
		if len(slug) < 6 || !strings.Contains(slug, "-") {
			continue
		}
		switch first, _, _ := strings.Cut(strings.ToLower(slug), "-"); first {
		case "apply", "register", "sign", "privacy", "submit", "join", "why", "meet", "life", "contact", "terms", "careers", "openings", "talent", "jobseeker", "candidate", "about", "login", "search", "unsubscribe", "delete", "logout":
			continue
		}
		sample = link
		break
	}
	if sample == "" {
		return nil
	}
	raw, err := v.get(sample)
	if err != nil {
		return nil
	}
	m := Member{Domain: strings.TrimPrefix(index.Host, "www.")}
	z := html.NewTokenizer(bytes.NewReader(raw))
	for {
		token := z.Next()
		if token == html.ErrorToken {
			break
		}
		if token != html.StartTagToken && token != html.SelfClosingTagToken {
			continue
		}
		t := z.Token()
		if t.Data != "a" {
			continue
		}
		for _, a := range t.Attr {
			if a.Key == "href" && len(a.Val) <= 2048 && strings.HasPrefix(a.Val, "https://") {
				m.recognize(a.Val)
			}
		}
	}
	v.resolveReferences(&m)
	if len(m.Boards) > 0 || len(m.Unassigned) > 0 {
		return append(m.Boards, m.Unassigned...)
	}
	if index.Path != "/careers" {
		return nil
	}
	if j, ok := officialPosting(raw, sample, false); ok && m.matchesCompany(j.Company) {
		return []core.Board{{Provider: "careers", Slug: index.Host}}
	}
	return nil
}
