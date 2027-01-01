package find

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/trapped/jobs/internal/core"
)

var currency = regexp.MustCompile("^[A-Z]{3}$")

// The catalog stores whole amounts. Leave ambiguous bands to the operator.
// In particular, never infer an annual salary by multiplying hourly wages.
func band(low, high float64, code, period string) core.Pay {
	code = strings.ToUpper(code)
	if low <= 0 || high < low || high > 1e9 || !currency.MatchString(code) || period == "" ||
		math.Trunc(low) != low || math.Trunc(high) != high {
		return core.Pay{}
	}
	return core.Pay{Low: int(low), High: int(high), Currency: code, Period: period}
}

type greenhouseRange struct {
	Title    string  `json:"title"`
	Low      float64 `json:"min_cents"`
	High     float64 `json:"max_cents"`
	Currency string  `json:"currency_type"`
}

var annual = regexp.MustCompile(`(?i)\b(annual|annually|per year|yearly)\b`)
var hourly = regexp.MustCompile(`(?i)\b(hourly|per hour)\b`)

func greenhousePay(raw jsontext.Value) core.Pay {
	var ranges []greenhouseRange
	if len(raw) == 0 || json.Unmarshal(raw, &ranges) != nil || len(ranges) != 1 {
		return core.Pay{}
	}
	r := ranges[0]
	var period string
	year, hour := annual.MatchString(r.Title), hourly.MatchString(r.Title)
	switch {
	case year && !hour:
		period = "year"
	case hour && !year:
		period = "hour"
	}
	return band(r.Low/100, r.High/100, r.Currency, period)
}

type ashbyComp struct {
	Tiers []struct {
		Title string `json:"title"`
		Parts []struct {
			Type     string  `json:"compensationType"`
			Interval string  `json:"interval"`
			Currency string  `json:"currencyCode"`
			Low      float64 `json:"minValue"`
			High     float64 `json:"maxValue"`
		} `json:"components"`
	} `json:"compensationTiers"`
}

func ashbyPay(raw jsontext.Value) core.Pay {
	var pay ashbyComp
	if len(raw) == 0 || json.Unmarshal(raw, &pay) != nil || len(pay.Tiers) != 1 {
		return core.Pay{}
	}
	var result core.Pay
	count := 0
	for _, p := range pay.Tiers[0].Parts {
		if p.Type != "Salary" {
			continue
		}
		count++
		if count > 1 {
			return core.Pay{}
		}
		result = band(p.Low, p.High, p.Currency, interval(p.Interval))
	}
	return result
}

func interval(s string) string {
	switch s {
	case "per-year", "1 YEAR":
		return "year"
	case "per-month", "1 MONTH":
		return "month"
	case "per-week", "1 WEEK":
		return "week"
	case "per-day", "1 DAY":
		return "day"
	case "per-hour", "1 HOUR":
		return "hour"
	}
	return ""
}

// Keep separate levels and locations separate. Never turn an employer's
// highest possible tier into an estimate of pay for a particular person.
func ashbyBands(raw jsontext.Value) []core.SalaryBand {
	var pay ashbyComp
	if len(raw) == 0 || json.Unmarshal(raw, &pay) != nil || len(pay.Tiers) < 2 || len(pay.Tiers) > 30 {
		return nil
	}
	var bands []core.SalaryBand
	for _, tier := range pay.Tiers {
		var salary core.Pay
		for _, p := range tier.Parts {
			if p.Type != "Salary" {
				continue
			}
			if salary.Low != 0 {
				return nil
			}
			salary = band(p.Low, p.High, p.Currency, interval(p.Interval))
			if salary.Low == 0 {
				return nil
			}
		}
		if salary.Low == 0 || strings.TrimSpace(tier.Title) == "" {
			return nil
		}
		bands = append(bands, core.SalaryBand{Label: Short(tier.Title, 150), Pay: salary})
	}
	return bands
}

var (
	payLabel = regexp.MustCompile(`(?i)\b(salar(y|ies|io|ial|i)|pay|base|compensation|wages?|salaire|rémunération|gehalt|retribución|remuneración|stipendio)\b`)
	money    = regexp.MustCompile(`(?i)(?:[$€£¥₹]|\b(?:eur|usd|gbp|cad|aud|chf|inr|jpy|brl|pln|sek|nok|dkk|mxn|sgd))[\s\x{00a0}]*[0-9]|[0-9]k?[\s\x{00a0}]*(?:[$€£¥₹]|(?:eur|usd|gbp|cad|aud|chf|inr|jpy|brl|pln|sek|nok|dkk|mxn|sgd)\b)`)
)

// PayExcerpts quotes the employer's words when a structured salary is
// unavailable. These fragments cannot affect pay, eligibility or ranking.
func PayExcerpts(description string) []string {
	var excerpts []string
	var previous string
	for line := range strings.SplitSeq(description, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		text := line
		if !payLabel.MatchString(line) && len(previous) <= 90 && payLabel.MatchString(previous) && !money.MatchString(previous) {
			text = previous + " " + line
		}
		previous = line
		if !payLabel.MatchString(text) {
			continue
		}
		mark := money.FindStringIndex(text)
		if mark == nil {
			continue
		}
		left, right := []rune(text[:mark[0]]), []rune(text[mark[0]:])
		if len(left) > 130 {
			left = append([]rune("…"), left[len(left)-130:]...)
		}
		if len(right) > 210 {
			end := string(right[:210])
			if i := strings.LastIndex(end, ". "); i >= 24 {
				right = []rune(end[:i+1])
			} else {
				right = append(right[:210], '…')
			}
		}
		excerpt := string(left) + string(right)
		if !payLabel.MatchString(excerpt) || slices.Contains(excerpts, excerpt) {
			continue
		}
		excerpts = append(excerpts, excerpt)
		if len(excerpts) == 3 {
			break
		}
	}
	return excerpts
}
