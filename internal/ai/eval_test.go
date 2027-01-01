package ai

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// Fixed synthetic evidence. Keep this out of normal CI. The paired run costs
// four to six requests, including any rescued batches. Report each path
// separately so a successful fallback never inflates direct coverage.
func TestRouteComparison(t *testing.T) {
	if os.Getenv("JOBS_EVAL") != "synthetic" {
		t.Skip("consumes gateway quota")
	}
	c, err := New(os.Getenv("BIFROST_URL"), os.Getenv("BIFROST_API_KEY"), os.Getenv("BIFROST_CA"), os.Getenv("JOBS_AI_MODEL"), true)
	if err != nil || c == nil {
		t.Fatal("requires a configured test gateway")
	}
	for _, tc := range []struct {
		name  string
		input Evidence
		want  []string
	}{
		{"care", Evidence{"Registered nurse", []string{"Staff RN", "Head of accounting", "Nursing assistant"}}, []string{"match", "different", "different"}},
		{"design", Evidence{"UX designer", []string{"Diseñadora de experiencia de usuario", "Sales director", "Design"}}, []string{"match", "different", "none"}},
	} {
		for _, title := range tc.input.Titles {
			if !core.SemanticCandidate(title, tc.input.Role) {
				t.Fatal("fixture no longer routed to the title classifier")
			}
		}
		for _, fast := range []bool{true, false} {
			var steps []string
			var input, output, cached int32
			c.Decisions = fast
			c.Record = func(_ context.Context, tr Trace) {
				steps = append(steps, tr.Route+"/"+tr.Outcome)
				input += tr.Usage.Input
				output += tr.Usage.Output
				cached += tr.Usage.Details.Cached
			}
			start := time.Now()
			got, path := c.Rank(t.Context(), tc.input)
			correct := 0
			for i, x := range got {
				if x == tc.want[i] {
					correct++
				}
			}
			t.Logf("%s fast=%t path=%s calls=%s correct=%d/%d duration=%v in=%d cached=%d out=%d", tc.name, fast, path, strings.Join(steps, ","), correct, len(tc.want), time.Since(start), input, cached, output)
			if len(got) != len(tc.want) {
				t.Error("no validated proposal")
			}
			if path == "decisions" && correct != len(tc.want) {
				t.Error("wrong direct classification", got)
			}
		}
	}
}
