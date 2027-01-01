package app

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/ai"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/training"
)

// All estimates have integer answers and name the expected unit. Do not
// compare rounded floats or trust an incoming "correct" flag.
func estimateMatches(s string, want int) bool {
	s = strings.TrimSpace(s)
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return false
	}
	n, err := strconv.Atoi(s)
	return err == nil && n == want
}

func checkInterview(l training.Lesson, w core.TrainingWork, rating string) error {
	data := w.Interview
	if data == nil || len(data.Rubric) != len(l.Interview.Rubric) || data.Seconds > int32(60*l.Minutes) {
		return invalid("Use the interview workbook for this lesson.")
	}
	covered, assessed := true, true
	for _, score := range data.Rubric {
		if score < -1 || score > 1 {
			return invalid("Check each self-assessment.")
		}
		covered = covered && score == 1
		assessed = assessed && score >= 0
	}
	if len(l.Tests) == 0 && (w.Code != "" || w.Passed != -1) {
		return invalid("This case has no coding exercise.")
	}
	r := data.Response
	if strings.TrimSpace(r.Probe) == "" && strings.TrimSpace(r.Reply) != "" {
		return invalid("Include the follow-up question with its answer.")
	}
	switch rating {
	case "draft":
		return nil
	case "again":
		if strings.TrimSpace(r.Scope+r.Estimate+r.Approach+r.Validation+r.FollowUp+r.Reply+w.Code+w.Notes) == "" && len(r.Flow) == 0 && !w.Coached && w.Hints == 0 && !w.Solution && w.Answer < 0 {
			return invalid("Attempt the case or note what you need to revisit.")
		}
		return nil
	case "hard", "good", "easy":
		if strings.TrimSpace(r.Scope) == "" || strings.TrimSpace(r.Approach) == "" || strings.TrimSpace(r.Validation) == "" || strings.TrimSpace(r.FollowUp) == "" || !assessed {
			return invalid("Complete the four responses and assess each criterion before rating, or use Again.")
		}
		if !data.Calculated || !estimateMatches(r.Estimate, l.Interview.Estimate.Value) {
			return invalid("Check the estimate and correct it before moving on.")
		}
		if len(l.Tests) > 0 && (int(w.Passed) != len(l.Tests) || strings.TrimSpace(w.Code) == "") {
			return invalid("Pass the local checks or choose Again to retry.")
		}
		if rating != "hard" && (!covered || w.Hints != 0 || w.Solution || w.Missed || w.Coached || w.Answer != l.Check.Correct) {
			return invalid("Use Hard for guided work or missing criteria. Longer intervals require independent answers and first-try checks.")
		}
		return nil
	default:
		return invalid("Choose a review rating.")
	}
}

type InterviewCoachRequest struct {
	LessonRequest
	Rev        int32                  `json:"rev" minimum:"0"`
	Action     string                 `json:"action" enum:"hint,probe,review"`
	Response   core.InterviewResponse `json:"response"`
	Question   string                 `json:"question" maxLength:"1000"`
	Language   string                 `json:"language,omitempty" enum:"python,javascript"`
	Code       string                 `json:"code,omitempty" maxLength:"16000"`
	TestResult string                 `json:"testResult,omitempty" maxLength:"1200"`
}
type InterviewAdvice struct {
	Feedback *ai.Feedback `json:"feedback,omitempty" nullable:"false"`
	Probe    *ai.Probe    `json:"probe,omitempty" nullable:"false"`
}

func (a *App) CoachInterview(ctx context.Context, in InterviewCoachRequest) (out InterviewAdvice, err error) {
	base, ok := training.Lookup(in.Lesson)
	if !ok || base.Interview == nil {
		return out, missing
	}
	var state db.TrainingProgress
	err = a.snapshot(ctx, func(q *db.Queries) error {
		if _, e := q.Profile(ctx, in.Profile); e != nil {
			return e
		}
		var e error
		state, e = currentLesson(ctx, q, in.LessonRequest)
		return e
	})
	if err != nil {
		return out, err
	}
	if state.Rev != in.Rev {
		return out, conflict
	}
	if in.Action != "hint" && strings.TrimSpace(in.Response.Approach) == "" {
		return out, invalid("Explain your approach first so the interviewer can respond to it.")
	}
	l := training.ForAttempt(base, state.Attempts)
	c := l.Interview
	// Build the evidence explicitly. Never send private notes, history,
	// candidate identity, model answers, numeric solutions or test keys.
	source := ai.InterviewSource{
		Track: c.Track, Case: l.Problem, Clarification: c.Context,
		Evaluation: strings.HasPrefix(l.ID, "ai-eval-"),
		Estimate:   c.Estimate.Question + " (" + c.Estimate.Unit + ")", FollowUp: c.FollowUp.Question,
		Response: in.Response, Question: in.Question,
	}
	if in.Action == "review" {
		source.Criteria = c.Rubric
	}
	if len(l.Tests) > 0 {
		source.Task = c.Implementation + " Use solve(" + l.Parameters + ")."
		source.Code, source.Language, source.TestResult = in.Code, in.Language, in.TestResult
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	switch in.Action {
	case "probe":
		out.Probe, err = a.AI.ProbeInterview(ctx, source)
	case "review", "hint":
		out.Feedback, err = a.AI.ReviewInterview(ctx, source, in.Action == "hint")
	default:
		return out, invalid("Choose a coaching action.")
	}
	if err != nil {
		return InterviewAdvice{}, &Problem{503, "AI coaching is unavailable. The case, hints and self-assessment still work."}
	}
	return out, nil
}
