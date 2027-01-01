package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dbos-inc/dbos-transact-golang/dbos"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

// Keep the first known spelling for handle-based feeds. Workday site IDs,
// Oracle sites and custom paths retain their original case.
func boardToken(b core.Board) string {
	switch b.Provider {
	case "greenhouse", "ashby", "lever", "lever-eu", "smartrecruiters", "gem", "workable":
		return b.Provider + ":" + strings.ToLower(b.Slug)
	}
	return ""
}

// Resolve and register a group in the same transaction. The short lock is
// independent of network reads, so concurrent search and discovery cannot
// both create the first spelling of a board.
func registerBoards(ctx context.Context, q *db.Queries, boards []core.Board, origin string) ([]core.Board, int64, error) {
	if len(boards) == 0 {
		return boards, 0, nil
	}
	if err := q.LockRegistry(ctx); err != nil {
		return nil, 0, err
	}
	var tokens []string
	for _, b := range boards {
		if key := boardToken(b); key != "" {
			tokens = append(tokens, key)
		}
	}
	known, err := q.BoardTokens(ctx, tokens)
	if err != nil {
		return nil, 0, err
	}
	canonical := map[string]string{}
	for _, r := range known {
		key := strings.ToLower(r.Source)
		if canonical[key] == "" {
			canonical[key] = r.Slug
		}
	}
	out := slices.Clone(boards)
	for i, b := range out {
		if key := boardToken(b); key != "" {
			if prior := canonical[key]; prior != "" {
				out[i].Slug = prior
			} else {
				canonical[key] = b.Slug
			}
		}
	}
	out, err = resolveOracle(ctx, q, out)
	if err != nil {
		return nil, 0, err
	}
	count, err := addBoards(ctx, q, out, origin)
	return out, count, err
}

// The registry stores a tenant handle, never a search result or target URL.
// Fixed provider endpoints are reconstructed only after revalidating the handle.
func addBoards(ctx context.Context, q *db.Queries, boards []core.Board, origin string) (int64, error) {
	var p db.AddBoardsParams
	p.Origin = origin
	seen := map[string]bool{}
	var sources []string
	for _, b := range boards {
		key := b.Provider + ":" + b.Slug
		if seen[key] {
			continue
		}
		if !find.ValidBoard(b) {
			return 0, fmt.Errorf("invalid board %s", key)
		}
		p.Providers = append(p.Providers, b.Provider)
		p.Slugs = append(p.Slugs, b.Slug)
		p.Names = append(p.Names, b.Name)
		sources = append(sources, key)
		seen[key] = true
	}
	if len(sources) == 0 {
		return 0, nil
	}
	count, err := q.AddBoards(ctx, p)
	if err == nil && origin == "discovery" && count < int64(len(sources)) {
		err = q.RecordDiscovered(ctx, sources)
	}
	return count, err
}

func (a *App) catalogTick(ctx dbos.Context, _ dbos.ScheduledWorkflowInput) (int, error) {
	return a.tick(ctx, db.CrawlKindCatalog)
}
func (a *App) pagedTick(ctx dbos.Context, _ dbos.ScheduledWorkflowInput) (int, error) {
	return a.tick(ctx, db.CrawlKindPaged)
}
func (a *App) workdayTick(ctx dbos.Context, _ dbos.ScheduledWorkflowInput) (int, error) {
	return a.tick(ctx, db.CrawlKindWorkday)
}
func (a *App) techTick(ctx dbos.Context, _ dbos.ScheduledWorkflowInput) (int, error) {
	return a.tick(ctx, db.CrawlKindTech)
}
func (a *App) ycTick(ctx dbos.Context, _ dbos.ScheduledWorkflowInput) (int, error) {
	return a.tick(ctx, db.CrawlKindYc)
}
func (a *App) tick(ctx dbos.Context, lane db.CrawlKind) (int, error) {
	if !a.Crawl || lane == db.CrawlKindYc {
		return 0, nil
	}
	return dbos.RunAsStep(ctx, func(c context.Context) (int, error) { return a.syncCatalog(c, lane) }, dbos.WithStepName("discover-and-sync"))
}

func timestamp(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: !t.IsZero()}
}

func (a *App) discoverYC(ctx context.Context, q *db.Queries) error {
	n, err := q.TakeYCSitemap(ctx)
	if err != nil || n == 0 {
		return err
	}
	boards, err := a.Find.YCBoards(ctx)
	if err != nil {
		var retry find.Batch
		retry.Failed(err)
		// A directory outage cannot remove an existing board.
		return q.YCSitemapDue(ctx, db.YCSitemapDueParams{Pause: timestamp(retry.RetryAfter)})
	}
	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := addBoards(ctx, q, boards, "directory"); err != nil {
			return err
		}
		var handles []string
		for _, b := range boards {
			handles = append(handles, b.Slug)
		}
		if err := q.IncludeYCCompanies(ctx, handles); err != nil {
			return err
		}
		if err := q.ConnectYC(ctx); err != nil {
			return err
		}
		return q.YCSitemapDue(ctx, db.YCSitemapDueParams{Due: timestamp(time.Now().Add(12 * time.Hour))})
	})
}

func (a *App) discoverBoards(ctx context.Context, q *db.Queries) error {
	if a.Find.Searx == "" {
		return nil
	}
	seq, e := q.DiscoverySlot(ctx)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	boards, err := a.Find.Discover(ctx, seq-1)
	var report db.RecordDiscoveryParams
	if err != nil {
		var failed find.Batch
		failed.Failed(err)
		report.LastReport = "Board discovery unavailable. Registered boards will still refresh."
		report.RetryAfter = timestamp(failed.RetryAfter)
	}
	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		txq := db.New(tx)
		_, count, e := registerBoards(ctx, txq, boards, "discovery")
		if e != nil {
			return e
		}
		report.LastHits = int32(len(boards))
		report.LastAdded = int32(count)
		return txq.RecordDiscovery(ctx, report)
	})
}

// Platsbanken has its own cursor and retry budget. A failure cannot
// block web discovery or mark an employer or a vacancy as unavailable.
func (a *App) discoverPlatsbanken(ctx context.Context, q *db.Queries) error {
	cursor, err := q.TakePlatsbanken(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	scan, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	page, err := a.Find.Platsbanken(scan, cursor.PlatsbankenBefore, cursor.PlatsbankenOffset)
	if err != nil {
		var failed find.Batch
		failed.Failed(err)
		return q.PausePlatsbanken(ctx, timestamp(failed.RetryAfter))
	}
	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		txq := db.New(tx)
		boards, _, err := registerBoards(ctx, txq, page.Boards, "discovery")
		if err != nil {
			return err
		}
		next := db.RecordPlatsbankenParams{BeforeStamp: page.Before, SkipRows: page.Offset}
		for _, b := range boards {
			next.Sources = append(next.Sources, b.Provider+":"+b.Slug)
		}
		return txq.RecordPlatsbanken(ctx, next)
	})
}

// Board workers can spend most of a visit waiting on different hosts.
// Serialize the bulk transactions after HTTP, before taking a connection.
// A slow WAL flush can otherwise leave every worker holding a connection
// while interactive requests and the DBOS lock renewal wait for one.
type boardWriter struct {
	once   sync.Once
	slot   chan struct{}
	slowAt atomic.Int64
}

func (w *boardWriter) acquire(ctx context.Context) error {
	w.once.Do(func() { w.slot = make(chan struct{}, 1) })
	select {
	case <-ctx.Done():
		return ctx.Err()
	case w.slot <- struct{}{}:
		w.slowAt.Store(time.Now().Add(2 * time.Second).UnixMilli())
		return nil
	}
}

func (w *boardWriter) release() {
	w.slowAt.Store(0)
	<-w.slot
}

// A slow database commit is a signal to reduce background writes. Count
// only time in the database, never a remote board's response time. Leave
// room for large imports and cap the delay at two scheduling intervals.
// This process-local hint cannot prevent an explicit check, change any
// persisted cooldown or discard an already claimed board.
func (a *App) observeWrite(start, end time.Time, ads int, yc bool) {
	excess := end.Sub(start) - 2*time.Second - time.Duration(ads)*20*time.Millisecond
	if excess <= 0 {
		return
	}
	resume := end.Add(min(2*time.Minute, max(20*time.Second, 4*excess))).UnixMilli()
	if yc {
		extendPause(&a.resumeYC, resume)
	}
	extendPause(&a.resumeCrawl, resume)
}

func extendPause(until *atomic.Int64, resume int64) {
	for {
		old := until.Load()
		if old >= resume || until.CompareAndSwap(old, resume) {
			return
		}
	}
}
func (a *App) busy() bool { return a.laneBusy(db.CrawlKindCatalog) }

// Pause claims while a bulk transaction is stalled. Once it finishes,
// paced YC reads can resume unless a YC claim or write was itself slow.
func (a *App) laneBusy(lane db.CrawlKind) bool {
	now := time.Now().UnixMilli()
	if at := a.writer.slowAt.Load(); at != 0 && at <= now {
		return true
	}
	if lane == db.CrawlKindYc {
		return now < a.resumeYC.Load()
	}
	return now < a.resumeCrawl.Load()
}

// A slow, paginated employer can span several ticks. The database lease
// prevents overlapping runs, even across a rolling deployment. Each board
// commits independently. Recovery skips work whose next due time has moved.
func (a *App) syncCatalog(ctx context.Context, lane db.CrawlKind) (n int, err error) {
	if a.laneBusy(lane) {
		return 0, nil
	}
	q := db.New(a.Pool)
	lease := uuid.NewString()
	taken, err := q.TakeCatalog(ctx, db.TakeCatalogParams{Lease: lease, Lane: lane})
	if err != nil || taken == 0 {
		return 0, err
	}
	defer func() {
		// Keep cleanup bounded but allow a slow WAL flush under load. The
		// database lease also expires if the process exits during cleanup.
		release, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		err = errors.Join(err, q.ReleaseCatalog(release, lease))
	}()
	deadline := time.Now().Add(50 * time.Second)
	if lane == db.CrawlKindYc {
		if err = a.discoverYC(ctx, q); err != nil {
			return n, err
		}
		if a.Crawl && !a.busy() {
			if err = a.refreshInvestors(ctx, q, true, deadline); err != nil {
				return n, err
			}
		}
		// A full YC page takes at least 48 seconds. Allow two more
		// minutes under the same ten-minute lease rather than losing
		// a minute each time a visit crosses the next tick.
		deadline = deadline.Add(2 * time.Minute)
	}
	if lane == db.CrawlKindCatalog {
		// Review a bounded page first. A slow board or a description
		// refresh can otherwise postpone screening for the whole sweep.
		err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
			return reviewTitles(ctx, db.New(tx), 8192)
		})
		if err != nil {
			return n, err
		}
		if err = q.ExpireVacancies(ctx); err != nil {
			return n, err
		}
		if err = a.discoverBoards(ctx, q); err != nil {
			return n, err
		}
		if a.Crawl && a.policy.Platsbanken {
			if err = a.discoverPlatsbanken(ctx, q); err != nil {
				return n, err
			}
		}
	}
	// Most directory boards are Greenhouse tenants. Keep one reader on
	// that host and another on all other short feeds. Both share the
	// original claim budget and the same database pressure signal.
	window := &boardWindow{lane: lane, deadline: deadline}
	var wg sync.WaitGroup
	var other int
	var otherErr, descriptionErr error
	if lane == db.CrawlKindTech || lane == db.CrawlKindCatalog {
		// Technology sites have independent hosts and per-board leases.
		// YC, Workday and other paginated feeds stay serial.
		wg.Go(func() { other, otherErr = a.visitBoards(ctx, q, window, lane == db.CrawlKindCatalog) })
	}
	if lane == db.CrawlKindCatalog && a.Crawl {
		wg.Go(func() { descriptionErr = a.readDescriptions(ctx, q, deadline) })
	}
	n, err = a.visitBoards(ctx, q, window, false)
	wg.Wait()
	n += other
	err = errors.Join(err, otherErr, descriptionErr)
	if err != nil {
		return n, err
	}
	if lane == db.CrawlKindCatalog && !a.busy() {
		_, err = q.BackfillFields(ctx)
	}
	return n, err
}

// Use the same board set for selecting a worker and scheduling its
// next page. Generic bulk readers retain their longer intervals.
var dedicatedSources = find.PhenomSources()

const maxVisits = 16

type boardWindow struct {
	lane        db.CrawlKind
	deadline    time.Time
	shortClaims atomic.Int32
}

func (a *App) visitBoards(ctx context.Context, q *db.Queries, window *boardWindow, greenhouse bool) (int, error) {
	var n int
	lane := window.lane
	params := db.ClaimBoardParams{
		Lane:           db.NullCrawlKind{CrawlKind: lane, Valid: true},
		InitialSources: find.InitialSources(), RefreshFunds: a.policy.RefreshFunds, FirstCheckFunds: a.policy.FirstCheckFunds, DedicatedSources: dedicatedSources,
		GreenhouseOnly: pgtype.Bool{Bool: greenhouse, Valid: lane == db.CrawlKindCatalog},
	}
	for n < maxVisits && time.Now().Before(window.deadline) && !a.laneBusy(lane) {
		if n != 0 {
			select {
			case <-ctx.Done():
				return n, ctx.Err()
			case <-time.After(2 * time.Second):
			}
			if !time.Now().Before(window.deadline) || a.laneBusy(lane) {
				break
			}
		}
		if lane == db.CrawlKindCatalog && window.shortClaims.Add(1) > maxVisits {
			break
		}
		params.Lease = uuid.NewString()
		params.SeedTurn = firstVisitTurn(window.deadline, n)
		params.FirstProvider = n == 0 && !greenhouse && (lane == db.CrawlKindCatalog || lane == db.CrawlKindPaged)
		start := time.Now()
		row, e := q.ClaimBoard(ctx, params)
		a.observeWrite(start, time.Now(), 0, lane == db.CrawlKindYc)
		if errors.Is(e, pgx.ErrNoRows) {
			break
		}
		if e != nil {
			return n, e
		}
		if e = a.readBoard(ctx, row, ""); e != nil {
			return n, e
		}
		n++
	}
	return n, nil
}

// A provider can correct a title while we inspect its card. Recheck
// suspected forms against their current document, then compare revisions
// in RetireForms. The checkpoint commits with any retirements.
func reviewTitles(ctx context.Context, q *db.Queries, size int32) error {
	key := find.TitleRules()
	after, err := q.TitleCursor(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	rows, err := q.ReviewTitles(ctx, db.ReviewTitlesParams{AfterID: after, BatchSize: size})
	if err != nil {
		return err
	}
	var ids []string
	for _, r := range rows {
		if !find.PostedRole(r.TitleTerms, r.Title) {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) > 0 {
		out, err := q.RecheckTitles(ctx, ids)
		if err != nil {
			return err
		}
		var rejected db.RetireFormsParams
		for _, o := range out {
			if !find.PostedRole(o.TitleTerms, o.Title) {
				rejected.Ids = append(rejected.Ids, o.ID)
				rejected.Revs = append(rejected.Revs, o.Rev)
			}
		}
		if len(rejected.Ids) != 0 {
			if _, err = q.RetireForms(ctx, rejected); err != nil {
				return err
			}
		}
	}
	p := db.CheckpointTitlesParams{Rules: key}
	if len(rows) > 0 && len(rows) == int(size) {
		p.AfterID = rows[len(rows)-1].ID
	}
	return q.CheckpointTitles(ctx, p)
}

// Explicit watchlists and the registry share leases, cooldowns and cursors.
// A paused board still gets a receipt in this run, without modifying its
// last real observation or generating synthetic listings.
func (a *App) fetch(ctx context.Context, id string, index int) error {
	q := db.New(a.Pool)
	_, s, ok, e := current(ctx, q, id)
	if e != nil || !ok {
		return e
	}
	if index < 0 || index >= len(s.Criteria.Boards) {
		return conflict
	}
	b := s.Criteria.Boards[index]
	source := b.Provider + ":" + b.Slug
	done, e := q.SourceDone(ctx, db.SourceDoneParams{RunID: id, Source: source})
	if done || e != nil {
		return e
	}
	resolved, e := resolveOracle(ctx, q, []core.Board{b})
	if e != nil {
		return e
	}
	target := resolved[0].Provider + ":" + resolved[0].Slug
	if _, e = addBoards(ctx, q, resolved, "selected"); e != nil {
		return e
	}
	row, e := q.ClaimBoard(ctx, db.ClaimBoardParams{Target: target, Lease: uuid.NewString()})
	if errors.Is(e, pgx.ErrNoRows) {
		return boardWait(ctx, q, id, source, target)
	}
	if e != nil {
		return e
	}
	return a.readBoardFor(ctx, row, id, source)
}
func boardWait(ctx context.Context, q *db.Queries, id, source, target string) error {
	rec, err := q.BoardWait(ctx, target)
	if err != nil {
		return err
	}
	msg := "Paused for this provider. Previous listings kept."
	if rec.Busy {
		msg = "Already refreshing this board. Previous listings kept."
	}
	if rec.RetryAfter.Valid {
		msg += retryNote(rec.RetryAfter.Time)
	}
	_, err = q.MarkSource(ctx, db.MarkSourceParams{RunID: id, Source: source, Report: msg, NextOffset: rec.NextOffset, RetryAfter: rec.RetryAfter})
	return err
}

const pausePrefix = " No new requests before "

func retryNote(t time.Time) string {
	return pausePrefix + t.UTC().Format("2 Jan 15:04:05 UTC") + "."
}

// The registry, page cursor and postings commit together. Only a sweep
// with an unchanged total and that many distinct IDs proves omissions.
// An outage can retry a page without forgetting earlier confirmations.
func boardProgress(row db.CrawlBoard, batch find.Batch, at pgtype.Timestamptz) db.FinishBoardParams {
	o := db.FinishBoardParams{
		Source: row.Source, Lease: row.Lease, Dedicated: slices.Contains(dedicatedSources, row.Source), Complete: batch.Complete, Success: batch.Complete || len(batch.Ads) > 0,
		Observed: int32(len(batch.Ads)), Report: batch.Warning, NextOffset: int32(batch.NextOffset), RetryAfter: timestamp(batch.RetryAfter),
	}
	page := batch.Page
	if row.NextOffset > 0 && (page != nil || batch.NextOffset > 0) {
		o.ScanStarted, o.ScanTotal, o.ScanIds = row.ScanStarted, row.ScanTotal, row.ScanIds
	}
	if page == nil {
		return o
	}
	if row.NextOffset == 0 {
		o.ScanStarted = at
		o.ScanTotal = int32(page.Total)
	}
	o.Success = o.Success || !page.Partial
	o.Complete = false
	total := int(o.ScanTotal)
	consistent := page.Total == total
	if page.RowOffset > 0 {
		// A rate-limited Workday continuation can lack the total. Only
		// inherit it when all previous positions have already been proved.
		consistent = (consistent || (row.Provider == "workday" && page.Total == -1)) && page.RowOffset == int(row.NextOffset) &&
			len(o.ScanIds) == page.RowOffset && len(page.Prefix) <= len(o.ScanIds) &&
			slices.Equal(o.ScanIds[:len(page.Prefix)], page.Prefix)
	}
	if page.Sample || page.Partial || !consistent || !o.ScanStarted.Valid || total <= 0 || len(o.ScanIds)+len(page.IDs) > total {
		o.ScanTotal = -1
		o.ScanIds = nil
	} else {
		o.ScanIds = append(o.ScanIds, page.IDs...)
	}
	if batch.NextOffset == 0 {
		slices.Sort(o.ScanIds)
		o.Complete = o.ScanTotal > 0 && len(slices.Compact(o.ScanIds)) == total
		o.ScanTotal, o.ScanIds = 0, nil
		if o.Complete {
			o.Report = ""
		} else if page.Sample && !page.Partial {
			o.Report = "Checked individual postings. The full inventory is unavailable."
		} else {
			o.Report = "Incomplete or changing inventory. Previous listings kept."
		}
	}
	return o
}

func (a *App) readBoard(ctx context.Context, row db.CrawlBoard, run string) error {
	return a.readBoardFor(ctx, row, run, row.Source)
}
func (a *App) readBoardFor(ctx context.Context, row db.CrawlBoard, run, receipt string) error {
	b := core.Board{Provider: row.Provider, Slug: row.Slug, Name: row.Name}
	cursor := find.Cursor{Offset: int(row.NextOffset), AfterLimit: row.RetryAfter.Valid}
	var topicID int32
	if row.Provider == "phenom" && len(row.ScanIds) == cursor.Offset {
		cursor.Known = row.ScanIds
	}
	if row.Provider == "workday" && !cursor.AfterLimit {
		// A different tenant can be the one that observed the pause.
		// Don't spend a recovering gateway's first call on a known page.
		var err error
		cursor.AfterLimit, err = db.New(a.Pool).RecentWorkdayPause(ctx, row.Slug)
		if err != nil {
			return err
		}
	}
	if row.Source == "tech:cider" && a.Find.Feishu == nil {
		var err error
		cursor.Known, err = db.New(a.Pool).KnownReferences(ctx, row.Source)
		if err != nil {
			return err
		}
	}
	if row.Source == find.PortalSource {
		var err error
		topicID, cursor.Portal, err = portalCursor(ctx, db.New(a.Pool))
		if err != nil {
			return err
		}
	}
	batch, err := a.Find.BoardFrom(ctx, b, cursor)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil && batch.OracleSlug != "" {
		if row.Source == receipt && !row.Verified.Valid {
			return a.adoptOracleSite(ctx, row, batch.OracleSlug, run)
		}
		// An established numbered board changing its identity is ambiguous.
		// Never follow a chain or transfer a previously confirmed inventory.
		err = find.ErrFeed
	}
	if err != nil {
		// Keep a proven contiguous prefix of a row-based provider.
		// Other cursor types retry the original page after the cooldown.
		if p := batch.Page; p == nil || p.Partial || len(p.IDs) == 0 || p.RowOffset != cursor.Offset || batch.NextOffset != cursor.Offset+len(p.IDs) || batch.NextOffset >= p.Total {
			batch.NextOffset = cursor.Offset
		}
		batch.Failed(err)
	}
	if !batch.RetryAfter.IsZero() {
		batch.Warning += retryNote(batch.RetryAfter)
	}
	// Use a name from the actual feed only when all returned roles agree.
	// Retain the operator's name and never use a search result title.
	var company string
	for i, ad := range batch.Ads {
		if i == 0 && b.Provider != "eures" && ad.Job.Company != row.Slug {
			company = ad.Job.Company
		} else if ad.Job.Company != company {
			company = ""
		}
		if ad.Source != row.Source || ad.Quality != 3 || ad.Native == "" {
			return find.ErrFeed
		}
	}
	if run == "" {
		if e := a.writer.acquire(ctx); e != nil {
			return e
		}
		defer a.writer.release()
	}
	writeStart := time.Now()
	defer func() { a.observeWrite(writeStart, time.Now(), len(batch.Ads), b.Provider == "yc") }()
	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		start, e := q.WriteTime(ctx)
		if e != nil {
			return e
		}
		stored, e := storeAds(ctx, q, batch.Ads)
		if e != nil {
			return e
		}
		added := map[string]bool{}
		var missing []string
		summaries := a.Crawl && find.SupportsDescription(row.Source)
		for i, o := range stored {
			if o.FirstSeen.Time.Equal(start.Time) {
				added[o.ID] = true
			}
			if summaries && batch.Ads[i].Job.Description == "" {
				missing = append(missing, o.ID)
			}
		}
		if len(missing) > 0 {
			if e = q.QueueDescriptions(ctx, db.QueueDescriptionsParams{Ids: missing}); e != nil {
				return e
			}
		}
		observation := boardProgress(row, batch, start)
		if err != nil && (row.Provider == "tech" || row.Provider == "yc") {
			observation.Success = false
		}
		if batch.Portal != nil {
			if e = commitPortal(ctx, q, topicID, cursor.Portal, batch.Portal); e != nil {
				return e
			}
			observation.Success = true
			observation.Complete = false
		} else if topicID != 0 {
			observation.Success = false
			observation.PortalBusy = errors.Is(err, find.ErrPortalBusy)
			if batch.RetryAfter.IsZero() {
				if e = q.DelayPortalTopic(ctx, db.DelayPortalTopicParams{ID: topicID, PortalBusy: observation.PortalBusy}); e != nil {
					return e
				}
			}
		}
		if len(batch.Withdrawn) > 0 {
			if e = q.WithdrawPostings(ctx, db.WithdrawPostingsParams{Source: row.Source, NativeIds: batch.Withdrawn}); e != nil {
				return e
			}
		}
		if observation.Complete {
			since := observation.ScanStarted
			if !since.Valid {
				since = start
			}
			if e = q.MissingAds(ctx, db.MissingAdsParams{Source: row.Source, ScanStarted: since}); e != nil {
				return e
			}
		}
		if observation.Complete || len(batch.Withdrawn) > 0 {
			if e = q.CloseMissing(ctx, row.Source); e != nil {
				return e
			}
		}
		observation.Company = find.Short(company, 120)
		observation.Added = int32(len(added))
		n, e := q.FinishBoard(ctx, observation)
		if e != nil {
			return e
		}
		if n != 1 {
			return conflict
		} // The lease was replaced. Roll back stale data.
		if run != "" {
			_, e = q.MarkSource(ctx, db.MarkSourceParams{RunID: run, Source: receipt, Report: observation.Report,
				Complete: observation.Complete, Observed: observation.Observed, Added: observation.Added,
				NextOffset: observation.NextOffset, RetryAfter: observation.RetryAfter})
		}
		return e
	})
}
