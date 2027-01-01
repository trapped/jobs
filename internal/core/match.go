package core

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

func Fold(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '+' && r != '#' {
			return ' '
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(strings.ToValidUTF8(s, " ")))), " ")
}
func Terms(s string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, term := range strings.Split(s, ",") {
		t := strings.TrimSpace(term)
		if id := Fold(t); id != "" && !seen[id] {
			seen[id] = true
			out = append(out, t)
		}
	}
	return out
}
func contains(text, term string) bool {
	f := Fold(term)
	return f != "" && strings.Contains(" "+text+" ", " "+f+" ")
}

// Use only geographic evidence supplied by the provider. A headquarters
// in the job description or an unqualified remote label cannot establish
// where a role is based. Aliases are whole words, never substrings.
var placeAliases = func() map[string][]string {
	aliases := map[string][]string{}
	for _, names := range [][]string{
		{"switzerland", "schweiz", "suisse", "svizzera", "suiza", "suica", "svizra", "ch", "che"},
		{"spain", "espana", "espanya", "spanien", "espagne", "spagna"},
		{"germany", "deutschland", "alemania", "allemagne", "germania"},
		{"france", "francia", "frankreich"},
		{"italy", "italia", "italien", "italie"},
		{"netherlands", "nederland", "paises bajos", "pays bas", "niederlande"},
		{"austria", "osterreich", "autriche"},
		{"united kingdom", "uk", "reino unido"},
		{"united states", "united states of america", "usa", "estados unidos"},
	} {
		for _, n := range names {
			aliases[n] = names
		}
	}
	return aliases
}()

// An uppercase code in its own location field is useful evidence. Keep it
// distinct from ordinary words such as "us" or "es" in longer phrases.
// CA, IN and DE can be states as well as countries. Leave them ambiguous.
func countryCode(label string) string {
	switch strings.TrimSpace(label) {
	case "US", "U.S.":
		return "united states"
	case "ES", "ESP":
		return "spain"
	case "GB", "GBR":
		return "united kingdom"
	case "FRA", "FR":
		return "france"
	case "DEU":
		return "germany"
	case "CHE":
		return "switzerland"
	}
	return ""
}

func locationTerms(raw string) string {
	return geographicTerms(raw, Fold(raw))
}

func geographicTerms(raw, area string) string {
	// A country may describe only the primary office. Keep explicitly
	// separated offices independent, e.g. "Palo Alto; Zurich" with a US
	// country field. A comma in "Geneva, IL" is part of one address.
	if strings.ContainsAny(raw, ";·|") {
		for office := range strings.FieldsFuncSeq(raw, func(r rune) bool {
			return strings.ContainsRune(";·|\n", r)
		}) {
			if swissLocation(" " + Fold(office) + " ") {
				area += " switzerland"
				break
			}
		}
	}
	for label := range strings.FieldsFuncSeq(raw, func(r rune) bool {
		return strings.ContainsRune(",;|/()·-—–\n", r)
	}) {
		if country := countryCode(label); country != "" {
			area += " " + country
		}
	}
	return area
}

func placeMatches(area, term string) bool {
	word := countryCode(term)
	if word == "" {
		word = Fold(term)
	}
	return matchPlace(" "+area+" ", word)
}

// Use the same geographic evidence for the Location filter and place:
// keywords. Location fields are folded and padded before this call.
func matchPlace(text, word string) bool {
	if word == "" {
		return false
	}
	names := placeAliases[word]
	if len(names) > 0 && names[0] == "switzerland" {
		return swissLocation(text)
	}
	if strings.Contains(text, " "+word+" ") {
		return true
	}
	for _, alias := range names {
		if strings.Contains(text, " "+alias+" ") {
			return true
		}
	}
	return false
}

var digits = regexp.MustCompile(`[0-9]`)

func TitleMatches(title, role string) bool {
	for _, t := range Terms(role) {
		if contains(Fold(title), t) {
			return true
		}
	}
	return false
}
func SemanticCandidate(title, role string) bool {
	return !TitleMatches(title, role) && !(digits.MatchString(role) && digits.MatchString(title))
}

// Match never invents eligibility. Absent evidence costs preference points
// but only an observed contradiction goes into Conflicts.
func Match(j Listing, f Filter, route, choice string) Fit {
	q, _ := Compile(f)
	return MatchQuery(j, f, route, choice, q)
}

func MatchQuery(j Listing, f Filter, route, choice string, q *Query) Fit {
	fit := Fit{Route: route}
	// Title searches can skip normalizing multi-page descriptions when
	// neither the query nor the ranking preferences read them.
	title := Fold(j.Title)
	var desc, all string
	withPreferences := f.Require != "" || f.Prefer != "" || f.Exclude != ""
	if withPreferences || q != nil && q.Description {
		desc = Fold(j.Description)
	}
	if withPreferences {
		all = title + " " + desc + " " + Fold(j.Company) + " " + Fold(j.Location+" "+j.Areas)
	}
	switch {
	case q != nil:
		fields := Fields{Title: title, Description: desc, Company: Fold(j.Company)}
		q.SetLocation(&fields, j.Location+"\n"+j.Areas)
		if q.Test(fields) {
			fit.RoleHit = true
			fit.Score = 70
			fit.Reasons = append(fit.Reasons, "Keyword rules match")
		} else {
			fit.Conflicts = append(fit.Conflicts, "Keyword rules no longer match")
		}
	case TitleMatches(title, f.Role):
		fit.RoleHit = true
		fit.Score = 70
		fit.Reasons = append(fit.Reasons, "Role in title")
	case choice == "match":
		fit.RoleHit = true
		fit.Score = 57
		fit.Reasons = append(fit.Reasons, "Related role")
	case choice == "different":
		fit.Score = 5
		fit.Unknown = append(fit.Unknown, "Check role relevance")
	default:
		fit.Score = 12
		for _, w := range strings.Fields(Fold(f.Role)) {
			if len(w) > 1 && contains(title, w) {
				fit.Score += 12
			}
		}
		fit.Score = min(fit.Score, 50)
		fit.Unknown = append(fit.Unknown, "Check role relevance")
	}
	if places := Terms(f.Location); len(places) > 0 {
		area := locationTerms(j.Location + "\n" + j.Areas)
		firstHit := func(terms []string) string {
			for _, term := range terms {
				if placeMatches(area, term) {
					return term
				}
			}
			return ""
		}
		if fit.LocationHit = firstHit(places); fit.LocationHit != "" {
			fit.Score += 10
			fit.Reasons = append(fit.Reasons, "Location matches")
		} else if fit.RegionHit = firstHit(Terms(f.Regions)); fit.RegionHit != "" {
			// A region is a useful lead but cannot establish residence eligibility.
			fit.Unknown = append(fit.Unknown, fit.RegionHit+" listed, check location eligibility")
		} else {
			fit.Unknown = append(fit.Unknown, "Check location eligibility")
		}
	}
	check := func(want, got, label string) {
		if want == "any" || want == "" {
			return
		}
		switch got {
		case "", "unknown":
			fit.Unknown = append(fit.Unknown, label+" unspecified")
		case want:
			fit.Score += 5
			fit.Reasons = append(fit.Reasons, want)
		default:
			fit.Conflicts = append(fit.Conflicts, label+" is "+got)
		}
	}
	check(f.Work, j.Work, "Workplace")
	check(f.Contract, j.Contract, "Contract")
	if f.Salary > 0 {
		quotes := j.SalaryQuotes()
		if len(quotes) > 0 {
			j.Pay = j.QuotedPay(quotes, f.Location)
		}
		switch {
		case len(j.Bands) > 0:
			// A level or region is not known at discovery time. Only count
			// evidence that holds for every posted base salary band.
			above, below := true, true
			low := j.Bands[0].Pay.Low
			for _, b := range j.Bands {
				low = min(low, b.Pay.Low)
				comparable := b.Pay.Period == "year" && b.Pay.Currency == f.Currency
				above = above && comparable && b.Pay.Low >= f.Salary
				below = below && comparable && b.Pay.High > 0 && b.Pay.High < f.Salary
			}
			switch {
			case above:
				fit.AnnualLow = low
				fit.Score += 6
				fit.Reasons = append(fit.Reasons, "All listed base ranges meet floor")
			case below:
				fit.Conflicts = append(fit.Conflicts, "Below salary floor")
			default:
				fit.Unknown = append(fit.Unknown, "Check level or regional pay band")
			}
		case len(quotes) > 0 && j.Pay.Low == 0:
			fit.Unknown = append(fit.Unknown, "Check which regional or level range applies")
		case j.Pay.Symbol != "":
			fit.Unknown = append(fit.Unknown, "Check the currency of the $ range")
		case len(quotes) > 0 && j.Pay.Period == "unknown":
			if j.Pay.Currency == f.Currency && j.Pay.High < f.Salary {
				fit.Unknown = append(fit.Unknown, "Below salary floor if annual · verify pay period")
			} else {
				fit.Unknown = append(fit.Unknown, "Check the published salary period")
			}
		case j.Pay.Period != "year" || j.Pay.Currency != f.Currency || max(j.Pay.Low, j.Pay.High) == 0:
			fit.Unknown = append(fit.Unknown, "Annual pay unverified")
		case j.Pay.High > 0 && j.Pay.High < f.Salary:
			fit.Conflicts = append(fit.Conflicts, "Below salary floor")
		case j.Pay.Low >= f.Salary:
			fit.AnnualLow = j.Pay.Low
			fit.Score += 6
			fit.Reasons = append(fit.Reasons, "Meets salary floor")
		default:
			fit.Unknown = append(fit.Unknown, "Check pay range")
		}
	}
	for _, t := range Terms(f.Require) {
		if contains(all, t) {
			fit.Score += 3
			fit.Reasons = append(fit.Reasons, t)
		} else {
			fit.Unknown = append(fit.Unknown, "Verify "+t)
		}
	}
	for _, t := range Terms(f.Prefer) {
		if contains(all, t) {
			fit.PreferredTitle = fit.PreferredTitle || contains(title, t)
			fit.Score += 3
			fit.Reasons = append(fit.Reasons, t)
		}
	}
	for _, t := range Terms(f.Exclude) {
		if contains(all, t) {
			fit.Conflicts = append(fit.Conflicts, "Mentions "+t)
		}
	}
	fit.Score = min(fit.Score, 100)
	if len(fit.Conflicts) > 0 {
		fit.Score = 0
	}
	return fit
}

func Personalize(fit Fit, j Listing, c Candidate) Fit {
	if c.Skills == "" {
		return fit
	}
	all := Fold(j.Title + " " + j.Description)
	n := 0
	for _, s := range Terms(c.Skills) {
		if contains(all, s) {
			// A search preference may also be a profile skill. Count the
			// personal boost once and show the supporting word only once.
			if !slices.ContainsFunc(fit.Reasons, func(reason string) bool { return strings.EqualFold(reason, s) }) {
				fit.Reasons = append(fit.Reasons, "Skill · "+s)
			}
			n++
		}
		if n == 5 {
			break
		}
	}
	if len(fit.Conflicts) == 0 {
		fit.Score = min(100, fit.Score+n*3)
	}
	return fit
}
