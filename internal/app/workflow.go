package app

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/dbos-inc/dbos-transact-golang/dbos"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/trapped/jobs/internal/ai"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

const queueName = "discovery"
const interactiveQueue = "interactive"
const workflowName = "search-v1"

type App struct {
	Pool        *pgxpool.Pool
	Find        *find.Client
	AI          *ai.Client
	Browser     *Browser
	Build       string
	Crawl       bool
	policy      find.CrawlPolicy
	engine      dbos.Context
	data        *dbos.DataSource
	evaluations evaluations
	writer      boardWriter
	resumeCrawl atomic.Int64
	resumeYC    atomic.Int64
}

func (a *App) Start(ctx context.Context) error {
	a.policy = find.Policy()
	if a.Crawl {
		if err := a.ImportCatalog(ctx); err != nil {
			return err
		}
	}
	if a.AI != nil {
		a.AI.Record = func(ctx context.Context, t ai.Trace) {
			_ = db.New(a.Pool).RecordCall(ctx, db.RecordCallParams{Route: t.Route, Model: a.AI.Model(), Outcome: t.Outcome, Latency: int32(t.Duration.Milliseconds()), InputTokens: t.Usage.Input, Cached: t.Usage.Details.Cached, OutputTokens: t.Usage.Output})
		}
	}
	// The application version describes replay compatibility, separate from the image SHA.
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn, ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
		if attr.Key == "database_url" {
			return slog.Attr{}
		}
		return attr
	}}))
	d, e := dbos.NewContext(ctx, dbos.Config{Logger: logger, AppName: "jobs", ApplicationVersion: "jobs-v1", SystemDBPool: a.Pool})
	if e != nil {
		return e
	}
	a.engine = d
	a.data, e = dbos.NewDataSource(d, a.Pool, dbos.WithDataSourceName("jobs"))
	if e != nil {
		return e
	}
	for _, name := range []string{queueName, interactiveQueue} {
		_, e = dbos.RegisterQueue(d, name, dbos.WithWorkerConcurrency(1), dbos.WithGlobalConcurrency(1), dbos.WithQueueBasePollingInterval(750*time.Millisecond))
		if e != nil {
			return e
		}
	}
	dbos.RegisterWorkflow(d, a.discover, dbos.WithWorkflowName(workflowName), dbos.WithMaxRecoveryAttempts(5))
	dbos.RegisterWorkflow(d, a.refresh, dbos.WithWorkflowName("refresh-v1"))
	dbos.RegisterWorkflow(d, a.catalogTick, dbos.WithWorkflowName("catalog-v1"))
	dbos.RegisterWorkflow(d, a.pagedTick, dbos.WithWorkflowName("paged-v1"))
	dbos.RegisterWorkflow(d, a.workdayTick, dbos.WithWorkflowName("workday-v1"))
	dbos.RegisterWorkflow(d, a.techTick, dbos.WithWorkflowName("tech-v1"))
	dbos.RegisterWorkflow(d, a.ycTick, dbos.WithWorkflowName("yc-v1"))
	dbos.RegisterWorkflow(d, a.portfolioTick, dbos.WithWorkflowName("portfolio-v1"))
	if e = dbos.Launch(d); e != nil {
		return e
	}
	schedules := []dbos.ScheduleSpec{{ScheduleName: "saved-searches", WorkflowName: "refresh-v1", Schedule: "0 */5 * * * *"}}
	if a.Crawl {
		schedules = append(schedules, dbos.ScheduleSpec{ScheduleName: "board-catalog", WorkflowName: "catalog-v1", Schedule: "15 * * * * *"},
			dbos.ScheduleSpec{ScheduleName: "workday-boards", WorkflowName: "workday-v1", Schedule: "30 * * * * *"},
			dbos.ScheduleSpec{ScheduleName: "paged-boards", WorkflowName: "paged-v1", Schedule: "45 * * * * *"},
			dbos.ScheduleSpec{ScheduleName: "big-tech", WorkflowName: "tech-v1", Schedule: "5 * * * * *"},
			dbos.ScheduleSpec{ScheduleName: "portfolio-boards", WorkflowName: "portfolio-v1", Schedule: "50 * * * * *"})
	}
	e = dbos.ApplySchedules(d, schedules)
	if e != nil {
		_ = a.Stop()
	}
	return e
}
func (a *App) Stop() error { return dbos.Shutdown(a.engine, 12*time.Second) }

func (a *App) refresh(ctx dbos.Context, in dbos.ScheduledWorkflowInput) (int, error) {
	return dbos.RunAsStep(ctx, func(step context.Context) (int, error) {
		q := db.New(a.Pool)
		if e := q.ExpireRuns(step); e != nil {
			return 0, e
		}
		due, e := q.Due(step)
		if e != nil {
			return 0, e
		}
		for _, item := range due {
			// Another refresh may already have picked it up. Recheck under lock.
			e = pgx.BeginFunc(step, a.Pool, func(tx pgx.Tx) error {
				txq := db.New(tx)
				s, err := txq.LockSearch(step, item.ID)
				if errors.Is(err, pgx.ErrNoRows) {
					return nil
				}
				if err != nil {
					return err
				}
				if s.Rev != item.Rev || s.Due.Time.After(time.Now()) || !s.Pinned || s.Criteria.Cadence == "manual" {
					return nil
				}
				_, err = a.enqueue(step, tx, s, uuid.NewString(), "")
				return err
			})
			if e != nil {
				return 0, e
			}
		}
		return len(due), nil
	}, dbos.WithStepName("check-saved-searches"))
}

func (a *App) enqueue(ctx context.Context, tx pgx.Tx, s db.Search, id, digest string) (Receipt, error) {
	q := db.New(tx)
	if _, e := q.StartRun(ctx, db.StartRunParams{ID: id, SearchID: s.ID, SearchRev: s.Rev, RequestHash: digest}); e != nil {
		return Receipt{}, e
	}
	if e := q.LinkRun(ctx, db.LinkRunParams{ID: s.ID, ActiveRun: id}); e != nil {
		return Receipt{}, e
	}
	// A manual lookup must not wait behind hundreds of paginated reads.
	// Scheduled lookups stay on the serial queue to observe prior refreshes.
	queue := queueName
	if len(s.Criteria.Boards) == 0 && s.Criteria.Cadence == "manual" {
		queue = interactiveQueue
	}
	_, err := dbos.Enqueue[string](a.engine, queue, workflowName, id, dbos.WithEnqueueTransaction(tx), dbos.WithEnqueueWorkflowID(id), dbos.WithEnqueueTimeout(75*time.Minute))
	return Receipt{ID: s.ID, Rev: s.Rev, Run: id}, err
}

func validateBoards(boards []core.Board) error {
	seen := map[string]bool{}
	for _, b := range boards {
		if b.Provider == "yc" {
			return invalid("This source is available for cached listings only.")
		}
		if !find.ValidBoard(b) {
			return invalid("Check the provider and board handle.")
		}
		key := boardToken(b)
		if key == "" {
			key = b.Provider + ":" + b.Slug
		}
		if seen[key] {
			return invalid("Remove duplicate boards.")
		}
		seen[key] = true
	}
	return nil
}

func (a *App) Search(ctx context.Context, in SearchInput) (receipt Receipt, err error) {
	f := in.Criteria
	f.Role = strings.TrimSpace(f.Role)
	query, err := core.Compile(f)
	if err != nil {
		return receipt, invalid(err.Error())
	}
	if query != nil {
		f.Exact = true
		f.Assist = false
	}
	if query == nil && (len(core.Terms(f.Role)) == 0 || len(core.Terms(f.Role)) > 12) {
		return receipt, invalid("Enter one to twelve roles separated by commas.")
	}
	if f.Cadence != "manual" && !in.Pinned {
		return receipt, invalid("Save the search to schedule it.")
	}
	if _, err = uuid.Parse(in.Request); err != nil {
		return receipt, invalid("Invalid request ID.")
	}
	in.Criteria = f
	payload, err := json.Marshal(in)
	if err != nil {
		return receipt, err
	}
	digest := find.Hash(string(payload))
	if f.Portfolio != "" {
		if _, ok := find.LookupPortfolio(f.Portfolio); !ok {
			return receipt, invalid("Choose a listed portfolio.")
		}
		if f.OnlyBoards {
			return receipt, invalid("Choose a portfolio or the selected boards for this search.")
		}
	}
	if f.OnlyBoards && len(f.Boards) == 0 {
		return receipt, invalid("Select a board before limiting the catalog.")
	}
	if strings.TrimSpace(f.TitleAny) != "" && len(core.Terms(f.TitleAny)) == 0 {
		return receipt, invalid("Enter a title keyword.")
	}
	if err = validateBoards(f.Boards); err != nil {
		return receipt, err
	}
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if e := q.LockRequest(ctx, in.Request); e != nil {
			return e
		}
		existing, e := q.Run(ctx, in.Request)
		if e == nil {
			if existing.RequestHash != digest {
				return conflict
			}
			receipt = Receipt{ID: existing.SearchID, Rev: existing.SearchRev, Run: existing.ID}
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		f.Boards, _, e = registerBoards(ctx, q, f.Boards, "selected")
		if e != nil {
			return e
		}
		var s db.Search
		if in.ID == "" {
			s, e = q.NewSearch(ctx, db.NewSearchParams{ID: uuid.NewString(), Criteria: f, Pinned: in.Pinned})
		} else {
			s, e = q.LockSearch(ctx, in.ID)
			if e != nil {
				return e
			}
			if s.Rev != in.Rev {
				return conflict
			}
			if _, err := q.SearchRun(ctx, s.ID); err == nil {
				return &Problem{409, "A refresh is already running."}
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			s, e = q.ChangeSearch(ctx, db.ChangeSearchParams{ID: in.ID, Criteria: f, Pinned: in.Pinned, Rev: in.Rev})
		}
		if e != nil {
			return e
		}
		receipt, e = a.enqueue(ctx, tx, s, in.Request, digest)
		return e
	})
	return receipt, err
}

type plan struct {
	Boards int
}

func (a *App) discover(ctx dbos.Context, id string) (string, error) {
	p, e := dbos.RunAsTransaction(ctx, a.data, func(c context.Context, tx dbos.Tx) (plan, error) {
		q := db.New(dbos.PgxTx(tx))
		r, e := q.Run(c, id)
		if e != nil {
			return plan{}, e
		}
		s, e := q.Search(c, r.SearchID)
		if e != nil {
			return plan{}, e
		}
		return plan{Boards: len(s.Criteria.Boards)}, q.SetRunning(c, id)
	}, dbos.WithStepName("begin-search"))
	for index := 0; e == nil && index < p.Boards; index++ {
		_, e = dbos.RunAsStep(ctx, func(c context.Context) (bool, error) { return true, a.fetch(c, id, index) },
			dbos.WithStepName(fmt.Sprintf("read-source-%d", index)), dbos.WithStepMaxRetries(1), dbos.WithStepBaseInterval(2*time.Second))
	}
	if e == nil {
		_, e = dbos.RunAsStep(ctx, func(c context.Context) (bool, error) { return true, a.evaluate(c, id) }, dbos.WithStepName("rank-and-publish"), dbos.WithStepMaxRetries(1), dbos.WithStepBaseInterval(time.Second))
	}
	if e != nil && ctx.Err() == nil {
		_, finishErr := dbos.RunAsTransaction(ctx, a.data, func(c context.Context, tx dbos.Tx) (int64, error) {
			return db.New(dbos.PgxTx(tx)).FinishRun(c, db.FinishRunParams{ID: id, Status: "failed", Report: "Search interrupted. Refresh to try again."})
		}, dbos.WithStepName("record-failure"))
		if finishErr != nil {
			return "", finishErr
		}
	}
	return id, e
}

func current(ctx context.Context, q *db.Queries, id string) (db.Run, db.Search, bool, error) {
	r, e := q.Run(ctx, id)
	if e != nil || r.Finished.Valid {
		return r, db.Search{}, false, e
	}
	s, e := q.Search(ctx, r.SearchID)
	if errors.Is(e, pgx.ErrNoRows) {
		return r, s, false, nil
	}
	return r, s, e == nil && s.ActiveRun == id && s.Rev == r.SearchRev, e
}

// Keep each batch small even when postings include long descriptions.
// Rows run in source order so an alias can see the previous observation.
func storeAds(ctx context.Context, q *db.Queries, ads []find.Ad) ([]db.StoreAdRow, error) {
	out := make([]db.StoreAdRow, 0, len(ads))
	for group := range slices.Chunk(ads, 64) {
		params := make([]db.StoreAdParams, len(group))
		for i, ad := range group {
			canonical, peer := ad.CatalogIdentity()
			params[i] = db.StoreAdParams{
				Canonical: canonical, PeerSource: peer, Url: ad.Job.URL, NativeID: ad.Native,
				Listing: ad.Job, Source: ad.Source, Quality: ad.Quality,
				TitleTerms: core.Fold(ad.Job.Title), MatchTerms: core.Fold(ad.Job.Title + " " + ad.Job.Description),
			}
		}
		var first error
		// sqlc's QueryRow closes the batch, returning a pooled connection.
		// Closing it again on a rejected write can race with the next user.
		q.StoreAd(ctx, params).QueryRow(func(_ int, row db.StoreAdRow, err error) {
			if first == nil {
				first = err
			}
			out = append(out, row)
		})
		if first != nil {
			return nil, first
		}
	}
	return out, nil
}
func saveAd(ctx context.Context, q *db.Queries, ad find.Ad) (db.Opening, error) {
	rows, err := storeAds(ctx, q, []find.Ad{ad})
	if err != nil {
		return db.Opening{}, err
	}
	return q.Opening(ctx, rows[0].ID)
}

func (a *App) evaluate(ctx context.Context, id string) error {
	q := db.New(a.Pool)
	_, s, ok, e := current(ctx, q, id)
	if e != nil || !ok {
		return e
	}
	query, e := core.Compile(s.Criteria)
	if e != nil {
		return e
	}
	progress := a.evaluations.start(id)
	defer progress.close()
	items, related, e := matches(ctx, q, s, query, progress)
	if e != nil {
		return e
	}
	reports, e := q.SourceReports(ctx, id)
	if e != nil {
		return e
	}
	var messages []string
	status := "done"
	for _, r := range reports {
		if r.Report != "" {
			status = "partial"
			messages = append(messages, r.Source+" · "+r.Report)
		}
	}
	if len(messages) > 1 {
		messages = []string{fmt.Sprintf("%d sources need attention. Previous listings kept.", len(messages))}
	}
	if related.limited {
		status = "partial"
		messages = append(messages, "Showing recent catalog matches. Narrow your search for more.")
	}
	if query == nil && s.Criteria.Assist {
		if a.AI == nil || !a.assist(ctx, s.Criteria, items, related.listings, progress) {
			status = "partial"
			messages = append(messages, "Some titles need manual review. Local results are available.")
		}
	}
	progress.show("publishing")
	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		latest, err := q.LockSearch(ctx, s.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if latest.ActiveRun != id || latest.Rev != s.Rev {
			return nil
		}
		n, e := q.FinishRun(ctx, db.FinishRunParams{ID: id, Status: status, Report: strings.Join(messages, " "), Found: int32(len(items))})
		if n == 0 || e != nil {
			return e
		}
		if e = q.ClearMatches(ctx, s.ID); e != nil {
			return e
		}
		if len(items) == 0 {
			return nil
		}
		_, e = q.SaveMatches(ctx, items)
		return e
	})
}

func (a *App) assist(ctx context.Context, f core.Filter, items []db.SaveMatchesParams, listings map[string]core.Listing, progress *meter) bool {
	var keys []string
	var indices []int
	for i, t := range items {
		if !core.SemanticCandidate(listings[t.Opening].Title, f.Role) || len(t.Fit.Conflicts) > 0 {
			continue
		}
		key := find.Hash("titles-v1/" + a.AI.Model() + "/" + f.Role + "\x00" + listings[t.Opening].Title)
		keys = append(keys, key)
		indices = append(indices, i)
		if len(keys) == 8 {
			break
		}
	}
	if len(keys) == 0 {
		return true
	}
	q := db.New(a.Pool)
	cached, e := q.CachedChoices(ctx, keys)
	if e != nil {
		return false
	}
	input := ai.Evidence{Role: f.Role}
	var pending []int
	for n, key := range keys {
		t := &items[indices[n]]
		if k := slices.IndexFunc(cached, func(c db.Decision) bool { return c.Fingerprint == key }); k >= 0 {
			t.Fit = core.Match(listings[t.Opening], f, cached[k].Route, cached[k].Choice)
		} else {
			input.Titles = append(input.Titles, listings[t.Opening].Title)
			pending = append(pending, n)
		}
	}
	if len(pending) == 0 {
		return true
	}
	progress.Comparing = len(pending)
	progress.show("comparing")
	results, route := a.AI.Rank(ctx, input)
	for k, n := range pending {
		t := &items[indices[n]]
		if len(results) == 0 {
			t.Fit.Route = "review"
			continue
		}
		if results[k] == "none" {
			t.Fit.Route = "review"
			continue
		}
		t.Fit = core.Match(listings[t.Opening], f, route, results[k])
		_ = q.CacheChoice(ctx, db.CacheChoiceParams{Fingerprint: keys[n], Route: route, Choice: results[k]})
	}
	return len(results) == len(pending)
}
