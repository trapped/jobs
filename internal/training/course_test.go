package training

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCourse(t *testing.T) {
	seen := map[string]bool{}
	levels := map[string]int{}
	identifier := regexp.MustCompile("^[a-z][a-z0-9-]*$")
	for _, l := range Course {
		if !identifier.MatchString(l.ID) || seen[l.ID] || !identifier.MatchString(l.LeetCode) {
			t.Fatal(l.ID)
		}
		seen[l.ID] = true
		levels[l.Level]++
		t.Run(l.ID, func(t *testing.T) {
			if len(l.Hints) != 3 || len(l.Walkthrough) < 3 || len(l.Check.Options) != 3 || l.Check.Correct < 0 || l.Check.Correct >= 3 || len(l.Tests) < 5 || len(l.Tests) > 20 || l.Minutes < 5 {
				t.Fatal("missing instruction, quiz, hints or checks")
			}
			if len(l.Trace.Rows) != len(l.Walkthrough) || len(l.Trace.Columns) < 2 || len(l.Trace.Columns) > 4 {
				t.Fatal("example steps and trace must match")
			}
			for _, row := range l.Trace.Rows {
				if len(row) != len(l.Trace.Columns) {
					t.Fatal("missing trace cells")
				}
			}
			for _, v := range []string{l.Topic, l.Title, l.Problem, l.Concept, l.Pitfall, l.Check.Question, l.Check.Why, l.Python, l.JavaScript, l.Explanation, l.Cost, l.Extension} {
				if strings.TrimSpace(v) == "" {
					t.Fatal("empty lesson field")
				}
			}
			if !strings.HasPrefix(l.Python, "def solve("+l.Parameters+"):") || !strings.HasPrefix(l.JavaScript, "function solve("+l.Parameters+")") {
				t.Fatal("mismatched signature")
			}
			other, ok := recall[l.ID]
			if !ok || len(other.Options) != 3 || other.Question == "" || other.Question == l.Check.Question || other.Why == "" || other.Correct < 0 || other.Correct >= 3 {
				t.Fatal("missing second checkpoint")
			}
			quiz := Pattern(l.ID)
			if len(quiz.Options) != 3 || quiz.Question == "" || quiz.Question == other.Question || quiz.Question == l.Check.Question || quiz.Why == "" || quiz.Correct < 0 || quiz.Correct >= 3 {
				t.Fatal("missing recognition question")
			}
			for i, choice := range quiz.Options {
				if strings.TrimSpace(choice) == "" || slices.Contains(quiz.Options[:i], choice) {
					t.Fatal("missing or duplicate strategy")
				}
			}
			for i := range int32(6) {
				q := ForAttempt(l, i).Check
				want := l.Check
				if i%2 != 0 {
					want = other
				}
				if q.Question != want.Question || q.Options[q.Correct] != want.Options[want.Correct] {
					t.Fatal("incorrect rotated option", i)
				}
			}
			seenInputs := map[string]bool{}
			extra := variations[l.ID]
			for _, c := range slices.Concat(l.Tests, extra[:]) {
				var args []json.RawMessage
				if json.Unmarshal([]byte(c.Arguments), &args) != nil || len(args) != len(strings.Split(l.Parameters, ",")) || !json.Valid([]byte(c.Expected)) || c.Focus == "" || seenInputs[c.Arguments] {
					t.Fatal("invalid case", c)
				}
				seenInputs[c.Arguments] = true
			}
		})
	}
	for _, level := range []string{"beginner", "intermediate", "advanced"} {
		if levels[level] < 10 {
			t.Fatal("incomplete level", level)
		}
	}
	if _, ok := Lookup("missing"); ok {
		t.Fatal("unknown lesson accepted")
	}
}

func TestSpacedRecall(t *testing.T) {
	now := time.Date(2026, 12, 30, 17, 0, 0, 0, time.UTC)
	first := Next(now, Schedule{}, "good")
	if first.Streak != 1 || first.Days != 2 || first.Due != now.Add(48*time.Hour) {
		t.Fatal(first)
	}
	if early := Next(now.Add(4*time.Hour), first, "easy"); early != first {
		t.Fatal("early practice advanced schedule")
	}
	second := Next(first.Due, first, "good")
	third := Next(second.Due, second, "easy")
	if second.Days != 5 || third.Days != 15 || third.Streak != 3 {
		t.Fatal(second, third)
	}
	for i := 0; i < 8; i++ {
		third = Next(third.Due, third, "easy")
	}
	if third.Days != 90 {
		t.Fatal("unbounded interval")
	}
	lapse := Next(now, third, "again")
	if lapse.Days != 0 || lapse.Streak != 0 || lapse.Due != now.Add(10*time.Minute) {
		t.Fatal(lapse)
	}
	if Next(now.Add(time.Minute), lapse, "good") != lapse {
		t.Error("early retry skipped the recall interval")
	}
	assisted := Next(now, third, "hard")
	if assisted.Days != 1 || assisted.Streak != 0 || assisted.Due != now.Add(24*time.Hour) {
		t.Fatal(assisted)
	}
	if Next(assisted.Due, assisted, "good").Days != 2 {
		t.Error("a guided day must not count towards retention")
	}
	if first != Next(now, first, "draft") {
		t.Fatal("a draft must preserve the schedule")
	}
}
