package app

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

// These are shared, explicit board settings. Changing a profile or
// running a local search cannot add an outbound term.
type PortalTopic struct {
	Field   string `json:"field" enum:"title,employer"`
	Term    string `json:"term" minLength:"1" maxLength:"70"`
	Checked string `json:"checked"`
}

type PortalChange struct {
	Field string `json:"field" enum:"title,employer"`
	Term  string `json:"term" minLength:"1" maxLength:"70"`
	Track bool   `json:"track"`
}

func portalTopics(ctx context.Context, q *db.Queries) (out []PortalTopic, err error) {
	topics, err := q.PortalTopics(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range topics {
		out = append(out, PortalTopic{Field: t.Field, Term: t.Term, Checked: instant(t.Checked)})
	}
	return out, nil
}

func (a *App) TrackPortal(ctx context.Context, in PortalChange) (Receipt, error) {
	term := strings.Join(strings.Fields(in.Term), " ")
	if !find.ValidPortalTerm(in.Field, term) {
		return Receipt{}, invalid("Use up to eight words in a job title or employer name.")
	}
	err := pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if e := q.LockRequest(ctx, find.PortalSource); e != nil {
			return e
		}
		if !in.Track {
			return q.RemovePortalTopic(ctx, db.RemovePortalTopicParams{Field: in.Field, Term: term})
		}
		topics, e := q.PortalTopics(ctx)
		if e != nil {
			return e
		}
		if slices.ContainsFunc(topics, func(x db.EuresTopic) bool { return x.Field == in.Field && strings.EqualFold(x.Term, term) }) {
			return nil
		}
		if len(topics) >= 64 {
			return invalid("Stop tracking a title or employer before adding another. Jobs tracks up to 64.")
		}
		portal := core.Board{Provider: "eures", Slug: "portal", Name: "EURES · Central portal"}
		if _, _, e = registerBoards(ctx, q, []core.Board{portal}, "selected"); e != nil {
			return e
		}
		if e = q.AddPortalTopic(ctx, db.AddPortalTopicParams{Field: in.Field, Term: term}); e != nil {
			return e
		}
		return q.WakePortal(ctx)
	})
	return Receipt{ID: find.PortalSource}, err
}

func portalCursor(ctx context.Context, q *db.Queries) (int32, *find.PortalQuery, error) {
	t, err := q.NextPortalTopic(ctx)
	if err != nil {
		return 0, nil, err
	}
	ids, err := q.PortalRechecks(ctx)
	if err != nil {
		return 0, nil, err
	}
	return t.ID, &find.PortalQuery{Field: t.Field, Term: t.Term, Page: int(t.Page), Recheck: ids}, nil
}

func commitPortal(ctx context.Context, q *db.Queries, topicID int32, query *find.PortalQuery, progress *find.PortalObservation) error {
	if query == nil || topicID == 0 {
		return find.ErrFeed
	}
	if err := q.FinishPortalTopic(ctx, db.FinishPortalTopicParams{ID: topicID, NextPage: int32(progress.NextPage), Total: int32(progress.Total)}); err != nil {
		return err
	}
	if len(query.Recheck) > 0 || len(progress.Gone) > 0 {
		if err := q.InspectPortal(ctx, db.InspectPortalParams{Gone: progress.Gone, InspectedIds: append(slices.Clone(query.Recheck), progress.Gone...)}); err != nil {
			return err
		}
	}
	if len(progress.Gone) > 0 {
		return q.CloseMissing(ctx, find.PortalSource)
	}
	return nil
}
