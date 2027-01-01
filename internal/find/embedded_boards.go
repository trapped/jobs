package find

import (
	"encoding/json/v2"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
)

// Screenloop renders the public company directory and a separate model on
// each public posting. A preview uses the same component as a live job.
type screenCompany struct {
	ID   int64  `json:"organizationId"`
	Name string `json:"name"`
	Slug string `json:"subdomain"`
}

type screenIndex struct {
	Company screenCompany `json:"companyInfo"`
	Posts   []struct {
		ID    int64  `json:"id"`
		Title string `json:"name"`
	} `json:"jobPosts"`
}

func (v *visit) screenloop(offset int) error {
	base := BoardURL(v.board)
	data, err := v.get(base)
	if err != nil {
		return err
	}
	var index screenIndex
	if json.Unmarshal(directoryAttr(data, "data-react-props"), &index) != nil || index.Company.ID <= 0 || index.Company.Name == "" || index.Company.Slug != v.board.Slug || index.Posts == nil || len(index.Posts) > 5000 {
		return ErrFeed
	}
	start, end := v.window(offset, len(index.Posts))
	for _, post := range index.Posts[start:end] {
		if post.ID <= 0 || post.Title == "" {
			v.batch.Page.Partial = true
			continue
		}
		id := strconv.FormatInt(post.ID, 10)
		link := base + "job_posts/" + id
		data, err := v.detail(link)
		if err != nil {
			return err
		}
		var detail struct {
			Company screenCompany `json:"companyInfo"`
			Preview *bool         `json:"previewMode"`
			Post    struct {
				ID     int64  `json:"jobPostId"`
				Title  string `json:"name"`
				Status string `json:"status"`
				Place  string `json:"location"`
				Mode   string `json:"locationType"`
			} `json:"previewJobPost"`
		}
		if json.Unmarshal(directoryAttr(data, "data-react-props"), &detail) != nil || detail.Preview == nil || *detail.Preview ||
			detail.Post.Status != "published" || detail.Company != index.Company || detail.Post.ID != post.ID || detail.Post.Title != post.Title {
			v.batch.Page.Partial = true
			continue
		}
		j, ok := officialPosting(data, link, false)
		if !ok || core.Fold(j.Company) != core.Fold(index.Company.Name) || core.Fold(j.Title) != core.Fold(post.Title) {
			v.batch.Page.Partial = true
			continue
		}
		if detail.Post.Place != "" {
			j.Location = detail.Post.Place
		}
		if j.Work == "unknown" {
			j.Work = status(detail.Post.Mode)
		}
		v.record(id, j)
	}
	return nil
}

type joinCompany struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Domain     string `json:"domain"`
	Public     bool   `json:"isPublic"`
	Review     bool   `json:"inReview"`
	Preference struct {
		General bool `json:"isSpontaneousApplicationEnabled"`
	} `json:"preference"`
}

type joinJob struct {
	ID    int64  `json:"id"`
	Path  string `json:"idParam"`
	Title string `json:"title"`
}

type joinPage struct {
	Data struct {
		Company joinCompany `json:"company"`
		Jobs    struct {
			Items      []joinJob `json:"items"`
			Pagination struct {
				Page  int  `json:"page"`
				Size  int  `json:"pageSize"`
				Total *int `json:"total"`
			} `json:"pagination"`
		} `json:"jobs"`
		Job struct {
			joinJob
			Last      int64       `json:"lastId"`
			Status    string      `json:"status"`
			Company   joinCompany `json:"company"`
			CompanyID int64       `json:"companyId"`
			Closed    *string     `json:"closedAt"`
		} `json:"job"`
	} `json:"pageData"`
}

var joinPath = regexp.MustCompile(`^[1-9][0-9]{0,17}-[a-zA-Z0-9_-]{1,290}$`)

// JOIN's URL prefix changes on republication. Follow a replacement only
// within this exact company, then require the original, stable job ID.
func (v *visit) joinPosting(base string, company joinCompany, row joinJob) (core.Listing, bool, error) {
	link := base + "/" + row.Path
	redirect := v.client.CheckRedirect
	defer func() { v.client.CheckRedirect = redirect }()
	v.client.CheckRedirect = func(r *http.Request, prior []*http.Request) error {
		path, ok := strings.CutPrefix(r.URL.String(), base+"/")
		if len(prior) > 2 || !ok || !joinPath.MatchString(path) {
			return http.ErrUseLastResponse
		}
		link = r.URL.String()
		return nil
	}
	data, err := v.detail(link)
	if err != nil {
		return core.Listing{}, false, err
	}
	var detail joinPage
	if json.Unmarshal(scriptID(data, "island-page-data"), &detail) != nil {
		return core.Listing{}, false, nil
	}
	d := detail.Data.Job
	if d.ID != row.ID || d.Title != row.Title || d.Status != "ONLINE" || d.Closed != nil ||
		d.CompanyID != company.ID || d.Company.ID != company.ID || d.Company.Domain != company.Domain || d.Company.Name != company.Name ||
		!d.Company.Public || d.Company.Review || base+"/"+d.Path != link {
		return core.Listing{}, false, nil
	}
	latest := d.Last
	if latest == 0 {
		latest = d.ID
	}
	j, ok := officialPosting(data, link, false)
	ok = ok && strings.HasPrefix(d.Path, strconv.FormatInt(latest, 10)+"-") && core.Fold(j.Title) == core.Fold(row.Title) && core.Fold(j.Company) == core.Fold(company.Name)
	return j, ok, nil
}

func (v *visit) joinBoard(offset int) error {
	base := BoardURL(v.board)
	page := offset + 1
	link := base
	if page > 1 {
		link += "?page=" + strconv.Itoa(page)
	}
	data, err := v.get(link)
	if err != nil {
		return err
	}
	var index joinPage
	if json.Unmarshal(scriptID(data, "island-page-data"), &index) != nil {
		return ErrFeed
	}
	c, rows, p := index.Data.Company, index.Data.Jobs.Items, index.Data.Jobs.Pagination
	if !c.Public || c.Review || c.Domain != v.board.Slug || c.ID <= 0 || c.Name == "" || rows == nil || p.Total == nil || *p.Total < 0 || *p.Total > 5000 ||
		p.Size < 1 || p.Size > 20 || p.Page != page || index.Data.Job.ID != 0 {
		return ErrFeed
	}
	total := *p.Total
	// A spontaneous application card occupies one place in the count.
	// It is never a job, even when it is the only item on the last page.
	if c.Preference.General && total > 0 {
		total--
	}
	v.batch.Page.Total = total
	if offset > 0 && offset*p.Size >= total {
		v.batch.Page.Partial = true
		return nil
	}
	if want := min(p.Size, total-offset*p.Size); want != len(rows) {
		v.batch.Page.Partial = true
	}
	if page*p.Size < total {
		v.batch.NextOffset = page
	}
	for _, row := range rows {
		if row.ID <= 0 || row.Title == "" || !joinPath.MatchString(row.Path) {
			v.batch.Page.Partial = true
			continue
		}
		j, ok, err := v.joinPosting(base, c, row)
		if err != nil {
			return err
		}
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		v.record(strconv.FormatInt(row.ID, 10), j)
	}
	return nil
}
