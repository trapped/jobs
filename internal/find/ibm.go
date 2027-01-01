package find

import (
	"encoding/json/v2"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
)

// IBM's own careers index returns 30 published vacancy cards at a time.
// It is separate from IBM's site-wide search. The public jobId on the
// Avature role is stable, while the search engine's document key is not.
const (
	ibmSearch   = "https://www-api.ibm.com/search/api/v2"
	ibmRole     = "https://careers.ibm.com/careers/JobDetail?jobId="
	ibmPublic   = "https://careers.ibm.com/en_US/careers/JobDetail?jobId="
	ibmPageSize = 30
)

var ibmNumber = regexp.MustCompile(`^[1-9][0-9]{3,11}$`)

func ibmID(u *url.URL) string {
	if u.Host != "careers.ibm.com" || u.RawPath != "" || (u.Path != "/en_US/careers/JobDetail" && u.Path != "/careers/JobDetail") {
		return ""
	}
	ids := u.Query()["jobId"]
	if len(ids) != 1 || !ibmNumber.MatchString(ids[0]) {
		return ""
	}
	return ids[0]
}

type ibmRoleCard struct {
	URL         string  `json:"url"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Access      *string `json:"entitled"`
	Area        string  `json:"field_keyword_08"`
	Mode        string  `json:"field_keyword_17"`
	Career      string  `json:"field_keyword_18"`
	Place       string  `json:"field_keyword_19"`
}
type ibmInventory struct {
	Timeout *bool `json:"timed_out"`
	Shards  struct {
		Failed     *int `json:"failed"`
		Successful int  `json:"successful"`
		Total      int  `json:"total"`
	} `json:"_shards"`
	Results struct {
		Count struct {
			Total    int    `json:"value"`
			Relation string `json:"relation"`
		} `json:"total"`
		Rows []struct {
			Role ibmRoleCard `json:"_source"`
		} `json:"hits"`
	} `json:"hits"`
}

func (r ibmRoleCard) listing() (string, core.Listing) {
	id, ok := strings.CutPrefix(r.URL, ibmRole)
	description := text(r.Description)
	if !ok || !ibmNumber.MatchString(id) || r.Access == nil || *r.Access != "" || len(description) < 30 || r.Title == "" || r.Place == "" {
		return "", core.Listing{}
	}
	var parts []string
	for _, s := range []string{r.Area, r.Career} {
		if t := text(s); t != "" {
			parts = append(parts, t)
		}
	}
	if len(parts) > 0 {
		description = strings.Join(parts, " · ") + "\n\n" + description
	}
	return id, core.Listing{URL: ibmPublic + id, Company: "IBM", Title: r.Title, Location: r.Place, Contract: contract(r.Career), Work: status(r.Mode), Description: description}
}

func (v *visit) ibm(offset int) error {
	if offset < 0 || offset%ibmPageSize != 0 || offset >= 10000 {
		return ErrFeed
	}
	v.rowCursor = true
	client := Client{Public: &v.client}
	p := v.batch.Page
	p.RowOffset = offset
	seen := map[string]bool{}
	for i := range 6 {
		if err := v.pace(); err != nil {
			return err
		}
		// Use the board's Newest To Oldest option. Ranking by page
		// views reshuffles identical cards between offset requests.
		// Only the fixed career scope and numeric offset leave Jobs.
		body := fmt.Sprintf(`{"appId":"careers","scopes":["careers2"],"query":{"bool":{"must":[]}},"from":%d,"size":%d,"sort":[{"dcdate":"desc"},{"_score":"desc"}],"lang":"zz","localeSelector":{},"sm":{"query":"","lang":"zz"},"_source":["_id","title","url","description","language","entitled","field_keyword_17","field_keyword_08","field_keyword_18","field_keyword_19"]}`, offset, ibmPageSize)
		data, e := client.index(v.ctx, ibmSearch, []byte(body))
		if e != nil {
			return e
		}
		var page ibmInventory
		if json.Unmarshal(data, &page) != nil || page.Timeout == nil || *page.Timeout || page.Shards.Failed == nil || *page.Shards.Failed != 0 || page.Shards.Total <= 0 || page.Shards.Successful != page.Shards.Total {
			return ErrFeed
		}
		total, rows := page.Results.Count.Total, page.Results.Rows
		if page.Results.Count.Relation != "eq" || total <= 0 || total > 10000 || rows == nil || len(rows) > ibmPageSize || len(rows) == 0 && offset < total {
			return ErrFeed
		}
		if i == 0 {
			p.Total = total
		}
		if total != p.Total || offset+len(rows) > total {
			p.Partial = true
		}
		for _, row := range rows {
			id, j := row.Role.listing()
			if id == "" || seen[id] {
				p.Partial = true
				continue
			}
			seen[id] = true
			v.record(id, j)
		}
		offset += len(rows)
		if offset >= total {
			return nil
		}
		if len(rows) != ibmPageSize {
			return ErrFeed
		}
	}
	v.batch.NextOffset = offset
	return nil
}
