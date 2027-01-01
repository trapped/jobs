package find

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

type greenhouseJob struct {
	ID          int64          `json:"id"`
	Title       string         `json:"title"`
	URL         string         `json:"absolute_url"`
	Content     string         `json:"content"`
	Ranges      jsontext.Value `json:"pay_input_ranges"`
	Company     string         `json:"company_name"`
	Metadata    jsontext.Value `json:"metadata"`
	Published   string         `json:"first_published"`
	Departments []struct {
		Name string `json:"name"`
	} `json:"departments"`
	Location struct {
		Name string `json:"name"`
	} `json:"location"`
}

func (c *Client) greenhouse(ctx context.Context, b core.Board) (Batch, error) {
	client := *c.Public
	client.Timeout = 60 * time.Second
	url := "https://boards-api.greenhouse.io/v1/boards/" + b.Slug + "/jobs?content=true&pay_transparency=true"
	resp, err := openFeed(ctx, &client, url, "application/json")
	if err != nil {
		return Batch{}, err
	}
	defer resp.Body.Close()
	return streamGreenhouse(resp.Body, b)
}

func streamGreenhouse(body io.Reader, b core.Board) (Batch, error) {
	jobs := collect(b)
	counts, err := streamRecords(body, "jobs", 7500, func(j greenhouseJob) int {
		if j.ID <= 0 {
			jobs.batch.Complete = false
			return 0
		}
		desc := text(j.Content)
		id := strconv.FormatInt(j.ID, 10)
		jobs.add(id, core.Listing{Title: j.Title, Company: j.employer(b.Slug), URL: j.link(b.Slug, id),
			Location: j.Location.Name, Work: workFromLocation(j.Location.Name), Pay: greenhousePay(j.Ranges),
			Description: desc, Published: j.Published})
		return len(desc) + len(j.Title) + len(j.URL) + len(j.Company) + len(j.Location.Name)
	})
	if err != nil {
		return Batch{}, err
	}
	if counts.expected == nil || *counts.expected != counts.records {
		jobs.batch.Complete = false
	}
	if !jobs.batch.Complete {
		jobs.batch.Warning = "Incomplete board. Previous listings retained."
	}
	return jobs.batch, nil
}

var greenDepartment = regexp.MustCompile(`^[a-zA-Z0-9 &-]{1,60}$`)

// Some published boards still advertise an HTTP embed. Never request it.
// Only upgrade when the job number in the embed matches the provider’s
// board response. The normal HTTPS, hostname and query checks still apply.
func (j *greenhouseJob) link(tenant, id string) string {
	if !strings.HasPrefix(j.URL, "http://") && !strings.HasPrefix(j.URL, "https://boards.greenhouse.io/embed/job_app?") {
		return j.URL
	}
	u, err := url.Parse(j.URL)
	if err != nil || u.User != nil || u.Port() != "" || u.RawFragment != "" || u.Fragment != "" || u.Opaque != "" || u.RawPath != "" || strings.ContainsAny(u.Path, "\\\r\n\t") || strings.Contains(u.Path, "..") {
		return ""
	}
	if u.Scheme == "https" {
		// Here 'token' is the same public numeric posting ID. Drop the entire
		// query and construct the public job page, never a link to a form.
		q, e := url.ParseQuery(u.RawQuery)
		if e != nil || u.Host != "boards.greenhouse.io" || u.Path != "/embed/job_app" || !slug.MatchString(tenant) || len(q) != 3 || len(q["for"]) != 1 || len(q["token"]) != 1 || len(q["gh_jid"]) != 1 || q.Get("for") != tenant || q.Get("token") != id || q.Get("gh_jid") != id {
			return ""
		}
		return "https://job-boards.greenhouse.io/" + tenant + "/jobs/" + id
	}
	if u.RawQuery != "gh_jid="+id {
		return ""
	}
	if tenant == "nordeus" && u.Host == "www.nordeus.com" && u.Path == "/careers" {
		if len(j.Departments) != 1 || !greenDepartment.MatchString(j.Departments[0].Name) {
			return ""
		}
		dept := strings.ReplaceAll(strings.ToLower(j.Departments[0].Name), " ", "_")
		return "https://nordeus.com/open-positions/" + dept + "/" + id
	}
	u.Scheme = "https"
	if u.Path == "" {
		u.Path = "/" // Retain the job query on a root-level embed.
	}
	return u.String()
}

// SpaceX publishes several programs on a single board. Exact program
// metadata distinguishes SpaceXSI. Its X team also marks roles in titles.
// Do not infer a subsidiary from generic departments or marketing text.
var xTeamTitle = regexp.MustCompile(`(?: \(X\)|, X(?: Chat| Core Product| Developer Platform| Engineering| Money)?)$`)

func (j *greenhouseJob) employer(slug string) string {
	if !strings.EqualFold(slug, "spacex") || j.Company != "SpaceX" {
		return j.Company
	}
	var fields []struct {
		ID    int64          `json:"id"`
		Name  string         `json:"name"`
		Type  string         `json:"value_type"`
		Value jsontext.Value `json:"value"`
	}
	if json.Unmarshal(j.Metadata, &fields) != nil {
		return j.Company
	}
	found := false
	for _, f := range fields {
		if f.Name != "Program" {
			continue
		}
		var programs []string
		if found || f.ID != 28070425002 || f.Type != "multi_select" || json.Unmarshal(f.Value, &programs) != nil || len(programs) != 1 || programs[0] != "SpaceXSI" {
			return j.Company
		}
		found = true
	}
	if !found {
		return j.Company
	}
	if xTeamTitle.MatchString(strings.TrimSpace(j.Title)) {
		return "X (SpaceXSI)"
	}
	return "SpaceXSI"
}
