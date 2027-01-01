package core

import "strings"

// Career drafts are independent of verified profile facts and approved packets.
// Each edition can be brought back into the editor without changing history.
type CareerDraft struct {
	Title    string          `json:"title" minLength:"1" maxLength:"100"`
	Target   string          `json:"target" maxLength:"6000"`
	Style    string          `json:"style" enum:"modern,classic"`
	Name     string          `json:"name" minLength:"1" maxLength:"90"`
	Email    string          `json:"email" maxLength:"200"`
	Phone    string          `json:"phone" maxLength:"45"`
	Location string          `json:"location" maxLength:"120"`
	Links    string          `json:"links" maxLength:"500"`
	CV       CVSections      `json:"cv"`
	LinkedIn LinkedInProfile `json:"linkedin"`
}

// These sections are the only fields the writing assistant can propose.
// Names, contact fields and private preferences stay out of structured prompts.
type CVSections struct {
	Headline   string        `json:"headline" maxLength:"180"`
	Summary    string        `json:"summary" maxLength:"1800"`
	Skills     string        `json:"skills" maxLength:"1000"`
	Experience []CareerEntry `json:"experience" nullable:"false" maxItems:"18"`
	Education  []CareerEntry `json:"education" nullable:"false" maxItems:"10"`
	Projects   []CareerEntry `json:"projects" nullable:"false" maxItems:"10"`
	Additional string        `json:"additional" maxLength:"1800"`
}
type CareerEntry struct {
	Title        string `json:"title" maxLength:"180"`
	Organization string `json:"organization" maxLength:"180"`
	Location     string `json:"location" maxLength:"120"`
	Dates        string `json:"dates" maxLength:"80"`
	Details      string `json:"details" maxLength:"2400"`
}
type LinkedInProfile struct {
	Headline   string `json:"headline" maxLength:"220"`
	About      string `json:"about" maxLength:"2600"`
	Experience string `json:"experience" maxLength:"8000"`
	Education  string `json:"education" maxLength:"3000"`
	Skills     string `json:"skills" maxLength:"1000"`
	Featured   string `json:"featured" maxLength:"2000"`
	Additional string `json:"additional" maxLength:"1800"`
}

type TrainingWork struct {
	Language  string         `json:"language" enum:"python,javascript"`
	Code      string         `json:"code" maxLength:"16000"`
	Notes     string         `json:"notes" maxLength:"4000"`
	Hints     int32          `json:"hints" minimum:"0" maximum:"3"`
	Coached   bool           `json:"coached" doc:"Received an AI hint or requested review before passing."`
	Missed    bool           `json:"missed" doc:"Missed the checkpoint or interview estimate on the first try."`
	Solution  bool           `json:"solution"`
	Answer    int32          `json:"answer" minimum:"-1" maximum:"2"`
	Passed    int32          `json:"passed" minimum:"-1" maximum:"20"`
	Interview *InterviewWork `json:"interview,omitempty" nullable:"false"`
}

// The response is the only part of an interview workbook shared with the
// interviewer. Personal notes, self-assessments and history stay in Jobs.
type InterviewResponse struct {
	Scope      string     `json:"scope" maxLength:"2400"`
	Estimate   string     `json:"estimate" maxLength:"24"`
	Approach   string     `json:"approach" maxLength:"8000"`
	Validation string     `json:"validation" maxLength:"3000"`
	FollowUp   string     `json:"followUp" maxLength:"3000"`
	Flow       []FlowLink `json:"flow" maxItems:"12" nullable:"false"`
	Probe      string     `json:"probe" maxLength:"600"`
	Reply      string     `json:"reply" maxLength:"2400"`
}

type FlowLink struct {
	From   string `json:"from" maxLength:"48"`
	To     string `json:"to" maxLength:"48"`
	Action string `json:"action" maxLength:"100"`
}

type InterviewWork struct {
	Mode       string            `json:"mode" enum:"guided,mock"`
	Step       string            `json:"step" enum:"learn,scope,build,adapt,review"`
	Response   InterviewResponse `json:"response"`
	Calculated bool              `json:"calculated" doc:"The learner checked the current estimate."`
	Rubric     []int32           `json:"rubric" minItems:"4" maxItems:"4" nullable:"false" doc:"In prompt order, -1 unrated, 0 missed, 1 covered."`
	Seconds    int32             `json:"seconds" minimum:"0" maximum:"7200" doc:"Time left on the optional practice timer."`
}

// LeetCodeWork is a manual record of the related exercise. The learner's
// problem summary and code are separate from notes and the local solution.
type LeetCodeWork struct {
	Status   string `json:"status" enum:"working,revisit,solved"`
	Language string `json:"language" enum:"python,javascript,typescript,java,cpp,go,rust,csharp"`
	Brief    string `json:"brief" maxLength:"1800"`
	Code     string `json:"code" maxLength:"16000"`
	Notes    string `json:"notes" maxLength:"4000"`
}

func (cv CVSections) HasContent() bool {
	if strings.TrimSpace(cv.Headline+cv.Summary+cv.Skills+cv.Additional) != "" {
		return true
	}
	for _, entries := range [][]CareerEntry{cv.Experience, cv.Education, cv.Projects} {
		for _, e := range entries {
			if strings.TrimSpace(e.Title+e.Organization+e.Location+e.Dates+e.Details) != "" {
				return true
			}
		}
	}
	return false
}
func (p LinkedInProfile) HasContent() bool {
	return strings.TrimSpace(p.Headline+p.About+p.Experience+p.Education+p.Skills+p.Featured+p.Additional) != ""
}
