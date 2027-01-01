package core

import (
	"slices"
	"strings"
	"testing"
)

func TestKeywordRules(t *testing.T) {
	j := Listing{Title: "Senior process engineer – II", Company: "A & B Pharma", Location: "São Paulo", Areas: "Brasil", Description: "Quotations, bids and estimates. C++ and C#."}
	for _, tc := range []struct {
		s            string
		title, match bool
	}{
		{`"process engineer"`, true, true}, {`“engineer process”`, false, false},
		{"process engineering", true, false}, {"process* engineer*", true, true},
		{"senior II", true, true}, {"II senior", false, true},
		{`"engineer II quotations"`, false, false},
		{"engineer AND NOT junior", true, true}, {"engineer -senior", true, false},
		{"engineer OR pharmacist AND junior", true, true},
		{"(engineer OR pharmacist) AND junior", true, false},
		{"(analyst | engineer) -manager", true, true},
		{"(chemist, senior) engineer", true, true},
		{`title:(senior OR staff) company:"A & B" location:(brasil or "sao paulo")`, true, true},
		{"title:quotations", false, false}, {"description:(quot* OR estimate*)", true, true},
		{"C++ C#", false, true}, {"C", false, false}, {"C++", true, false},
		{"=bid", false, false}, {"bids", false, true}, {"=engineer", false, true},
		{"pharma", false, false}, {"company:pharma", true, true},
		{`"procesS engineer"*`, true, true}, {`"A & B Pharma"`, false, false},
		{"title:process AND -description:bid*", false, false},
	} {
		q, err := Compile(Filter{Role: tc.s, TitleOnly: tc.title, Exact: true})
		if err != nil || q == nil || q.Matches(j) != tc.match {
			t.Errorf("%q want %v, got %v, err %v", tc.s, tc.match, q, err)
		}
	}
}
func TestInvalidKeywords(t *testing.T) {
	for _, s := range []string{"", " ", `""`, `"hello`, "()", "AND foo", "term OR", "term AND OR bar", "a )", "(a", "-foo", "a OR NOT b", "a b:foo", "*engineer", "*", "e**", "=abc*", "a,,b", strings.Repeat("x ", 97), strings.Repeat("(", 13) + "nested" + strings.Repeat(")", 13), strings.Repeat("x", 1201)} {
		if _, e := Compile(Filter{Role: s, Exact: true}); e == nil {
			t.Errorf("accepted %q", s)
		}
	}
}
func TestOptInKeywords(t *testing.T) {
	for _, s := range []string{"Staff, Principal", "Design and Engineering", "C++", "Administrative assistant"} {
		if q, err := Compile(Filter{Role: s}); err != nil || q != nil {
			t.Errorf("legacy query %q changed", s)
		}
	}
	for _, s := range []string{"=bid", "C++ OR C#", "-sales AND engineer*", "company:pharma", `«process engineer»`} {
		if q, err := Compile(Filter{Role: s}); err != nil || q == nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	q, err := CompileFilter(`"process engineer" company:"van der Meer"`)
	if err != nil || !q.Matches(Listing{Title: "Process Engineer", Company: "Van der Meer"}) {
		t.Fatal(err)
	}
}
func TestStrictSearchAndIndexEvidence(t *testing.T) {
	f := Filter{Role: "engineer", Exact: true, TitleOnly: true}
	if got := Match(Listing{Title: "Bioengineer"}, f, "responses", "match"); got.RoleHit || len(got.Conflicts) == 0 {
		t.Fatal(got)
	}
}
func FuzzKeywords(f *testing.F) {
	for _, s := range []string{`title:"process engineer" -senior`, "foo OR", "company:(x AND y)", "=C++", "\""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		q, err := Compile(Filter{Role: s, Exact: true})
		if err == nil && (q == nil || q.Matches(Listing{})) {
			t.Fatal("unbounded expression")
		}
		if err == nil {
			hints := q.RequiredTitleTerms()
			for _, needle := range hints {
				if strings.ContainsAny(needle, "%_\\") {
					t.Fatal("unescaped title term", needle)
				}
			}
			j := Listing{Title: "Senior Process Engineer C++", Company: "X Pharma", Location: "Paris", Description: "Y"}
			if accepted := q.TitleAlternatives(); len(accepted) > 0 {
				actual := slices.ContainsFunc(accepted, func(needle string) bool { return strings.Contains(" "+Fold(j.Title)+" ", needle) })
				if actual != q.Matches(j) {
					t.Fatal("title predicate differs", s)
				}
			}
			if len(hints) > 0 && q.Matches(j) {
				for _, needle := range hints {
					if strings.Contains(" "+Fold(j.Title)+" ", needle) {
						return
					}
				}
				t.Fatal("title filter rejected a valid match", s, hints)
			}
		}
	})
}

func TestNecessaryTitleConditions(t *testing.T) {
	for _, tc := range []struct {
		s    string
		want []string
	}{
		{`title:"Process Engineer" company:Pharma`, []string{" process engineer "}},
		{`title:(staff OR principal) location:España -title:architect`, []string{" staff ", " principal "}},
		{`title:(Bid OR Tender) title:Engineer*`, []string{" engineer"}},
		{`title:bid OR company:Thermo`, nil},
		{`(title:bid description:calculation) OR (location:Paris title:devis)`, []string{" bid ", " devis "}},
		{`title:engineer* OR (title:engineer* company:factory)`, []string{" engineer"}},
		{`company:factory -title:manager`, nil},
		{`"quotation engineer"`, nil},
		{`title:("R&D" OR C# OR C++)`, []string{" r d ", " c# ", " c++ "}},
		{`title:(a,b,c,d,e,f,g,h,i,j,k,l,m)`, nil},
	} {
		q, e := CompileFilter(tc.s)
		if e != nil || q == nil || !slices.Equal(q.RequiredTitleTerms(), tc.want) {
			t.Fatal(tc, e, q)
		}
	}
}

func TestCompleteTitleAlternatives(t *testing.T) {
	for _, tc := range []struct {
		s    string
		want []string
	}{
		{`title:"prócess engineer"`, []string{" process engineer "}},
		{`title:(staff OR principal OR C++ OR proposal*)`, []string{" staff ", " principal ", " c++ ", " proposal"}},
		{`title:staff title:engineer`, nil},
		{`title:staff OR (title:principal AND title:engineer)`, nil},
		{`title:bid OR company:Thermo`, nil},
		{`title:engineer -title:junior`, nil},
		{`"quotation engineer"`, nil},
		{"", nil},
	} {
		q, e := CompileFilter(tc.s)
		if e != nil || !slices.Equal(q.TitleAlternatives(), tc.want) {
			t.Fatal(tc, e, q)
		}
	}
}
