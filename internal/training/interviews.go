package training

import (
	"slices"
	"strings"

	"github.com/trapped/jobs/internal/core"
)

const (
	Coding  = "coding"
	Systems = "system-design"
	AI      = "ai"
)

// A case is a discussion with a quantitative check. Some cases also have
// a small implementation task, run by the same local worker as coding lessons.
type Interview struct {
	Track          string          `json:"track" enum:"system-design,ai"`
	Context        string          `json:"context"`
	Estimate       Estimate        `json:"estimate"`
	FollowUp       FollowUp        `json:"followUp"`
	Rubric         []string        `json:"rubric"`
	Flow           []core.FlowLink `json:"flow" nullable:"false"`
	Implementation string          `json:"implementation"`
	Repair         *Repair         `json:"repair,omitempty" nullable:"false"`
	Reading        Reading         `json:"reading"`
}

// Repair supplies a runnable, deliberately flawed implementation. The
// reference solutions remain in the usual lesson fields for the debrief.
type Repair struct {
	Python     string `json:"python"`
	JavaScript string `json:"javascript"`
}

type Estimate struct {
	Question string `json:"question"`
	Unit     string `json:"unit"`
	Value    int    `json:"value"`
	Why      string `json:"why"`
}

type FollowUp struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type Reading struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

type caseStudy struct {
	Unit
	// AI specialties are comma-separated in the authored syllabus. Core
	// lessons have no filter and are part of every role's path.
	focus      string
	concept    string
	example    []string
	pitfall    string
	brief      string
	context    string
	estimates  [2]Estimate
	probes     [2]FollowUp
	hints      []string
	rubric     []string
	answer     string
	flow       []core.FlowLink
	checkpoint Check
	alternate  Check
	reading    Reading
}

type implementation struct {
	task, parameters         string
	tests                    []Case
	repair                   *Repair
	python, javascript, cost string
}

type SyllabusItem struct {
	Unit
	Focus   []string `json:"focus" nullable:"false"`
	HandsOn bool     `json:"handsOn"`
	Debug   bool     `json:"debug,omitempty"`
}

// Keep the original progression inside each level. The evals specialty can
// also be practiced on its own without changing existing lesson identities.
var aiCourse = func() []caseStudy {
	course := slices.Concat(aiCore, evalCourse)
	order := map[string]int{"beginner": 0, "intermediate": 1, "advanced": 2}
	slices.SortStableFunc(course, func(a, b caseStudy) int { return order[a.Level] - order[b.Level] })
	return course
}()

var cases = func() map[string]caseStudy {
	result := make(map[string]caseStudy)
	for _, course := range [][]caseStudy{designCourse, aiCourse} {
		for _, c := range course {
			result[c.ID] = c
		}
	}
	return result
}()

func TrackOf(id string) string {
	switch {
	case strings.HasPrefix(id, "sd-"):
		return Systems
	case strings.HasPrefix(id, "ai-"):
		return AI
	default:
		return Coding
	}
}

// A plan never contains solution code, workbook text or other tracks' prompts.
func Syllabus(track string) []SyllabusItem {
	var result []SyllabusItem
	if track == Coding {
		for _, l := range Course {
			result = append(result, SyllabusItem{Unit: l.Unit, HandsOn: true})
		}
		return result
	}
	course := designCourse
	if track == AI {
		course = aiCourse
	} else if track != Systems {
		return nil
	}
	for _, c := range course {
		lab, ok := labs[c.ID]
		result = append(result, SyllabusItem{Unit: c.Unit, Focus: strings.Fields(c.focus), HandsOn: ok, Debug: lab.repair != nil})
	}
	return result
}

func (c caseStudy) lesson(attempts int32) Lesson {
	variant := attempts % 2
	q := c.checkpoint
	if variant == 1 {
		q = c.alternate
	}
	lab := labs[c.ID]
	tests := lab.tests
	if len(tests) > 2 {
		// Keep the first teaching example in place. Vary the second example
		// without dropping edge cases or changing the pass threshold.
		offset := 1 + int(attempts)%(len(tests)-1)
		tests = slices.Concat(tests[:1], tests[offset:], tests[1:offset])
	}
	return Lesson{
		Unit: c.Unit, Concept: c.concept, Walkthrough: c.example, Pitfall: c.pitfall,
		Check: rotate(q, int(attempts/2)), Problem: c.brief, Hints: c.hints, Explanation: c.answer,
		Parameters: lab.parameters, Tests: tests, Python: lab.python, JavaScript: lab.javascript, Cost: lab.cost,
		Interview: &Interview{
			Track: TrackOf(c.ID), Context: c.context, Estimate: c.estimates[variant],
			FollowUp: c.probes[variant], Rubric: c.rubric, Flow: c.flow,
			Implementation: lab.task, Repair: lab.repair, Reading: c.reading,
		},
	}
}
