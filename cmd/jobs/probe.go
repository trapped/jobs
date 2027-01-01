package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/trapped/jobs/internal/ai"
	"github.com/trapped/jobs/internal/app"
	"github.com/trapped/jobs/internal/core"
)

// probe requires an explicit CLI invocation and never opens PostgreSQL. Exercise
// the production network paths with fixed public and fictional input only.
func probe(a *app.App) error {
	if a.AI == nil || a.Browser == nil || a.Find.Searx == "" {
		return errors.New("probe requires all three integrations")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	var failure error
	check := func(name string, ok bool) {
		slog.Info("connector probe", "service", name, "ok", ok)
		if !ok {
			failure = errors.New("one or more connector probes failed")
		}
	}
	batch, err := a.Find.Discover(ctx, 0)
	check("searxng", err == nil && len(batch) > 0)
	pdf, err := a.Browser.PDF(ctx, app.Letter{Name: "Example", Letter: "A synthetic PDF export."})
	check("chromium", err == nil && len(pdf) > 0)
	labels, route := a.AI.Rank(ctx, ai.Evidence{Role: "Nurse", Titles: []string{"Registered nurse", "Head of accounting"}})
	check("bifrost/"+route, len(labels) == 2 && labels[0] == "match" && labels[1] == "different" && (!a.AI.Decisions || route == "decisions"))
	letter, err := a.AI.Draft(ctx, core.Listing{Title: "Exhibit designer", Company: "Fictional museum", Description: "Design exhibits for children."}, "Created two interactive exhibits for a science centre.")
	check("bifrost/draft", err == nil && letter != "")
	return failure
}
