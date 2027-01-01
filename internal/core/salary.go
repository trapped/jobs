package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// SalaryQuote retains the source sentence alongside its normalized endpoints.
// This is a read-time projection. It never replaces provider data or changes
// a listing's revision when the parser improves.
type SalaryQuote struct {
	Region string `json:"region,omitempty" maxLength:"70"`
	Pay    Pay    `json:"pay"`
	Text   string `json:"text" maxLength:"400"`
}

const (
	currencyCode = `(?:USD|EUROS?|EUR|GBP|CAD|AUD|CHF|INR|JPY|BRL|PLN|SEK|NOK|DKK|MXN|SGD|RON|CZK|ILS|NZD|HKD)`
	moneyUnit    = `(?:` + currencyCode + `(?:\s*\$)?|\$\s*` + currencyCode + `|US\$|CA\$|A\$|[€£$₹])`
	placeName    = `[\p{Lu}][\p{L}.’'-]{1,28}(?: [\p{Lu}][\p{L}.’'-]{1,28}){0,3}`
	number       = `(?:[0-9]{1,3}(?:[., '\x{2019}][0-9]{3})+|[0-9]{1,9})(?:[.,][0-9]{1,2})?(?:\s*k\b)?`
	amount       = `(?:` + moneyUnit + `\s*)?(?:` + number + `)(?:\s*` + moneyUnit + `)?`
)

var (
	payHeading         = regexp.MustCompile(`\bWhat (?:you will get|we offer)\b[: ]+`)
	postedAmount       = regexp.MustCompile(`(?i)^(` + amount + `)\s+([\p{L}]+)$`)
	pricePair          = regexp.MustCompile(`(?i)(` + amount + `)\s*(?:-|–|—|−|\bto\b|\band\b|\ba\b|\by\b|\bhasta\b|\bbis\b)\s*(` + amount + `)`)
	payUnit            = regexp.MustCompile(`(?i)` + moneyUnit)
	amountValue        = regexp.MustCompile(`(?i)^([0-9]{1,3}(?:[., '\x{2019}][0-9]{3})+|[0-9]{1,9})(?:[.,]([0-9]{1,2}))?\s*(k?)$`)
	salaryLabel        = regexp.MustCompile(`(?i)\b(?:salary|salaries|pay range|base pay|base compensation|salario|salaire|gehalt|jahresgehalt|sueldo)\b`)
	salaryTail         = regexp.MustCompile(`(?i)^[\s,)]*(?:\(\s*)?(?:(?:gross|bruto|brutos|brut|brutto)\s*)?(?:(?:per|a|an|al|por|par)\s+|/\s*)?(yearly|years?|yrs?|annually|annual|annum|p\.a|anuales|anual|an|año|ans|jahr|mon(?:th|ths|thly)|mo|mes|mensual|mois|monat|week|weekly|day|daily|hour|hours|hourly|hr|hora)(?:\b|\.)`)
	compensationExtras = regexp.MustCompile(`(?i)^[\s,]*(?:[\(\[]\s*)?(?:OTE\b|on.target|total (?:pay|cash|rewards?|compensation)|(?:bonus|commission|stock|equity|incentive)s? included|(?:incl(?:udes?|uding|\.)?|with)\s+(?:an? |the )?(?:[0-9]+% )?(?:target |annual )?(?:bonus|commission|equity|stock|incentive))`)
	// An explicit region belongs to the range. It never supplies a work location.
	salaryRegion     = regexp.MustCompile(`(?i)\b(?:United States(?: of America)?|United Kingdom|The Netherlands|Great Britain|(?-i:USA|US|UK|GBR|ESP|CAN)|Spain|España|France|Germany|Italy|Portugal|Netherlands|Switzerland|Singapore|Canada|Australia|Ireland|Bulgaria|Poland|Sweden|Norway|Finland|Denmark|Austria|Brazil|Japan|India|Mexico|Belgium|Romania|Czechia|Israel|New Zealand)\b`)
	hiringLocation   = regexp.MustCompile(`^(?:[●•-]\s*)?(?i:for )(?:(?i:the) )?(` + placeName + `)(?i:[ -]based hires)\b|(?i:\bin the )(` + placeName + `)(?i: area)\b`)
	regionSuffix     = regexp.MustCompile(`(?i)^[\s)]*(?:\(\s*)?(?:(?:in|for|en)\s+)?(?:the\s+)?(` + salaryRegion.String() + `)`)
	unmatchedRegion  = regexp.MustCompile(`^(?i:[\s)]*(?:in|en)\s+|[\s)]*for\s+(?:the\s+)?)\p{Lu}`)
	invalidMagnitude = regexp.MustCompile(`(?i)^\s*(?:m|mn|thousand|million|billion|lakh|crore)s?\b`)
	frenchYear       = regexp.MustCompile(`(?i)(?:par\s+|/\s*)an\b`)
	periodAdjective  = regexp.MustCompile(`^(?:annual|yearly|monthly|weekly|daily|hourly)$`)
	nextBenefit      = regexp.MustCompile(`(?i)^\s+(?:paid\s+)?(?:leave|holidays?|vacation|reviews?|bonuses?|bonus|incentive|commission|equity|raises?|training|stipend|allowance|budget|retreat|travel|benefits?)\b`)
)

func parseAmount(raw string, scale bool) (int, string, bool) {
	var code string
	var dollar bool
	for _, token := range payUnit.FindAllString(raw, -1) {
		unit := strings.ToUpper(strings.ReplaceAll(token, " ", ""))
		switch unit {
		case "$":
			dollar = true
			continue
		case "€", "EURO", "EUROS":
			unit = "EUR"
		case "£":
			unit = "GBP"
		case "₹":
			unit = "INR"
		case "US$":
			unit = "USD"
		case "A$":
			unit = "AUD"
		case "CA$":
			unit = "CAD"
		default:
			unit = strings.Trim(unit, "$")
		}
		if code != "" && code != unit {
			return 0, "", false
		}
		code = unit
	}
	value := strings.TrimSpace(payUnit.ReplaceAllString(raw, ""))
	m := amountValue.FindStringSubmatch(value)
	if m == nil {
		return 0, "", false
	}
	var group rune
	for _, c := range m[1] {
		if unicode.IsDigit(c) {
			continue
		}
		if group != 0 && group != c {
			return 0, "", false
		}
		group = c
	}
	if group != 0 && m[2] != "" && strings.LastIndex(value, string(group)) > len(m[1])-1 {
		return 0, "", false
	}
	digits := strings.Map(func(c rune) rune {
		if unicode.IsDigit(c) {
			return c
		}
		return -1
	}, m[1])
	if len(digits) > 9 || digits[0] == '0' {
		return 0, "", false
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return 0, "", false
	}
	if m[3] != "" || scale && n < 1000 && group == 0 {
		if n > 1000000 || group != 0 && n > 9999 {
			return 0, "", false
		}
		n *= 1000
		if m[2] != "" {
			fraction, _ := strconv.Atoi((m[2] + "000")[:3])
			n += fraction
		}
	} else if strings.Trim(m[2], "0") != "" {
		return 0, "", false
	}
	return n, code, dollar
}

func dollarCode(code string) bool {
	switch code {
	case "USD", "AUD", "CAD", "SGD", "MXN", "NZD", "HKD":
		return true
	}
	return false
}

// A printed dollar sign is useful display evidence, even though several
// currencies use it. A provider location can corroborate the symbol but
// never authorizes selecting a currency for comparison.
func (j Listing) dollarLocation() bool {
	area := locationTerms(j.Location + "\n" + j.Areas)
	for _, market := range []string{"United States", "Canada", "Australia", "Singapore", "Mexico", "New Zealand", "Hong Kong"} {
		if placeMatches(area, market) {
			return true
		}
	}
	return false
}

func parsePair(low, high string) Pay {
	// "€65–75k" applies the suffix to both amounts. The K in SEK or NOK
	// belongs to the currency and never changes the scale.
	magnitude := strings.TrimSpace(payUnit.ReplaceAllString(high, ""))
	a, code, d1 := parseAmount(low, strings.HasSuffix(strings.ToLower(magnitude), "k"))
	b, other, d2 := parseAmount(high, false)
	if code == "" {
		code = other
	}
	if other != "" && code != other || a <= 0 || b < a || b > 1e9 {
		return Pay{}
	}
	if code == "" && d1 && d2 {
		return Pay{Low: a, High: b, Symbol: "$", Period: "unknown"}
	}
	if code == "" || (d1 || d2) && !dollarCode(code) {
		return Pay{}
	}
	return Pay{Low: a, High: b, Currency: code, Period: "unknown"}
}

func salaryPeriod(s string) string {
	switch s {
	case "year", "years", "yr", "yrs", "annual", "annually", "yearly", "annum", "anual", "anuales", "ano", "an", "ans", "jahr", "jahrlich", "jährlich", "jahresgehalt", "p a":
		return "year"
	case "month", "months", "monthly", "mo", "mes", "mensual", "mois", "monat", "monatlich":
		return "month"
	case "hour", "hours", "hourly", "hr", "hora", "stundlich", "stündlich":
		return "hour"
	case "week", "weekly":
		return "week"
	case "day", "daily":
		return "day"
	}
	return ""
}

// Read modifiers on either side of the price pair. The region may be
// before or after a period ("in Spain per year", "per year in Spain").
func salarySuffix(tail string) (place, period string, n int, ok bool) {
	for {
		rest := tail[n:]
		if compensationExtras.MatchString(rest) || invalidMagnitude.MatchString(rest) {
			return "", "", 0, false
		}
		if m := regionSuffix.FindStringSubmatch(rest); m != nil {
			if place != "" {
				return "", "", 0, false
			}
			place = m[1]
			n += len(m[0])
			continue
		}
		if unmatchedRegion.MatchString(rest) {
			// Don't count a country-specific range as a worldwide salary.
			return "", "", 0, false
		}
		m := salaryTail.FindStringSubmatch(rest)
		if m == nil {
			return place, period, n, true
		}
		unit := Fold(m[1])
		// In English "annual" can start a different benefit, as in
		// "€90k–120k, annual leave and insurance". In French, "an" only
		// specifies a year as part of "par an" or "/an".
		if unit == "an" && !frenchYear.MatchString(m[0]) ||
			periodAdjective.MatchString(unit) && nextBenefit.MatchString(rest[len(m[0]):]) {
			return place, period, n, true
		}
		if period != "" {
			return "", "", 0, false
		}
		period = salaryPeriod(unit)
		n += len(m[0])
	}
}

// Require a salary label and a narrow grammatical connection to the amount.
// A reference to annual leave, a bonus or an OTE elsewhere is not a pay period.
func (j Listing) salaryContext(header, suffixPlace, suffixPeriod, code string, continuation bool) (region, period string, ok bool) {
	period = suffixPeriod
	// Remove a possessive only for this posting's actual employer. A
	// currency label must agree with the units on the amounts themselves.
	header = strings.TrimSpace(header)
	if j.Company != "" {
		if rest, ok := strings.CutPrefix(header, j.Company+"’s "); ok {
			header = rest
		} else {
			header = strings.TrimPrefix(header, j.Company+"'s ")
		}
	}
	header = strings.TrimPrefix(header, code+" ")
	// "For Spain-based hires" and "in the Toronto area" qualify
	// a range. A city needs independent evidence in provider locations.
	if m := hiringLocation.FindStringSubmatch(header); m != nil {
		loc := m[1] + m[2]
		if suffixPlace != "" || len([]rune(loc)) > 70 || (salaryRegion.FindString(loc) != loc && !placeMatches(locationTerms(j.Location+"\n"+j.Areas), loc)) {
			return "", "", false
		}
		suffixPlace = loc
		header = strings.Replace(header, m[0], " ", 1)
	}
	places := salaryRegion.FindAllString(header, -1)
	if suffixPlace != "" {
		places = append(places, suffixPlace)
	}
	if len(places) > 1 {
		return "", "", false
	}
	if len(places) == 1 {
		region = places[0]
		switch strings.ToUpper(region) {
		case "ESP":
			region = "Spain"
		case "THE NETHERLANDS":
			region = "Netherlands"
		case "GBR", "UK", "GREAT BRITAIN":
			region = "United Kingdom"
		case "CAN":
			region = "Canada"
		case "USA", "US":
			region = "United States"
		}
	}
	if !salaryLabel.MatchString(header) && !(continuation && region != "") {
		return "", "", false
	}
	words := strings.Fields(Fold(salaryRegion.ReplaceAllString(header, " ")))
	for _, word := range words {
		if d := salaryPeriod(word); d != "" && word != "an" {
			if period != "" && period != d {
				return "", "", false
			}
			period = d
			continue
		}
		switch word {
		case "in", "the", "for", "this", "role", "position", "job", "is", "a", "an", "can", "of", "per", "between", "and", "to", "will", "be", "our", "we", "offer", "from", "expected", "estimated", "indicative", "approximate", "gross", "starting", "full", "time", "anticipated", "targeted", "typical", "hiring", "range", "ranges", "band", "scale", "shown", "base", "pay", "compensation", "salary", "salaries", "at", "by", "level", "or", "rate", "amount", "on", "your", "location",
			"salario", "sueldo", "bruto", "brutos", "rango", "salarial", "entre", "es", "el", "en", "de", "para", "este", "puesto", "al", "por", "salaire", "brut", "par", "gehalt", "brutto":
		default:
			return "", "", false
		}
	}
	return region, period, true
}

func hasSalaryLabel(s string) bool {
	// Only a small fraction of numeric lines need the full grammar.
	v := strings.ToLower(s)
	return (strings.Contains(v, "sala") || strings.Contains(v, "pay") || strings.Contains(v, "compensation") || strings.Contains(v, "gehalt") || strings.Contains(v, "sueldo")) && salaryLabel.MatchString(s)
}

// Never take a numeric substring or a prefix of an unsupported unit.
func wholePair(s string, left, right int) bool {
	if left > 0 && strings.ContainsAny(s[left-1:left], "0123456789.,") {
		return false
	}
	if right == len(s) {
		return true
	}
	c := s[right]
	if c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
		return false
	}
	return (c != '.' && c != ',') || right+1 == len(s) || s[right+1] < '0' || s[right+1] > '9'
}

func (j Listing) SalaryQuotes() []SalaryQuote {
	if j.Pay.High > 0 || j.Pay.Low > 0 || len(j.Bands) > 0 || j.Description == "" {
		return nil
	}
	var result []SalaryQuote
	var previous string
	for raw := range strings.SplitSeq(j.Description, "\n") {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if strings.IndexAny(raw, "0123456789") < 0 {
			// A short label on the previous line can qualify a range.
			previous = ""
			if len(raw) <= 100 {
				previous = raw
			}
			continue
		}
		candidate := previous
		previous = ""
		label := hasSalaryLabel(raw)
		if !label && (candidate == "" || !hasSalaryLabel(candidate)) {
			continue
		}
		line := strings.Join(strings.Fields(raw), " ")
		if !label {
			line = strings.Join(strings.Fields(candidate), " ") + " " + line
		}
		line = strings.ReplaceAll(line, "U.S.", "US")
		from := 0
		series := false
		sharedPeriod := ""
		for _, span := range pricePair.FindAllStringSubmatchIndex(line, 12) {
			left, right := span[0], span[1]
			if left < from || !wholePair(line, left, right) {
				continue
			}
			start := from
			if i := strings.LastIndex(line[from:left], ". "); i >= 0 {
				start += i + 2
				series = false
			}
			if series {
				if i := strings.LastIndex(line[start:left], ";"); i >= 0 {
					start += i + 1
				} else if i := strings.LastIndex(line[start:left], " and "); i >= 0 && salaryRegion.MatchString(line[start+i+5:left]) {
					start += i + 5
				}
			}
			// A Workday summary can flatten a list and its next heading
			// onto one line. Keep the salary clause after the heading.
			if i := payHeading.FindStringIndex(line[start:left]); i != nil {
				start += i[1]
				series = false
			}
			header, tail := line[start:left], line[right:]
			if len(header) > 240 {
				continue
			}
			suffixPlace, suffixPeriod, size, ok := salarySuffix(tail)
			if !ok {
				continue
			}
			pay := parsePair(line[span[2]:span[3]], line[span[4]:span[5]])
			if pay.Low == 0 {
				continue
			}
			if pay.Symbol != "" {
				if code, _, _ := strings.Cut(strings.TrimSpace(header), " "); dollarCode(code) {
					pay.Currency, pay.Symbol = code, ""
				}
			}
			region, period, ok := j.salaryContext(header, suffixPlace, suffixPeriod, pay.Currency, series)
			if !ok {
				continue
			}
			if !series || salaryLabel.MatchString(header) {
				sharedPeriod = ""
				if suffixPlace != "" && suffixPeriod == "" {
					sharedPeriod = period
				}
			} else if period == "" {
				period = sharedPeriod
			}
			if period != "" {
				pay.Period = period
			}
			if pay.Symbol != "" && (pay.Period == "unknown" || !j.dollarLocation()) {
				continue
			}
			right += size
			if right < len(line) && line[right] == ')' && strings.Contains(line[start:right], "(") {
				right++
			}
			text := strings.TrimSpace(line[start:right])
			if len([]rune(text)) > 400 {
				continue
			}
			q := SalaryQuote{Region: region, Pay: pay, Text: text}
			if !slices.Contains(result, q) {
				result = append(result, q)
			}
			if len(result) > 12 {
				return nil
			}
			series = region != ""
			from = right
		}
	}
	return result
}

// QuotedPay uses a regional salary only when the region appears in the
// employer's location fields. Unresolved location or level splits stay separate.
func (j Listing) QuotedPay(quotes []SalaryQuote, locations string) Pay {
	var result Pay
	for _, q := range quotes {
		if q.Region != "" {
			if !placeMatches(locationTerms(j.Location+"\n"+j.Areas), q.Region) {
				continue
			}
			if locations != "" && !placeMatches(locationTerms(locations), q.Region) {
				continue
			}
		} else if len(quotes) > 1 {
			return Pay{}
		}
		if result.Low != 0 && result != q.Pay {
			return Pay{}
		}
		result = q.Pay
	}
	return result
}

// PostedPayRange parses one complete, explicitly timed provider field.
// Prose and regional salary ranges use SalaryQuotes instead.
func PostedPayRange(raw string) Pay {
	raw = strings.TrimSpace(raw)
	var pay Pay
	var unit string
	if pair := pricePair.FindStringSubmatch(raw); pair != nil && strings.HasPrefix(raw, pair[0]) {
		pay = parsePair(pair[1], pair[2])
		unit = strings.TrimSpace(raw[len(pair[0]):])
	} else if fixed := postedAmount.FindStringSubmatch(raw); fixed != nil {
		pay = parsePair(fixed[1], fixed[1])
		unit = fixed[2]
	}
	period := salaryPeriod(strings.ToLower(unit))
	if period == "" || period == "unknown" {
		return Pay{}
	}
	if pay.Symbol != "" {
		return Pay{}
	}
	if pay.Low > 0 {
		pay.Period = period
	}
	return pay
}
