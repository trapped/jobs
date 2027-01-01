// Package find collects public postings. It has no access to candidate data.
package find

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// Browser reads share the same cooldown handling as other public feeds.
func BrowserStatus(code int, retry string) error {
	return providerError(&http.Response{StatusCode: code, Header: http.Header{"Retry-After": {retry}}})
}

type Client struct {
	Feishu     FeishuReader
	HiBob      HiBobReader
	Public     *http.Client
	Search     *http.Client
	Searx      string
	phenomMaps phenomCache
	recovery   workdayRecovery
}
type Ad struct {
	Job            core.Listing
	Source, Native string
	Quality        int32
}

// A page proves which native records were inspected, including expired
// vacancies. A sequence with duplicate or missing IDs cannot close listings.
type Page struct {
	Total   int
	IDs     []string
	Partial bool
	// A set of employer-verified references has no authoritative total.
	// Only explicit withdrawals can close a listing in this case.
	Sample bool
	// Row-based continuations can reread a prefix, or omit the total
	// after throttling. Page-number cursors leave these fields unset.
	RowOffset int
	Prefix    []string
}
type Batch struct {
	OracleSlug string // verified site number replaces a public alias before the API read
	Portal     *PortalObservation
	Page       *Page
	NextOffset int
	RetryAfter time.Time
	Ads        []Ad
	Withdrawn  []string
	Complete   bool
	Warning    string
}

var ErrURL = errors.New("expected a public HTTPS link")
var ErrPortal = errors.New("Use the link to one EURES vacancy, or browse EURES in Discover.")
var ErrFeed = errors.New("unavailable or incomplete source")
var ErrPostingInactive = errors.New("provider confirmed this posting is inactive")
var blocked = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}

func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.Zone() != "" {
		return false
	}
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, b := range blocked {
		if b.Contains(ip) {
			return false
		}
	}
	return true
}

var domain = regexp.MustCompile(`^([a-z0-9][a-z0-9-]{0,62}\.)+[a-z]{2,63}$`)

func Clean(raw string) (string, error) {
	if len(raw) > 2048 || strings.ContainsAny(raw, "\\\r\n\t") {
		return "", ErrURL
	}
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" || u.Port() != "" {
		return "", ErrURL
	}
	host := strings.ToLower(u.Host)
	// Canonicalize individual EURES job links. Never treat a portal
	// search page, an API path or a redirect as a vacancy.
	if id := portalID(u); id != "" {
		return portalLink(id), nil
	}
	if host == "eures.europa.eu" || strings.HasSuffix(host, ".eures.europa.eu") || host == "europa.eu" && strings.HasPrefix(strings.ToLower(path.Clean(u.Path))+"/", "/eures/") {
		return "", ErrPortal
	}
	if !domain.MatchString(host) {
		return "", ErrURL
	}
	for _, s := range []string{".home.arpa", ".local", ".localhost", ".internal", ".lan", ".onion"} {
		if strings.HasSuffix(host, s) {
			return "", ErrURL
		}
	}
	u.Host = host
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil {
		return "", ErrURL
	}
	for k := range q {
		switch strings.ToLower(k) {
		case "token", "auth", "access_token", "password", "secret", "signature", "x-amz-signature", "code":
			return "", ErrURL
		case "gclid", "fbclid", "gh_src", "lever-source", "lever-origin", "ref_src":
			q.Del(k)
		}
		if strings.HasPrefix(strings.ToLower(k), "utm_") {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func New(searx string) *Client {
	// Resolve and validate at connection time. Never forward provider requests
	// through the trusted in-network SearXNG transport.
	tr := &http.Transport{MaxConnsPerHost: 2, MaxIdleConns: 8, IdleConnTimeout: 25 * time.Second, TLSHandshakeTimeout: 6 * time.Second, MaxResponseHeaderBytes: 65536,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, e := net.SplitHostPort(addr)
			if e != nil || port != "443" {
				return nil, ErrURL
			}
			ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if e != nil || len(ips) == 0 {
				return nil, ErrURL
			}
			for _, ip := range ips {
				if !public(ip) {
					return nil, ErrURL
				}
			}
			d := net.Dialer{Timeout: 4 * time.Second}
			for _, ip := range ips {
				conn, e := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if e == nil {
					return conn, nil
				}
			}
			return nil, ErrFeed
		}}
	return &Client{Public: &http.Client{Transport: &publicTransport{Transport: tr, eightfold: make(chan struct{}, 1), smart: make(chan struct{}, 1)}, Timeout: 18 * time.Second, CheckRedirect: func(req *http.Request, prev []*http.Request) error {
		if len(prev) > 4 {
			return ErrURL
		}
		_, err := Clean(req.URL.String())
		return err
	}}, Search: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, Searx: searx}
}
func read(ctx context.Context, client *http.Client, raw string, limit int64) ([]byte, error) {
	// YC negotiates its routes by media type. Asking for JSON on an
	// XML sitemap returns 404 even when the directory is available.
	switch raw {
	case ycSite + "/companies/sitemap", ycSite + "/jobs/sitemap":
		return readAs(ctx, client, raw, "application/xml, text/xml;q=0.9", limit)
	}
	return readAs(ctx, client, raw, "application/json, text/html;q=0.8", limit)
}

func readAs(ctx context.Context, client *http.Client, raw, accept string, limit int64) ([]byte, error) {
	resp, err := openFeed(ctx, client, raw, accept)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return limited(resp.Body, limit)
}

func openFeed(ctx context.Context, client *http.Client, raw, accept string) (*http.Response, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if e != nil {
		return nil, ErrURL
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "Jobs/1.0 (personal job search)")
	// Galaxus requires a language even on its English vacancy pages.
	if req.URL.Host == "www.galaxus.ch" && strings.HasPrefix(req.URL.Path, "/en/joboffer") {
		req.Header.Set("Accept-Language", "en-CH,en;q=0.9")
	}
	resp, e := client.Do(req)
	if e != nil {
		return nil, feedFailure(e)
	}

	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, providerError(resp)
	}
	return resp, nil
}

type statusError struct {
	code       int
	retryAfter time.Time
}

func (s *statusError) Error() string { return fmt.Sprintf("%s (HTTP %d)", ErrFeed, s.code) }
func (s *statusError) Unwrap() error { return ErrFeed }

func providerError(resp *http.Response) *statusError {
	now := time.Now().UTC()
	s := &statusError{code: resp.StatusCode}
	// A rate limit with no usable Retry-After still needs a quiet period.
	if s.code == http.StatusTooManyRequests {
		s.retryAfter = now.Add(time.Hour)
	}
	if s.code == http.StatusTooManyRequests || s.code == http.StatusServiceUnavailable || s.code == http.StatusBadRequest {
		h := strings.TrimSpace(resp.Header.Get("Retry-After"))
		when, _ := http.ParseTime(h)
		if seconds, e := strconv.ParseUint(h, 10, 31); e == nil {
			when = now.Add(time.Duration(seconds) * time.Second)
		}
		if when.After(now) && when.After(s.retryAfter) {
			s.retryAfter = when.UTC()
		}
	}
	return s
}

func (s *statusError) reason(subject string) string {
	var reason string
	switch s.code {
	case http.StatusTooManyRequests:
		reason = subject + " limited access"
	case http.StatusUnauthorized, http.StatusForbidden:
		reason = subject + " denied access"
	case http.StatusNotFound, http.StatusGone:
		reason = subject + " couldn’t find the requested page"
	case http.StatusMethodNotAllowed:
		reason = subject + " rejected the request method"
	case http.StatusServiceUnavailable:
		reason = subject + " unavailable"
	default:
		if s.code >= 300 && s.code < 400 {
			reason = subject + " redirected the request"
		} else if s.code >= 400 && s.code < 600 {
			reason = subject + " returned an error"
		}
	}

	if reason == "" {
		return ""
	}
	return fmt.Sprintf("%s (HTTP %d).", reason, s.code)
}

// WebsiteFailure describes an employer discovery visit without exposing
// the response or implying there were any job postings to retain.
func WebsiteFailure(err error) (string, time.Time) {
	var status *statusError
	if errors.As(err, &status) {
		if reason := status.reason("Website"); reason != "" {
			return reason, status.retryAfter
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "The website check timed out.", time.Time{}
	}
	return "Website unavailable on the last check.", time.Time{}
}

// Failed retains any pages already read. Public diagnostics never include a
// provider's response body, headers, raw URLs or transport errors.
func (b *Batch) Failed(err error) {
	b.Complete = false
	b.Warning = "Couldn’t load or verify this board. Previous listings kept."
	var status *statusError
	var network net.Error
	switch {
	case errors.Is(err, ErrPortalBusy):
		b.Warning = "EURES temporarily unavailable. This page will retry. Verified offers kept."
	case errors.As(err, &status):
		b.RetryAfter = status.retryAfter
		if reason := status.reason("Provider"); reason != "" {
			b.Warning = reason + " Previous listings kept."
		}
	case errors.As(err, &network) && network.Timeout():
		b.Warning = "The board check timed out. Previous listings kept."
	}
}

// Keep the timeout classification without retaining a URL, response body
// or transport-specific error in the diagnostic.
func feedFailure(err error) error {
	var network net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &network) && network.Timeout() {
		return errors.Join(ErrFeed, context.DeadlineExceeded)
	}
	return ErrFeed
}

func limited(body io.Reader, limit int64) ([]byte, error) {
	data, e := io.ReadAll(io.LimitReader(body, limit+1))
	if e != nil {
		return nil, feedFailure(e)
	}
	if int64(len(data)) > limit {
		return nil, ErrFeed
	}
	return data, nil
}

func Hash(s string) string { d := sha256.Sum256([]byte(s)); return hex.EncodeToString(d[:]) }

var boardURL = regexp.MustCompile(`^/(?:embed/)?([a-zA-Z0-9_-]+)/(?:jobs/)?([a-zA-Z0-9_-]+)(?:/application|/apply)?/?$`)

func Identity(raw string) string {
	u, e := url.Parse(raw)
	if e != nil {
		return Hash(raw)
	}
	if id := ibmID(u); id != "" {
		return Hash(ibmPublic + id)
	}
	if site, ok := icimsSites[u.Host]; ok && u.RawPath == "" && site.match(u.Path) && strings.TrimSuffix(u.Path, "/") != site.path {
		return Hash("https://" + u.Host + strings.TrimSuffix(u.Path, "/"))
	}
	if u.Host == mokaHost {
		// Different career sites can publish the same UUID for the same
		// organization. Never merge across tenants or hash an index page.
		id, job := strings.CutPrefix(u.Fragment, "/job/")
		if job && postingUUID.MatchString(id) {
			if b, ok := customBoard(u); ok && b.Provider == "moka" {
				org, _, _ := strings.Cut(b.Slug, ".")
				return Hash("moka:" + org + ":" + id)
			}
		}
	}
	if u.Host == "apply.workable.com" {
		_, tail, ok := strings.Cut(u.Path, "/j/")
		code, _, _ := strings.Cut(tail, "/")
		if ok && slug.MatchString(code) {
			return Hash("workable:" + code)
		}
	}
	// Ashby board names may include spaces and dots. Match the directory
	// form and the apply URL to the same posting without retaining a token.
	if u.Host == "jobs.ashbyhq.com" && u.RawPath == "" {
		tenant, id, ok := strings.Cut(strings.TrimPrefix(strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), "/application"), "/"), "/")
		if ok && ashbyTenant.MatchString(tenant) && postingUUID.MatchString(id) {
			return Hash("ashby:" + strings.ToLower(tenant) + ":" + id)
		}
	}
	m := boardURL.FindStringSubmatch(u.Path)
	if m != nil {
		source := ""
		switch u.Host {
		case "job-boards.greenhouse.io", "job-boards.eu.greenhouse.io", "boards.greenhouse.io":
			source = "greenhouse"
		case "jobs.lever.co":
			source = "lever"
		case "jobs.eu.lever.co":
			source = "lever-eu"
		case "jobs.smartrecruiters.com":
			source = "smartrecruiters"
			id, _, _ := strings.Cut(m[2], "-")
			if _, e := strconv.ParseUint(id, 10, 64); e == nil {
				m[2] = id
			}
		case "jobs.gem.com":
			source = "gem"
		case "jobs.ashbyhq.com":
			source = "ashby"
		}
		if source != "" {
			return Hash(source + ":" + strings.ToLower(m[1]) + ":" + m[2])
		}
	}
	if id := u.Query().Get("gh_jid"); id != "" {
		return Hash(u.Host + "?gh_jid=" + id)
	}
	return Hash(strings.TrimSuffix(raw, "/"))
}
func Short(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\x00", ""))
	if len(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:min(n, len(r))])
}

func Validate(j core.Listing) (core.Listing, error) {
	clean, e := Clean(j.URL)
	if e != nil {
		return j, e
	}
	j.URL = clean
	j.Title = Short(strings.Join(strings.Fields(j.Title), " "), 300)
	j.Company = Short(j.Company, 180)
	j.Location = Short(j.Location, 300)
	j.Areas = Short(j.Areas, 2500)
	// Unconfirmed symbols are read-only annotations of verified descriptions.
	if j.Pay.Symbol != "" {
		return j, ErrFeed
	}
	for _, b := range j.Bands {
		if b.Pay.Symbol != "" || b.Pay.Low <= 0 || b.Pay.High < b.Pay.Low || !currency.MatchString(b.Pay.Currency) || b.Pay.Period == "unknown" {
			return j, ErrFeed
		}
	}
	j.Description = Short(j.Description, 24000)
	j.Published = Short(j.Published, 40)
	if j.Expires != "" {
		if _, err := time.Parse(time.DateOnly, j.Expires); err != nil {
			return j, ErrFeed
		}
	}
	if j.Title == "" {
		return j, ErrFeed
	}
	if j.Work == "" {
		j.Work = "unknown"
	}
	if j.Contract == "" {
		j.Contract = "unknown"
	}
	if j.Pay.Period == "" {
		j.Pay.Period = "unknown"
	}
	if j.Pay.High > 0 && j.Pay.High < j.Pay.Low {
		return j, ErrFeed
	}
	return j, nil
}

// Scheduled crawls, manual checks and investor profiles use the same
// client. Space request starts across that traffic, including the
// employers using the same hiring platform on different hostnames.
// Persistent provider cool-downs in PostgreSQL still take precedence.
type publicTransport struct {
	*http.Transport
	eightfold, smart chan struct{}
}

func (tr *publicTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var gate chan struct{}
	var gap time.Duration
	// Do not access this provider, even for an imported source or a redirect.
	// Legacy links and cached listings remain readable.
	host := strings.TrimSuffix(strings.ToLower(req.URL.Hostname()), ".")
	if host == "ycombinator.com" || strings.HasSuffix(host, ".ycombinator.com") {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, ErrURL
	}
	switch host {
	case "api.smartrecruiters.com":
		gate, gap = tr.smart, time.Second

	case "explore.jobs.netflix.net", "apply.careers.microsoft.com", "careers.qualcomm.com", "nvidia.eightfold.ai", "app.eightfold.ai", "bostonscientific.eightfold.ai", "paypal.eightfold.ai", "jobs.autodesk.com", "careers.gf.com", "careers.micron.com", "apply.hp.com", "jobs.dsm-firmenich.com", "jobs.on.com":
		gate, gap = tr.eightfold, 2*time.Second
	}
	if gate != nil {
		if err := reserveRequest(req.Context(), gate, gap); err != nil {
			if req.Body != nil {
				_ = req.Body.Close()
			}
			return nil, err
		}
	}
	return tr.Transport.RoundTrip(req)
}

func reserveRequest(ctx context.Context, gate chan struct{}, gap time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case gate <- struct{}{}:
		time.AfterFunc(gap, func() { <-gate })
		return nil
	}
}
