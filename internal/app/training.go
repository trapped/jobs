package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/trapped/jobs/internal/ai"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/training"
)

type TrainingRequest struct {
	Profile string `json:"profile" format:"uuid"`
	Track   string `json:"track,omitempty" enum:"coding,system-design,ai" doc:"Defaults to coding."`
}
type TrainingPlan struct {
	Units  []UnitProgress  `json:"units"`
	Tracks []TrackProgress `json:"tracks"`
	Now    string          `json:"now"`
}
type TrackProgress struct {
	Track     string `json:"track" enum:"coding,system-design,ai"`
	Total     int    `json:"total"`
	Practiced int    `json:"practiced"`
	Due       int    `json:"due"`
}
type UnitProgress struct {
	training.SyllabusItem
	Pattern        training.Check `json:"pattern"`
	InProgress     bool           `json:"inProgress"`
	Attempts       int32          `json:"attempts"`
	Streak         int32          `json:"streak"`
	Due            string         `json:"due"`
	Updated        string         `json:"updated"`
	LastRubric     []int32        `json:"lastRubric,omitempty" minItems:"4" maxItems:"4" doc:"Last rated interview's self-assessment in rubric order, independent of any newer draft."`
	LeetCodeStatus string         `json:"leetcodeStatus,omitempty" enum:"working,revisit,solved"`
}
type LessonRequest struct {
	Profile string `json:"profile" format:"uuid"`
	Lesson  string `json:"lesson" minLength:"1" maxLength:"60"`
}
type LessonState struct {
	Lesson      training.Lesson    `json:"lesson"`
	Language    string             `json:"language" enum:"python,javascript"`
	Rev         int32              `json:"rev"`
	Draft       *core.TrainingWork `json:"draft,omitempty" nullable:"false"`
	Attempts    int32              `json:"attempts"`
	History     []Attempt          `json:"history"`
	Due         string             `json:"due"`
	GoodDue     string             `json:"goodDue"`
	EasyDue     string             `json:"easyDue"`
	LeetCodeLog *LeetCodeRecord    `json:"leetcodeLog,omitempty" nullable:"false"`
}
type LeetCodeRecord struct {
	Rev     int32             `json:"rev"`
	Updated string            `json:"updated"`
	Work    core.LeetCodeWork `json:"work"`
}
type LeetCodeInput struct {
	LessonRequest
	Rev  int32             `json:"rev" minimum:"0"`
	Work core.LeetCodeWork `json:"work"`
}
type Attempt struct {
	Rating       string            `json:"rating" enum:"again,hard,good,easy"`
	Recorded     string            `json:"recorded"`
	Work         core.TrainingWork `json:"work"`
	Challenge    string            `json:"challenge,omitempty"`
	EstimateUnit string            `json:"estimateUnit,omitempty"`
	FollowUp     string            `json:"followUp,omitempty"`
}
type TrainingInput struct {
	LessonRequest
	Rev    int32             `json:"rev" minimum:"0"`
	Rating string            `json:"rating" enum:"draft,again,hard,good,easy"`
	Work   core.TrainingWork `json:"work"`
}
type CoachRequest struct {
	LessonRequest
	Language   string `json:"language" enum:"python,javascript,typescript,java,cpp,go,rust,csharp"`
	Code       string `json:"code" maxLength:"16000"`
	Action     string `json:"action" enum:"hint,review,leetcode-hint,leetcode-review"`
	Brief      string `json:"brief,omitempty" maxLength:"1800" doc:"Learner's own problem summary, required for LeetCode coaching."`
	Question   string `json:"question" maxLength:"1000"`
	TestResult string `json:"testResult" maxLength:"1200"`
}

func (a *App) Training(ctx context.Context, in TrainingRequest) (out TrainingPlan, err error) {
	if in.Track == "" {
		in.Track = training.Coding
	}
	err = a.snapshot(ctx, func(q *db.Queries) error {
		if _, err := q.Profile(ctx, in.Profile); err != nil {
			return err
		}
		rows, err := q.TrainingProgress(ctx, in.Profile)
		if err != nil {
			return err
		}
		progress := map[string]db.TrainingProgressRow{}
		for _, p := range rows {
			progress[p.Lesson] = p
		}
		status := map[string]string{}
		if in.Track == training.Coding {
			logs, err := q.LeetCodeStatuses(ctx, in.Profile)
			if err != nil {
				return err
			}
			for _, v := range logs {
				status[v.Lesson] = v.Status
			}
		}
		now := time.Now().UTC()
		out.Now = now.Format(time.RFC3339)
		for _, track := range []string{training.Coding, training.Systems, training.AI} {
			units := training.Syllabus(track)
			stats := TrackProgress{Track: track, Total: len(units)}
			for _, u := range units {
				p := progress[u.ID]
				if p.Attempts > 0 {
					stats.Practiced++
				}
				if p.Due.Valid && !p.Due.Time.After(now) {
					stats.Due++
				}
				if track != in.Track {
					continue
				}
				out.Units = append(out.Units, UnitProgress{
					SyllabusItem: u, Pattern: training.Pattern(u.ID), InProgress: p.InProgress, Attempts: p.Attempts,
					Streak: p.Streak, Due: instant(p.Due), Updated: instant(p.Updated), LastRubric: p.LastRubric, LeetCodeStatus: status[u.ID],
				})
			}
			out.Tracks = append(out.Tracks, stats)
		}
		return nil
	})
	return
}

func currentLesson(ctx context.Context, q *db.Queries, in LessonRequest) (db.TrainingProgress, error) {
	p, err := q.LessonProgress(ctx, db.LessonProgressParams(in))
	if errors.Is(err, pgx.ErrNoRows) {
		return db.TrainingProgress{Profile: in.Profile, Lesson: in.Lesson}, nil
	}
	return p, err
}

func schedule(p db.TrainingProgress, now time.Time, rating string) training.Schedule {
	return training.Next(now, training.Schedule{Days: p.Days, Streak: p.Streak, Due: p.Due.Time}, rating)
}

func (a *App) Lesson(ctx context.Context, in LessonRequest) (out LessonState, err error) {
	lesson, ok := training.Lookup(in.Lesson)
	if !ok {
		return out, missing
	}
	err = a.snapshot(ctx, func(q *db.Queries) error {
		if _, e := q.Profile(ctx, in.Profile); e != nil {
			return e
		}
		p, e := currentLesson(ctx, q, in)
		if e != nil {
			return e
		}
		out.Lesson, out.Rev, out.Attempts, out.Due = training.ForAttempt(lesson, p.Attempts), p.Rev, p.Attempts, instant(p.Due)
		out.Language = p.Work.Language
		if out.Language == "" {
			out.Language, e = q.TrainingLanguage(ctx, in.Profile)
			if e != nil {
				return e
			}
		}
		if p.InProgress {
			out.Draft = &p.Work
		}
		history, e := q.LessonAttempts(ctx, db.LessonAttemptsParams(in))
		if e != nil {
			return e
		}
		for i, h := range history {
			entry := Attempt{Rating: h.Rating, Recorded: instant(h.Recorded), Work: h.Work}
			if lesson.Interview != nil && p.Attempts > int32(i) {
				earlier := training.ForAttempt(lesson, p.Attempts-int32(i)-1).Interview
				entry.Challenge, entry.FollowUp = earlier.Estimate.Question, earlier.FollowUp.Question
				entry.EstimateUnit = earlier.Estimate.Unit
			}
			out.History = append(out.History, entry)
		}
		if lesson.Interview == nil {
			log, err := q.LeetCodeLog(ctx, db.LeetCodeLogParams(in))
			if err == nil {
				out.LeetCodeLog = &LeetCodeRecord{log.Rev, instant(log.Updated), log.Work}
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		now := time.Now().UTC()
		out.GoodDue = schedule(p, now, "good").Due.Format(time.RFC3339)
		out.EasyDue = schedule(p, now, "easy").Due.Format(time.RFC3339)
		return nil
	})
	return
}

func checkRating(l training.Lesson, w core.TrainingWork, rating string) error {
	// Test counts are self-reported from an isolated local runner. No submitted
	// code is executed by the server, including when accessed via MCP.
	if int(w.Passed) > len(l.Tests) || w.Passed < -1 || w.Hints < 0 || w.Hints > 3 || w.Answer < -1 || w.Answer > 2 {
		return invalid("Check the attempt details.")
	}
	if l.Interview != nil {
		return checkInterview(l, w, rating)
	}
	if w.Interview != nil {
		return invalid("Use a coding draft for this lesson.")
	}
	switch rating {
	case "draft":
		return nil
	case "again":
		if strings.TrimSpace(w.Code+w.Notes) == "" && !w.Solution && !w.Coached && w.Hints == 0 && w.Answer < 0 {
			return invalid("Try the problem or note what you need to revisit.")
		}
		return nil
	case "hard", "good", "easy":
		if strings.TrimSpace(w.Code) == "" || int(w.Passed) != len(l.Tests) {
			return invalid("Pass the checks before moving on, or choose Again to retry.")
		}
		if rating != "hard" && (w.Hints > 0 || w.Solution || w.Coached || w.Missed || w.Answer != l.Check.Correct) {
			return invalid("Use Hard for guided work. For a longer interval, answer the checkpoint on the first try and solve without help.")
		}
		return nil
	default:
		return invalid("Choose a review rating.")
	}
}
func (a *App) SaveTraining(ctx context.Context, in TrainingInput) (out Receipt, err error) {
	l, ok := training.Lookup(in.Lesson)
	if !ok {
		return out, missing
	}
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := q.LockProfile(ctx, in.Profile); err != nil {
			return err
		}
		p, err := currentLesson(ctx, q, in.LessonRequest)
		if err != nil {
			return err
		}
		if p.Rev != in.Rev {
			return conflict
		}
		current := training.ForAttempt(l, p.Attempts)
		if c, book := current.Interview, in.Work.Interview; c != nil && book != nil {
			// A resumed attempt retains its help flags even if a stale client
			// omits them. Starting the next scheduled attempt resets the flags.
			if p.InProgress {
				in.Work.Missed = in.Work.Missed || p.Work.Missed
				in.Work.Solution = in.Work.Solution || p.Work.Solution
				in.Work.Coached = in.Work.Coached || p.Work.Coached
				in.Work.Hints = max(in.Work.Hints, p.Work.Hints)
			}
			if book.Calculated && !estimateMatches(book.Response.Estimate, c.Estimate.Value) {
				in.Work.Missed = true
			}
		}
		if in.Work.Answer >= 0 && in.Work.Answer != current.Check.Correct {
			in.Work.Missed = true
		}
		if err := checkRating(current, in.Work, in.Rating); err != nil {
			return err
		}
		if in.Rating != "draft" {
			next := schedule(p, time.Now().UTC(), in.Rating)
			p.Days, p.Streak, p.Due = next.Days, next.Streak, pgtype.Timestamptz{Valid: true, Time: next.Due}
			p.Attempts++
		}
		p.InProgress = in.Rating == "draft"
		p.Work = in.Work
		if p.Rev == 0 {
			out.Rev, err = q.StartLesson(ctx, db.StartLessonParams{Profile: p.Profile, Lesson: p.Lesson, Work: p.Work, InProgress: p.InProgress, Attempts: p.Attempts, Streak: p.Streak, Days: p.Days, Due: p.Due})
		} else {
			out.Rev, err = q.UpdateLesson(ctx, db.UpdateLessonParams{Profile: p.Profile, Lesson: p.Lesson, Rev: p.Rev, Work: p.Work, InProgress: p.InProgress, Attempts: p.Attempts, Streak: p.Streak, Days: p.Days, Due: p.Due})
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return conflict
		}
		if err != nil {
			return err
		}
		out.ID = p.Lesson
		if p.InProgress {
			return nil
		}
		return q.RecordAttempt(ctx, db.RecordAttemptParams{Profile: p.Profile, Lesson: p.Lesson, Rev: out.Rev, Work: p.Work, Rating: in.Rating})
	})
	return
}

func (a *App) SaveLeetCodeLog(ctx context.Context, in LeetCodeInput) (out Receipt, err error) {
	if l, ok := training.Lookup(in.Lesson); !ok || l.Interview != nil {
		return out, missing
	}
	out.ID = in.Lesson
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := q.LockProfile(ctx, in.Profile); err != nil {
			return err
		}
		var e error
		if in.Rev == 0 {
			out.Rev, e = q.NewLeetCodeLog(ctx, db.NewLeetCodeLogParams{Profile: in.Profile, Lesson: in.Lesson, Work: in.Work})
		} else {
			out.Rev, e = q.UpdateLeetCodeLog(ctx, db.UpdateLeetCodeLogParams{Profile: in.Profile, Lesson: in.Lesson, Rev: in.Rev, Work: in.Work})
		}
		if errors.Is(e, pgx.ErrNoRows) {
			return conflict
		}
		return e
	})
	return
}

func (a *App) Coach(ctx context.Context, in CoachRequest) (ai.Feedback, error) {
	l, ok := training.Lookup(in.Lesson)
	if !ok || l.Interview != nil {
		return ai.Feedback{}, missing
	}
	if _, err := db.New(a.Pool).Profile(ctx, in.Profile); err != nil {
		return ai.Feedback{}, err
	}
	hint := in.Action == "hint" || in.Action == "leetcode-hint"
	if !hint && strings.TrimSpace(in.Code) == "" {
		return ai.Feedback{}, invalid("Write a solution to review first.")
	}
	problem, signature := l.Problem, fmt.Sprintf("solve(%s)", l.Parameters)
	if in.Action == "leetcode-hint" || in.Action == "leetcode-review" {
		if strings.TrimSpace(in.Brief) == "" {
			return ai.Feedback{}, invalid("Describe the related problem in your own words for the coach.")
		}
		problem = "Related exercise " + l.LeetCode + " described by the learner. " + in.Brief
		signature = ""
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	result, err := a.AI.Coach(ctx, ai.CoachingSource{Problem: problem, Signature: signature, Language: in.Language, Code: in.Code, Question: in.Question, TestResult: in.TestResult}, hint)
	if err != nil {
		return ai.Feedback{}, &Problem{503, "AI coaching is unavailable. Try the lesson hints and test cases."}
	}
	return *result, nil
}
