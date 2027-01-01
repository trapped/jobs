package app

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/trapped/jobs/internal/ai"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/find"
)

// These opt-in probes use synthetic fixtures only. No account or employer writes.
func TestConnectors(t *testing.T) {
	if os.Getenv("JOBS_PROBE") != "synthetic" {
		t.Skip("requires explicit synthetic integration environment")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	t.Run("ConfiguredModel", func(t *testing.T) {
		a, e := ai.New(os.Getenv("BIFROST_URL"), os.Getenv("BIFROST_API_KEY"), os.Getenv("BIFROST_CA"), os.Getenv("JOBS_AI_MODEL"), true)
		if e != nil || a == nil {
			t.Fatal("Bifrost not configured")
		}
		a.Record = func(_ context.Context, v ai.Trace) {
			t.Logf("%s %s %v input=%d cached=%d output=%d", v.Route, v.Outcome, v.Duration, v.Usage.Input, v.Usage.Details.Cached, v.Usage.Output)
		}
		result, path := a.Rank(ctx, ai.Evidence{Role: "Nurse", Titles: []string{"Registered nurse", "Head of accounting"}})
		if path != "decisions" || len(result) != 2 || result[0] != "match" || result[1] != "different" {
			t.Errorf("route %s results %v", path, result)
		}
		letter, e := a.Draft(ctx, core.Listing{Title: "Exhibit designer", Company: "Fictional museum", Description: "Design exhibits for children."}, "Created two interactive exhibits for a science centre.")
		if e != nil || len(letter) < 25 {
			t.Errorf("draft: %v", e)
		}
	})
	t.Run("Browserless", func(t *testing.T) {
		b, e := NewBrowser(os.Getenv("JOBS_BROWSERLESS_URL"), os.Getenv("JOBS_BROWSERLESS_TOKEN"))
		if e != nil || b == nil {
			t.Fatal("Browserless not configured")
		}
		pdf, e := b.PDF(ctx, Letter{"Sample Candidate", "Example city", "A synthetic paragraph with accents. À bientôt! <script>throw 1</script>"})
		if e != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
			t.Fatalf("render: %v", e)
		}
		t.Logf("PDF bytes=%d", len(pdf))
	})
	t.Run("Search", func(t *testing.T) {
		c := find.New(os.Getenv("SEARXNG_URL"))
		b, e := c.Discover(ctx, 0)
		if e != nil {
			t.Fatal(e)
		}
		t.Logf("board candidates=%d", len(b))
	})
}
