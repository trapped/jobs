package app

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

// Claim a single feed at a time. Never hold a PostgreSQL connection while
// reading a remote website. Only successful parses replace the profile queue.
func (a *App) updateDirectory(ctx context.Context, q *db.Queries, yc bool) (bool, error) {
	id, err := q.NextFeed(ctx, db.NextFeedParams{Enabled: a.policy.InvestorFeeds, Yc: yc})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	feed, readErr := a.Find.InvestorFeed(ctx, id)
	return true, pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		txq := db.New(tx)
		result := db.MarkFeedParams{Fund: id}
		if readErr != nil {
			var failed find.Batch
			failed.Failed(readErr)
			result.Report = "Directory unavailable. Keeping existing companies."
			result.Pause = timestamp(failed.RetryAfter)
			if id == "yc" && result.Pause.Valid {
				if err := txq.PauseYC(ctx, result.Pause); err != nil {
					return err
				}
			}
			return txq.MarkFeed(ctx, result)
		}
		if len(feed.Members) > 0 {
			if err := includeMembers(ctx, txq, feed.Members, false); err != nil {
				return err
			}
		}
		if len(feed.Profiles) > 0 {
			refs := db.QueueProfilesParams{Fund: id}
			for _, r := range feed.Profiles {
				refs.Slugs = append(refs.Slugs, r.Slug)
				refs.Samples = append(refs.Samples, r.Sample)
			}
			if err := txq.QueueProfiles(ctx, refs); err != nil {
				return err
			}
			if err := txq.RetireProfiles(ctx, db.RetireProfilesParams{Fund: id, Slugs: refs.Slugs}); err != nil {
				return err
			}
		}
		return txq.MarkFeed(ctx, result)
	})
}

func (a *App) updateCompanyProfile(ctx context.Context, q *db.Queries, queue db.NextProfileParams) (bool, error) {
	ref, err := q.NextProfile(ctx, queue)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	member, readErr := a.Find.InvestorProfile(ctx, ref.Fund, find.InvestorRef{Slug: ref.Slug, Sample: ref.Sample})
	return true, pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		txq := db.New(tx)
		result := db.MarkProfileParams{Fund: ref.Fund, Slug: ref.Slug, Failed: readErr != nil}
		if readErr != nil {
			var failed find.Batch
			failed.Failed(readErr)
			result.Pause = timestamp(failed.RetryAfter)
			if result.Pause.Valid {
				if err := txq.PauseFeed(ctx, db.PauseFeedParams{Fund: ref.Fund, Pause: result.Pause}); err != nil {
					return err
				}
				if queue.Yc {
					if err := txq.PauseYC(ctx, result.Pause); err != nil {
						return err
					}
				}
			}
		} else {
			if err := includeMembers(ctx, txq, []find.Member{member}, false); err != nil {
				return err
			}
			if queue.Yc && member.Domain != "" {
				if err := txq.ReconcileYC(ctx); err != nil {
					return err
				}
				if err := txq.ConnectYC(ctx); err != nil {
					return err
				}
			}
		}
		return txq.MarkProfile(ctx, result)
	})
}

// Alternate first visits with the oldest due work, including when a slow
// website leaves room for just one visit. A preferred turn can always
// fall back to the normal queue and never advances a due time.
func firstVisitTurn(deadline time.Time, slot int) bool {
	return (deadline.Minute()+slot)%2 == 0
}

// YC metadata shares the YC board lane and its provider-wide cooldown.
// Other investor directories are independent of every job inventory.
func (a *App) refreshInvestors(ctx context.Context, q *db.Queries, yc bool, deadline time.Time) error {
	read, err := a.updateDirectory(ctx, q, yc)
	if err != nil {
		return err
	}
	budget := 4
	if yc {
		budget = 1
	}
	queue := db.NextProfileParams{Enabled: a.policy.InvestorFeeds, Yc: yc}
	for i := range budget {
		if time.Now().After(deadline) {
			break
		}
		if read {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(1500 * time.Millisecond):
			}
		}
		queue.FirstVisit = !yc && firstVisitTurn(deadline, i)
		read, err = a.updateCompanyProfile(ctx, q, queue)
		if !read || err != nil {
			return err
		}
	}
	return nil
}
