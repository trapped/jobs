package core

import (
	"slices"
	"testing"
)

func TestEvidence(t *testing.T) {
	f := Filter{Role: "Diseñadora, Product Designer", Location: "México, Barcelona", Work: "remote", Contract: "part-time", Currency: "EUR", Salary: 35000, Prefer: "Ruby", Require: "Danish"}
	j := Listing{Title: "Senior product designer", Location: "Barcelona, Spain", Description: "Design mobile products in Go and C++.", Pay: Pay{Low: 50000, High: 80000, Currency: "USD", Period: "year"}}
	fit := Match(j, f, "local", "")
	if len(fit.Conflicts) > 0 || len(fit.Unknown) != 4 || !slices.Contains(fit.Reasons, "Location matches") {
		t.Fatalf("missing evidence: %+v", fit)
	}
	a := Personalize(fit, j, Candidate{Skills: "Go, C++, Java"})
	b := Personalize(fit, j, Candidate{Skills: "Accounting"})
	if !slices.Contains(a.Reasons, "Skill · Go") || !slices.Contains(a.Reasons, "Skill · C++") || slices.Contains(a.Reasons, "Skill · Java") || slices.Contains(b.Reasons, "Skill · Go") {
		t.Fatal(a, b)
	}
	j.Pay = Pay{High: 30000, Currency: "EUR", Period: "year"}
	j.Contract = "full-time"
	j.Work = "hybrid"
	fit = Match(j, f, "local", "")
	if len(fit.Conflicts) != 3 || fit.Score != 0 {
		t.Fatal(fit)
	}
}
func TestIndependentCareers(t *testing.T) {
	for _, c := range []struct {
		role, title string
		matches     bool
	}{
		{"Enfermería", "Prácticas de enfermeria", true}, {"Registered nurse", "Senior registered nurse", true}, {"Go", "Golang", false}, {"C", "C++", false}, {"CEO", "Geosciences", false}, {"試験", "試験", true}, {"Manager", "Nurse", false},
	} {
		if TitleMatches(c.title, c.role) != c.matches {
			t.Errorf("%v", c)
		}
	}
	if SemanticCandidate("class 3", "class 2") {
		t.Fatal("numeric comparison reached the semantic classifier")
	}
}
func FuzzFold(f *testing.F) {
	f.Add("München")
	f.Add("C++")
	f.Fuzz(func(t *testing.T, s string) {
		if Fold(Fold(s)) != Fold(s) {
			t.Error("not idempotent")
		}
	})
}
func TestAnnualBaseFromAllBands(t *testing.T) {
	f := Filter{Role: "Translator", Currency: "EUR", Salary: 50000}
	j := Listing{Title: "Translator", Bands: []SalaryBand{{Label: "B", Pay: Pay{Low: 90000, High: 100000, Currency: "EUR", Period: "year"}}, {Label: "A", Pay: Pay{Low: 60000, High: 70000, Currency: "EUR", Period: "year"}}}}
	if v := Match(j, f, "local", ""); v.AnnualLow != 60000 || len(v.Unknown) != 0 {
		t.Fatal(v)
	}
	for _, change := range []Pay{{Low: 60000, High: 70000, Currency: "USD", Period: "year"}, {Low: 60000, High: 70000, Currency: "EUR", Period: "month"}, {Low: 40000, High: 70000, Currency: "EUR", Period: "year"}} {
		j.Bands[1].Pay = change
		if v := Match(j, f, "local", ""); v.AnnualLow != 0 || len(v.Unknown) != 1 {
			t.Fatal(v)
		}
	}
}

func TestLocationCodesOnProviderLabels(t *testing.T) {
	for _, c := range []struct {
		place, requested string
		matches          bool
	}{
		{"Barcelona, ES", "Spain", true}, {"Madrid, España", "ES", true}, {"Remote (ESP)", "Spain", true},
		{"U.S.", "United States", true}, {"Remote - US", "United States", true}, {"New York, USA", "US", true},
		{"Paris, FR", "France", true}, {"Zürich | CHE", "Suiza", true}, {"London, GB", "UK", true},
		{"Contact us about relocation", "United States", false}, {"Es posible trabajar en remoto", "Spain", false},
		{"San Francisco, CA", "Canada", false}, {"Indianapolis, IN", "India", false}, {"Dover, DE", "Germany", false},
	} {
		j := Listing{Title: "Designer", Location: c.place}
		fit := Match(j, Filter{Role: "Designer", Location: c.requested, Work: "any", Contract: "any"}, "local", "")
		if (fit.LocationHit != "") != c.matches {
			t.Errorf("%q with %q returned %q", c.place, c.requested, fit.LocationHit)
		}
	}
}
