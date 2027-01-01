package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

// Queue and board checkpoints live in Postgres. Rows inspected during the
// current evaluation are transient. Publishing a small value per page keeps
// polling read-only and avoids extra WAL writes on the crawl hot path.
type SearchProgress struct {
	Run        string `json:"run"`
	Stage      string `json:"stage" enum:"queued,boards,catalog,ranking,comparing,publishing"`
	Elapsed    int    `json:"elapsed" minimum:"0"`
	Scanned    int    `json:"scanned" minimum:"0"`
	Candidates int    `json:"candidates" minimum:"0"`
	Evaluated  int    `json:"evaluated" minimum:"0"`
	Matched    int    `json:"matched" minimum:"0"`
	Comparing  int    `json:"comparing" minimum:"0" maximum:"8"`
}

type evaluations struct {
	mu   sync.Mutex
	live map[string]SearchProgress
}

// A meter belongs to one DBOS step attempt. Readers only see copies,
// keyed by run ID so a refresh can never inherit another run's counters.
type meter struct {
	SearchProgress
	owner *evaluations
	run   string
}

func (e *evaluations) start(run string) *meter {
	m := &meter{owner: e, run: run}
	m.show("catalog")
	return m
}

func (m *meter) show(stage string) {
	m.Stage = stage
	if m.owner == nil {
		return
	}
	e := m.owner
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.live == nil {
		e.live = make(map[string]SearchProgress)
	}
	e.live[m.run] = m.SearchProgress
}

func (m *meter) close() {
	m.owner.mu.Lock()
	defer m.owner.mu.Unlock()
	delete(m.owner.live, m.run)
}

func (e *evaluations) snapshot(run, status string, started time.Time, boards []BoardReport) *SearchProgress {
	var p SearchProgress
	switch status {
	case "queued":
		p.Stage = "queued"
	case "running":
		e.mu.Lock()
		p = e.live[run]
		e.mu.Unlock()
		if p.Stage == "" {
			// Between steps or after a restart, use committed receipts until
			// the evaluator resumes. A receipt can also be a provider pause.
			p.Stage = "catalog"
			for _, b := range boards {
				if !b.Current {
					p.Stage = "boards"
					break
				}
			}
		}
	default:
		return nil
	}
	p.Run = run
	p.Elapsed = max(0, int(time.Since(started).Seconds()))
	return &p
}

type WatchSearch struct {
	Run string `json:"run" format:"uuid" minLength:"36" maxLength:"36"`
}

type SearchUpdate struct {
	Progress *SearchProgress `json:"progress,omitempty" nullable:"false"`
	Boards   []BoardReport   `json:"boards"`
}

// Poll one attempt without loading profiles or re-ranking its previous
// results. An absent meter tells the client to reload the workspace once,
// including when another run has already replaced the requested attempt.
func (a *App) SearchProgress(ctx context.Context, in WatchSearch) (out SearchUpdate, err error) {
	err = pgx.BeginTxFunc(ctx, a.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		q := db.New(tx)
		r, s, active, e := current(ctx, q, in.Run)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil
		}
		if e != nil || !active {
			return e
		}
		out.Boards, e = a.boardReports(ctx, q, s)
		if e != nil {
			return e
		}
		out.Progress = a.evaluations.snapshot(s.ActiveRun, r.Status, r.Started.Time, out.Boards)
		return nil
	})
	return out, err
}

func (a *App) boardReports(ctx context.Context, q *db.Queries, selected db.Search) ([]BoardReport, error) {
	if len(selected.Criteria.Boards) == 0 {
		return nil, nil
	}
	boards := make([]BoardReport, 0, len(selected.Criteria.Boards))
	checks, err := q.RecentBoardReads(ctx, selected.ID)
	if err != nil {
		return nil, err
	}
	bySource := make(map[string]db.RecentBoardReadsRow, len(checks))
	for _, read := range checks {
		bySource[read.Source] = read
	}
	resolved, err := resolveOracle(ctx, q, selected.Criteria.Boards)
	if err != nil {
		return nil, err
	}
	for i, b := range resolved {
		original := selected.Criteria.Boards[i]
		report := BoardReport{Board: b, Name: find.BoardName(b), URL: find.BoardURL(b)}
		if read, ok := bySource[original.Provider+":"+original.Slug]; ok {
			report.Checked = read.Checked.Time.Format(time.RFC3339)
			report.Current = read.RunID == selected.ActiveRun
			report.Complete = read.Complete
			report.Observed, report.Added, report.Report = read.Observed, read.Added, read.Report
			report.Verified, report.LatestCheck = instant(read.Verified), instant(read.LatestCheck)
			report.CheckStatus = CheckStatus{
				Reading: read.Reading, RetryQueued: read.RetryQueued, RetryAfter: instant(read.RetryAfter),
				Inspected: read.Inspected, Inventory: read.Inventory,
			}
			// A historical receipt without a current registry row cannot
			// identify a pending first visit or a failed check to retry.
			if read.LatestCheck.Valid {
				report.CheckStatus = a.checkStatus(b.Provider+":"+b.Slug, read.LatestCheck, read.Failed, report.CheckStatus)
			}
			if read.RetryAfter.Valid {
				report.Report, _, _ = strings.Cut(report.Report, pausePrefix)
			}
			if read.LatestCheck.Valid && read.LatestCheck.Time.After(read.Checked.Time) {
				report.LatestComplete = read.LatestComplete
				report.LatestReport, _, _ = strings.Cut(read.LatestReport, pausePrefix)
			}
			if a.Crawl && read.NextCheck.Valid && read.NextCheck.Time.After(time.Now()) && read.NextCheck.InfinityModifier == pgtype.Finite {
				report.NextCheck = instant(read.NextCheck)
			}
			report.Continuing = read.Continuing
		}
		boards = append(boards, report)
	}
	return boards, nil
}
