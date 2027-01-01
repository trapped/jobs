// Package training holds three self-contained courses. Exercises are original.
// LeetCode links in the coding course are optional transfer practice.
package training

type Unit struct {
	ID      string `json:"id"`
	Level   string `json:"level" enum:"beginner,intermediate,advanced"`
	Title   string `json:"title"`
	Topic   string `json:"topic"`
	Minutes int    `json:"minutes"`
}

type Lesson struct {
	Unit
	Concept     string     `json:"concept"`
	Walkthrough []string   `json:"walkthrough"`
	Trace       Trace      `json:"trace"`
	Pitfall     string     `json:"pitfall"`
	Check       Check      `json:"check"`
	Problem     string     `json:"problem"`
	Parameters  string     `json:"parameters"`
	Tests       []Case     `json:"tests"`
	Hints       []string   `json:"hints"`
	Explanation string     `json:"explanation"`
	Python      string     `json:"python"`
	JavaScript  string     `json:"javascript"`
	Cost        string     `json:"cost"`
	Extension   string     `json:"extension"`
	LeetCode    string     `json:"leetcode"`
	Interview   *Interview `json:"interview,omitempty" nullable:"false"`
}

// Trace rows are snapshots after each step in Walkthrough. They describe the
// example, never the learner's submitted program.
type Trace struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}
type Check struct {
	Question string   `json:"question"`
	Options  []string `json:"options"`
	Correct  int32    `json:"correct"`
	Why      string   `json:"why"`
}

// Arguments is a JSON array, Expected is a JSON value. Neither field is program source.
type Case struct {
	Arguments string `json:"arguments"`
	Expected  string `json:"expected"`
	Focus     string `json:"focus"`
}

var Course = append(append(beginner, intermediate...), advanced...)

func Lookup(id string) (Lesson, bool) {
	for _, l := range Course {
		if l.ID == id {
			return l, true
		}
	}
	if c, ok := cases[id]; ok {
		return c.lesson(0), true
	}
	return Lesson{}, false
}
