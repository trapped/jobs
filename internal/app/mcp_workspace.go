package app

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
)

func (s *agents) workspaceTools() {
	tool(s, "status", "Inspect Jobs capabilities, web address, build, UTC date and seven-day AI usage. Searches and catalog settings are shared. Applications and documents are profile-specific. Jobs never sends applications.", read, s.status)
	tool(s, "list_profiles", "List active candidates with IDs, revisions and headlines. Identify the right person before using a profile ID.", read, s.listProfiles)
	tool(s, "get_profile", "Read one candidate's private contact information, skills, saved facts, preferences, counts and paged PDF metadata. Use only for that person.", read, s.getProfile)
	tool(s, "save_profile", "Create with empty id and rev 0, or replace the full candidate from get_profile using its id and rev. Use empty strings for absent fields, comma-separated skills and one verified fact per line. Changes invalidate prior reviews.", write|replace, s.saveProfile)
	tool(s, "list_searches", "List pinned searches and recent manual searches across all profiles, with the latest run IDs, schedules and outcomes.", read, s.listSearches)
	tool(s, "get_search", "Read all criteria, revision, pin and latest run ID for a shared search. Copy the full criteria to edit with run_search.", read, s.getSearch)
	tool(s, "run_search", "Run a shared search. Create with empty id and rev 0 or replace the full criteria from get_search at its current rev. Use a fresh request UUID, replay exactly on retry. For unrestricted fields use empty strings, work and contract any, salary 0, currency EUR, boards [], cadence manual, assist false. Pin scheduled searches. Boards refresh first. onlyBoards restricts results. Exact queries disable AI. Poll search_status, then list_jobs with the search ID.", write|replace|external|repeatable, s.runSearch)
	tool(s, "refresh_search", "Refresh an existing search unchanged, including any selected board checks and requested AI comparison. Use the current id and rev and a fresh request UUID. Poll search_status with the returned run.", write|external|repeatable, s.refreshSearch)
	tool(s, "search_status", "Check a run's status, progress, match count and board issues. Current runs include paged board reports with any retry arguments. Use attentionOnly for search warnings. A superseded run has no board page.", read, s.searchStatus)
	tool(s, "pin_search", "Keep a recent manual search in the sidebar without rerunning it.", write|repeatable, s.Pin)
	tool(s, "archive", "Archive the specified profile or search at the current revision. This hides it for everyone and stops future runs of an archived search. History is retained.", write|replace, s.Archive)
	tool(s, "list_jobs", `Browse cached postings without starting a run. Defaults to discover. Filter with term, e.g. title:"data analyst" AND (location:Spain OR location:France), =sql, analy*, company:Studio or -intern. Use place:Switzerland for Swiss country names and offices. Use search for ranked results, profile for personal matches and tracked views. Source is provider:slug, portfolio:<fund>, division:<id>, eures or manual. dueOnly means active follow-ups through today UTC. Follow nextOffset. Use get_job for full text and pay evidence.`, read, s.listJobs)
}

type agentStatus struct {
	Build               string   `json:"build"`
	URL                 string   `json:"url"`
	Today               string   `json:"today"`
	Features            Features `json:"features"`
	AutomaticSubmission bool     `json:"automaticSubmission"`
	Usage               []Stats  `json:"usage"`
}

func (s *agents) status(ctx context.Context, _ struct{}) (agentStatus, error) {
	stats, err := usage(ctx, db.New(s.Pool))
	return agentStatus{Build: s.Build, URL: s.base, Today: time.Now().UTC().Format(time.DateOnly), Features: s.features(), Usage: stats}, err
}

func (s *agents) listProfiles(ctx context.Context, p PageRequest) (agentPage[ProfileSummary], error) {
	items, err := profiles(ctx, db.New(s.Pool))
	return pageList(items, p), err
}

type profileQuery struct {
	PageRequest
	Profile string `json:"profile" format:"uuid"`
}
type profileInfo struct {
	ProfileInput
	Counts    Counts          `json:"counts"`
	Documents agentPage[File] `json:"documents"`
}

func (s *agents) getProfile(ctx context.Context, in profileQuery) (out profileInfo, err error) {
	err = s.snapshot(ctx, func(q *db.Queries) error {
		p, e := q.Profile(ctx, in.Profile)
		if e != nil {
			return e
		}
		out.ProfileInput = ProfileInput{ID: p.ID, Rev: p.Rev, Candidate: p.Candidate}
		stats, e := q.Counts(ctx, db.CountsParams{Profile: p.ID, ProfileRev: p.Rev, Today: time.Now().UTC().Format(time.DateOnly)})
		if e != nil {
			return e
		}
		out.Counts = Counts(stats)
		files, e := q.Documents(ctx, p.ID)
		if e != nil {
			return e
		}
		var documents []File
		for _, d := range files {
			documents = append(documents, File{d.ID, d.Name, d.Digest})
		}
		out.Documents = pageList(documents, in.PageRequest)
		return nil
	})
	return out, err
}

func validEdit(id string, rev int32) bool {
	return id == "" && rev == 0 || len(id) == 36 && uuid.Validate(id) == nil && rev > 0
}

func (s *agents) saveProfile(ctx context.Context, in ProfileInput) (Receipt, error) {
	if !validEdit(in.ID, in.Rev) {
		return Receipt{}, invalid("Create with an empty id and rev 0, or supply an existing profile id and its revision.")
	}
	return s.Profile(ctx, in)
}

type briefSearch struct {
	ID       string `json:"id"`
	Rev      int32  `json:"rev"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Location string `json:"location"`
	Cadence  string `json:"cadence"`
	Pinned   bool   `json:"pinned"`
	Boards   int    `json:"boards"`
	Run      string `json:"run"`
	Status   string `json:"status"`
	Found    int32  `json:"found"`
	Report   string `json:"report,omitempty"`
	Started  string `json:"started"`
	Due      string `json:"due,omitempty"`
	URL      string `json:"url"`
}

func (s *agents) listSearches(ctx context.Context, p PageRequest) (agentPage[briefSearch], error) {
	rows, err := db.New(s.Pool).Searches(ctx, "")
	var items []briefSearch
	for _, r := range rows {
		x, f := r.Search, r.Search.Criteria
		items = append(items, briefSearch{ID: x.ID, Rev: x.Rev, Name: f.Name, Role: f.Role, Location: f.Location, Cadence: f.Cadence, Pinned: x.Pinned, Boards: len(f.Boards), Run: x.ActiveRun, Status: r.Status, Found: r.Found, Report: r.Report, Started: instant(r.Started), Due: instant(x.Due), URL: s.base + "/#search=" + url.QueryEscape(x.ID)})
	}
	return pageList(items, p), err
}

type searchKey struct {
	ID string `json:"id" format:"uuid"`
}
type searchInfo struct {
	ID       string      `json:"id"`
	Rev      int32       `json:"rev"`
	Pinned   bool        `json:"pinned"`
	Run      string      `json:"run"`
	Criteria core.Filter `json:"criteria"`
}

func (s *agents) getSearch(ctx context.Context, in searchKey) (searchInfo, error) {
	x, err := db.New(s.Pool).Search(ctx, in.ID)
	return searchInfo{x.ID, x.Rev, x.Pinned, x.ActiveRun, x.Criteria}, err
}

func (s *agents) runSearch(ctx context.Context, in SearchInput) (Receipt, error) {
	if !validEdit(in.ID, in.Rev) {
		return Receipt{}, invalid("Create with an empty id and rev 0, or supply an existing search id and its revision.")
	}
	return s.Search(ctx, in)
}

type refreshInput struct {
	Pin
	Request string `json:"request" format:"uuid" minLength:"36" maxLength:"36"`
}

func (s *agents) refreshSearch(ctx context.Context, in refreshInput) (Receipt, error) {
	x, err := db.New(s.Pool).Search(ctx, in.ID)
	if err != nil {
		return Receipt{}, err
	}
	if x.Rev != in.Rev {
		return Receipt{}, conflict
	}
	return s.Search(ctx, SearchInput{ID: x.ID, Rev: x.Rev, Request: in.Request, Pinned: x.Pinned, Criteria: x.Criteria})
}

type runQuery struct {
	PageRequest
	WatchSearch
	AttentionOnly bool `json:"attentionOnly,omitempty"`
}
type runInfo struct {
	Receipt
	Status    string                 `json:"status" enum:"queued,running,done,partial,failed,cancelled"`
	Found     int32                  `json:"found"`
	Report    string                 `json:"report,omitempty"`
	Started   string                 `json:"started"`
	Finished  string                 `json:"finished,omitempty"`
	Current   bool                   `json:"current"`
	Progress  *SearchProgress        `json:"progress,omitempty" nullable:"false"`
	Attention int                    `json:"attention"`
	Boards    agentPage[BoardReport] `json:"boards"`
}

func (s *agents) searchStatus(ctx context.Context, in runQuery) (out runInfo, err error) {
	err = s.snapshot(ctx, func(q *db.Queries) error {
		r, e := q.Run(ctx, in.Run)
		if e != nil {
			return e
		}
		out.Receipt = Receipt{ID: r.SearchID, Rev: r.SearchRev, Run: r.ID}
		out.Status, out.Found, out.Report = r.Status, r.Found, r.Report
		out.Started, out.Finished = instant(r.Started), instant(r.Finished)
		x, e := q.Search(ctx, r.SearchID)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil
		}
		if e != nil || x.ActiveRun != r.ID {
			return e
		}
		out.Current = true
		boards, e := s.boardReports(ctx, q, x)
		if e != nil {
			return e
		}
		out.Progress = s.evaluations.snapshot(r.ID, r.Status, r.Started.Time, boards)
		var rows []BoardReport
		for _, b := range boards {
			if b.Current && (!b.Complete || b.Report != "") {
				out.Attention++
			} else if in.AttentionOnly {
				continue
			}
			rows = append(rows, b)
		}
		out.Boards = pageList(rows, in.PageRequest)
		return nil
	})
	return out, err
}

type jobsQuery struct {
	PageRequest
	Profile string `json:"profile,omitempty" format:"uuid"`
	Search  string `json:"search,omitempty" format:"uuid"`
	View    string `json:"view,omitempty" enum:"discover,shortlist,pipeline,review,dismissed"`
	Term    string `json:"term,omitempty" maxLength:"1200"`
	Source  string `json:"source,omitempty" maxLength:"145"`
	Bucket  string `json:"bucket,omitempty" enum:"all,match,check,flagged"`
	NewOnly bool   `json:"newOnly,omitempty"`
	DueOnly bool   `json:"dueOnly,omitempty"`
}

func (s *agents) listJobs(ctx context.Context, in jobsQuery) (agentPage[Card], error) {
	var out Workspace
	if in.View == "" {
		in.View = "discover"
	}
	if in.Bucket == "" {
		in.Bucket = "all"
	}
	if in.View != "discover" && in.Profile == "" {
		return agentPage[Card]{}, invalid("Choose a profile for tracked applications.")
	}
	if in.DueOnly && in.View != "pipeline" {
		return agentPage[Card]{}, invalid("Use dueOnly with the pipeline view.")
	}
	if (in.NewOnly || in.Bucket != "all") && in.Search == "" {
		return agentPage[Card]{}, invalid("Use newOnly or a match bucket with a search id.")
	}
	selection := Selection{Profile: in.Profile, Search: in.Search, View: in.View, Term: in.Term, Source: strings.TrimSpace(in.Source), Bucket: in.Bucket, NewOnly: in.NewOnly, DueOnly: in.DueOnly, Offset: in.Offset}
	err := s.snapshot(ctx, func(q *db.Queries) error {
		var p db.Profile
		var search db.Search
		var e error
		if in.Profile != "" {
			p, e = q.Profile(ctx, in.Profile)
			if e != nil {
				return e
			}
		}
		if in.Search != "" {
			search, e = q.Search(ctx, in.Search)
			if e != nil {
				return e
			}
		}
		if e = s.selectJobs(ctx, q, selection, p, search, time.Now().UTC().Format(time.DateOnly), &out); e != nil {
			return e
		}
		if out.FilterError != "" {
			return invalid(out.FilterError)
		}
		return nil
	})
	return pageRows(out.Jobs, out.Total, in.PageRequest), err
}
