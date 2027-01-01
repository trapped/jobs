package find

import (
	"encoding/json/v2"
	"slices"
	"strings"

	"github.com/trapped/jobs/internal/core"
)

const (
	ciderHost      = "https://ciderglobal.jobs.feishu.cn"
	ciderBoard     = ciderHost + "/index/position"
	ciderDirectory = "https://jobs.a16z.com/jobs/cider"
	ciderCompany   = "n97dqvdc9w2mr60a27w7d3kcdh8caa0x"
)

func ciderLink(id string) string { return ciderBoard + "/" + id + "/detail" }

// Combine operator-provided hints with known postings. Never follow a
// directory URL or treat absence from the hints as a withdrawal.
func ciderReferences(data []byte, seeds string, known []string) []string {
	refs := strings.Fields(seeds)
	for _, id := range known {
		if feishuID(id) {
			refs = append(refs, id)
		}
	}
	var hints []struct {
		Company string `json:"company_id"`
		ID      string `json:"ats_posting_id"`
		Link    string `json:"apply_url"`
	}
	if json.Unmarshal(firstArray(flightData(data), "jobs"), &hints) == nil && len(hints) <= 200 {
		for _, h := range hints {
			if h.Company == ciderCompany && feishuID(h.ID) && h.Link == ciderLink(h.ID) {
				refs = append(refs, h.ID)
			}
		}
	}
	slices.Sort(refs)
	return slices.Compact(refs)
}

func verifyCider(data []byte, id string) (core.Listing, bool) {
	var payload struct {
		Code *int `json:"code"`
		Data struct {
			Post struct {
				bytePosting
				JobID     string `json:"job_id"`
				Published int64  `json:"publish_time"`
			} `json:"job_post_detail"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &payload) != nil || payload.Code == nil || *payload.Code != 0 {
		return core.Listing{}, false
	}
	row := payload.Data.Post
	published := publicEpoch(row.Published)
	if !feishuID(id) || row.ID != id || !feishuID(row.JobID) || row.Online == nil {
		return core.Listing{}, false
	}
	// A detail read outside the website can show an inactive channel
	// for a role that the public inventory still lists. This fallback
	// can only confirm active jobs. It cannot prove a withdrawal.
	if *row.Online != 1 || published == "" || len(strings.TrimSpace(row.Description)) < 30 {
		return core.Listing{}, false
	}
	j := row.listing("Cider", ciderLink(id))
	j.Published = published
	if end := row.Info.Expiry; end != nil && *end > 0 {
		j.Expires = publicEpoch(*end)
		if j.Expires == "" {
			return core.Listing{}, false
		}
	}
	return j, true
}

func (v *visit) cider(cursor Cursor) error {
	data, err := v.get(ciderBoard)
	if err != nil {
		return err
	}
	var tenant struct {
		Company struct {
			Name string `json:"tenant_name"`
		} `json:"tenant_info"`
		Site struct {
			Path string `json:"path"`
		} `json:"website_info"`
	}
	if json.Unmarshal(scriptID(data, "js-websiteInfo"), &tenant) != nil || tenant.Company.Name != "Cider" || tenant.Site.Path != "index" {
		return ErrFeed
	}
	hints, err := v.get(ciderDirectory)
	if err != nil {
		// An unavailable directory cannot invalidate proven jobs. Honor
		// its rate limit and revisit the same cursor after the cooldown.
		var b Batch
		b.Failed(err)
		if !b.RetryAfter.IsZero() {
			return err
		}
	}
	refs := ciderReferences(hints, registry.cider, cursor.Known)
	start, end := v.window(cursor.Offset, len(refs))
	v.batch.Page.Sample = true
	for _, id := range refs[start:end] {
		if !feishuID(id) {
			return ErrFeed
		}
		data, err := v.detail(ciderHost + "/api/v1/job/posts/" + id + "?portal_type=6&with_recommend=false")
		if err != nil {
			return err
		}
		j, ok := verifyCider(data, id)
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(id, j)
	}
	return nil
}
