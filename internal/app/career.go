package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/trapped/jobs/internal/ai"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
)

type CareerRequest struct {
	Profile string `json:"profile" format:"uuid"`
	Rev     int32  `json:"rev" minimum:"0" doc:"Read a specific edition, or use 0 for the latest."`
}
type Edition struct {
	Rev     int32  `json:"rev"`
	Title   string `json:"title"`
	Created string `json:"created"`
}
type CareerState struct {
	Rev        int32            `json:"rev"`
	ProfileRev int32            `json:"profileRev"`
	Draft      core.CareerDraft `json:"draft"`
	History    []Edition        `json:"history"`
}
type CareerInput struct {
	Profile    string           `json:"profile" format:"uuid"`
	ProfileRev int32            `json:"profileRev" minimum:"1"`
	Rev        int32            `json:"rev" minimum:"0" doc:"Latest edition, even when restoring from an older one."`
	Draft      core.CareerDraft `json:"draft"`
}

func (a *App) Career(ctx context.Context, in CareerRequest) (out CareerState, err error) {
	err = a.snapshot(ctx, func(q *db.Queries) error {
		p, err := q.Profile(ctx, in.Profile)
		if err != nil {
			return err
		}
		out.ProfileRev = p.Rev
		saved, err := q.CareerEdition(ctx, db.CareerEditionParams{Profile: p.ID, Revision: in.Rev})
		if errors.Is(err, pgx.ErrNoRows) && in.Rev == 0 {
			c := p.Candidate
			out.Draft = core.CareerDraft{Title: "My CV", Style: "modern", Name: c.Name, Location: c.Home, Email: c.Email, Phone: c.Phone,
				CV: core.CVSections{Headline: c.Headline, Skills: c.Skills}, LinkedIn: core.LinkedInProfile{Headline: c.Headline, Skills: c.Skills}}
			return nil
		}
		if err != nil {
			return err
		}
		out.Rev, out.Draft = saved.Rev, saved.Draft
		history, err := q.CareerHistory(ctx, p.ID)
		if err != nil {
			return err
		}
		for _, v := range history {
			out.History = append(out.History, Edition{v.Rev, v.Title, instant(v.Created)})
		}
		return nil
	})
	return
}

func (a *App) SaveCareer(ctx context.Context, in CareerInput) (out Receipt, err error) {
	in.Draft.Title = strings.TrimSpace(in.Draft.Title)
	in.Draft.Name = strings.TrimSpace(in.Draft.Name)
	if in.Draft.Title == "" || in.Draft.Name == "" {
		return out, invalid("Give this edition a title and enter your name.")
	}
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		p, err := q.LockProfile(ctx, in.Profile)
		if err != nil {
			return err
		}
		if p.Rev != in.ProfileRev {
			return conflict
		}
		rev, err := q.SaveCareer(ctx, db.SaveCareerParams{Profile: p.ID, Previous: in.Rev, Draft: in.Draft})
		if errors.Is(err, pgx.ErrNoRows) {
			return conflict
		}
		out = Receipt{ID: p.ID, Rev: rev}
		return err
	})
	return
}

type CVExport struct {
	Profile string `json:"profile" format:"uuid"`
	Rev     int32  `json:"rev" minimum:"1"`
}

func (a *App) ExportCV(ctx context.Context, in CVExport) (Receipt, error) {
	// Export exactly the selected immutable edition. Later edits cannot change it.
	s, err := a.Career(ctx, CareerRequest(in))
	if err != nil {
		return Receipt{}, err
	}
	if !s.Draft.CV.HasContent() {
		return Receipt{}, invalid("Add some CV content before exporting.")
	}
	pdf, err := a.Browser.CV(ctx, s.Draft)
	if err != nil {
		return Receipt{}, err
	}
	return a.savePDF(ctx, in.Profile, cvFilename(s.Draft.Title, s.Rev), pdf)
}

type CareerAssist struct {
	Profile    string                `json:"profile" format:"uuid"`
	ProfileRev int32                 `json:"profileRev" minimum:"1"`
	Action     string                `json:"action" enum:"extract-cv,extract-linkedin,write-cv,write-linkedin,review-cv,review-linkedin"`
	Text       string                `json:"text,omitempty" maxLength:"24000"`
	Target     string                `json:"target,omitempty" maxLength:"6000"`
	Facts      string                `json:"facts,omitempty" maxLength:"8000"`
	Guidance   string                `json:"guidance,omitempty" maxLength:"6400" doc:"Optional editorial preferences for write actions only. Never used as evidence."`
	CV         *core.CVSections      `json:"cv,omitempty" nullable:"false"`
	LinkedIn   *core.LinkedInProfile `json:"linkedin,omitempty" nullable:"false"`
}
type CareerProposal struct {
	CV       *core.CVSections      `json:"cv,omitempty" nullable:"false"`
	LinkedIn *core.LinkedInProfile `json:"linkedin,omitempty" nullable:"false"`
	Review   *ai.Feedback          `json:"review,omitempty" nullable:"false"`
}

func (a *App) AssistCareer(ctx context.Context, in CareerAssist) (out CareerProposal, err error) {
	p, err := db.New(a.Pool).Profile(ctx, in.Profile)
	if err != nil {
		return out, err
	}
	if p.Rev != in.ProfileRev {
		return out, conflict
	}
	if in.Facts != "" {
		for _, line := range strings.Split(in.Facts, "\n") {
			if !strings.Contains("\n"+p.Candidate.Facts+"\n", "\n"+line+"\n") {
				return out, invalid("Select only saved career facts.")
			}
		}
	}
	// Never forward the whole request or a database record. Each action has its
	// own evidence type, even if a caller includes unrelated fields.
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	switch in.Action {
	case "extract-cv", "extract-linkedin":
		if strings.TrimSpace(in.Text) == "" {
			return out, invalid("Add the source text to extract.")
		}
		if in.Action == "extract-cv" {
			out.CV, err = a.AI.ExtractCV(ctx, in.Text)
		} else {
			out.LinkedIn, err = a.AI.ExtractLinkedIn(ctx, in.Text)
		}
	case "write-cv", "write-linkedin":
		if (in.CV == nil || !in.CV.HasContent()) && (in.LinkedIn == nil || !in.LinkedIn.HasContent()) && strings.TrimSpace(in.Facts) == "" {
			return out, invalid("Select CV or LinkedIn content or choose verified facts first.")
		}
		source := ai.WritingSource{CV: in.CV, LinkedIn: in.LinkedIn, Target: in.Target, Facts: in.Facts, Guidance: in.Guidance}
		if in.Action == "write-cv" {
			out.CV, err = a.AI.WriteCV(ctx, source)
		} else {
			out.LinkedIn, err = a.AI.WriteLinkedIn(ctx, source)
		}
	case "review-cv":
		if in.CV == nil || !in.CV.HasContent() {
			return out, invalid("Add CV content to review.")
		}
		out.Review, err = a.AI.ReviewCV(ctx, *in.CV, in.Target)
	case "review-linkedin":
		if in.LinkedIn == nil || !in.LinkedIn.HasContent() {
			return out, invalid("Add LinkedIn content to review.")
		}
		out.Review, err = a.AI.ReviewLinkedIn(ctx, *in.LinkedIn, in.Target)
	default:
		return out, invalid("Choose a career action.")
	}
	if err != nil {
		return CareerProposal{}, &Problem{503, "AI could not produce a usable result. Your draft is unchanged. You can still edit and save it."}
	}
	return
}
