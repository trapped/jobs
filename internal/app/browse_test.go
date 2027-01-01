package app

import (
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/trapped/jobs/internal/db"
)

// Compare the indexed path with a fresh count and sort, including when a
// new source is dirty or a previously cached cutoff has been reached.
func TestBrowseCountsAndVisibility(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, err := a.Pool.Begin(ctx)
	require(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	exec := func(sql string, args ...any) { t.Helper(); _, e := tx.Exec(ctx, sql, args...); require(t, e) }
	person := uuid.NewString()
	first, other := "tech:"+person, "lever:"+person
	sources := []string{first, other}
	exec(`INSERT INTO profiles(id,candidate) VALUES($1,'{}')`, person)
	exec(`INSERT INTO openings(id,source,quality,listing,title_terms,match_terms,first_seen,last_seen,expires)
 SELECT $1::text||n,CASE WHEN n%5=0 THEN $3 ELSE $2 END,3,
 jsonb_build_object('title','Engineer '||n,'company',CASE WHEN n%2=0 THEN 'Brand' ELSE 'Parent' END),
 'engineer','engineer',now()-n*interval '1 minute',now()-interval '2 hours',
 CASE WHEN n=17 THEN (now() AT TIME ZONE 'UTC')::date END FROM generate_series(1,63) n`, person, first, other)
	exec(`INSERT INTO applications(profile,opening,stage,profile_rev,opening_rev,packet,next_action)
 VALUES ($1,$1||'1','dismissed',1,1,'{}','Hidden'),($1,$1||'2','saved',1,1,'{}','Later')`, person)
	// Simulate deployment onto an existing card table.
	exec(`UPDATE catalog_build SET counted=false`)
	exec(`DELETE FROM catalog_totals WHERE source=$1`, first)
	before, e := q.Browse(ctx, db.BrowseParams{Sources: sources})
	require(t, e)
	if len(before) != 0 {
		t.Fatal("uninitialized counts used")
	}
	require(t, q.PrimeTotals(ctx))
	check := func(expected int64) {
		t.Helper()
		for _, p := range []db.BrowseParams{
			{Sources: sources}, {Sources: []string{first}, Person: person, SkipRows: 40}, {Sources: sources, Person: person}, {Sources: sources, Person: person, SkipRows: 40},
			{Sources: sources, Person: person, ScopedBoards: []string{first}, ScopedEmployers: []string{"Brand"}},
			{Person: person},
		} {
			want, e := q.Latest(ctx, db.LatestParams{Sources: p.Sources, Person: p.Person, SkipRows: p.SkipRows, ScopedBoards: p.ScopedBoards, ScopedEmployers: p.ScopedEmployers})
			require(t, e)
			page, e := catalogPage(ctx, q, db.ResultsParams{SourceFilter: p.Sources, Person: p.Person, SkipRows: p.SkipRows, ScopedBoards: p.ScopedBoards, ScopedEmployers: p.ScopedEmployers}, nil)
			require(t, e)
			if !reflect.DeepEqual(page, want) {
				t.Fatal("inconsistent page or profile state", p)
			}
			got, e := q.Browse(ctx, p)
			require(t, e)
			if len(got) != len(want) || len(got) == 0 {
				t.Fatal(p, len(got), len(want))
			}
			if p.Person == "" && got[0].Total != expected {
				t.Fatalf("expected %d, got %d", expected, got[0].Total)
			}
			for i, r := range got {
				if !reflect.DeepEqual(db.LatestRow(r), want[i]) {
					t.Fatalf("page %d row %d differs. totals %d vs %d", p.SkipRows, i, r.Total, want[i].Total)
				}
			}
		}
	}
	check(63)
	require(t, q.FillTotals(ctx, sources))
	check(63)
	var imminent bool
	require(t, tx.QueryRow(ctx, `SELECT valid_until=((now() AT TIME ZONE 'UTC')::date+1)::timestamp AT TIME ZONE 'UTC' FROM catalog_totals WHERE source=$1`, first).Scan(&imminent))
	if !imminent {
		t.Fatal("the last application day must be inclusive")
	}
	exec(`UPDATE catalog_totals SET visible=9999,valid_until=now() WHERE source=$1`, first)
	check(63)
	exec(`UPDATE openings SET closed=true WHERE id=$1`, person+"3")
	exec(`UPDATE openings SET unlisted=true WHERE id=$1`, person+"4")
	exec(`UPDATE openings SET last_seen=now()-interval '15 days' WHERE id=$1`, person+"5")
	exec(`UPDATE openings SET source=$2 WHERE id=$1`, person+"8", other)
	check(60)
	require(t, q.FillTotals(ctx, sources))
	check(60)
	exec(`UPDATE openings SET last_seen=now() WHERE id=$1`, person+"5")
	exec(`UPDATE openings SET closed=false WHERE id=$1`, person+"3")
	exec(`UPDATE openings SET title_terms='talent pool' WHERE id=$1`, person+"6")
	check(61)
	require(t, q.FillTotals(ctx, sources))
	exec(`DELETE FROM openings WHERE id=$1`, person+"5")
	check(60)
}

func TestRefreshCountsSkipsInFlightChanges(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	source := "lever:" + uuid.NewString()
	q := db.New(a.Pool)
	require(t, a.refreshTotals(ctx, q))
	_, e := a.Pool.Exec(ctx, `INSERT INTO catalog_totals(source,visible,valid_until)VALUES($1,0,'-infinity')`, source)
	require(t, e)
	defer func() { _, _ = a.Pool.Exec(ctx, `DELETE FROM catalog_totals WHERE source=$1`, source) }()
	tx, e := a.Pool.Begin(ctx)
	require(t, e)
	defer func() { _ = tx.Rollback(ctx) }()
	_, e = tx.Exec(ctx, `INSERT INTO openings(id,source,listing,quality,title_terms,match_terms)
 VALUES($1,$1,'{"title":"Teacher"}',3,'teacher','teacher')`, source)
	require(t, e)
	pending, e := q.LockTotals(ctx)
	require(t, e)
	if slices.Contains(pending, source) {
		t.Fatal("started recount before the writer committed")
	}
	got, e := db.New(tx).Browse(ctx, db.BrowseParams{Sources: []string{source}})
	require(t, e)
	if len(got) != 1 || got[0].Total != 1 {
		t.Fatal("transaction did not observe its own write")
	}
}
