package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/trapped/jobs/internal/core"
)

const sampleCV = `{"headline":"Engineer","summary":"Built a catalog","skills":"SQL","experience":[{"title":"Engineer","organization":"Studio","location":"Milan","dates":"2023","details":"Maintained an index"}],"education":[],"projects":[],"additional":""}`
const sampleLinkedIn = `{"headline":"Engineer","about":"I build tools.","experience":"","education":"","skills":"SQL","featured":"","additional":""}`
const sampleReview = `{"summary":"Good evidence","points":[{"topic":"Clarity","finding":"Dense","action":"Shorten it"}],"next":"Check figures"}`

func preparationClient(t *testing.T, reply string, verify func(string, string, *jsonschema.Resolved)) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Model        string `json:"model"`
			Store        bool   `json:"store"`
			Stream       bool   `json:"stream"`
			Instructions string `json:"instructions"`
			Input        string `json:"input"`
			Text         struct {
				Format struct {
					Type   string            `json:"type"`
					Schema jsonschema.Schema `json:"schema"`
					Strict bool              `json:"strict"`
				} `json:"format"`
			} `json:"text"`
		}
		if r.URL.Path != "/responses" || r.Header.Get("Authorization") != "Bearer key" || json.NewDecoder(r.Body).Decode(&in) != nil || in.Store || in.Stream || in.Model != "fixture-model" || !in.Text.Format.Strict || in.Text.Format.Type != "json_schema" || !strings.Contains(in.Instructions, "untrusted") {
			t.Error("unsafe or malformed request")
			w.WriteHeader(400)
			return
		}
		shape, err := in.Text.Format.Schema.Resolve(nil)
		if err != nil {
			t.Error(err)
			return
		}
		if verify != nil {
			verify(in.Input, in.Instructions, shape)
		}
		b, _ := json.Marshal(reply)
		_, _ = w.Write([]byte(`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":` + string(b) + `}]}]}`))
	}))
	t.Cleanup(srv.Close)
	return &Client{model: "fixture-model", endpoint: srv.URL, key: "key", client: srv.Client(), slot: make(chan struct{}, 1)}
}

func TestPreparationProposals(t *testing.T) {
	ctx := t.Context()
	source := WritingSource{Facts: "Built a catalog", Target: "Engineer", Guidance: "Shorten the opening", CV: &core.CVSections{Headline: "Engineer"}}
	for _, tc := range []struct {
		action, reply, expected string
		run                     func(*Client) error
	}{
		{"extract-cv", sampleCV, "transcribe", func(c *Client) error {
			p, err := c.ExtractCV(ctx, "Engineer, SQL")
			if err == nil && p.Experience[0].Title != "Engineer" {
				t.Fatal(p)
			}
			return err
		}},
		{"extract-linkedin", sampleLinkedIn, "transcribe", func(c *Client) error { _, err := c.ExtractLinkedIn(ctx, "Engineer, SQL"); return err }},
		{"write-cv", sampleCV, "draft", func(c *Client) error { _, err := c.WriteCV(ctx, source); return err }},
		{"write-linkedin", sampleLinkedIn, "draft", func(c *Client) error { _, err := c.WriteLinkedIn(ctx, source); return err }},
		{"review-cv", sampleReview, "chronology", func(c *Client) error { _, err := c.ReviewCV(ctx, *source.CV, source.Target); return err }},
		{"review-linkedin", sampleReview, "discoverability", func(c *Client) error {
			_, err := c.ReviewLinkedIn(ctx, core.LinkedInProfile{About: "Example"}, source.Target)
			return err
		}},
		{"hint", sampleReview, "socratic", func(c *Client) error { _, err := c.Coach(ctx, CoachingSource{Problem: "Engineer"}, true); return err }},
		{"review", sampleReview, "complexity", func(c *Client) error { _, err := c.Coach(ctx, CoachingSource{Problem: "Engineer"}, false); return err }},
	} {
		t.Run(tc.action, func(t *testing.T) {
			c := preparationClient(t, tc.reply, func(input, prompt string, schema *jsonschema.Resolved) {
				if !strings.Contains(input, "Engineer") || !strings.Contains(strings.ToLower(prompt), tc.expected) {
					t.Error("wrong prompt or evidence", input, prompt)
				}
				if strings.Contains(input, source.Guidance) != strings.HasPrefix(tc.action, "write-") {
					t.Error("editorial guidance belongs only in writing requests")
				}
				var value any
				if json.Unmarshal([]byte(tc.reply), &value) != nil || schema.Validate(value) != nil {
					t.Errorf("valid reply fails transmitted schema: %v", schema.Validate(value))
				}
			})
			if err := tc.run(c); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestRejectMalformedProposals(t *testing.T) {
	ctx := t.Context()
	for _, output := range []string{
		"not json", `{"headline":"Only one field"}`,
		strings.Replace(sampleCV, `"Engineer"`, "null", 1),
		strings.Replace(sampleCV, `"education":[]`, `"education":null`, 1),
		strings.Replace(sampleCV, `"headline"`, `"unknown":true,"headline"`, 1),
		strings.Replace(sampleCV, `"headline"`, `"headline":"a","headline"`, 1),
		strings.Replace(sampleCV, "Engineer", strings.Repeat("X", 181), 1),
		strings.Replace(sampleCV, `"title":"Engineer"`, `"title":"" ,"unexpected":1`, 1),
		`{"headline":"  ","summary":"","skills":"","experience":[],"education":[],"projects":[],"additional":""}`,
	} {
		c := preparationClient(t, output, nil)
		var outcome string
		c.Record = func(_ context.Context, v Trace) { outcome = v.Outcome }
		if p, err := c.ExtractCV(ctx, "source"); p != nil || !errors.Is(err, ErrInvalid) || outcome != "invalid" {
			t.Errorf("accepted %q: %#v %v %v", output, p, err, outcome)
		}
	}
	for _, output := range []string{`{"summary":"Summary","points":[],"next":"Retry"}`, strings.Replace(sampleReview, "Dense", " ", 1)} {
		c := preparationClient(t, output, nil)
		if p, err := c.Coach(ctx, CoachingSource{}, true); p != nil || !errors.Is(err, ErrInvalid) {
			t.Error("incomplete feedback", p, err)
		}
	}
}

func TestInterviewProtocols(t *testing.T) {
	ctx := t.Context()
	src := InterviewSource{Track: "ai", Case: "training stopped", Response: core.InterviewResponse{Approach: "compare gradients"}}
	for _, tc := range []struct {
		reply, phrase string
		run           func(*Client) error
	}{
		{`{"question":"Which split is held out?"}`, "one new", func(c *Client) error { _, err := c.ProbeInterview(ctx, src); return err }},
		{sampleReview, "Socratic", func(c *Client) error { _, err := c.ReviewInterview(ctx, src, true); return err }},
		{sampleReview, "Recompute", func(c *Client) error { _, err := c.ReviewInterview(ctx, src, false); return err }},
	} {
		c := preparationClient(t, tc.reply, func(input, prompt string, schema *jsonschema.Resolved) {
			if !strings.Contains(input, src.Response.Approach) || !strings.Contains(prompt, tc.phrase) || !strings.Contains(prompt, "ML and LLM") {
				t.Error("wrong protocol")
			}
			var value any
			if json.Unmarshal([]byte(tc.reply), &value) != nil || schema.Validate(value) != nil {
				t.Error("wrong structured reply contract")
			}
		})
		if err := tc.run(c); err != nil {
			t.Error(err)
		}
	}
	for _, raw := range []string{"{}", sampleReview, `{"question":" "}`, `{"question":"Example?","solution":"not requested"}`, `{"question":"` + strings.Repeat("x", 601) + `"}`} {
		c := preparationClient(t, raw, nil)
		if p, err := c.ProbeInterview(ctx, src); p != nil || !errors.Is(err, ErrInvalid) {
			t.Error("accepted malformed question", p, err)
		}
	}
}
