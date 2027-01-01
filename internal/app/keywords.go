package app

import (
	"context"
	"slices"
	"sort"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
)

func keywordIDs(ctx context.Context, q *db.Queries, query *core.Query, p db.KeywordRowsParams, progress *meter) ([]string, error) {
	p.NeedBody, p.NeedCompany, p.NeedLocation = query.Description, query.Company, query.Location
	p.NeedPlaces = query.Places
	// Fold removes SQL wildcard and escape characters. Push down a small
	// set of necessary title alternatives before reading any descriptions,
	// companies or locations. Test still checks the entire expression and
	// matches() rechecks the independent TitleAny filter on hydrated jobs.
	if hints := query.RequiredTitleTerms(); len(hints) > 0 && (len(p.Qualifiers) == 0 || len(hints) < len(p.Qualifiers)) {
		p.Qualifiers = make([]string, len(hints))
		for i, s := range hints {
			p.Qualifiers[i] = "%" + s + "%"
		}
	}
	p.BatchSize = 8192
	if p.NeedBody {
		p.BatchSize = 512
	}
	var ids []string
	var inspected int
	report := func() {
		if progress != nil {
			progress.Scanned, progress.Candidates = inspected, len(ids)
			progress.show("catalog")
		}
	}
	visit := func(id, title, company, location, body string) {
		f := core.Fields{Title: title}
		if p.NeedBody {
			f.Description = strings.TrimSpace(strings.TrimPrefix(body, title))
		}
		if p.NeedCompany {
			f.Company = core.Fold(company)
		}
		query.SetLocation(&f, location)
		if query.Test(f) {
			ids = append(ids, id)
		}
		inspected++
		if inspected%int(p.BatchSize) == 0 {
			report()
		}
	}
	// One snapshot, no per-page seek through random IDs. The ranking pass
	// below rechecks the full predicate against each latest listing revision.
	if p.Search == "" && !p.NeedBody && !p.IncludeClosed && !slices.Contains(p.Sources, "manual") {
		err := q.EachLiveTerm(ctx, db.LiveTermsParams{
			NeedCompany: p.NeedCompany, NeedLocation: p.NeedLocation, Sources: p.Sources,
			ScopedBoards: p.ScopedBoards, ScopedEmployers: p.ScopedEmployers, Qualifiers: p.Qualifiers,
		}, func(r db.LiveTermsRow) { visit(r.ID, r.TitleTerms, r.Company, r.Location, "") })
		if err != nil {
			return nil, err
		}
		report()
		return ids, nil
	}
	for {
		rows, err := q.KeywordRows(ctx, p)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.Eligible {
				visit(row.ID, row.TitleTerms, row.Company, row.Location, row.Body)
			}
		}
		if len(rows) < int(p.BatchSize) {
			report()
			return ids, nil
		}
		p.AfterID = rows[len(rows)-1].ID
	}
}

type relatedWindow struct {
	limited  bool
	listings map[string]core.Listing
}

// Both paths return ready-to-publish COPY rows. Only the bounded related-role
// window needs full listings for model review. Exact matches can span the
// catalog, so hydrate them in groups and retain only the revision and fit.
func matches(ctx context.Context, q *db.Queries, s db.Search, query *core.Query, progress *meter) ([]db.SaveMatchesParams, relatedWindow, error) {
	f := s.Criteria
	var scope boardScope
	var qualifiers []string
	// Resolve membership on every run. A saved portfolio follows newly
	// verified employers without expanding into a fixed list of board IDs.
	if f.Portfolio != "" {
		var err error
		scope, err = portfolioScope(ctx, q, f.Portfolio)
		if err != nil || len(scope.sources) == 0 {
			return nil, relatedWindow{}, err
		}
	} else if f.OnlyBoards {
		boards, err := resolveOracle(ctx, q, f.Boards)
		if err != nil {
			return nil, relatedWindow{}, err
		}
		for _, b := range boards {
			scope.sources = append(scope.sources, b.Provider+":"+b.Slug)
		}
	}
	for _, t := range core.Terms(f.TitleAny) {
		qualifiers = append(qualifiers, "% "+core.Fold(t)+" %")
	}
	var items []db.SaveMatchesParams
	var related relatedWindow
	add := func(o db.OnBoardRow) {
		if query != nil && strings.TrimSpace(f.TitleAny) != "" && !core.TitleMatches(o.Listing.Title, f.TitleAny) {
			return
		}
		fit := core.MatchQuery(o.Listing, f, "local", "", query)
		if f.StrictLocation && strings.TrimSpace(f.Location) != "" && fit.LocationHit == "" {
			return
		}
		if query != nil && !fit.RoleHit {
			return
		}
		if related.listings != nil {
			related.listings[o.ID] = o.Listing
		}
		items = append(items, db.SaveMatchesParams{SearchID: s.ID, SearchRev: s.Rev, Opening: o.ID, OpeningRev: o.Rev, Fit: fit})
	}
	if query != nil {
		ids, err := keywordIDs(ctx, q, query, db.KeywordRowsParams{Sources: scope.sources, ScopedBoards: scope.boards, ScopedEmployers: scope.employers, Qualifiers: qualifiers}, progress)
		if err != nil {
			return nil, relatedWindow{}, err
		}
		progress.show("ranking")
		// The card projection has one row per ID. The paged fallback also
		// advances on a unique ID, and the fuzzy query deduplicates with UNION.
		items = make([]db.SaveMatchesParams, 0, len(ids))
		for chunk := range slices.Chunk(ids, 128) {
			rows, err := q.KeywordOpenings(ctx, chunk)
			if err != nil {
				return nil, relatedWindow{}, err
			}
			for _, o := range rows {
				add(db.OnBoardRow(o))
			}
			progress.Evaluated += len(chunk)
			progress.Matched = len(items)
			progress.show("ranking")
		}
	} else {
		terms := core.Terms(f.Role)
		var patterns, roles []string
		for i, term := range terms {
			terms[i] = core.Fold(term)
			roles = append(roles, "% "+terms[i]+" %")
			for _, w := range strings.Fields(terms[i]) {
				if len(w) >= 3 && !slices.Contains(patterns, "% "+w+" %") {
					patterns = append(patterns, "% "+w+" %")
				}
			}
		}
		patterns = append(patterns, roles...)
		if f.TitleOnly {
			patterns = roles
		}
		rows, err := q.OnBoard(ctx, db.OnBoardParams{Patterns: patterns, Roles: roles, Query: strings.Join(terms, " OR "), Sources: scope.sources, ScopedBoards: scope.boards, ScopedEmployers: scope.employers, Qualifiers: qualifiers, TitleOnly: f.TitleOnly})
		if err != nil {
			return nil, relatedWindow{}, err
		}
		related.limited = len(rows) == 1000
		items = make([]db.SaveMatchesParams, 0, len(rows))
		if f.Assist {
			related.listings = make(map[string]core.Listing, len(rows))
		}
		progress.Scanned, progress.Candidates = len(rows), len(rows)
		progress.show("ranking")
		for group := range slices.Chunk(rows, 128) {
			for _, o := range group {
				add(o)
			}
			progress.Evaluated += len(group)
			progress.Matched = len(items)
			progress.show("ranking")
		}
	}
	if query == nil && f.Assist {
		sort.SliceStable(items, func(i, j int) bool { return items[i].Fit.Score > items[j].Fit.Score })
	}
	return items, related, nil
}
