package find

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// Public indexes use a bodyless GET or a fixed search on the hiring site.
// No operator-supplied query, redirect, credential or profile is accepted.
func (c *Client) index(ctx context.Context, endpoint string, payload []byte) ([]byte, error) {
	method, limit := http.MethodGet, int64(32<<20)
	if payload != nil {
		method, limit = http.MethodPost, 8<<20
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, ErrFeed
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.readIndex(req, limit)
}

func (c *Client) readIndex(req *http.Request, limit int64) ([]byte, error) {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "en-US")
	req.Header.Set("User-Agent", "Jobs/1.0 (personal job search)")
	httpc := *c.Public
	httpc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, ErrFeed
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		failure := providerError(resp)
		// These are shared search gateways. A 503 without Retry-After
		// should pause the gateway instead of trying every tenant.
		if failure.code == http.StatusServiceUnavailable && failure.retryAfter.IsZero() {
			failure.retryAfter = time.Now().UTC().Add(15 * time.Minute)
		}
		return nil, failure
	}
	return limited(resp.Body, limit)
}

// https://api.gem.com/job_board/v0/reference
// The public feed is a single list of job *posts*. Use the post ID, not
// internal_job_id or requisition_id, as the stable employer-facing key.
type gemPost struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Plain     string `json:"content_plain"`
	HTML      string `json:"content"`
	Published string `json:"first_published_at"`
	URL       string `json:"absolute_url"`
	Type      string `json:"location_type"`
	Contract  string `json:"employment_type"`
	Location  struct {
		Name string `json:"name"`
	} `json:"location"`
	Offices []struct {
		Location struct {
			Name string `json:"name"`
		} `json:"location"`
		Deleted string `json:"deleted_at"`
	} `json:"offices"`
}

var gemID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,140}={0,2}$`)

func (c *Client) gem(ctx context.Context, b core.Board) (Batch, error) {
	raw, err := c.index(ctx, "https://api.gem.com/job_board/v0/"+b.Slug+"/job_posts/", nil)
	if err != nil {
		return Batch{}, err
	}
	var posts []gemPost
	if json.Unmarshal(raw, &posts) != nil || posts == nil {
		return Batch{}, ErrFeed
	}
	dst := collect(b)
	for _, p := range posts {
		link, err := Clean(p.URL)
		u, ok := parseBoardURL(link)
		if err != nil || !ok || !gemID.MatchString(p.ID) || u.Host != "jobs.gem.com" ||
			strings.TrimSuffix(u.Path, "/") != "/"+b.Slug+"/"+p.ID {
			dst.batch.Complete = false
			continue
		}
		desc := strings.TrimSpace(p.Plain)
		if desc == "" {
			desc = text(p.HTML)
		}
		var areas string
		for _, office := range p.Offices {
			if office.Deleted == "" && office.Location.Name != p.Location.Name {
				areas = addArea(areas, office.Location.Name)
			}
		}
		dst.add(p.ID, core.Listing{Title: p.Title, Location: p.Location.Name, Areas: areas,
			URL: BoardURL(b) + "/" + p.ID, Work: status(p.Type), Contract: contract(p.Contract),
			Description: desc, Published: p.Published})
	}
	return dst.finish()
}

type workdayPage struct {
	Total *int `json:"total"`
	Jobs  []struct {
		Title    string `json:"title"`
		Path     string `json:"externalPath"`
		Location string `json:"locationsText"`
	} `json:"jobPostings"`
}

// Boards and individual descriptions share one pace per Workday shard,
// including visits to different employers after a provider cooldown.
type workdayRecovery struct {
	mu    sync.Mutex
	gates map[string]chan struct{}
}

func (r *workdayRecovery) gate(shard string) chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gates == nil {
		r.gates = make(map[string]chan struct{})
	}
	if r.gates[shard] == nil {
		r.gates[shard] = make(chan struct{}, 1)
	}
	return r.gates[shard]
}

func (c *Client) workday(ctx context.Context, b core.Board, cursor Cursor) (Batch, error) {
	resume := cursor.Offset
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	s := workdayOrigin(b)
	endpoint := "https://" + s.host + "/wday/cxs/" + s.tenant + "/" + s.name + "/jobs"
	dst := collect(b)
	total, offset, observed := -1, 0, 0
	// Revisit page one on ordinary scans. After a requested pause, spend
	// the first allowed call on the unread page and stop. A provider with
	// a one-request window must not leave the cursor stuck on page one.
	pagesPerVisit := 4
	if cursor.AfterLimit {
		offset = resume
		pagesPerVisit = 1
	}
	skipped := offset != 0
	partial := func(reason string) (Batch, error) {
		if offset > 0 && observed == len(dst.batch.Ads) {
			dst.window(total, offset, resume)
		}
		dst.batch.Complete = false
		dst.batch.NextOffset = offset
		if total < 0 {
			dst.batch.Warning = fmt.Sprintf("Read %d. %s", len(dst.batch.Ads), reason)
		} else {
			dst.batch.Warning = fmt.Sprintf("Read %d of %d. %s", len(dst.batch.Ads), total, reason)
		}
		return dst.finish()
	}
	// Workday limits can be shared by multiple employers on one shard.
	// Keep visits short and commit progress before waiting for another turn.
	for pageIndex := range pagesPerVisit {
		if err := reserveRequest(ctx, c.recovery.gate(s.shard), 10*time.Second); err != nil {
			if pageIndex == 0 {
				return Batch{}, err
			}
			return partial("Time limit reached. Previous listings kept.")
		}
		payload := fmt.Appendf(nil, `{"appliedFacets":{},"limit":20,"offset":%d,"searchText":""}`, offset)
		raw, err := c.index(ctx, endpoint, payload)
		if err != nil {
			if pageIndex == 0 {
				return Batch{}, err
			}
			dst.batch.Failed(err)
			return partial(dst.batch.Warning)
		}
		var page workdayPage
		if json.Unmarshal(raw, &page) != nil || page.Jobs == nil || len(page.Jobs) > 20 {
			break
		}
		if offset == 0 {
			if page.Total == nil || *page.Total < 0 || *page.Total > 1000000 {
				return Batch{}, ErrFeed
			}
			total = *page.Total
		} else if pageIndex == 0 {
			// Workday often omits or zeroes the total beyond the first
			// page. A short last page ends this resumed scan only.
			if page.Total != nil && *page.Total != 0 {
				if *page.Total < 0 || *page.Total > 1000000 {
					return Batch{}, ErrFeed
				}
				total = *page.Total
			}
			if len(page.Jobs) == 0 {
				return Batch{Warning: "End of a resumed scan. Previous listings kept."}, nil
			}
		} else if page.Total != nil && *page.Total != 0 && *page.Total != total {
			break
		}
		for _, j := range page.Jobs {
			u, e := url.Parse(j.Path)
			if e != nil || !strings.HasPrefix(j.Path, "/job/") || u.RawQuery != "" || u.Fragment != "" || strings.Contains(u.Path, "..") || strings.Contains(u.Path, "\\") {
				dst.batch.Complete = false
				continue
			}
			id := j.Path
			if i := strings.LastIndex(j.Path, "_"); i >= 0 && slug.MatchString(j.Path[i+1:]) {
				id = j.Path[i+1:]
			}
			dst.add(id, core.Listing{Title: j.Title, Location: j.Location, URL: BoardURL(b) + j.Path})
		}
		observed += len(page.Jobs)
		offset += len(page.Jobs)
		if observed != len(dst.batch.Ads) || (total >= 0 && offset > total) || offset > 1000000 {
			break
		}
		if offset == total || (total < 0 && len(page.Jobs) < 20) {
			if skipped {
				dst.window(total, offset, resume)
				offset = 0
				return partial("Finished a resumed scan. Previous listings kept.")
			}
			return dst.finish()
		}
		if len(page.Jobs) == 0 {
			break
		}
		if offset < resume && resume < total {
			offset = resume
			skipped = true
		}
		if pageIndex+1 == pagesPerVisit {
			return partial("Continuing in batches. Previous listings kept.")
		}
	}
	// An unstable index needs a fresh scan, not a cursor into a new order.
	dst.batch.Complete = false
	return dst.finish()
}
