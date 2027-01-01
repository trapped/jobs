package core

import (
	"strings"
	"testing"
)

func TestPayDisclosures(t *testing.T) {
	for _, tc := range []struct {
		kind, text, unit, symbol, period string
		low, high                        int
	}{
		{"compensation", "In Spain, the compensation range for this role is EUR 110,000 - EUR 137,000. Annual training is available.", "EUR", "", "unknown", 110000, 137000},
		{"total", "The annual total compensation range for this role is GBP 160,000 – GBP 195,000.", "GBP", "", "year", 160000, 195000},
		{"target", "In the United States, the OTE (On-Target Earnings) compensation range for this role is $199,000 - $210,000.", "", "$", "unknown", 199000, 210000},
		{"target", "The typical starting On-Target Earnings range (Base Salary + Variable) for this role is:\n€105.100—€166.200 EUR", "EUR", "", "unknown", 105100, 166200},
		{"target", "In Germany, the OTE compensation range for this role is 122000 EUR - 135000 EUR per year.", "EUR", "", "year", 122000, 135000},
		{"base", "In the US, the base compensation range for this role is $112,000 to $134,000", "", "$", "unknown", 112000, 134000},
		{"regional", "USA base pay range (CA, WA, NY, NJ, CT) per year: $151,000 - 198,000", "", "$", "year", 151000, 198000},
		{"regional", "USA Sapphire base pay range (all other U.S. states): $112,000–$165,000", "", "$", "unknown", 112000, 165000},
		{"regional", "For Lisbon based hires: Estimated annual salary of €68,000-84,000", "EUR", "", "year", 68000, 84000},
		{"regional", "The expected base pay range for this position in the New York City area is $125,000 - $142,000, not inclusive of equity.", "", "$", "unknown", 125000, 142000},
	} {
		j := Listing{Title: "Engineer", Location: "Remote", Description: tc.text}
		qs := j.PayDisclosures()
		if len(qs) != 1 || qs[0].Kind != tc.kind || qs[0].Pay != (Pay{Low: tc.low, High: tc.high, Currency: tc.unit, Period: tc.period, Symbol: tc.symbol}) || !strings.HasPrefix(strings.ReplaceAll(tc.text, "\n", " "), qs[0].Text) {
			t.Errorf("%s => %+v", tc.text, qs)
		}
		for _, floor := range []int{1, 1_000_000} {
			m := Match(j, Filter{Role: "Engineer", Currency: "EUR", Salary: floor}, "local", "")
			if len(j.SalaryQuotes()) != 0 || m.AnnualLow != 0 || len(m.Conflicts) > 0 {
				t.Errorf("treated as salary: %q %+v", tc.text, m)
			}
		}
	}
}
func TestPayDisclosureGuardrails(t *testing.T) {
	for _, text := range []string{
		"In Canada, the OTE (On-Target Earnings)/Base compensation range is CAD $100k–$200k.",
		"Our typical bonus range for this role is €5,000-€10,000.",
		"The OTE range for this role is USD 120k – EUR 200k.",
		"The compensation range for this role is €135k - €120k.",
		"Annual total compensation range: EUR 4500-5400 per month.",
		"Compensation range for this position: USD 120 to 150 thousand.",
		"In Sweden, the compensation range for this role is EUR 110k - EUR 145k in Germany.",
		"The salary range is competitive. Please donate €200-€300.",
		"For Lisbon based hires: Estimated annual salary of $80,000-€90,000",
		"The OTE range for this role is €1-2 million.", "Total compensation range €175k.",
		"Compensation range: 120,000 to 180,000",
		"In Germany the total compensation range for this role is €100,000-€110,000 or €60k-70k.",
	} {
		if qs := (Listing{Description: text}).PayDisclosures(); len(qs) > 0 {
			t.Errorf("%q => %+v", text, qs)
		}
	}
}
