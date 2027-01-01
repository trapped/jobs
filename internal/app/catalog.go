package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

type CatalogQuery struct {
	Provider string `json:"provider" maxLength:"36"`
	State    string `json:"state" enum:"all,active,discovered,platsbanken,pending,failing"`
	Term     string `json:"term" maxLength:"180"`
	Offset   int32  `json:"offset" minimum:"0" maximum:"1000000"`
}
type ProviderStats struct {
	Provider   string `json:"provider"`
	Total      int32  `json:"total"`
	Verified   int32  `json:"verified"`
	Discovered int32  `json:"discovered"`
	Pending    int32  `json:"pending"`
	Failing    int32  `json:"failing"`
}
type CatalogBoard struct {
	CheckStatus
	Board       core.Board `json:"board"`
	Name        string     `json:"name"`
	URL         string     `json:"url"`
	Origin      string     `json:"origin" enum:"directory,discovery,selected"`
	Discovered  string     `json:"discovered"`
	Platsbanken string     `json:"platsbanken"`
	Verified    string     `json:"verified"`
	Checked     string     `json:"checked"`
	Due         string     `json:"due"`
	Observed    int32      `json:"observed"`
	Cached      int32      `json:"cached"`
	Added       int32      `json:"added"`
	Complete    bool       `json:"complete"`
	Continuing  bool       `json:"continuing"`
	Report      string     `json:"report"`
}
type Catalog struct {
	DiscoveryEnabled   bool            `json:"discoveryEnabled"`
	PlatsbankenEnabled bool            `json:"platsbankenEnabled"`
	Enabled            bool            `json:"enabled"`
	Providers          []ProviderStats `json:"providers"`
	Boards             []CatalogBoard  `json:"boards"`
	Total              int64           `json:"total"`
	LastDiscovery      string          `json:"lastDiscovery"`
	LastHits           int32           `json:"lastHits"`
	LastAdded          int32           `json:"lastAdded"`
	LastReport         string          `json:"lastReport"`
	PlatsbankenChecked string          `json:"platsbankenChecked"`
	PlatsbankenFailed  bool            `json:"platsbankenFailed"`
}

func instant(t pgtype.Timestamptz) string {
	if !t.Valid || t.InfinityModifier != pgtype.Finite {
		return ""
	}
	return t.Time.UTC().Format(time.RFC3339)
}
func (a *App) Catalog(ctx context.Context, in CatalogQuery) (out Catalog, err error) {
	q := db.New(a.Pool)
	out, err = a.providerStats(ctx, q)
	if err != nil {
		return out, err
	}
	out.Boards, out.Total, err = a.browseBoards(ctx, q, in)
	return out, err
}

func (a *App) providerStats(ctx context.Context, q *db.Queries) (out Catalog, err error) {
	out.Enabled = a.Crawl
	out.DiscoveryEnabled = a.Crawl && a.Find != nil && a.Find.Searx != ""
	out.PlatsbankenEnabled = a.Crawl && a.policy.Platsbanken
	control, err := q.CatalogControl(ctx)
	if err != nil {
		return out, err
	}
	out.LastDiscovery = instant(control.LastDiscovery)
	out.PlatsbankenChecked, out.PlatsbankenFailed = instant(control.PlatsbankenChecked), control.PlatsbankenFailed
	out.LastHits, out.LastAdded, out.LastReport = control.LastHits, control.LastAdded, control.LastReport
	stats, err := q.TrackedProviders(ctx)
	if err != nil {
		return out, err
	}
	for _, p := range stats {
		out.Providers = append(out.Providers, ProviderStats(p))
	}
	return out, nil
}

func (a *App) browseBoards(ctx context.Context, q *db.Queries, in CatalogQuery) (boards []CatalogBoard, total int64, err error) {
	rows, err := q.BrowseBoards(ctx, db.BrowseBoardsParams{Provider: in.Provider, State: in.State, Term: strings.TrimSpace(in.Term), SkipRows: in.Offset})
	if err != nil {
		return nil, 0, err
	}
	for _, r := range rows {
		b := core.Board{Provider: r.Provider, Slug: r.Slug, Name: r.Name}
		report, due := boardNotice(r.Report, r.Due, r.RetryAfter)
		total = r.Total
		boards = append(boards, CatalogBoard{
			CheckStatus: a.checkStatus(r.Source, r.Checked, r.Failures > 0, CheckStatus{
				RetryQueued: r.RetryRequested, Reading: r.Reading, RetryAfter: instant(r.RetryAfter),
				Inspected: r.Inspected, Inventory: r.Inventory,
			}),
			Board: b, Name: find.BoardName(b), URL: find.BoardURL(b), Origin: r.Origin,
			Discovered: instant(r.Discovered), Platsbanken: instant(r.Platsbanken), Verified: instant(r.Verified),
			Checked: instant(r.Checked), Due: due, Report: report, Observed: r.Observed, Cached: r.Cached,
			Added: r.Added, Complete: r.Complete, Continuing: r.NextOffset > 0 && r.Failures == 0 && !r.RetryAfter.Valid,
		})
	}
	return boards, total, nil
}

// Preserve exact and alias matches in the configured directory while making
// newly verified tenants available for watchlists without a code release.
func (a *App) Suggest(ctx context.Context, in find.DirectoryQuery) (find.Directory, error) {
	out, err := find.Suggest(ctx, in)
	term := strings.TrimSpace(in.Term)
	if err != nil || len(term) < 2 || strings.Contains(term, "://") {
		return out, err
	}
	rows, err := db.New(a.Pool).BoardNames(ctx, term)
	if err != nil {
		return out, err
	}
	seen := map[string]bool{}
	for _, e := range out.Employers {
		seen[e.Board.Provider+":"+e.Board.Slug] = true
	}
	for _, row := range rows {
		b := core.Board{Provider: row.Provider, Slug: row.Slug, Name: row.Name}
		if b.Provider != "yc" && !seen[b.Provider+":"+b.Slug] {
			out.Employers = append(out.Employers, find.Employer{Board: b, Name: find.BoardName(b)})
		}
	}
	return out, nil
}

// A retry refers to the latest failed observation of an existing source.
// No user-supplied address or provider parameters ever reach a reader.
type BoardRetry struct {
	Source  string `json:"source" minLength:"3" maxLength:"145"`
	Checked string `json:"checked" minLength:"20" maxLength:"35"`
}

type QueuedCheck struct {
	Due string `json:"due"`
}

// CheckStatus always describes the current worker and shared provider
// window, including when a search receipt was written by an earlier run.
type CheckStatus struct {
	FirstCheck  *FirstCheck `json:"firstCheck,omitempty" nullable:"false"`
	Retry       *BoardRetry `json:"retry,omitempty" nullable:"false"`
	RetryQueued bool        `json:"retryQueued,omitempty"`
	Reading     bool        `json:"reading,omitempty"`
	Inspected   int32       `json:"inspected,omitempty" minimum:"0"`
	Inventory   int32       `json:"inventory,omitempty" minimum:"0"`
	RetryAfter  string      `json:"retryAfter,omitempty"`
}

func (a *App) checkStatus(source string, checked pgtype.Timestamptz, failed bool, now CheckStatus) CheckStatus {
	if !a.Crawl || strings.HasPrefix(source, "yc:") || now.RetryQueued || now.Reading || now.RetryAfter != "" {
		return now
	}
	if !checked.Valid && !failed {
		now.FirstCheck = &FirstCheck{Source: source}
	} else if failed && checked.Valid && checked.InfinityModifier == pgtype.Finite {
		now.Retry = &BoardRetry{Source: source, Checked: checked.Time.UTC().Format(time.RFC3339Nano)}
	}
	return now
}

// A later HTTP limit on a different board can extend the pause. The client
// formats the current deadline separately from the original reason.
func boardNotice(report string, due, pause pgtype.Timestamptz) (string, string) {
	report, _, _ = strings.Cut(report, pausePrefix)
	if pause.Valid {
		if report == "" {
			report = "Provider temporarily paused."
		}
		if pause.Time.After(due.Time) {
			due = pause
		}
	}
	return report, instant(due)
}

func (a *App) RetryBoard(ctx context.Context, in BoardRetry) (QueuedCheck, error) {
	if !a.Crawl || strings.HasPrefix(in.Source, "yc:") {
		return QueuedCheck{}, &Problem{409, "Automatic checks are off for this board."}
	}
	checked, err := time.Parse(time.RFC3339Nano, in.Checked)
	if err != nil || checked.UTC().Format(time.RFC3339Nano) != in.Checked || checked.Nanosecond()%1000 != 0 {
		return QueuedCheck{}, invalid("Reload board status for a current check time.")
	}
	due, err := db.New(a.Pool).RequestBoardRetry(ctx, db.RequestBoardRetryParams{Source: in.Source, CheckedAt: timestamp(checked)})
	if errors.Is(err, pgx.ErrNoRows) {
		return QueuedCheck{}, &Problem{409, "This board has changed or is paused. Reload status to see its next check."}
	}
	return QueuedCheck{Due: instant(due)}, err
}

// FirstCheck changes only the order of a scheduled first visit. The
// request can name an existing source, never a URL or new tenant.
type FirstCheck struct {
	Source string `json:"source" minLength:"3" maxLength:"145"`
}

func (a *App) PrioritizeBoard(ctx context.Context, in FirstCheck) (QueuedCheck, error) {
	if !a.Crawl || strings.HasPrefix(in.Source, "yc:") {
		return QueuedCheck{}, &Problem{409, "Automatic checks are off for this board."}
	}
	due, err := db.New(a.Pool).PrioritizeFirstCheck(ctx, in.Source)
	if errors.Is(err, pgx.ErrNoRows) {
		return QueuedCheck{}, &Problem{409, "This board is no longer waiting for a first check or is paused. Refresh to see its current status."}
	}
	if err != nil {
		return QueuedCheck{}, err
	}
	return QueuedCheck{Due: instant(due)}, nil
}
