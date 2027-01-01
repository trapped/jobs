package core

import (
	"slices"
	"strings"
	"testing"
)

const spainBase = "In Spain, the Base compensation range for this role is EUR\u00a096,846 – EUR 121,058."

func TestSalaryInDescription(t *testing.T) {
	for _, tc := range []struct {
		text, region, code, period string
		low, high                  int
	}{
		{"Base salary: €80k–€120k, annual leave and benefits", "", "EUR", "unknown", 80000, 120000},
		{"Salary €80k-€120k, an additional bonus", "", "EUR", "unknown", 80000, 120000},
		{"Salary: EUR 80,000 – EUR 120,000 annual bonus available", "", "EUR", "unknown", 80000, 120000},
		{"We can offer a gross salary of 130k - 185k EUR (annual)", "", "EUR", "year", 130000, 185000},
		{"Salaire 80k€ - 120k€ par an", "", "EUR", "year", 80000, 120000},
		{"Gross salary range: CHF 139'000–190'000 p.a.", "", "CHF", "year", 139000, 190000},
		{"Base salary €120k–€140k in Spain per year", "Spain", "EUR", "year", 120000, 140000},
		{"Salary €130k–€155k annually (Ireland)", "Ireland", "EUR", "year", 130000, 155000},
		{spainBase + " We also have an annual leave policy.", "Spain", "EUR", "unknown", 96846, 121058},
		{"ESP base pay range per year: €103,000 - €139,000", "Spain", "EUR", "year", 103000, 139000},
		{"Annual base salary: €101k–€121k plus equity.", "", "EUR", "year", 101000, 121000},
		{"Base pay: USD $120,000.00 to $155,000.00 annually", "", "USD", "year", 120000, 155000},
		{"In Canada, the base salary range is CAD $92,000 to $CAD 120,000", "Canada", "CAD", "unknown", 92000, 120000},
		{"The salary range shown (€65–75k gross/year) is a general guideline.", "", "EUR", "year", 65000, 75000},
		{"Salary range\nCHF 98’000 — 120’000 per annum", "", "CHF", "year", 98000, 120000},
		{"Salary range: 110\u202f000 - 150\u202f000 EUR /year", "", "EUR", "year", 110000, 150000},
		{"Salario entre 40.000 € y 55.000 € brutos anuales", "", "EUR", "year", 40000, 55000},
		{"Salario bruto: 38,5k–44k EUR al año", "", "EUR", "year", 38500, 44000},
		{"Monthly base salary: 4,800–5,100 euros", "", "EUR", "month", 4800, 5100},
		{"Base pay £38 – £48 per hour", "", "GBP", "hour", 38, 48},
		{"Salary range $152,000–175,000 USD per year", "", "USD", "year", 152000, 175000},
		{"Salary 60-80 SEK per day", "", "SEK", "day", 60, 80},
	} {
		got := Listing{Description: tc.text}.SalaryQuotes()
		if len(got) != 1 || got[0].Region != tc.region || got[0].Pay != (Pay{Low: tc.low, High: tc.high, Currency: tc.code, Period: tc.period}) || got[0].Text == "" {
			t.Errorf("%q => %+v", tc.text, got)
		}
	}
}

func TestRejectAmbiguousSalaryText(t *testing.T) {
	for _, s := range []string{
		"In Spain, the OTE compensation range for this role is EUR 225,000 – EUR 265,000.",
		"In Canada, the OTE (On-Target Earnings)/Base compensation range is CAD $100k–$200k.",
		"The total compensation salary range including equity: €140,000 – €185,000 per year.",
		"Annual salary €110k – €145k including bonuses",
		"Salary: £110,000–145,000 per year (including commission)",
		"Bonus EUR 141,200 – 151,200. Our base salary is competitive.",
		"We will support your annual training budget of €800–1,200. Salary reviewed yearly.",
		"Salary is competitive. Home office stipend €800-1,200 per year",
		"The salary range is €96,846–USD 121,058.",
		"Base salary €120,000 to €90,000.",
		"Annual base pay $140k-$150k", "Salary €70,000", "Salary EUR 13x–15k",
		"Salary range: EUR 90,000—110,000.59", "Salary: 10–20 EUR per hour annually",
		"Salary €1,300–1,400,00", "Salary range €134,000–146,000,000,000",
		"Annual full time base salary: €100-130 million", "Base pay €120-180T",
		"Salary €100-150k total cash", "Salary €90-100k/year bonus included",
		"Salary: €110,000–€120,000 in London", "Salary: €88,000–€121,000 for Spain in Portugal",
		"Salary: 10k-50k", "Salary: CNY 60k-80k", "Annual salary €96k to $110k",
		"€150,000 to €165,000 for 12 months", "Salary range 90-110 million USD",
	} {
		if quotes := (Listing{Description: s}).SalaryQuotes(); len(quotes) > 0 {
			t.Errorf("%q => %+v", s, quotes)
		}
	}
}

func TestSalaryLocationAndPeriod(t *testing.T) {
	const text = "Salary Range: Poland - 300,000 – 395,000 PLN per year (gross) and Bulgaria 80,000 - 90,000 Euro per year (gross)"
	j := Listing{Title: "Engineer", Location: "Remote Bulgaria, Poland, Spain", Description: text}
	quotes := j.SalaryQuotes()
	if len(quotes) != 2 || quotes[0].Pay.Period != "year" || quotes[1].Pay.Period != "year" || j.QuotedPay(quotes, "Poland").Low != 300000 || j.QuotedPay(quotes, "Bulgaria").High != 90000 || j.QuotedPay(quotes, "Spain").High != 0 || j.QuotedPay(quotes, "").Low != 0 {
		t.Fatal(quotes)
	}
	f := Filter{Role: "Engineer", Location: "Spain", Salary: 140000, Currency: "EUR"}
	for _, tc := range []struct {
		text, conflict, unknown string
		annual                  int
	}{
		{text, "", "Check which regional or level range applies", 0},
		{spainBase, "", "Below salary floor if annual · verify pay period", 0},
		{"ESP base pay range per year: €103,000–€139,000", "Below salary floor", "", 0},
		{"Base salary €132k—€155k annually", "", "Check pay range", 0},
		{"Base salary €145k—€165k annually", "", "", 145000},
		{"Base salary €145k—€165k", "", "Check the published salary period", 0},
		{"Base salary: $140k to $170k USD per year", "", "Annual pay unverified", 0},
		{"Base salary: €45–€80 per hour", "", "Annual pay unverified", 0},
		{"Base salary: €145k—€170k annually\nBase salary: €115k–€119k annually", "", "Check which regional or level range applies", 0},
	} {
		j.Description = tc.text
		fit := Match(j, f, "local", "")
		if tc.annual != fit.AnnualLow || tc.conflict != "" && !slices.Contains(fit.Conflicts, tc.conflict) || tc.conflict == "" && len(fit.Conflicts) > 0 || tc.unknown != "" && !slices.Contains(fit.Unknown, tc.unknown) || tc.unknown == "" && len(fit.Unknown) > 0 {
			t.Errorf("%s => %#v", tc.text, fit)
		}
	}
	j.Description = spainBase
	j.Pay = Pay{Low: 145000, High: 175000, Currency: "EUR", Period: "year"}
	if len(j.SalaryQuotes()) > 0 || Match(j, f, "local", "").AnnualLow != 145000 {
		t.Fatal("description replaced structured pay")
	}
	j.Bands = []SalaryBand{{Label: "Spain", Pay: j.Pay}}
	j.Pay = Pay{}
	if len(j.SalaryQuotes()) > 0 || Match(j, f, "local", "").AnnualLow != 145000 {
		t.Fatal("description replaced structured band")
	}
}

func TestSalaryRegionsAfterAmounts(t *testing.T) {
	j := Listing{Location: "Spain, Ireland", Description: "Annual salary ranges: €140,000 – €175,000 in Ireland, €90,000 – €115,000 in Spain."}
	q := j.SalaryQuotes()
	if len(q) != 2 || q[0].Region != "Ireland" || q[1].Region != "Spain" || q[1].Pay.Period != "year" || j.QuotedPay(q, "Spain").High != 115000 || j.QuotedPay(q, "Ireland").Low != 140000 || j.QuotedPay(q, "").Low != 0 {
		t.Fatal(q)
	}
	j.Description = "Salary: €90k-€110k per year in Spain. Base salary €115k–€140k in Ireland."
	q = j.SalaryQuotes()
	if len(q) != 2 || q[0].Pay.Period != "year" || q[1].Pay.Period != "unknown" {
		t.Fatal(q)
	}
}

func TestPostedPayRange(t *testing.T) {
	for input, want := range map[string]Pay{
		"35.000 € - 55.000 € Anual":         {Low: 35000, High: 55000, Currency: "EUR", Period: "year"},
		"500 € - 1.500 € Monatlich":         {Low: 500, High: 1500, Currency: "EUR", Period: "month"},
		"1.290 € Monatlich":                 {Low: 1290, High: 1290, Currency: "EUR", Period: "month"},
		"CHF 120.000 Jährlich":              {Low: 120000, High: 120000, Currency: "CHF", Period: "year"},
		"25 € Stündlich":                    {Low: 25, High: 25, Currency: "EUR", Period: "hour"},
		"€1,200":                            {},
		"$1,200 monthly":                    {},
		"1.290 € Bonus Monatlich":           {},
		"up to £82,000 yearly":              {},
		"€1,000 per month plus bonus":       {},
		"534 € - 800 € Mensual":             {Low: 534, High: 800, Currency: "EUR", Period: "month"},
		"£70,000 - £100,000 Annual":         {Low: 70000, High: 100000, Currency: "GBP", Period: "year"},
		"$100,000 - $120,000 Annual":        {},
		"€20,648.6 - €23,382.97 Annual":     {},
		"35.000 € - 55.000 €":               {},
		"£70,000 - €100,000 Annual":         {},
		"Bonus €5,000 - €6,000 annual":      {},
		"€30,000 - €50,000 annual + equity": {},
	} {
		if got := PostedPayRange(input); got != want {
			t.Errorf("%q: %+v, want %+v", input, got, want)
		}
	}
}

func TestEmployerAndAreaSalaryLabels(t *testing.T) {
	for _, tc := range []struct {
		company, location, words, region string
		want                             Pay
	}{
		{"Planta", "Milan", "Indicative gross annual salary: €35,000 - €45,000.", "", Pay{Low: 35000, High: 45000, Currency: "EUR", Period: "year"}},
		{"Widgets", "Spain", "● For Spain based hires: Estimated annual salary is between €156,000 - €215,000.", "Spain", Pay{Low: 156000, High: 215000, Currency: "EUR", Period: "year"}},
		{"Widgets", "Lisbon", "For Lisbon-based hires: Estimated annual salary of €52k-€96k", "Lisbon", Pay{Low: 52000, High: 96000, Currency: "EUR", Period: "year"}},
		{"Widgets", "Toronto, Canada", "The expected base pay range for this position in the Toronto area is CAD $36 - CAD $42 per hour.", "Toronto", Pay{Low: 36, High: 42, Currency: "CAD", Period: "hour"}},
		{"Tools", "Canada", "Tools’s base salary range for this role in Canada is:\n$120,000—$160,000 CAD", "Canada", Pay{Low: 120000, High: 160000, Currency: "CAD", Period: "unknown"}},
		{"Tools", "US", "Tools's base salary range for this role in the U.S. is:\n$95,000—$120,000 USD", "United States", Pay{Low: 95000, High: 120000, Currency: "USD", Period: "unknown"}},
		{"Tools", "Remote UK", "GBP base pay range per year: £120,000 - £168,000", "", Pay{Low: 120000, High: 168000, Currency: "GBP", Period: "year"}},
	} {
		l := Listing{Company: tc.company, Location: tc.location, Description: tc.words}
		q := l.SalaryQuotes()
		if len(q) != 1 || q[0].Region != tc.region || q[0].Pay != tc.want || l.QuotedPay(q, "") != tc.want {
			t.Errorf("%q => %+v", tc.words, q)
		}
		if tc.region != "" && l.QuotedPay(q, "Belgium").Low != 0 {
			t.Fatal("applied foreign pay", q)
		}
	}
	for _, raw := range []string{
		"Other’s annual base salary is €110,000–€120,000.",
		"Tools's target salary including equity is €130,000-€180,000.",
		"For Spain-based hires: Indicative annual salary including commission €110k-€170k",
		"For Madrid based hires: Estimated annual salary is between €45k and €70k.",
		"For Spain based hires: Salary €40k-€60k in France.",
		"The typical starting On-Target Earnings range (Base Salary + Variable) for this role is:\n€105.100—€166.200 EUR",
		"GBP base pay range per year: €120,000 - €168,000",
		"The full-time base annual salary for this position is expected to range between $93,000 to $155,000.",
	} {
		l := Listing{Company: "Tools", Location: "Barcelona, Spain", Description: raw}
		if got := l.SalaryQuotes(); len(got) != 0 {
			t.Errorf("%q => %+v", raw, got)
		}
	}
}

func TestSymbolOnlyPay(t *testing.T) {
	const rangeText = "The full-time base annual salary for this position is expected to range between $93,000 to $155,000"
	j := Listing{Title: "Engineer", Location: "US - Vacaville, CA", Description: strings.Repeat("Equipment design ", 25) + "What you will get " + rangeText + ". In addition, we offer a bonus."}
	quotes := j.SalaryQuotes()
	if len(quotes) != 1 || quotes[0].Pay.Symbol != "$" || quotes[0].Text != rangeText || quotes[0].Pay.Currency != "" || quotes[0].Pay.Low != 93000 || quotes[0].Pay.High != 155000 || quotes[0].Pay.Period != "year" {
		t.Fatalf("expected only the printed range and period: %+v", quotes)
	}
	for _, currency := range []string{"USD", "CAD", "AUD", "EUR", ""} {
		for _, floor := range []int{80000, 190000} {
			fit := Match(j, Filter{Role: "Engineer", Currency: currency, Salary: floor}, "local", "")
			if fit.AnnualLow != 0 || len(fit.Conflicts) > 0 || !slices.Contains(fit.Unknown, "Check the currency of the $ range") {
				t.Error(currency, floor, fit)
			}
		}
	}
	for _, raw := range []string{
		"Annual salary between $93,000 to €155,000",
		"Annual salary between $93,000 to $155,000 million",
		"Annual salary between $93,000 to $155,000 including commission",
		"Salary $93,000 to $155,000. Annual leave is provided.",
		"Annual compensation including bonus $93,000 to $155,000",
		"The total annual salary including OTE ranges from $93,000 to $155,000",
		"Annual salary in GBP $93,000 to $155,000",
		"Salary $93,000 to $155,000, annual bonus available",
		"Annual salary $90k to 120k",
	} {
		j.Description = raw
		if got := j.SalaryQuotes(); len(got) != 0 {
			t.Errorf("%q => %+v", raw, got)
		}
	}
}

func TestSymbolAndCodeMustAgree(t *testing.T) {
	j := Listing{Title: "Engineer", Location: "Vancouver, Canada", Description: "CAN base pay range per year: $77,000 - $127,000"}
	q := j.SalaryQuotes()
	if len(q) != 1 || q[0].Region != "Canada" || q[0].Pay.Symbol != "$" || q[0].Pay.Currency != "" || j.QuotedPay(q, "Spain").High > 0 {
		t.Fatal(q)
	}
	for _, code := range []string{"CAD", "USD", "AUD", "NZD", "HKD", "SGD", "MXN"} {
		j.Description = code + " base salary per year: $77,000–$127,000"
		q = j.SalaryQuotes()
		if len(q) != 1 || q[0].Pay.Symbol != "" || q[0].Pay.Currency != code || Match(j, Filter{Role: "Engineer", Currency: code, Salary: 72000}, "local", "").AnnualLow != 77000 {
			t.Error(code, q)
		}
	}
	for _, raw := range []string{"EUR base salary per year: $77,000–$127,000", "CAD base salary per year: $77,000–$127,000 USD", "Salary: MXN 77,000–$127,000 GBP per year"} {
		j.Description = raw
		if got := j.SalaryQuotes(); len(got) != 0 {
			t.Errorf("%q => %+v", raw, got)
		}
	}
}
