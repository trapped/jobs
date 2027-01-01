package app

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

// Exercise the same board lease, persistence and source filters as the
// scheduled worker. Never run this fixture against the external portal.
func TestPortalRotationAndRechecks(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	q := db.New(a.Pool)
	exec := func(sql string, args ...any) { t.Helper(); _, err := a.Pool.Exec(ctx, sql, args...); require(t, err) }
	const source = find.PortalSource
	const id = "Uk9MRS03NjUgMzM"
	const topic = "Mill Test Engineer"
	const listing = `{"id":"Uk9MRS03NjUgMzM","reference":"ROLE-765","connectionPointId":33,"source":"PES","creationDate":1735689600000,"preferredLanguage":"en","jvProfiles":{"en":{"title":"Mill Test Engineer","numberOfPosts":1,"description":"Validate process machinery and transfer the designs to production.","locations":[{"countryCode":"be","cityName":"Gent"}],"employer":{"name":"Test Machinery"}}}}`
	c := PortalChange{"title", topic, true}
	// Tracking the first term must create the board in an empty installation.
	var e error
	defer func() {
		_, _ = a.Pool.Exec(context.WithoutCancel(ctx), `DELETE FROM eures_topics WHERE term='Mill Test Engineer';
   DELETE FROM crawl_boards WHERE source='eures:portal';
   DELETE FROM revisions WHERE opening IN (SELECT opening FROM postings WHERE source='eures:portal' AND native_id='Uk9MRS03NjUgMzM');
   DELETE FROM postings WHERE source='eures:portal' AND native_id='Uk9MRS03NjUgMzM';
   DELETE FROM openings WHERE source='eures:portal' AND listing->>'title'='Mill Test Engineer'`)
	}()
	if _, e = a.TrackPortal(ctx, PortalChange{"title", "https://jobs.example", true}); e == nil {
		t.Fatal("unbounded input")
	}
	for range 2 {
		_, e = a.TrackPortal(ctx, c)
		require(t, e)
	}
	first, e := q.NextPortalTopic(ctx)
	require(t, e)
	if first.Term != topic || first.Page != 1 {
		t.Fatal(first)
	}
	state := 200
	a.Find.Public.Transport = feed(func(r *http.Request) (*http.Response, error) {
		code := 200
		body := `{"numberRecords":11,"jvs":[{"id":"Uk9MRS03NjUgMzM","title":"Mill Test Engineer"}]}`
		if r.Method == "POST" {
			if state != 200 {
				body = `{"numberRecords":0,"jvs":[]}`
			}
			if state == 429 {
				code = state
			}
		} else {
			if r.Method != "GET" || !strings.HasSuffix(r.URL.Path, "/"+id) {
				t.Fatal(r.URL)
			}
			code, body = state, listing
		}
		return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	read := func() {
		t.Helper()
		row, err := q.ClaimBoard(ctx, db.ClaimBoardParams{Target: source, Lease: uuid.NewString()})
		require(t, err)
		require(t, a.readBoard(ctx, row, ""))
	}
	read()
	var valid bool
	require(t, a.Pool.QueryRow(ctx, `SELECT page=2 AND checked IS NOT NULL AND total=11 FROM eures_topics WHERE term=$1`, topic).Scan(&valid))
	if !valid {
		t.Fatal("position not saved")
	}
	for _, filter := range []string{"eures", source, "eures:job-days"} {
		ws, err := a.Workspace(ctx, Selection{View: "discover", Source: filter, Term: `title:"mill test engineer" location:Belgium`})
		require(t, err)
		if filter == "eures:job-days" {
			if ws.Total != 0 {
				t.Fatal("wrong board")
			}
		} else if ws.Total != 1 || len(ws.PortalTopics) == 0 || ws.Jobs[0].Source != source || ws.Jobs[0].Job.Company != "Test Machinery" {
			t.Fatal(filter, ws.Total)
		}
	}
	state = 404
	// Disappearing from the search window must not count as a withdrawal.
	read()
	check := func(missing int, closed bool) {
		t.Helper()
		require(t, a.Pool.QueryRow(ctx, `SELECT p.missing=$1 AND o.closed=$2 AND o.unlisted=($1>0) FROM postings p JOIN openings o ON p.opening=o.id WHERE p.source=$3 AND p.native_id=$4`, missing, closed, source, id).Scan(&valid))
		if !valid {
			t.Fatalf("expected %d negative details, closed %v", missing, closed)
		}
	}
	check(0, false)
	again, e := a.Workspace(ctx, Selection{View: "discover", Source: source, Term: `title:"mill test engineer"`})
	require(t, e)
	if len(again.Jobs) != 1 || again.Jobs[0].Unconfirmed {
		t.Fatal("unrelated search aged a current vacancy")
	}
	stale := func() {
		exec(`UPDATE postings SET inspected=NULL,last_seen=now()-interval '2 days' WHERE source=$1 AND native_id=$2`, source, id)
	}
	stale()
	read()
	check(1, false)
	read()
	check(1, false)
	stale()
	read()
	check(2, true)
	state = 429
	read()
	row, err := q.BoardRecord(ctx, source)
	require(t, err)
	if !row.RetryAfter.Valid || row.Complete || row.Failures != 1 {
		t.Fatal("forgot provider limit")
	}
	c.Track = false
	_, e = a.TrackPortal(ctx, c)
	require(t, e)
	require(t, a.Pool.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM eures_topics WHERE term=$1)`, topic).Scan(&valid))
	if !valid {
		t.Fatal("topic still followed")
	}
}

func TestRelatedPortalOffersKeepSeparateHistories(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, e := a.Pool.Begin(ctx)
	require(t, e)
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := db.New(tx)
	body := strings.Repeat("Specify process instrumentation for industrial plant installations. ", 6)
	const city = "Gent, Belgium"
	store := func(title, location, description string) string {
		t.Helper()
		id := uuid.NewString()
		ad := find.Ad{Source: find.PortalSource, Native: id, Quality: 3, Job: core.Listing{
			URL:   "https://europa.eu/eures/portal/jv-se/jv-details/" + id + "?lang=en",
			Title: title, Company: "Gent Instruments", Location: location, Description: description,
		}}
		row, err := saveAd(ctx, q, ad)
		require(t, err)
		return row.ID
	}
	first := store("Proposal Engineer", city, body)
	second := store("Junior Proposal Engineer", city, body)
	store("Proposal Engineer", "Paris, France", body)
	store("Proposal Engineer", city, body+" Different responsibilities.")
	other := store("Proposal Engineer", city, body)
	_, e = tx.Exec(ctx, "UPDATE openings SET unlisted=true WHERE id=$1", other)
	require(t, e)
	person := uuid.NewString()
	_, e = tx.Exec(ctx, "INSERT INTO profiles(id,candidate) VALUES($1,'{}')", person)
	require(t, e)
	_, e = tx.Exec(ctx, "INSERT INTO applications(profile,opening,stage,profile_rev,opening_rev,packet) VALUES($1,$2,'saved',1,1,'{}')", person, second)
	require(t, e)
	read := func(profile string) []db.RelatedPortalOffersRow {
		t.Helper()
		rows, err := q.RelatedPortalOffers(ctx, db.RelatedPortalOffersParams{Person: profile, CurrentID: first, Place: city, Body: body})
		require(t, err)
		return rows
	}
	if got := read(person); len(got) != 1 || got[0].ID != second || got[0].Stage != "saved" || got[0].Title != "Junior Proposal Engineer" {
		t.Fatal(got)
	}
	if got := read(""); len(got) != 1 || got[0].Stage != "" {
		t.Fatal(got)
	}
	_, e = tx.Exec(ctx, "UPDATE applications SET stage='dismissed' WHERE profile=$1", person)
	require(t, e)
	if len(read(person)) != 0 || len(read("")) != 1 {
		t.Fatal("dismissal crossed profiles")
	}
	_, e = tx.Exec(ctx, "UPDATE openings SET expires=CURRENT_DATE-2 WHERE id=$1", second)
	require(t, e)
	if len(read("")) != 0 {
		t.Fatal("showed expired related listing")
	}
}

func TestPortalFailureBackoff(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	tx, e := a.Pool.Begin(ctx)
	require(t, e)
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := db.New(tx)
	_, e = addBoards(ctx, q, []core.Board{{Provider: "eures", Slug: "portal"}}, "directory")
	require(t, e)
	var topic int32
	require(t, tx.QueryRow(ctx, `INSERT INTO eures_topics(field,term,page,due)
	 VALUES ('title','Deferred Test Role',5,'-infinity') RETURNING id`).Scan(&topic))
	require(t, q.DelayPortalTopic(ctx, db.DelayPortalTopicParams{ID: topic, PortalBusy: true}))
	var valid bool
	require(t, tx.QueryRow(ctx, "SELECT page=5 AND checked IS NULL AND due=now()+interval '15 minutes' FROM eures_topics WHERE id=$1", topic).Scan(&valid))
	if !valid {
		t.Fatal("failed topic advanced or lost its retry")
	}
	for _, minutes := range []int{2, 10, 60} {
		row, err := q.ClaimBoard(ctx, db.ClaimBoardParams{Target: find.PortalSource, Lease: uuid.NewString()})
		require(t, err)
		n, err := q.FinishBoard(ctx, db.FinishBoardParams{Source: row.Source, Lease: row.Lease, PortalBusy: true})
		require(t, err)
		require(t, tx.QueryRow(ctx, `SELECT due=now()+make_interval(mins=>$2) FROM crawl_boards WHERE source=$1`, row.Source, minutes).Scan(&valid))
		if n != 1 || !valid {
			t.Fatal("expected minutes", minutes)
		}
	}
}
