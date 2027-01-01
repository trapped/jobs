package app

import (
	"testing"
	"time"
)

func TestProgressFollowsRun(t *testing.T) {
	var e evaluations
	start := time.Now().Add(-30 * time.Second)
	snap := func(id, status string, boards ...BoardReport) *SearchProgress {
		return e.snapshot(id, status, start, boards)
	}
	if s := snap("a", "queued"); s.Stage != "queued" || s.Elapsed < 30 {
		t.Fatal(s)
	}
	if s := snap("a", "running", BoardReport{Current: true}, BoardReport{}); s.Stage != "boards" {
		t.Fatal(s)
	}
	if s := snap("a", "running", BoardReport{Current: true}); s.Stage != "catalog" {
		t.Fatal(s)
	}
	m := e.start("a")
	m.Candidates, m.Scanned = 384, 15278
	m.show("ranking")
	s := snap("a", "running")
	if s.Stage != "ranking" || s.Scanned != 15278 || s.Candidates != 384 || s.Matched != 0 {
		t.Fatal(s)
	}
	m.Evaluated = 128
	m.Matched = 19
	m.show("ranking")
	other := snap("b", "running")
	if s.Evaluated != 0 || other.Candidates != 0 || other.Stage != "catalog" {
		t.Fatal(s, other)
	}
	if snap("a", "done") != nil || snap("a", "failed") != nil {
		t.Fatal("terminal run still reporting")
	}
	m.close()
	if len(e.live) != 0 || snap("a", "running").Scanned != 0 {
		t.Fatal("stale progress after retry")
	}
}
