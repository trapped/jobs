package find

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"slices"

	"github.com/trapped/jobs/internal/core"
)

// InHire serves its public career index and role descriptions on a single
// host. The tenant belongs in the documented X-Tenant header. The API also
// returns configuration for application forms, which we do not decode.
const inhireIndex = "https://api.inhire.app/job-posts/public/pages"

type inhirePost struct {
	Name        string   `json:"tenantName"`
	ID          string   `json:"jobId"`
	Title       string   `json:"displayName"`
	Status      string   `json:"status"`
	Pages       []string `json:"careerPageIds"`
	Description string   `json:"description"`
	Published   string   `json:"publishedAt"`
	Place       string   `json:"location"`
	Work        string   `json:"workplaceType"`
}

func (r inhirePost) published() bool {
	return postingUUID.MatchString(r.ID) && r.Title != "" && r.Status == "published" && slices.Contains(r.Pages, "default")
}

func (v *visit) inhirePage(path string) ([]byte, error) {
	if err := v.pace(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(v.ctx, http.MethodGet, inhireIndex+path, nil)
	if err != nil {
		return nil, ErrURL
	}
	req.Header.Set("X-Tenant", v.board.Slug)
	c := Client{Public: &v.client}
	return c.readIndex(req, 5<<20)
}

func (v *visit) inhire(offset int) error {
	data, err := v.inhirePage("")
	if err != nil {
		return err
	}
	var page struct {
		Name string       `json:"tenantName"`
		Jobs []inhirePost `json:"jobsPage"`
	}
	if json.Unmarshal(data, &page) != nil || page.Name == "" || page.Jobs == nil || len(page.Jobs) > 5000 {
		return ErrFeed
	}
	start, end := v.window(offset, len(page.Jobs))
	for _, r := range page.Jobs[start:end] {
		if !r.published() {
			v.batch.Page.Partial = true
			continue
		}
		body, e := v.inhirePage("/" + r.ID)
		if e != nil {
			var status *statusError
			if errors.As(e, &status) && (status.code == 404 || status.code == 410) {
				v.batch.Page.Partial = true
				continue
			}
			return e
		}
		var p inhirePost
		if json.Unmarshal(body, &p) != nil || !p.published() || p.Name != page.Name || p.ID != r.ID || p.Title != r.Title || datePart(p.Published) == "" {
			v.batch.Page.Partial = true
			continue
		}
		v.record(p.ID, core.Listing{URL: BoardURL(v.board) + "/" + p.ID, Company: p.Name, Title: p.Title, Published: datePart(p.Published), Location: p.Place, Work: status(p.Work), Description: text(p.Description)})
	}
	return nil
}
