package find

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// Sweden's employment service shares listings with EURES and publishes
// its own open data. Ask JobSearch only for a paging key and the external
// application address. No EURES calls, vacancy content or applicant data.
// https://data.arbetsformedlingen.se/dataset/job-ads/
type BoardPage struct {
	Boards []core.Board
	Before string
	Offset int32
}

func (c *Client) Platsbanken(ctx context.Context, before string, offset int32) (BoardPage, error) {
	const stamp = "2006-01-02T15:04:05"
	const size = 100
	params := url.Values{"limit": {strconv.Itoa(size)}, "sort": {"pubdate-desc"}}
	if before != "" {
		if _, err := time.Parse(stamp, before); err != nil || offset < 0 || offset > 2000 {
			return BoardPage{}, ErrFeed
		}
		params.Set("published-before", before)
		params.Set("offset", strconv.Itoa(int(offset)))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://jobsearch.api.jobtechdev.se/search?"+params.Encode(), nil)
	if err != nil {
		return BoardPage{}, ErrFeed
	}
	req.Header.Set("X-Fields", "hits{publication_date,application_details{url}}")
	data, err := c.readIndex(req, 512<<10)
	if err != nil {
		return BoardPage{}, err
	}
	var page struct {
		Hits []struct {
			Published   string `json:"publication_date"`
			Application struct {
				URL string `json:"url"`
			} `json:"application_details"`
		} `json:"hits"`
	}
	if json.Unmarshal(data, &page) != nil || page.Hits == nil || len(page.Hits) > size {
		return BoardPage{}, ErrFeed
	}
	var out BoardPage
	seen := map[core.Board]bool{}
	previous := before
	for _, hit := range page.Hits {
		if _, err := time.Parse(stamp, hit.Published); err != nil || len(hit.Published) != len(stamp) || previous != "" && hit.Published > previous {
			return BoardPage{}, ErrFeed
		}
		previous = hit.Published
		if b, ok := discoveredBoard(hit.Application.URL); ok && !seen[b] {
			seen[b] = true
			out.Boards = append(out.Boards, b)
		}
	}
	if len(page.Hits) == size {
		// published-before includes the boundary second. Overlap the last
		// second to avoid losing ties. Use the bounded offset only when the
		// entire page shares a timestamp. Never advance on a failed read.
		out.Before = previous
		if previous == before {
			out.Offset = offset + size
			if out.Offset > 2000 {
				t, _ := time.Parse(stamp, previous)
				out.Before = t.Add(-time.Second).Format(stamp)
				out.Offset = 0
			}
		}
	}
	return out, nil
}
