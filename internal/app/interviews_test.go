package app

import (
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/trapped/jobs/internal/ai"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/training"
)

func verifyInterviewEnvelope(t *testing.T, input, prompt string) {
	t.Helper()
	var source ai.InterviewSource
	if err := json.Unmarshal([]byte(input), &source); err != nil {
		t.Error(err)
		return
	}
	id := "sd-short-links"
	if source.Track == training.AI {
		id = "ai-attention"
		if strings.Contains(prompt, "fixtures and counterexamples") {
			id = "ai-eval-support"
		} else if !strings.Contains(prompt, "ML and LLM") {
			t.Error("missing AI interview focus")
		}
		if source.Language != "python" || source.Code != "synthetic implementation" || source.TestResult != "3 passed" {
			t.Error("wrong AI evidence")
		}
	} else if source.Track != training.Systems || !strings.Contains(prompt, "system design") || source.Code+source.Language+source.Task+source.TestResult != "" {
		t.Error("unrelated code in design request")
	}
	l, _ := training.Lookup(id)
	if len(l.Tests) > 0 && !strings.Contains(source.Task, "solve("+l.Parameters+")") {
		t.Error("wrong lab signature")
	}
	c := l.Interview
	if source.Case != l.Problem || source.Clarification != c.Context || !strings.Contains(source.Estimate, c.Estimate.Question) || source.FollowUp != c.FollowUp.Question || source.Response.Approach != "synthetic interview" || len(source.Response.Flow) != 1 {
		t.Error("missing selected case or response")
	}
	if strings.Contains(input, c.Estimate.Why) || strings.Contains(input, c.FollowUp.Answer) || strings.Contains(input, l.Explanation) || strings.Contains(input, "private") || strings.Contains(input, "solutionKey") {
		t.Error("additional evidence in interview payload")
	}
	if strings.Contains(prompt, "supplied criteria") != slices.Equal(source.Criteria, c.Rubric) {
		t.Error("criteria outside full review")
	}
}

func interviewWork(l training.Lesson) core.TrainingWork {
	w := core.TrainingWork{Language: "python", Notes: "private reflection", Answer: l.Check.Correct, Passed: -1, Interview: &core.InterviewWork{
		Mode: "guided", Step: "review", Seconds: 410, Calculated: true, Rubric: []int32{1, 1, 1, 1},
		Response: core.InterviewResponse{Scope: "question", Approach: "synthetic interview", Validation: "test", FollowUp: "new constraint", Estimate: strconv.Itoa(l.Interview.Estimate.Value), Flow: []core.FlowLink{{From: "A", Action: "publish", To: "B"}}},
	}}
	if len(l.Tests) > 0 {
		w.Code = "synthetic implementation"
		w.Passed = int32(len(l.Tests))
	}
	return w
}

func TestInterviewRatings(t *testing.T) {
	for _, id := range []string{"sd-short-links", "ai-attention", "ai-eval-support", "ai-eval-launch"} {
		l, _ := training.Lookup(id)
		for _, rating := range []string{"draft", "again", "hard", "good", "easy"} {
			if err := checkRating(l, interviewWork(l), rating); err != nil {
				t.Error(id, rating, err)
			}
		}
		for _, mutate := range []func(*core.TrainingWork){
			func(w *core.TrainingWork) { w.Interview = nil },
			func(w *core.TrainingWork) { w.Interview.Response.Scope = "  " },
			func(w *core.TrainingWork) { w.Interview.Response.Approach = "" },
			func(w *core.TrainingWork) { w.Interview.Response.FollowUp = "" },
			func(w *core.TrainingWork) { w.Interview.Response.Validation = "" },
			func(w *core.TrainingWork) { w.Interview.Response.Reply = "no question" },
			func(w *core.TrainingWork) { w.Interview.Calculated = false },
			func(w *core.TrainingWork) { w.Interview.Response.Estimate = "invalid" },
			func(w *core.TrainingWork) { w.Interview.Rubric[1] = -1 },
			func(w *core.TrainingWork) { w.Interview.Rubric[1] = 2 },
			func(w *core.TrainingWork) { w.Interview.Rubric = nil },
			func(w *core.TrainingWork) { w.Interview.Seconds = int32(60*l.Minutes + 1) },
			func(w *core.TrainingWork) { w.Passed = 0 },
			func(w *core.TrainingWork) {
				if len(l.Tests) > 0 {
					w.Code = " "
				} else {
					w.Code = "ignored code"
				}
			},
		} {
			w := interviewWork(l)
			mutate(&w)
			if checkRating(l, w, "hard") == nil {
				t.Errorf("%s accepted incomplete interview %+v", id, w)
			}
		}
		for _, mutate := range []func(*core.TrainingWork){
			func(w *core.TrainingWork) { w.Interview.Rubric[0] = 0 },
			func(w *core.TrainingWork) { w.Answer = -1 },
			func(w *core.TrainingWork) { w.Hints = 1 },
			func(w *core.TrainingWork) { w.Coached = true },
			func(w *core.TrainingWork) { w.Missed = true },
			func(w *core.TrainingWork) { w.Solution = true },
		} {
			w := interviewWork(l)
			mutate(&w)
			if checkRating(l, w, "hard") != nil || checkRating(l, w, "good") == nil || checkRating(l, w, "easy") == nil {
				t.Error("incorrect assisted rating", id)
			}
		}
		blank := core.TrainingWork{Language: "python", Passed: -1, Answer: -1, Interview: &core.InterviewWork{Mode: "mock", Step: "scope", Rubric: []int32{-1, -1, -1, -1}}}
		if checkRating(l, blank, "draft") != nil || checkRating(l, blank, "again") == nil {
			t.Error("empty assignment counted")
		}
	}
	for _, s := range []string{"", "-12", "+12", "12.0", "1 2", "12x", "1e1", "01200", "999999999999999999999999"} {
		if estimateMatches(s, 12) {
			t.Error("invalid input accepted", s)
		}
	}
	if !estimateMatches(" 012 ", 12) {
		t.Error("valid integer rejected")
	}
}

// A draft has no saved due date. Each read projects the first Good and Easy
// dates from the current second, which can tick over during coaching.
func readInterviewDraft(t *testing.T, c *agentClient, request LessonRequest) LessonState {
	t.Helper()
	start := time.Now().UTC().Truncate(time.Second)
	state := agentCall[LessonState](t, c, "get_lesson", request)
	end := time.Now().UTC()
	for rating, preview := range map[string]string{"good": state.GoodDue, "easy": state.EasyDue} {
		due, err := time.Parse(time.RFC3339, preview)
		require(t, err)
		earliest := training.Next(start, training.Schedule{}, rating).Due
		latest := training.Next(end, training.Schedule{}, rating).Due
		if due.Before(earliest) || due.After(latest) {
			t.Fatalf("%s has an invalid %s preview %s", request.Lesson, rating, preview)
		}
	}
	// Compare every other field, including the actual due date and revision.
	state.GoodDue, state.EasyDue = "", ""
	return state
}

func TestInterviewWorkflows(t *testing.T) {
	a := testApp(t)
	c := newAgentClient(t, a)
	one, err := a.Profile(t.Context(), ProfileInput{Candidate: core.Candidate{Name: "Synthetic interview student", Facts: "private profile"}})
	require(t, err)
	two, err := a.Profile(t.Context(), ProfileInput{Candidate: core.Candidate{Name: "Another interview student"}})
	require(t, err)
	q := LessonRequest{Profile: one.ID, Lesson: "sd-short-links"}
	call := InterviewCoachRequest{LessonRequest: q, Action: "review"}
	c.call(t, "coach_interview", call, "422 ")
	call.Action = "hint"
	c.call(t, "coach_interview", call, "503 ")
	a.AI = feedbackGateway(t)
	for _, id := range []string{"sd-short-links", "ai-attention", "ai-eval-support"} {
		request := LessonRequest{Profile: one.ID, Lesson: id}
		l := agentCall[LessonState](t, c, "get_lesson", request)
		if l.Lesson.Interview == nil || l.LeetCodeLog != nil || l.Rev != 0 {
			t.Fatal(id, "wrong initial state")
		}
		w := interviewWork(l.Lesson)
		in := TrainingInput{LessonRequest: request, Work: w, Rating: "draft"}
		in.Work.Interview.Response.Estimate = "0"
		receipt := agentCall[Receipt](t, c, "save_training", in)
		c.call(t, "save_training", in, "409 ")
		draft := readInterviewDraft(t, c, request)
		if draft.Draft == nil || !draft.Draft.Missed || draft.Attempts != 0 || draft.Due != "" || !reflect.DeepEqual(draft.Draft.Interview, w.Interview) {
			t.Fatal(id, "missing workbook or schedule changed")
		}
		call = InterviewCoachRequest{LessonRequest: request, Action: "review", Language: "python", Code: "private ignored", TestResult: "private summary", Response: w.Interview.Response}
		if w.Code != "" {
			call.Code = w.Code
			call.TestResult = "3 passed"
		}
		c.call(t, "coach_interview", call, "409 ")
		call.Rev = receipt.Rev
		for _, action := range []string{"review", "hint", "probe"} {
			call.Action = action
			out := agentCall[InterviewAdvice](t, c, "coach_interview", call)
			if action == "probe" {
				if out.Feedback != nil || out.Probe == nil || !out.Probe.HasContent() {
					t.Fatal("missing probe")
				}
				in.Work.Interview.Response.Probe = out.Probe.Question
				in.Work.Interview.Response.Reply = "new response"
			} else if out.Probe != nil || out.Feedback == nil || !out.Feedback.HasContent() {
				t.Fatal("missing feedback")
			}
		}
		after := readInterviewDraft(t, c, request)
		if !reflect.DeepEqual(draft, after) {
			t.Fatal(id, "coach changed the workbook")
		}
		in.Work.Interview.Response.Estimate = strconv.Itoa(l.Lesson.Interview.Estimate.Value)
		in.Rev = receipt.Rev
		in.Rating = "good"
		// A client clearing its missed flag cannot extend the interval on resume.
		c.call(t, "save_training", in, "422 ")
		in.Rating = "hard"
		in.Work.Interview.Rubric[2] = 0
		record := agentCall[Receipt](t, c, "save_training", in)
		next := agentCall[LessonState](t, c, "get_lesson", request)
		if next.Rev != record.Rev || next.Draft != nil || next.Attempts != 1 || next.Due == "" || len(next.History) != 1 || !next.History[0].Work.Missed || !reflect.DeepEqual(next.History[0].Work.Interview, w.Interview) {
			t.Fatal(id, "missing graded interview")
		}
		if next.History[0].Challenge != l.Lesson.Interview.Estimate.Question || next.History[0].EstimateUnit != l.Lesson.Interview.Estimate.Unit || next.History[0].FollowUp != l.Lesson.Interview.FollowUp.Question || next.Lesson.Interview.Estimate.Question == next.History[0].Challenge || next.Lesson.Interview.FollowUp.Question == next.History[0].FollowUp {
			t.Fatal("wrong variant after review")
		}
		in.Work = interviewWork(next.Lesson)
		in.Rev = record.Rev
		in.Rating = "draft"
		in.Rev = agentCall[Receipt](t, c, "save_training", in).Rev
		previous := agentCall[TrainingPlan](t, c, "get_training", TrainingRequest{Profile: one.ID, Track: training.TrackOf(id)})
		index := slices.IndexFunc(previous.Units, func(unit UnitProgress) bool { return unit.ID == id })
		if index < 0 || !slices.Equal(previous.Units[index].LastRubric, []int32{1, 1, 0, 1}) {
			t.Fatal("draft displaced last assessment")
		}
		in.Rating = "easy"
		agentCall[Receipt](t, c, "save_training", in)
		other := agentCall[LessonState](t, c, "get_lesson", LessonRequest{Profile: two.ID, Lesson: id})
		if other.Rev != 0 || other.Draft != nil || len(other.History) != 0 {
			t.Fatal("interview leaked across profiles")
		}
		c.call(t, "save_leetcode_log", LeetCodeInput{LessonRequest: request, Work: core.LeetCodeWork{Status: "working", Language: "python"}}, "404 ")
		c.call(t, "coach_code", CoachRequest{LessonRequest: request, Language: "python", Action: "hint"}, "404 ")
	}
	for _, track := range []string{training.Coding, training.Systems, training.AI} {
		plan := agentCall[TrainingPlan](t, c, "get_training", TrainingRequest{Profile: one.ID, Track: track})
		if len(plan.Tracks) != 3 || len(plan.Units) != len(training.Syllabus(track)) {
			t.Fatal(track, "missing tracks")
		}
		for _, u := range plan.Units {
			if training.TrackOf(u.ID) != track {
				t.Fatal("mixed tracks")
			}
			if (u.Attempts == 0 && len(u.LastRubric) != 0) || (u.Attempts > 0 && !slices.Equal(u.LastRubric, []int32{1, 1, 1, 1})) {
				t.Fatal("wrong last assessment", u.ID, u.LastRubric)
			}
		}
		for _, stats := range plan.Tracks {
			expected := map[string]int{training.Coding: 0, training.Systems: 1, training.AI: 2}[stats.Track]
			if stats.Practiced != expected || stats.Due != 0 || stats.Total != len(training.Syllabus(stats.Track)) {
				t.Fatal("wrong progress", stats)
			}
		}
	}
	call.Lesson = "running-total"
	c.call(t, "coach_interview", call, "404 ")
}
