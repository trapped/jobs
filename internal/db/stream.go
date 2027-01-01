package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// EachLiveTerm uses the sqlc projection and streams the result. Calling the
// generated slice collector here would keep every job in Go memory through
// the whole scan. Reuse the four scan targets, passing the values by copy.
// TestLiveTermStream compares the bindings with the generated method.
func (q *Queries) EachLiveTerm(ctx context.Context, p LiveTermsParams, visit func(LiveTermsRow)) error {
	rows, err := q.db.Query(ctx, liveTerms, p.NeedCompany, p.NeedLocation, p.Sources, p.ScopedBoards, p.ScopedEmployers, p.Qualifiers)
	if err != nil {
		return err
	}
	var r LiveTermsRow
	_, err = pgx.ForEachRow(rows, []any{&r.ID, &r.TitleTerms, &r.Company, &r.Location}, func() error {
		visit(r)
		return nil
	})
	return err
}
