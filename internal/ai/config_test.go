package ai

import (
	"strings"
	"testing"
)

func TestConfiguration(t *testing.T) {
	const base = "https://gateway.example.org/v1"
	const model = "provider/model-1"
	const key = "fixture-key"
	c, err := New("", "", "", "", false)
	if c != nil || err != nil || c.Model() != "" {
		t.Fatal("AI must be opt-in")
	}
	for _, tc := range []struct {
		url, token, model string
		decisions         bool
	}{
		{"", "", "", true},
		{base, key, "", false},
		{"", key, model, false},
		{"http://gateway.example.org/v1", key, model, false},
		{"https://login@gateway.example.org/v1", key, model, false},
		{base + "?debug=1", key, model, false},
		{base, key, "bad model", false},
		{base, key, model, true},
	} {
		c, err = New(tc.url, tc.token, "", tc.model, tc.decisions)
		if c != nil || err == nil || strings.Contains(err.Error(), key) {
			t.Fatal("bad settings accepted or echoed", err)
		}
	}
	c, err = New(base, key, "", model, false)
	if err != nil || c == nil || c.Model() != model || c.Decisions {
		t.Fatal(err)
	}
}
