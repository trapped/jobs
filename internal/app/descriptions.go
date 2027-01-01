package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

func (a *App) prioritizeDescriptions(ctx context.Context) error {
	start := time.Now()
	defer func() { a.observeWrite(start, time.Now(), 0, false) }()
	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		ids, err := q.SavedDescriptionPage(ctx)
		if err != nil || len(ids) == 0 {
			return err
		}
		return q.QueueDescriptions(ctx, db.QueueDescriptionsParams{Ids: ids, Priority: true})
	})
}

// Share the catalog lease. Only one detail request can be in flight, with
// a small allowance for Workday so board pagination keeps most of its budget.
func (a *App) readDescriptions(ctx context.Context, q *db.Queries, deadline time.Time) error {
	if a.busy() || !time.Now().Before(deadline) {
		return nil
	}
	if err := a.prioritizeDescriptions(ctx); err != nil {
		return err
	}
	workday := 0
	for i := range 12 {
		if a.busy() || !time.Now().Before(deadline) {
			break
		}
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Second):
			}
			if a.busy() || !time.Now().Before(deadline) {
				break
			}
		}
		start := time.Now()
		lease := uuid.NewString()
		task, err := q.ClaimDescription(ctx, db.ClaimDescriptionParams{Lease: lease, Workday: workday < 2})
		a.observeWrite(start, time.Now(), 0, false)
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			return err
		}
		if task.Provider == "workday" {
			workday++
		}
		if err = a.readDescription(ctx, lease, task); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) readDescription(ctx context.Context, lease string, t db.ClaimDescriptionRow) error {
	var body string
	var result find.Batch
	var withdrawn bool
	active := t.Active && t.Native != "" && t.Source == t.Provider+":"+t.Slug
	if active {
		request, cancel := context.WithTimeout(ctx, 25*time.Second)
		b := core.Board{Provider: t.Provider, Slug: t.Slug}
		var err error
		body, err = a.Find.Description(request, b, t.Native, t.Listing)
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, find.ErrPostingInactive) {
			withdrawn = true
		} else if err != nil {
			result.Failed(err)
		}
	}
	start := time.Now()
	defer func() { a.observeWrite(start, time.Now(), 1, false) }()
	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		paused := timestamp(result.RetryAfter)
		n, err := q.ReleaseDescription(ctx, db.ReleaseDescriptionParams{Source: t.Source, Lease: lease, Paused: paused})
		if err != nil || n == 0 {
			return err
		} // A replacement worker owns the result.
		if withdrawn {
			n, err = q.WithdrawDetail(ctx, db.WithdrawDetailParams{
				Source: t.Source, Opening: t.Opening, NativeID: t.Native, Rev: t.Rev,
			})
			if err != nil {
				return err
			}
			// A second reference can keep the role open for renewal.
			active = n == 0
		}
		finish := db.FinishDescriptionParams{Opening: t.Opening, Source: t.Source, Rev: t.Rev, Paused: paused, Success: body != ""}
		if active && body != "" && body != t.Listing.Description {
			n, err = q.EnrichOpening(ctx, db.EnrichOpeningParams{
				Opening: t.Opening, Source: t.Source, Rev: t.Rev, Body: body, MatchTerms: core.Fold(t.Listing.Title + " " + body),
			})
			if err != nil {
				return err
			}
			active = n == 1
			finish.Bump = int32(n)
		}
		if !active {
			return q.DiscardDescription(ctx, db.DiscardDescriptionParams{Opening: t.Opening, Source: t.Source, Rev: t.Rev})
		}
		return q.FinishDescription(ctx, finish)
	})
}

// An explicit request changes position in the normal queue only. It never
// accepts a URL or triggers an out-of-band network read.
func (a *App) RequestDescription(ctx context.Context, in DescriptionRequest) (Receipt, error) {
	if !a.Crawl {
		return Receipt{}, &Problem{409, "Automatic board checks are off."}
	}
	n, err := db.New(a.Pool).RequestDescription(ctx, db.RequestDescriptionParams{Opening: in.ID, Rev: in.Rev})
	if err != nil {
		return Receipt{}, err
	}
	if n == 0 {
		return Receipt{}, &Problem{409, "This posting changed or is already prioritized. Reload to see its current status."}
	}
	return Receipt{ID: in.ID, Rev: in.Rev}, nil
}

func descriptionCheck(ctx context.Context, q *db.Queries, o db.Opening) (*DescriptionCheck, error) {
	r, err := q.DescriptionState(ctx, db.DescriptionStateParams{Opening: o.ID, Source: o.Source, Rev: o.Rev})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	state := &DescriptionCheck{Queued: r.Queued, Requested: r.Requested, Failed: r.Failed}
	if r.Earliest.Time.After(time.Now()) {
		state.Earliest = instant(r.Earliest)
	}
	return state, nil
}
