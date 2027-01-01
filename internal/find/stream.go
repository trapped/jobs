package find

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
)

type feedCounts struct {
	records  int
	expected *int
}

// A board can repeat thousands of locations on every vacancy. Read one
// element at a time and separately bound the decompressed bytes, record
// size and retained fields. Discard the whole feed on a framing error.
// A well-formed inventory with missing rows can still supply positive ads.
func streamRecords[T any](body io.Reader, field string, maxRecords int, visit func(T) int) (counts feedCounts, err error) {
	const (
		maxBytes = 128 << 20
		maxItem  = 2 << 20
		maxSaved = 48 << 20
	)
	input := &io.LimitedReader{R: body, N: maxBytes + 1}
	chunk := &io.LimitedReader{R: input, N: maxItem + 1}
	d := jsontext.NewDecoder(chunk)
	take := func(kind jsontext.Kind) bool {
		t, err := d.ReadToken()
		return err == nil && t.Kind() == kind
	}
	if !take('{') {
		return counts, ErrFeed
	}
	found, saved := false, 0
	for d.PeekKind() != '}' {
		chunk.N = maxItem + 1
		key, err := d.ReadToken()
		if err != nil {
			return counts, ErrFeed
		}
		switch key.String() {
		case "meta":
			var meta struct {
				Total *int `json:"total"`
			}
			if json.UnmarshalDecode(d, &meta) != nil {
				return counts, ErrFeed
			}
			counts.expected = meta.Total
		case field:
			if found || !take('[') {
				return counts, ErrFeed
			}
			found = true
			for d.PeekKind() != ']' {
				chunk.N = maxItem + 1
				start := d.InputOffset()
				var row T
				if counts.records >= maxRecords || json.UnmarshalDecode(d, &row) != nil || d.InputOffset()-start > maxItem {
					return counts, ErrFeed
				}
				counts.records++
				saved += visit(row)
				if saved > maxSaved {
					return counts, ErrFeed
				}
			}
			if !take(']') {
				return counts, ErrFeed
			}
		default:
			if d.SkipValue() != nil {
				return counts, ErrFeed
			}
		}
	}
	if !found || !take('}') {
		return counts, ErrFeed
	}
	if _, err := d.ReadToken(); err != io.EOF || input.N == 0 || chunk.N == 0 {
		return counts, ErrFeed
	}
	return counts, nil
}
