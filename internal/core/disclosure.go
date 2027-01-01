package core

import (
	"regexp"
	"slices"
	"strings"
)

// PayDisclosure is display-only. Unlike a salary quote, it can describe
// variable pay, an unresolved regional split or unspecified compensation.
// It cannot be passed to QuotedPay or used to clear a salary threshold.
type PayDisclosure struct {
	Kind string `json:"kind" enum:"target,total,compensation,regional,base"`
	Pay  Pay    `json:"pay"`
	Text string `json:"text" maxLength:"400"`
}

var (
	areaPay  = regexp.MustCompile(`^(?i:the expected base pay range for this position in the )` + placeName + `(?i: area is)$`)
	localPay = regexp.MustCompile(`^(?i:for )` + placeName + `(?i:[ -]based hires: estimated annual salary of)$`)
	// Require a direct label. A sentence mentioning OTE elsewhere says
	// nothing about whether a particular range includes variable pay.
	compHeading = regexp.MustCompile(`(?i)^(?:in (?:the )?` + salaryRegion.String() + `,? )?(?:the )?(?:typical starting )?(?:annual )?(?:(OTE(?: \(on-target earnings\))?|on-target earnings(?: \(OTE\))?)(?: compensation)? range(?: \(base salary \+ variable\))?|(?:(total|base) )?compensation range)(?: for this (?:role|position))?(?: is| of)?\s*:?$`)
	usStateBand = regexp.MustCompile(`^USA (?:[A-Z][a-z]+ )?base pay range \((?:[A-Z]{2}(?:, [A-Z]{2}){1,15}|all other US states)\)( per year)?:$`)
)

func disclosureKind(header string) (string, string) {
	if areaPay.MatchString(header) {
		return "regional", ""
	}
	if localPay.MatchString(header) {
		return "regional", "year"
	}
	header = strings.ReplaceAll(header, "U.S.", "US")
	if m := usStateBand.FindStringSubmatch(header); m != nil {
		if m[1] != "" {
			return "regional", "year"
		}
		return "regional", ""
	}
	m := compHeading.FindStringSubmatch(header)
	if m == nil {
		return "", ""
	}
	h := strings.ToLower(header)
	period := ""
	if strings.Contains(h, "annual ") {
		period = "year"
	}
	if m[1] != "" {
		return "target", period
	}
	if m[2] != "" {
		return strings.ToLower(m[2]), period
	}
	return "compensation", period
}

// A caller checks for structured pay and salary quotes first. Keep the
// printed label with its range. Never infer the currency or pay period.
func (j Listing) PayDisclosures() []PayDisclosure {
	var out []PayDisclosure
	prev := ""
	for line := range strings.SplitSeq(j.Description, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		header := prev
		prev = ""
		if len(line) > 1200 {
			continue
		}
		line = strings.Join(strings.Fields(line), " ")
		if strings.IndexAny(line, "0123456789") < 0 {
			if k, _ := disclosureKind(line); k != "" {
				prev = line
			}
			continue
		}
		if header != "" {
			line = header + " " + line
		}
		if low := strings.ToLower(line); !strings.Contains(low, "range") && !strings.Contains(low, "salary") {
			continue
		}
		span := pricePair.FindStringSubmatchIndex(line)
		if span == nil || !wholePair(line, span[0], span[1]) {
			continue
		}
		h := strings.TrimSpace(line[:span[0]])
		kind, period := disclosureKind(h)
		if kind == "" {
			continue
		}
		low, high := line[span[2]:span[3]], line[span[4]:span[5]]
		// A single leading sign can label the pair on a regional pay table.
		// Keep the symbol. It does not identify a currency.
		if kind == "regional" && strings.HasPrefix(low, "$") && !payUnit.MatchString(high) {
			high = "$" + high
		}
		p := parsePair(low, high)
		if p.Low == 0 {
			continue
		}
		suffix, sPeriod, n, ok := salarySuffix(line[span[1]:])
		if !ok || suffix != "" || sPeriod != "" && period != "" && period != sPeriod {
			continue
		}
		end := span[1] + n
		if tail := strings.TrimSpace(line[end:]); tail != "" && tail != "." && !strings.HasPrefix(tail, ". ") && !(kind == "regional" && strings.HasPrefix(tail, ", not inclusive of ")) {
			continue
		}
		if sPeriod != "" {
			p.Period = sPeriod
		} else if period != "" {
			p.Period = period
		}
		d := PayDisclosure{Kind: kind, Pay: p, Text: line[:end]}
		if len([]rune(d.Text)) <= 400 && !slices.Contains(out, d) {
			out = append(out, d)
			if len(out) > 12 {
				return nil
			}
		}
	}
	return out
}
