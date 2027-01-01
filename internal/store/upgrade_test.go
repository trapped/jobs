package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/trapped/jobs/internal/db"
)

func TestUpgradeToBoardCatalog(t *testing.T) {
	raw := os.Getenv("JOBS_TEST_DATABASE_URL")
	if testing.Short() || raw == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil || !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("requires a disposable *_test database")
	}
	schema := pgx.Identifier{"upgrade_" + strings.ReplaceAll(uuid.NewString(), "-", "")}.Sanitize()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	ctx := t.Context()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec("CREATE SCHEMA " + schema)
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := pool.Exec(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	exec("CREATE TABLE jobs_migrations(file text primary key,digest bytea not null)")
	for _, name := range []string{"001.sql", "002.sql", "003.sql", "004.sql"} {
		body, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(body))
		sum := sha256.Sum256(body)
		exec("INSERT INTO jobs_migrations VALUES($1,$2)", name, sum[:])
	}
	exec(`INSERT INTO searches(id,criteria,active_run,pinned) VALUES
 ('s1','{"role":"Engineer","web":true,"boards":[{"provider":"workday","slug":"one.wd5.Public","backup":"old","name":"One"},{"provider":"smartrecruiters","slug":"ClientDemoSandbox255"},{"provider":"oracle","slug":"one.fa.us2.India","name":"One India"}]}','r2',true),
 ('s2','{"role":"Engineer","web":true,"boards":null}','r3',false);
 INSERT INTO runs(id,search_id,search_rev,status) VALUES('r1','s1',1,'done'),('r2','s1',1,'partial'),('r3','s2',1,'done');
 INSERT INTO run_sources(run_id,source,report,checked,observed,next_offset,retry_after) VALUES
 ('r1','workday:one.wd5.Public','',now()-interval '2 days',10,0,null),
 ('r2','workday:one.wd5.Public','Limited',now(),80,80,now()+interval '2 days'),
 ('r2','smartrecruiters:ClientDemoSandbox255','',now(),1,0,null),
 ('r2','oracle:one.fa.us2.India','Limited',now(),800,800,now()+interval '2 days'),
 ('r3','web','',now(),12,0,null);
 INSERT INTO openings(id,source,quality,listing,title_terms) VALUES
 ('unscoped','oracle:one.fa.us2.India',3,'{"title":"Engineer","company":"One US"}','engineer'),
 ('bad','web',1,'{"title":"job seeker FAQ"}','job seeker faq'),
 ('good','workday:one.wd5.Public',3,'{"title":"Engineer","company":"Firm","location":"Visp","areas":"CH"}','engineer'),
 ('manual','manual',2,'{"title":"Engineer"}','engineer'),
 ('demo','smartrecruiters:ClientDemoSandbox255',3,'{"title":"Chemical Engineer"}','chemical engineer'),
 ('form','ashby:example',3,'{"title":"General Application"}','general application'),
 ('pool','greenhouse:example',3,'{"title":"Didn’t find the right position?"}','didn t find the right position'),
 ('placeholder','smartrecruiters:example',3,'{"title":"Test job2"}','test job2'),
 ('unsolicited','lever:example',3,'{"title":"Spontanbewerbung Schweiz"}','spontanbewerbung schweiz');
 INSERT INTO revisions(opening,rev,listing) SELECT id,rev,listing FROM openings;
 INSERT INTO matches(search_id,search_rev,opening,opening_rev,fit) VALUES ('s1',1,'bad',1,'{}'),('s1',1,'good',1,'{}');`)
	for range 2 {
		if err = Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	q := db.New(pool)
	board, err := q.BoardRecord(ctx, "workday:one.wd5.Public")
	if err != nil || board.NextOffset != 80 || !board.Verified.Valid || board.Name != "One" || board.Due.Time.Before(board.RetryAfter.Time) {
		t.Fatal(board, err)
	}
	site, err := q.BoardRecord(ctx, "oracle:one.fa.us2.India")
	if err != nil || site.Name != "One India" || site.Verified.Valid || site.NextOffset != 0 || !site.RetryAfter.Valid || site.Due.Time.Before(site.RetryAfter.Time) {
		t.Fatal(site, err)
	}
	if o, e := q.Opening(ctx, "unscoped"); e != nil || o.Closed || o.Rev != 1 {
		t.Fatal("unconfirmed history lost", o, e)
	}
	demo, err := q.BoardRecord(ctx, "smartrecruiters:ClientDemoSandbox255")
	if err != nil || !demo.Nonproduction {
		t.Fatal(demo, err)
	}
	if _, err = pool.Exec(ctx, "UPDATE crawl_boards SET due=now() WHERE nonproduction"); err != nil {
		t.Fatal(err)
	}
	if _, err = q.ClaimBoard(ctx, db.ClaimBoardParams{Target: demo.Source, Lease: "blocked"}); err != pgx.ErrNoRows {
		t.Fatal("demo board was eligible", err)
	}
	if got, e := q.BrowseBoards(ctx, db.BrowseBoardsParams{Provider: "smartrecruiters", State: "all"}); e != nil || len(got) != 0 {
		t.Fatal("demo shown", got, e)
	}
	if _, err = q.Opening(ctx, "bad"); err != pgx.ErrNoRows {
		t.Fatal("historical snippet served", err)
	}
	rows, err := q.Results(ctx, db.ResultsParams{View: "discover", Bucket: "all", Search: "s1"})
	if err != nil || len(rows) != 1 || rows[0].ID != "good" {
		t.Fatal(rows, err)
	}
	rows, err = q.Results(ctx, db.ResultsParams{View: "discover", Bucket: "all"})
	if err != nil || len(rows) != 1 || rows[0].ID != "good" {
		t.Fatal(rows, err)
	}
	// An older installation must be searchable while its label fields
	// are still empty. A retry has nothing left to rewrite.
	for _, want := range []int64{8, 0} {
		keywords, err := q.KeywordRows(ctx, db.KeywordRowsParams{BatchSize: 512, NeedCompany: true, NeedLocation: true})
		if err != nil || len(keywords) != 1 || keywords[0].Company != "Firm" || keywords[0].Location != "Visp CH" {
			t.Fatal("search projection disagrees with the stored listing", keywords, err)
		}
		if n, e := q.BackfillFields(ctx); e != nil || n != want {
			t.Fatal("unexpected backfill", n, want, e)
		}
	}
	var receipts int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM openings").Scan(&receipts); err != nil || receipts != 9 {
		t.Fatal("lost prior data", receipts, err)
	}
	var retired int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM openings o WHERE closed AND rev=2
 AND (SELECT count(*) FROM revisions r WHERE r.opening=o.id)=2`).Scan(&retired); err != nil || retired != 5 {
		t.Fatal("expected to retire forms and a demo without losing revision history", retired, err)
	}
	// Simulate the earlier seed and a subsequent user edit. Upgrades must
	// leave both the seed choice and the recorded checksum alone.
	exec("UPDATE jobs_migrations SET digest=decode($1,'hex') WHERE file='021.sql'", oldPortalSeed)
	exec("INSERT INTO eures_topics(field,term,page) VALUES ('title','Librarian',4)")
	for range 2 {
		if err := Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	var preserved bool
	if err := pool.QueryRow(ctx, `SELECT encode(digest,'hex')=$1 AND
   (SELECT count(*) FROM eures_topics WHERE field<>'latest')=1 AND
   EXISTS(SELECT FROM eures_topics WHERE term='Librarian' AND page=4)
   FROM jobs_migrations WHERE file='021.sql'`, oldPortalSeed).Scan(&preserved); err != nil || !preserved {
		t.Fatal("prior digest or selected topics changed", err)
	}
	// This schema is disposable. Simulate an existing database created
	// with a different migration and confirm startup leaves it intact.
	exec("UPDATE jobs_migrations SET digest = 'alternate' WHERE file='021.sql'")
	if err := Migrate(ctx, pool); !errors.Is(err, ErrMigrationMismatch) {
		t.Fatal("accepted a different migration", err)
	}
	var unchanged bool
	if err := pool.QueryRow(ctx, "SELECT digest='alternate' FROM jobs_migrations WHERE file='021.sql'").Scan(&unchanged); err != nil || !unchanged {
		t.Fatal("rewrote an existing migration digest", err)
	}
}

func TestOnlyKnownPortalMigrationPairIsCompatible(t *testing.T) {
	body, err := migrations.ReadFile("migrations/021.sql")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	previous, err := hex.DecodeString(oldPortalSeed)
	if err != nil {
		t.Fatal(err)
	}
	if !migrationMatches("021.sql", previous, sum) || !migrationMatches("021.sql", sum[:], sum) {
		t.Fatal("expected a recognized migration")
	}
	if migrationMatches("020.sql", previous, sum) || migrationMatches("021.sql", previous[:31], sum) ||
		migrationMatches("021.sql", previous, sha256.Sum256(append(body, ' '))) {
		t.Fatal("accepted a different migration")
	}
	previous[0] ^= 1
	if migrationMatches("021.sql", previous, sum) {
		t.Fatal("accepted altered digest")
	}
}
