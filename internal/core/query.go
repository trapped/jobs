package core

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Query is a bounded, compiled predicate over normalized job fields. A nil
// query leaves the existing relevance search and comma-separated roles intact.
type Query struct {
	root                           *expression
	Description, Company, Location bool
	Places                         bool
}

// Fields are individually folded. Phrases cannot cross a field boundary.
type Fields struct {
	Title, Description, Company, Location string
	places                                string
}

// Keep geographic aliases separate from the literal location field,
// including when an expression uses both fields in the same query.
func (q *Query) SetLocation(f *Fields, raw string) {
	if q.Location {
		f.Location = Fold(raw)
		if q.Places {
			f.places = geographicTerms(raw, f.Location)
		}
	}
}

func (q *Query) Matches(j Listing) bool {
	f := Fields{Title: Fold(j.Title)}
	if q.Description {
		f.Description = Fold(j.Description)
	}
	if q.Company {
		f.Company = Fold(j.Company)
	}
	q.SetLocation(&f, j.Location+"\n"+j.Areas)
	return q.Test(f)
}
func (q *Query) Test(f Fields) bool {
	// Pad once per document so each test can use byte-oriented boundaries.
	f.Title = " " + f.Title + " "
	f.Description = " " + f.Description + " "
	f.Company = " " + f.Company + " "
	f.Location = " " + f.Location + " "
	if q.Places {
		if f.places == "" {
			f.places = f.Location
		} else {
			f.places = " " + f.places + " "
		}
	}
	return q.root.test(f)
}

// RequiredTitleTerms returns a necessary, never sufficient, condition.
// A matching title must contain at least one of these padded needles. A
// nil result means to read all candidates. Prefixes retain the same open
// right boundary as Test. Only normalized title leaves can constrain reads.
func (q *Query) RequiredTitleTerms() []string { return q.root.titles() }

// TitleAlternatives returns a complete predicate only for an exact title
// leaf or a union of such leaves. For a conjunction or mixed fields, title
// hints alone could admit a false match and Test must run in full.
func (q *Query) TitleAlternatives() []string {
	if q == nil || !q.root.titleUnion() {
		return nil
	}
	return q.RequiredTitleTerms()
}

func (e *expression) titleUnion() bool {
	if e.op == "OR" {
		return e.a.titleUnion() && e.b.titleUnion()
	}
	return e.op == "" && e.field == "title"
}

func (e *expression) titles() []string {
	switch e.op {
	case "AND":
		a, b := e.a.titles(), e.b.titles()
		if len(a) == 0 || len(b) > 0 && len(b) < len(a) {
			return b
		}
		return a
	case "OR":
		a, b := e.a.titles(), e.b.titles()
		if len(a) == 0 || len(b) == 0 {
			return nil
		}
		for _, s := range b {
			if !slices.Contains(a, s) {
				if len(a) >= 12 {
					return nil
				}
				a = append(a, s)
			}
		}
		return a
	case "NOT":
		return nil
	}
	if e.field == "title" {
		return []string{e.needle}
	}
	return nil
}

type expression struct {
	op, field, needle string
	a, b              *expression
}

func (e *expression) test(f Fields) bool {
	switch e.op {
	case "AND":
		return e.a.test(f) && e.b.test(f)
	case "OR":
		return e.a.test(f) || e.b.test(f)
	case "NOT":
		return !e.a.test(f)
	}
	switch e.field {
	case "title":
		return strings.Contains(f.Title, e.needle)
	case "company":
		return strings.Contains(f.Company, e.needle)
	case "location":
		return strings.Contains(f.Location, e.needle)
	case "place":
		return matchPlace(f.places, e.needle)
	case "description":
		return strings.Contains(f.Description, e.needle)
	case "any":
		if strings.Contains(f.Company, e.needle) || strings.Contains(f.Location, e.needle) {
			return true
		}
	}
	return strings.Contains(f.Title, e.needle) || strings.Contains(f.Description, e.needle)
}

var advanced = regexp.MustCompile(`["“”«»|=*:()]|(^|[\s,])(-\S|(?:AND|OR|NOT)(?:[\s,]|$))`)
var queryToken = regexp.MustCompile(`^\s+|^"[^"]*"\*?|^[-,|():=]|^[^,|():="\s]+`)
var quotes = strings.NewReplacer("“", "\"", "”", "\"", "«", "\"", "»", "\"", "\u00a0", " ")

// Compile returns nil for a traditional role search. Exact mode uses
// implicit AND, phrase adjacency, optional trailing prefix wildcards and
// OR-separated alternatives. Explicit fields override the default scope.
func Compile(f Filter) (*Query, error) {
	scope := "text"
	if f.TitleOnly {
		scope = "title"
	}
	return compile(f.Role, scope, f.Exact)
}
func CompileFilter(s string) (*Query, error) { return compile(s, "any", false) }
func compile(s, scope string, exact bool) (*Query, error) {
	if !exact && !advanced.MatchString(s) {
		return nil, nil
	}
	if utf8.RuneCountInString(s) > 1200 {
		return nil, errors.New("Use up to 1,200 characters in a keyword search")
	}
	p := parser{}
	for rest := quotes.Replace(s); rest != ""; {
		t := queryToken.FindString(rest)
		if t == "" {
			return nil, errors.New("Close the double quote around the phrase")
		}
		rest = rest[len(t):]
		if strings.TrimSpace(t) == "" {
			continue
		}
		switch t {
		case ",", "|":
			t = "OR"
		case "-":
			t = "NOT"
		default:
			if v := strings.ToUpper(t); v == "OR" || v == "AND" || v == "NOT" {
				t = v
			}
		}
		p.tokens = append(p.tokens, t)
		if len(p.tokens) > 256 {
			return nil, errors.New("Simplify the keyword expression")
		}
	}
	root, err := p.parse(scope, 0, 1)
	if err != nil {
		return nil, err
	}
	if p.peek() != "" {
		return nil, fmt.Errorf("Unexpected %q in keyword search", p.peek())
	}
	p.query.root = root
	if p.query.Test(Fields{}) {
		return nil, errors.New("Include a positive keyword in each alternative")
	}
	return &p.query, nil
}

type parser struct {
	tokens []string
	query  Query
	terms  int
}

func (p *parser) peek() string {
	if len(p.tokens) == 0 {
		return ""
	}
	return p.tokens[0]
}
func (p *parser) pop() string {
	t := p.peek()
	if t != "" {
		p.tokens = p.tokens[1:]
	}
	return t
}

// Precedence climbing keeps flat chains iterative. NOT binds tighter than
// AND (including adjacent words), which binds tighter than OR.
func (p *parser) parse(scope string, depth, minPrec int) (*expression, error) {
	a, err := p.unary(scope, depth)
	if err != nil {
		return nil, err
	}
	for p.peek() != "" && p.peek() != ")" {
		op, prec := "AND", 2
		if p.peek() == "OR" {
			op, prec = "OR", 1
		}
		if prec < minPrec {
			break
		}
		if p.peek() == op {
			p.pop()
		}
		b, err := p.parse(scope, depth, prec+1)
		if err != nil {
			return nil, err
		}
		a = &expression{op: op, a: a, b: b}
	}
	return a, nil
}
func (p *parser) unary(scope string, depth int) (*expression, error) {
	if depth > 12 {
		return nil, errors.New("Use fewer nested groups or operators")
	}
	t := p.pop()
	switch t {
	case "", ")", "AND", "OR", ":":
		return nil, errors.New("Expected a keyword, quoted phrase or group")
	case "NOT":
		a, err := p.unary(scope, depth+1)
		return &expression{op: "NOT", a: a}, err
	case "(":
		a, err := p.parse(scope, depth+1, 1)
		if err != nil {
			return nil, err
		}
		if p.pop() != ")" {
			return nil, errors.New("Close the parenthesis in the keyword search")
		}
		return a, nil
	}
	if p.peek() == ":" {
		p.pop()
		switch name := strings.ToLower(t); name {
		case "company", "title", "location", "place", "description":
			return p.unary(name, depth+1)
		default:
			return nil, errors.New("Use title:, company:, location:, place: or description: as a field")
		}
	}
	if t == "=" {
		t = p.pop()
		if t == "AND" || t == "OR" || t == "NOT" || strings.Contains(t, "*") {
			return nil, errors.New("Use a whole word or phrase after =")
		}
	}
	t, prefix := strings.CutSuffix(t, "*")
	if strings.Contains(t, "*") {
		return nil, errors.New("Use * only at the end of a word or phrase")
	}
	needle := Fold(t)
	if needle == "" {
		return nil, errors.New("Enter a keyword or phrase before a wildcard or operator")
	}
	p.terms++
	if p.terms > 96 {
		return nil, errors.New("Use up to 96 keywords or phrases")
	}
	p.query.Description = p.query.Description || scope == "text" || scope == "any" || scope == "description"
	p.query.Location = p.query.Location || scope == "any" || scope == "location" || scope == "place"
	p.query.Company = p.query.Company || scope == "any" || scope == "company"
	if scope == "place" {
		if !prefix {
			p.query.Places = true
			if code := countryCode(t); code != "" {
				needle = code
			}
			return &expression{field: scope, needle: needle}, nil
		}
		// A partial place name is a literal prefix, not a country alias.
		scope = "location"
	}
	if !prefix {
		needle += " "
	}
	return &expression{field: scope, needle: " " + needle}, nil
}
