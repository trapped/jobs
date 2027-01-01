package training

import (
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestInterviewSyllabus(t *testing.T) {
	seen := map[string]bool{}
	for _, l := range Course {
		seen[l.ID] = true
	}
	identifier := regexp.MustCompile("^(sd|ai)-[a-z][a-z0-9-]*$")
	if Syllabus("missing") != nil || len(Syllabus(Coding)) != len(Course) {
		t.Fatal("unknown track or coding syllabus")
	}
	for _, track := range []string{Systems, AI} {
		stages := map[string]int{}
		handsOn := map[string]int{}
		paths := map[string]int{}
		for _, unit := range Syllabus(track) {
			id := unit.ID
			if seen[id] || !identifier.MatchString(id) || TrackOf(id) != track {
				t.Fatal("invalid case identity", id)
			}
			seen[id] = true
			stages[unit.Level]++
			if unit.HandsOn {
				handsOn[unit.Level]++
			}
			if track == Systems && len(unit.Focus) != 0 {
				t.Error("ML roles in system design")
			}
			for _, role := range unit.Focus {
				if !slices.Contains([]string{"applied", "research", "infrastructure", "evals"}, role) {
					t.Error("unknown path", role)
				}
				paths[role]++
			}
			t.Run(id, func(t *testing.T) {
				l, ok := Lookup(id)
				if !ok || l.Interview == nil || l.Interview.Track != track || l.Unit != unit.Unit || l.Minutes < 15 || l.Minutes > 120 || l.LeetCode != "" {
					t.Fatal("broken unit")
				}
				c := l.Interview
				for _, field := range []string{l.Title, l.Topic, l.Problem, l.Concept, l.Pitfall, l.Explanation, c.Context, c.Reading.Title} {
					if strings.TrimSpace(field) == "" {
						t.Fatal("missing content")
					}
				}
				source, err := url.Parse(c.Reading.URL)
				if err != nil || source.Scheme != "https" || source.Host == "" {
					t.Fatal("invalid reading")
				}
				if len(c.Rubric) != 4 || len(l.Hints) != 3 || len(l.Walkthrough) < 3 || len(c.Flow) < 3 {
					t.Fatal("incomplete interview")
				}
				for _, ss := range [][]string{l.Hints, l.Walkthrough, c.Rubric} {
					for i, v := range ss {
						if strings.TrimSpace(v) == "" || slices.Contains(ss[:i], v) {
							t.Error("empty or duplicate", v)
						}
					}
				}
				for _, link := range c.Flow {
					if link.From == "" || link.To == "" || link.Action == "" {
						t.Fatal("incomplete example flow")
					}
				}
				retry := ForAttempt(l, 1)
				if retry.Interview.Estimate.Question == c.Estimate.Question || retry.Interview.FollowUp.Question == c.FollowUp.Question || retry.Check.Question == l.Check.Question {
					t.Fatal("identical repeat")
				}
				drill := Pattern(id)
				if drill.Question == "" || drill.Question == l.Check.Question || drill.Question == retry.Check.Question || drill.Why == "" || len(drill.Options) != 3 || drill.Correct < 0 || drill.Correct >= 3 {
					t.Error("missing independent quiz")
				}
				for i, v := range drill.Options {
					if v == "" || slices.Contains(drill.Options[:i], v) {
						t.Error("empty or duplicate quiz option")
					}
				}
				for attempt := range int32(6) {
					variant := ForAttempt(l, attempt)
					q, e, p := variant.Check, variant.Interview.Estimate, variant.Interview.FollowUp
					if e.Value <= 0 || e.Unit == "" || e.Question == "" || e.Why == "" || p.Question == "" || p.Answer == "" {
						t.Fatal("missing alternate material")
					}
					if len(q.Options) != 3 || q.Correct < 0 || q.Correct >= 3 || q.Question == "" || q.Why == "" {
						t.Fatal("bad checkpoint")
					}
					for i, choice := range q.Options {
						if choice == "" || slices.Contains(q.Options[:i], choice) {
							t.Fatal("duplicate choice")
						}
					}
					reference := l
					if attempt%2 == 1 {
						reference = retry
					}
					if q.Options[q.Correct] != reference.Check.Options[reference.Check.Correct] || e != reference.Interview.Estimate || p != reference.Interview.FollowUp {
						t.Fatal("inconsistent attempt variant")
					}
					if len(l.Tests) != len(variant.Tests) {
						t.Fatal("dropped lab checks")
					}
					for _, test := range l.Tests {
						if !slices.Contains(variant.Tests, test) {
							t.Fatal("lost edge case")
						}
					}
				}
				if unit.Debug != (c.Repair != nil) || (unit.Debug && !unit.HandsOn) {
					t.Fatal("lab kind mismatch")
				}
				if r := c.Repair; r != nil && (r.Python == l.Python || r.JavaScript == l.JavaScript || !strings.HasPrefix(r.Python, "def solve("+l.Parameters+"):") || !strings.HasPrefix(r.JavaScript, "function solve("+l.Parameters+")")) {
					t.Fatal("bad debugging task")
				}
				if !unit.HandsOn {
					if len(l.Tests) != 0 || l.Parameters+l.Python+l.JavaScript+l.Cost+c.Implementation != "" {
						t.Fatal("unexpected code task")
					}
					return
				}
				if c.Implementation == "" || len(l.Tests) < 5 || len(l.Tests) > 20 || l.Cost == "" || !strings.HasPrefix(l.Python, "def solve("+l.Parameters+"):") || !strings.HasPrefix(l.JavaScript, "function solve("+l.Parameters+")") {
					t.Fatal("missing lab material")
				}
				inputs := map[string]bool{}
				for _, test := range l.Tests {
					var args []json.RawMessage
					if json.Unmarshal([]byte(test.Arguments), &args) != nil || len(args) != len(strings.Split(l.Parameters, ",")) || inputs[test.Arguments] || test.Focus == "" || !json.Valid([]byte(test.Expected)) {
						t.Fatal("invalid lab check", test)
					}
					inputs[test.Arguments] = true
				}
			})
		}
		for _, level := range []string{"beginner", "intermediate", "advanced"} {
			if stages[level] < 6 || handsOn[level] == 0 {
				t.Error("missing stage or lab", track, level)
			}
		}
		if track == AI && len(paths) != 4 {
			t.Error("missing AI role")
		}
	}
	for id := range labs {
		if !seen[id] || TrackOf(id) == Coding {
			t.Error("orphaned lab", id)
		}
	}
}

func TestEvalPath(t *testing.T) {
	levels := []string{"beginner", "intermediate", "advanced"}
	counts := make([]int, len(levels))
	var original, evals []string
	var labCount, repairCount int
	last := 0
	for _, u := range Syllabus(AI) {
		level := slices.Index(levels, u.Level)
		if level < last {
			t.Fatalf("out of order or unknown level for %s", u.ID)
		}
		last = level
		// Direct lesson links and the interviewer select this path by ID.
		if strings.HasPrefix(u.ID, "ai-eval-") != slices.Contains(u.Focus, "evals") {
			t.Fatalf("inconsistent path for %s", u.ID)
		}
		if !slices.Contains(u.Focus, "evals") {
			original = append(original, u.ID)
			continue
		}
		if len(u.Focus) != 1 {
			t.Fatalf("unexpected role in dedicated path for %s", u.ID)
		}
		counts[level]++
		evals = append(evals, u.ID)
		if u.HandsOn {
			labCount++
		}
		if u.Debug {
			repairCount++
		}
	}
	if !slices.Equal(counts, []int{8, 9, 8}) || labCount != 15 || repairCount != 4 {
		t.Fatalf("incomplete eval path, levels %v, labs %d, repairs %d", counts, labCount, repairCount)
	}
	for i, unit := range aiCore {
		if i >= len(original) || original[i] != unit.ID {
			t.Fatalf("original AI progression changed at %s", unit.ID)
		}
	}
	if len(original) != len(aiCore) || evals[0] != "ai-eval-support" || evals[len(evals)-1] != "ai-eval-autonomy" {
		t.Fatal("wrong paths or missing opening or closing challenge")
	}
}
