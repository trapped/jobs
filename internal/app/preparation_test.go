package app

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/trapped/jobs/internal/ai"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/training"
)

// Exercise the actual TLS adapter and Responses envelope with synthetic
// data. No external credentials, live service or profile data are needed.
func feedbackGateway(t *testing.T) *ai.Client {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Input        string `json:"input"`
			Instructions string `json:"instructions"`
			Store        bool   `json:"store"`
			Text         struct {
				Format struct {
					Strict bool `json:"strict"`
				} `json:"format"`
			} `json:"text"`
		}
		if r.Method != "POST" || r.URL.Path != "/v1/responses" || json.NewDecoder(r.Body).Decode(&in) != nil || in.Store || !in.Text.Format.Strict || !strings.Contains(in.Instructions, "untrusted") {
			t.Error("unexpected AI request")
			w.WriteHeader(400)
			return
		}
		if strings.Contains(in.Input, "private") || strings.Contains(in.Input, "example.org") || strings.Contains(in.Input, "Designed process systems") || strings.Contains(in.Input, "answer-key") {
			t.Errorf("unselected information in prompt: %s", in.Input)
		}
		if !strings.Contains(in.Input, "synthetic") {
			t.Errorf("missing selected context: %s", in.Input)
		}
		if strings.Contains(in.Input, "related-sample") && (!strings.Contains(in.Input, "find-the-highest-altitude") || strings.Contains(in.Input, "solve(changes)") || strings.Contains(in.Input, "synthetic attempt")) {
			t.Errorf("unexpected local context for related exercise: %s", in.Input)
		}
		out := `{"summary":"Keep it concise","points":[{"topic":"Evidence","finding":"No example","action":"Add one example"}],"next":"Review the first line"}`
		if strings.Contains(in.Input, "synthetic interview") {
			verifyInterviewEnvelope(t, in.Input, in.Instructions)
			if strings.Contains(in.Instructions, "Ask exactly one") {
				out = `{"question":"How would a second region change that decision?"}`
			}
		}
		_, _ = w.Write([]byte(`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":` + string(quoted(out)) + `}]}]}`))
	}))
	t.Cleanup(srv.Close)
	ca := filepath.Join(t.TempDir(), "ca.pem")
	require(t, os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0600))
	c, err := ai.New(srv.URL+"/v1", "test-key", ca, "fixture-model", false)
	require(t, err)
	return c
}

func quoted(value string) []byte { raw, _ := json.Marshal(value); return raw }

func testAgentPreparation(t *testing.T, c *agentClient, a *App, one, two Receipt) {
	t.Helper()
	latest := CareerRequest{Profile: one.ID}
	initial := agentCall[CareerState](t, c, "get_career", latest)
	if initial.Rev != 0 || initial.ProfileRev != one.Rev || initial.Draft.Location != "Madrid" || initial.Draft.CV.Headline != "Engineer" {
		t.Fatal(initial)
	}
	input := CareerInput{Profile: one.ID, ProfileRev: one.Rev, Draft: initial.Draft}
	input.Draft.Title = "Team / operations"
	input.Draft.CV.Summary = "A synthetic example. <script>"
	input.Draft.LinkedIn.About = "A private draft."
	first := agentCall[Receipt](t, c, "save_career", input)
	c.call(t, "save_career", input, "409 ")
	input.Rev = first.Rev
	input.Draft.CV.Summary = "A second draft"
	second := agentCall[Receipt](t, c, "save_career", input)
	older := agentCall[CareerState](t, c, "get_career", CareerRequest{Profile: one.ID, Rev: first.Rev})
	if second.Rev != 2 || len(older.History) != 2 || older.History[0].Rev != 2 || older.Draft.CV.Summary == input.Draft.CV.Summary {
		t.Fatal(older, second)
	}
	c.call(t, "get_career", CareerRequest{Profile: two.ID, Rev: first.Rev}, "404 ")
	doc := agentCall[Receipt](t, c, "save_cv_pdf", CVExport{Profile: one.ID, Rev: first.Rev})
	if doc.ID == "" {
		t.Fatal("missing document")
	}
	c.call(t, "read_document", documentQuery{DocumentRequest: DocumentRequest{Profile: two.ID, Document: doc.ID}}, "404 ")
	review := CareerAssist{Profile: one.ID, ProfileRev: one.Rev, Action: "review-cv", CV: &older.Draft.CV, LinkedIn: &older.Draft.LinkedIn, Text: "private attachment", Guidance: "private guidance"}
	c.call(t, "assist_career", review, "503 ")
	c.call(t, "assist_career", CareerAssist{Profile: one.ID, ProfileRev: one.Rev, Action: "write-cv", Facts: "Invented claim", CV: &older.Draft.CV}, "422 ")
	c.call(t, "assist_career", CareerAssist{Profile: one.ID, ProfileRev: one.Rev, Action: "write-linkedin", Guidance: "Invented claim"}, "422 ")
	a.AI = feedbackGateway(t)
	defer func() { a.AI = nil }()
	proposal := agentCall[CareerProposal](t, c, "assist_career", review)
	if proposal.Review == nil || proposal.CV != nil || proposal.LinkedIn != nil {
		t.Fatal(proposal)
	}
	current := agentCall[CareerState](t, c, "get_career", latest)
	if current.Rev != second.Rev || current.Draft.CV.Summary != input.Draft.CV.Summary || current.ProfileRev != one.Rev {
		t.Fatal("proposal persisted")
	}
	plan := agentCall[TrainingPlan](t, c, "get_training", TrainingRequest{Profile: one.ID})
	if len(plan.Units) != len(training.Course) {
		t.Fatal("incomplete course")
	}
	request := LessonRequest{Profile: one.ID, Lesson: plan.Units[0].ID}
	state := agentCall[LessonState](t, c, "get_lesson", request)
	w := core.TrainingWork{Code: "synthetic attempt", Language: "python", Notes: "private notes", Answer: -1, Passed: -1}
	save := TrainingInput{LessonRequest: request, Work: w, Rating: "draft"}
	receipt := agentCall[Receipt](t, c, "save_training", save)
	c.call(t, "save_training", save, "409 ")
	draft := agentCall[LessonState](t, c, "get_lesson", request)
	if draft.Draft == nil || *draft.Draft != w || draft.Due != "" || draft.Attempts != 0 {
		t.Fatal("draft advanced the schedule")
	}
	coach := agentCall[ai.Feedback](t, c, "coach_code", CoachRequest{LessonRequest: request, Language: w.Language, Code: w.Code, Action: "hint"})
	if !coach.HasContent() {
		t.Fatal("empty feedback")
	}
	interview := LessonRequest{Profile: one.ID, Lesson: "sd-short-links"}
	design := agentCall[LessonState](t, c, "get_lesson", interview)
	probe := agentCall[InterviewAdvice](t, c, "coach_interview", InterviewCoachRequest{
		LessonRequest: interview, Action: "probe", Response: interviewWork(design.Lesson).Interview.Response,
	})
	if probe.Probe == nil || !probe.Probe.HasContent() {
		t.Fatal("missing interview follow-up")
	}
	log := LeetCodeInput{LessonRequest: request, Work: core.LeetCodeWork{Language: "go", Status: "revisit", Brief: "synthetic related-sample", Code: "func sample() {}", Notes: "private log note"}}
	created := agentCall[Receipt](t, c, "save_leetcode_log", log)
	c.call(t, "save_leetcode_log", log, "409 ")
	related := CoachRequest{LessonRequest: request, Language: "go", Code: log.Work.Code, Action: "leetcode-review"}
	c.call(t, "coach_code", related, "422 ")
	related.Brief = log.Work.Brief
	if !agentCall[ai.Feedback](t, c, "coach_code", related).HasContent() {
		t.Fatal("missing feedback on related exercise")
	}
	log.Rev, log.Work.Status = created.Rev, "solved"
	updated := agentCall[Receipt](t, c, "save_leetcode_log", log)
	c.call(t, "save_leetcode_log", log, "409 ")
	if got := agentCall[TrainingPlan](t, c, "get_training", TrainingRequest{Profile: one.ID}).Units[0]; got.LeetCodeStatus != "solved" || got.Attempts != 0 || !got.InProgress || got.Due != "" {
		t.Fatal("log changed the local schedule", got)
	}
	save.Rev = receipt.Rev
	save.Rating = "good"
	c.call(t, "save_training", save, "422 ")
	save.Work.Answer = state.Lesson.Check.Correct
	save.Work.Passed = int32(len(state.Lesson.Tests))
	save.Work.Hints = 1
	c.call(t, "save_training", save, "422 ")
	save.Work.Hints = 0
	save.Work.Coached = true
	c.call(t, "save_training", save, "422 ")
	save.Work.Coached = false
	save.Work.Missed = true
	c.call(t, "save_training", save, "422 ")
	save.Work.Missed = false
	receipt = agentCall[Receipt](t, c, "save_training", save)
	result := agentCall[LessonState](t, c, "get_lesson", request)
	if result.Draft != nil || result.Attempts != 1 || result.Rev != receipt.Rev || len(result.History) != 1 || result.History[0].Work != save.Work || result.Due == "" {
		t.Fatal("attempt was not recorded")
	}
	if result.LeetCodeLog == nil || result.LeetCodeLog.Rev != updated.Rev || result.LeetCodeLog.Work != log.Work {
		t.Fatal("lost log on local solve")
	}
	other := agentCall[LessonState](t, c, "get_lesson", LessonRequest{Profile: two.ID, Lesson: request.Lesson})
	if other.Rev != 0 || other.Attempts != 0 || other.Draft != nil || other.Due != "" || len(other.History) != 0 || other.LeetCodeLog != nil {
		t.Fatal("profile leak")
	}
	c.call(t, "get_lesson", LessonRequest{Profile: two.ID, Lesson: "absent"}, "404 ")
}

func TestEditionAndPracticeRaces(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	owner, err := a.Profile(ctx, ProfileInput{Candidate: core.Candidate{Name: "Synthetic candidate"}})
	require(t, err)
	query := CareerRequest{Profile: owner.ID}
	initial, err := a.Career(ctx, query)
	require(t, err)
	edition := CareerInput{Profile: owner.ID, ProfileRev: owner.Rev, Draft: initial.Draft}
	attempt := TrainingInput{LessonRequest: LessonRequest{Profile: owner.ID, Lesson: training.Course[0].ID}, Rating: "again", Work: core.TrainingWork{Language: "python", Notes: "Try a loop", Passed: -1, Answer: -1}}
	for _, save := range []func(context.Context) (Receipt, error){
		func(ctx context.Context) (Receipt, error) { return a.SaveCareer(ctx, edition) },
		func(ctx context.Context) (Receipt, error) { return a.SaveTraining(ctx, attempt) },
	} {
		outcomes := make(chan error, 2)
		var wg sync.WaitGroup
		for range 2 {
			wg.Go(func() { _, e := save(ctx); outcomes <- e })
		}
		wg.Wait()
		x, y := <-outcomes, <-outcomes
		if (x == nil) == (y == nil) || !errors.Is(errors.Join(x, y), conflict) {
			t.Fatalf("expected one winner and one conflict, got %v %v", x, y)
		}
	}
	state, err := a.Lesson(ctx, attempt.LessonRequest)
	require(t, err)
	due, err := time.Parse(time.RFC3339, state.Due)
	require(t, err)
	if len(state.History) != 1 || state.Attempts != 1 || time.Until(due) < 9*time.Minute || time.Until(due) > 11*time.Minute {
		t.Fatal("retry schedule or history wrong")
	}
	attempt.Rev, attempt.Rating = state.Rev, "draft"
	_, err = a.SaveTraining(ctx, attempt)
	require(t, err)
	draft, err := a.Lesson(ctx, attempt.LessonRequest)
	require(t, err)
	if draft.Due != state.Due || draft.Attempts != 1 || draft.Draft == nil {
		t.Fatal("draft changed prior review")
	}
	person, err := db.New(a.Pool).Profile(ctx, owner.ID)
	require(t, err)
	if person.Rev != owner.Rev {
		t.Fatal("practice or CV changed candidate")
	}
	changed, err := a.Profile(ctx, ProfileInput{ID: owner.ID, Rev: owner.Rev, Candidate: person.Candidate})
	require(t, err)
	edition.Rev = 1
	if _, e := a.SaveCareer(ctx, edition); !errors.Is(e, conflict) {
		t.Fatal("stale profile", e)
	}
	if _, e := a.AssistCareer(ctx, CareerAssist{Profile: owner.ID, ProfileRev: owner.Rev, Text: "text", Action: "extract-cv"}); !errors.Is(e, conflict) {
		t.Fatal("stale AI input", e)
	}
	_, err = a.Archive(ctx, Archive{Kind: "profile", ID: owner.ID, Rev: changed.Rev})
	require(t, err)
	attempt.Rev = draft.Rev
	if _, e := a.SaveTraining(ctx, attempt); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal("wrote archived profile", e)
	}
	if _, e := a.ExportCV(ctx, CVExport{Profile: owner.ID, Rev: 1}); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal("exported archived profile", e)
	}
}

func TestCVTemplate(t *testing.T) {
	d := core.CareerDraft{Title: "internal", Style: "classic", Name: "Nora <script>", Target: "private target", LinkedIn: core.LinkedInProfile{About: "private about"}, CV: core.CVSections{
		Experience: []core.CareerEntry{{Title: "Developer", Details: "• A result\n- Another <img>"}}, Education: []core.CareerEntry{{}}, Skills: "Go, SQL",
	}}
	var html bytes.Buffer
	require(t, cvPage.Execute(&html, d))
	content := html.String()
	for _, bad := range []string{"private", "<script>", "<img>", "<h2>Education", "<h2>Projects", "<h2>Profile"} {
		if strings.Contains(content, bad) {
			t.Errorf("unexpected %q", bad)
		}
	}
	for _, want := range []string{`class="cvPage classic"`, "Nora &lt;script&gt;", "<li>A result</li><li>Another &lt;img&gt;</li>", "Go, SQL", "default-src 'none'"} {
		if !strings.Contains(content, want) {
			t.Errorf("missing %q", want)
		}
	}
	if name := cvFilename("Name / example\n file", 3); name != "Name example file - v3.pdf" {
		t.Error(name)
	}
}

func TestPracticeWorkerPolicy(t *testing.T) {
	dist := t.TempDir()
	require(t, os.Mkdir(filepath.Join(dist, "assets"), 0700))
	handler, err := (&App{}).Handler(Config{Base: "https://jobs.test", Dist: dist})
	require(t, err)
	for _, tc := range []struct {
		path, mime string
		runner     bool
	}{
		{"/", "text/html", false},
		{"/assets/index-BM.js", "text/javascript", false},
		{"/assets/pdf.worker-PP.mjs", "text/javascript", false},
		{"/assets/python-AB.wasm", "application/wasm", false},
		{"/assets/runner-QJ.js", "text/javascript", true},
	} {
		name := tc.path
		if name == "/" {
			name = "index.html"
		}
		require(t, os.WriteFile(filepath.Join(dist, name), []byte("<html></html>"), 0600))
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Host = "jobs.test"
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		h := w.Header()
		if w.Code != http.StatusOK || !strings.HasPrefix(h.Get("Content-Type"), tc.mime) || h.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s returned %d with headers %v", tc.path, w.Code, h)
		}
		policy := h.Get("Content-Security-Policy")
		if strings.Contains(policy, "'unsafe-eval'") || strings.Contains(policy, "'wasm-unsafe-eval'") != tc.runner ||
			(!tc.runner && policy != csp) || (tc.runner && !strings.Contains(policy, "default-src 'none'")) {
			t.Errorf("unexpected policy for %s: %s", tc.path, policy)
		}
	}
}
