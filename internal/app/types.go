package app

import (
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/find"
)

type Problem struct {
	Status int    `json:"-"`
	Detail string `json:"detail"`
}

func (p *Problem) Error() string { return p.Detail }
func invalid(msg string) error   { return &Problem{422, msg} }

var conflict = &Problem{409, "This changed since you opened it. Reload before continuing."}
var missing = &Problem{404, "This item is no longer available."}

type Receipt struct {
	ID  string `json:"id"`
	Rev int32  `json:"rev"`
	Run string `json:"run"`
}
type ProfileInput struct {
	ID        string         `json:"id" maxLength:"36"`
	Rev       int32          `json:"rev" minimum:"0"`
	Candidate core.Candidate `json:"candidate"`
}
type ProfileSummary struct {
	ID       string `json:"id"`
	Rev      int32  `json:"rev"`
	Name     string `json:"name"`
	Headline string `json:"headline"`
}
type File struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Digest string `json:"digest"`
}
type Upload struct {
	Profile string `json:"profile" minLength:"1" maxLength:"36"`
	Name    string `json:"name" minLength:"5" maxLength:"160"`
	Content string `json:"content" minLength:"12" maxLength:"8388608"`
}
type Archive struct {
	Kind string `json:"kind" enum:"search,profile"`
	ID   string `json:"id" minLength:"1" maxLength:"36"`
	Rev  int32  `json:"rev" minimum:"1"`
}

type Pin struct {
	ID  string `json:"id" format:"uuid"`
	Rev int32  `json:"rev" minimum:"1"`
}

type SearchInput struct {
	ID       string      `json:"id" maxLength:"36"`
	Rev      int32       `json:"rev" minimum:"0"`
	Request  string      `json:"request" format:"uuid" minLength:"36" maxLength:"36"`
	Pinned   bool        `json:"pinned"`
	Criteria core.Filter `json:"criteria"`
}
type SearchSummary struct {
	ID       string      `json:"id"`
	Rev      int32       `json:"rev"`
	Criteria core.Filter `json:"criteria"`
	Pinned   bool        `json:"pinned"`
	Status   string      `json:"status" enum:"queued,running,done,partial,failed,cancelled"`
	Report   string      `json:"report"`
	Found    int32       `json:"found"`
	Started  string      `json:"started"`
}

type Selection struct {
	DueOnly bool   `json:"dueOnly,omitempty"`
	NewOnly bool   `json:"newOnly,omitempty"`
	Source  string `json:"source,omitempty" maxLength:"145"`
	Bucket  string `json:"bucket,omitempty" enum:"all,match,check,flagged"`
	Profile string `json:"profile" maxLength:"36"`
	Search  string `json:"search" maxLength:"36"`
	View    string `json:"view" enum:"discover,shortlist,pipeline,review,dismissed,career,training"`
	Term    string `json:"term" maxLength:"1200"`
	Offset  int32  `json:"offset" minimum:"0" maximum:"1000000"`
}

type Card struct {
	Bucket         string       `json:"bucket" enum:"all,match,check,flagged"`
	ID             string       `json:"id"`
	Rev            int32        `json:"rev"`
	Source         string       `json:"source"`
	Closed         bool         `json:"closed"`
	Unconfirmed    bool         `json:"unconfirmed"`
	First          string       `json:"first"`
	Seen           string       `json:"seen"`
	Job            core.Listing `json:"job"`
	Fit            core.Fit     `json:"fit"`
	Stage          string       `json:"stage" enum:",saved,preparing,applied,interview,offer,rejected,withdrawn,dismissed"`
	ApplicationRev int32        `json:"applicationRev"`
	FollowUp       string       `json:"followUp"`
	NextAction     string       `json:"nextAction"`
}
type Stats struct {
	Route   string `json:"route"`
	Outcome string `json:"outcome"`
	Count   int64  `json:"count"`
	Millis  int    `json:"millis"`
	Input   int64  `json:"input"`
	Cached  int64  `json:"cached"`
	Output  int64  `json:"output"`
}
type Features struct {
	Sync      bool `json:"sync"`
	Discovery bool `json:"discovery"`
	AI        bool `json:"ai"`
	Decisions bool `json:"decisions"`
	Browser   bool `json:"browser"`
}
type Counts struct {
	Shortlist int64 `json:"shortlist"`
	Review    int64 `json:"review"`
	Pipeline  int64 `json:"pipeline"`
	Due       int64 `json:"due"`
}
type BoardReport struct {
	CheckStatus
	LatestComplete bool       `json:"latestComplete,omitempty"`
	Verified       string     `json:"verified,omitempty"`
	LatestCheck    string     `json:"latestCheck,omitempty"`
	LatestReport   string     `json:"latestReport,omitempty"`
	NextCheck      string     `json:"nextCheck,omitempty"`
	Continuing     bool       `json:"continuing,omitempty"`
	Board          core.Board `json:"board"`
	Name           string     `json:"name"`
	URL            string     `json:"url"`
	Checked        string     `json:"checked"`
	Current        bool       `json:"current"`
	Complete       bool       `json:"complete"`
	Observed       int32      `json:"observed"`
	Added          int32      `json:"added"`
	Report         string     `json:"report"`
}

type Workspace struct {
	Progress     *SearchProgress `json:"progress,omitempty" nullable:"false"`
	Employer     string          `json:"employer,omitempty"`
	Networks     []find.Network  `json:"networks"`
	Network      *find.Network   `json:"network,omitempty" nullable:"false"`
	PortalTopics []PortalTopic   `json:"portalTopics,omitempty"`
	Coverage     []CatalogBoard  `json:"coverage,omitempty"`

	FilterError string           `json:"filterError,omitempty"`
	Boards      []BoardReport    `json:"boards"`
	Profiles    []ProfileSummary `json:"profiles"`
	Profile     *ProfileInput    `json:"profile,omitempty" nullable:"false"`
	Documents   []File           `json:"documents"`
	Searches    []SearchSummary  `json:"searches"`
	Jobs        []Card           `json:"jobs"`
	Total       int64            `json:"total"`
	Counts      Counts           `json:"counts"`
	Features    Features         `json:"features"`
	Stats       []Stats          `json:"stats"`
	Build       string           `json:"build"`
}
type Open struct {
	Profile string `json:"profile" maxLength:"36"`
	ID      string `json:"id" minLength:"64" maxLength:"64"`
}
type Change struct {
	Profile        string      `json:"profile" minLength:"1" maxLength:"36"`
	ProfileRev     int32       `json:"profileRev" minimum:"1"`
	ID             string      `json:"id" minLength:"64" maxLength:"64"`
	Rev            int32       `json:"rev" minimum:"1"`
	ApplicationRev int32       `json:"applicationRev" minimum:"0"`
	Stage          string      `json:"stage" enum:"saved,preparing,applied,interview,offer,rejected,withdrawn,dismissed"`
	Notes          string      `json:"notes" maxLength:"8000"`
	FollowUp       string      `json:"followUp" maxLength:"10"`
	NextAction     string      `json:"nextAction" maxLength:"180"`
	Packet         core.Packet `json:"packet"`
	Approve        bool        `json:"approve"`
}
type Event struct {
	Name   string `json:"name"`
	Detail string `json:"detail"`
	When   string `json:"when"`
}
type Source struct {
	Source string `json:"source"`
	URL    string `json:"url"`
}
type RelatedOffer struct {
	Source  string `json:"source,omitempty"`
	ID      string `json:"id" minLength:"64" maxLength:"64"`
	Title   string `json:"title"`
	Company string `json:"company"`
	Stage   string `json:"stage" enum:",saved,preparing,applied,interview,offer,rejected,withdrawn"`
}
type DescriptionRequest struct {
	ID  string `json:"id" minLength:"64" maxLength:"64"`
	Rev int32  `json:"rev" minimum:"1"`
}

type DescriptionCheck struct {
	Queued    bool   `json:"queued"`
	Requested bool   `json:"requested"`
	Failed    bool   `json:"failed"`
	Earliest  string `json:"earliest,omitempty"`
}

type Details struct {
	DescriptionCheck *DescriptionCheck    `json:"descriptionCheck,omitempty" nullable:"false"`
	SalaryQuotes     []core.SalaryQuote   `json:"salaryQuotes,omitempty" maxItems:"12"`
	Related          []RelatedOffer       `json:"related,omitempty" maxItems:"3"`
	PayDisclosures   []core.PayDisclosure `json:"payDisclosures,omitempty" maxItems:"12"`
	PayExcerpts      []string             `json:"payExcerpts,omitempty" maxItems:"3"`
	Job              core.Listing         `json:"job"`
	Rev              int32                `json:"rev"`
	Source           string               `json:"source"`
	Closed           bool                 `json:"closed"`
	Unlisted         bool                 `json:"unlisted"`
	Sources          []Source             `json:"sources"`
	Change           *Change              `json:"change,omitempty" nullable:"false"`
	Stale            bool                 `json:"stale"`
	History          []Event              `json:"history"`
}
type Link struct {
	URL string `json:"url" minLength:"8" maxLength:"2048"`
}
type ImportInput struct {
	ID  string       `json:"id" maxLength:"64"`
	Rev int32        `json:"rev" minimum:"0"`
	Job core.Listing `json:"job"`
}
type Preview struct {
	Job        core.Listing `json:"job"`
	Structured bool         `json:"structured"`
}
type Prepare struct {
	Profile    string `json:"profile" minLength:"1" maxLength:"36"`
	ID         string `json:"id" minLength:"64" maxLength:"64"`
	ProfileRev int32  `json:"profileRev" minimum:"1"`
	Rev        int32  `json:"rev" minimum:"1"`
	Action     string `json:"action" enum:"questions,letter"`
	Facts      string `json:"facts" maxLength:"8000"`
}
