package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

// Older saved searches and newly discovered addresses can use a public
// Oracle handle. Keep the saved spelling and resolve it for each read.
func resolveOracle(ctx context.Context, q *db.Queries, boards []core.Board) ([]core.Board, error) {
	var sources []string
	for _, b := range boards {
		if b.Provider == "oracle" {
			sources = append(sources, "oracle:"+b.Slug)
		}
	}
	if len(sources) == 0 {
		return boards, nil
	}
	aliases, e := q.OracleAliases(ctx, sources)
	if e != nil {
		return nil, e
	}
	if len(aliases) == 0 {
		return boards, nil
	}
	bySource := map[string]string{}
	for _, a := range aliases {
		bySource[a.Source] = a.Slug
	}
	out := slices.Clone(boards)
	for i, b := range out {
		if slug := bySource[b.Provider+":"+b.Slug]; slug != "" {
			out[i].Slug = slug
		}
	}
	return out, nil
}

// Transfer the address, never its scan state. A known target retains its
// own cursor, name, lease and provider pause. A new one is read immediately.
// Keep the original address on the run receipt for idempotent workflow retries.
func (a *App) adoptOracleSite(ctx context.Context, row db.CrawlBoard, slug, run string) error {
	board := core.Board{Provider: "oracle", Slug: slug}
	if row.Provider != "oracle" || !find.ValidBoard(board) || !strings.HasPrefix(slug, row.Slug[:strings.LastIndexByte(row.Slug, '.')+1]) {
		return find.ErrFeed
	}
	var claim db.CrawlBoard
	err := pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if e := q.LockRegistry(ctx); e != nil {
			return e
		}
		// Existing operator labels take precedence over a newly found alias.
		origin := row.Origin
		if origin == "selected" {
			origin = "directory"
		}
		if _, e := addBoards(ctx, q, []core.Board{board}, origin); e != nil {
			return e
		}
		target := "oracle:" + slug
		n, e := q.LinkOracleSite(ctx, db.LinkOracleSiteParams{Source: row.Source, Target: target, Lease: row.Lease})
		if e != nil {
			return e
		}
		if n != 1 {
			return conflict
		}
		active, e := q.BoardRecord(ctx, target)
		if e != nil {
			return e
		}
		if run == "" && (active.Due.InfinityModifier == pgtype.Infinity || active.Checked.Valid) {
			return nil
		}
		claim, e = q.ClaimBoard(ctx, db.ClaimBoardParams{Target: target, Lease: uuid.NewString()})
		if errors.Is(e, pgx.ErrNoRows) {
			if run == "" {
				return nil
			}
			return boardWait(ctx, q, run, row.Source, target)
		}
		return e
	})
	if err != nil || claim.Source == "" {
		return err
	}
	return a.readBoardFor(ctx, claim, run, row.Source)
}
