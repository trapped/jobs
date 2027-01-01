package app

import (
	"strconv"
	"testing"
	"time"

	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

// A public job page and a Workday summary can describe the very same
// requisition. Keep both observations and one visible revision history.
func TestSharedRequisition(t *testing.T) {
	a := testApp(t)
	tx, err := a.Pool.Begin(t.Context())
	require(t, err)
	defer func() { _ = tx.Rollback(t.Context()) }()
	q := db.New(tx)
	ctx := t.Context()
	token := strconv.FormatInt(time.Now().UnixNano(), 10)
	wd := "workday:paypal.wd1.jobs"
	const title = "Staff Engineer"
	const body = "Build resilient payments services with distributed engineering teams."
	save := func(ad find.Ad) db.Opening { t.Helper(); o, e := saveAd(ctx, q, ad); require(t, e); return o }
	for i, order := range []string{"detail", "summary", "legacy"} {
		native := "R" + token[len(token)-6:] + strconv.Itoa(i)
		summary := find.Ad{Job: core.Listing{Title: title, Company: "PayPal", Location: "Madrid", URL: "https://paypal.wd1.myworkdayjobs.com/jobs/job/Madrid/Staff-Engineer_" + native}, Native: native, Source: wd, Quality: 3}
		detail := summary
		detail.Job.URL = "https://paypal.eightfold.ai/careers/job/" + token + native[len(native)-1:]
		detail.Job.Description = body
		detail.Source = "tech:paypal"
		if order == "legacy" {
			// Old rows used their portal URL. Paired feeds must keep that
			// opening ID, including any saved references.
			old := find.Identity(summary.Job.URL)
			q.StoreAd(ctx, []db.StoreAdParams{{
				Canonical: old, Url: summary.Job.URL, NativeID: native,
				Listing: summary.Job, Source: wd, Quality: 3,
				TitleTerms: core.Fold(title), MatchTerms: core.Fold(title),
			}}).QueryRow(func(_ int, x db.StoreAdRow, e error) {
				require(t, e)
				if x.ID != old {
					t.Fatalf("expected old ID %s got %s", old, x.ID)
				}
			})
			if got := save(detail); got.ID != old || got.Source != detail.Source || got.Rev != 2 {
				t.Fatal(got)
			}
		}
		if order == "summary" {
			summaryID := save(summary).ID
			if summaryID != save(detail).ID {
				t.Fatal("new feed split a previously seen job")
			}
		}
		first := save(detail)
		got := save(summary)
		if got.ID != first.ID || got.Rev != first.Rev || got.Listing.Description != body || got.Source != detail.Source {
			t.Fatal(got)
		}
		var n int
		require(t, tx.QueryRow(ctx, `SELECT count(*) FROM postings WHERE opening=$1 AND missing=0`, got.ID).Scan(&n))
		if n != 2 {
			t.Fatal(n)
		}
		other := summary
		other.Source = "workday:someother.wd1.jobs"
		other.Job.URL = "https://someother.wd1.myworkdayjobs.com/jobs/job/Madrid/Staff-Engineer_" + native
		if save(other).ID == got.ID {
			t.Fatal("unrelated employer reused the requisition ID")
		}
		// Different requirements supersede even a recent detail.
		newTitle := summary
		newTitle.Job.Title = "Principal Engineer"
		if changed := save(newTitle); changed.ID != got.ID || changed.Source != wd || changed.Rev <= got.Rev || changed.Listing.Title != newTitle.Job.Title {
			t.Fatal(changed)
		}
		got = save(detail)
		_, err = tx.Exec(ctx, `UPDATE postings SET last_seen=now()-interval '37 hours' WHERE opening=$1 AND source=$2`, got.ID, detail.Source)
		require(t, err)
		if stale := save(summary); stale.ID != got.ID || stale.Source != wd || stale.Rev <= got.Rev || stale.Listing.Description != "" {
			t.Fatal(stale)
		}
		got = save(detail)
		// Once the detail is no longer current, the summary is authoritative.
		_, err = tx.Exec(ctx, `UPDATE postings SET missing=1 WHERE opening=$1 AND source=$2`, got.ID, detail.Source)
		require(t, err)
		next := save(summary)
		if next.ID != got.ID || next.Rev <= got.Rev || next.Source != wd || next.Listing.Description != "" {
			t.Fatal(next)
		}
	}
}
