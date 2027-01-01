package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/mail"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

func (a *App) Workspace(ctx context.Context, in Selection) (out Workspace, err error) {
	if in.Bucket == "" || in.Search == "" {
		in.Bucket = "all"
	}
	out.Build = a.Build
	out.Networks = find.PortfolioFilters
	out.Features = a.features()
	err = pgx.BeginTxFunc(ctx, a.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		q := db.New(tx)
		var e error
		out.Profiles, e = profiles(ctx, q)
		if e != nil {
			return e
		}
		var person db.Profile
		today := time.Now().UTC().Format(time.DateOnly)
		if in.Profile != "" {
			person, e = q.Profile(ctx, in.Profile)
			if e != nil {
				return e
			}
			out.Profile = &ProfileInput{person.ID, person.Rev, person.Candidate}
			docs, e := q.Documents(ctx, in.Profile)
			if e != nil {
				return e
			}
			for _, d := range docs {
				out.Documents = append(out.Documents, File{d.ID, d.Name, d.Digest})
			}
			stats, e := q.Counts(ctx, db.CountsParams{Profile: in.Profile, ProfileRev: person.Rev, Today: today})
			if e != nil {
				return e
			}
			out.Counts = Counts(stats)
		}
		searches, e := q.Searches(ctx, in.Search)
		if e != nil {
			return e
		}
		var selected db.Search
		var status string
		var started time.Time
		for _, r := range searches {
			s := r.Search
			out.Searches = append(out.Searches, SearchSummary{s.ID, s.Rev, s.Criteria, s.Pinned, r.Status, r.Report, r.Found, r.Started.Time.Format(time.RFC3339)})
			if in.Search == s.ID {
				selected = s
				status, started = r.Status, r.Started.Time
			}
		}
		if in.Search != "" && selected.ID == "" {
			return missing
		}
		out.Boards, e = a.boardReports(ctx, q, selected)
		if e != nil {
			return e
		}
		out.Progress = a.evaluations.snapshot(selected.ActiveRun, status, started, out.Boards)
		if in.View != "career" && in.View != "training" {
			if e = a.selectJobs(ctx, q, in, person, selected, today, &out); e != nil || out.FilterError != "" {
				return e
			}
		}
		out.Stats, e = usage(ctx, q)
		return e
	})
	return out, err
}

func (a *App) features() Features {
	return Features{Sync: a.Crawl, Discovery: a.Crawl && a.Find.Searx != "", AI: a.AI != nil, Decisions: a.AI != nil && a.AI.Decisions, Browser: a.Browser != nil}
}

func profiles(ctx context.Context, q *db.Queries) (out []ProfileSummary, err error) {
	people, e := q.Profiles(ctx)
	if e != nil {
		return nil, e
	}
	for _, p := range people {
		out = append(out, ProfileSummary{p.ID, p.Rev, p.Name, p.Headline})
	}
	return out, nil
}

func usage(ctx context.Context, q *db.Queries) (out []Stats, err error) {
	usage, e := q.Stats(ctx)
	if e != nil {
		return nil, e
	}
	for _, s := range usage {
		out = append(out, Stats{s.Route, s.Outcome, s.Calls, int(s.Latency), s.Tokens, s.Cached, s.OutputTokens})
	}
	return out, nil
}

// Both clients run the same query, ranking and evidence checks in the
// caller's snapshot. An agent reading openings needs no sidebar, files
// or unrelated profiles.
func (a *App) selectJobs(ctx context.Context, q *db.Queries, in Selection, person db.Profile, selected db.Search, today string, out *Workspace) error {
	var e error
	var dueBy string
	if in.DueOnly && in.View == "pipeline" {
		dueBy = today
	}
	var skills []string
	if in.Search != "" {
		for _, skill := range core.Terms(person.Candidate.Skills) {
			skills = append(skills, " "+core.Fold(skill)+" ")
		}
	}
	term := strings.TrimSpace(in.Term)
	keywords, parseErr := core.CompileFilter(term)
	if parseErr != nil {
		out.FilterError = parseErr.Error()
		return nil
	}
	if in.Search != "" || in.Source != "" || keywords != nil || in.View != "discover" {
		if e = q.PlanSelection(ctx); e != nil {
			return e
		}
	}
	// Source coverage and result rows must describe the same snapshot.
	if in.Source == "eures" || strings.HasPrefix(in.Source, "eures:") {
		out.PortalTopics, e = portalTopics(ctx, q)
		if e != nil {
			return e
		}
		out.Coverage, _, e = a.browseBoards(ctx, q, CatalogQuery{Provider: "eures"})
		if e != nil {
			return e
		}
	}
	var ids []string
	var scope boardScope
	switch in.Source {
	case "":
	case "eures":
		scope.sources = []string{"eures:job-days", "eures:slovakia", find.PortalSource}
	default:
		if id, group := strings.CutPrefix(in.Source, "portfolio:"); group {
			network, ok := find.LookupPortfolio(id)
			if !ok {
				return invalid("Unknown portfolio.")
			}
			out.Network = &network
			scope, e = portfolioScope(ctx, q, id)
			if e != nil {
				return e
			}
			// An empty slice means "all boards" in the search engine.
			if len(scope.sources) == 0 {
				return nil
			}
		} else if strings.HasPrefix(in.Source, "division:") {
			scope, e = portfolioScope(ctx, q, in.Source)
			if e != nil {
				return e
			}
			if len(scope.sources) != 1 || len(scope.employers) != 1 {
				return invalid("Unknown shared board.")
			}
			out.Employer = scope.employers[0]
		} else if slug, ok := strings.CutPrefix(in.Source, "oracle:"); ok {
			boards, err := resolveOracle(ctx, q, []core.Board{{Provider: "oracle", Slug: slug}})
			if err != nil {
				return err
			}
			scope.sources = []string{"oracle:" + boards[0].Slug}
		} else {
			scope.sources = []string{in.Source}
		}
	}
	var titleAny []string
	if in.View == "discover" && in.Search == "" && !slices.Contains(scope.sources, "manual") {
		for _, needle := range keywords.TitleAlternatives() {
			titleAny = append(titleAny, "%"+needle+"%")
		}
	}
	if len(titleAny) > 0 {
		// The entire expression is expressible on the projected title.
		// Avoid sorting and transferring all matching IDs to Go and back.
		term = ""
	} else if keywords != nil {
		ids, e = keywordIDs(ctx, q, keywords, db.KeywordRowsParams{Sources: scope.sources, ScopedBoards: scope.boards, ScopedEmployers: scope.employers, Search: in.Search, IncludeClosed: in.View != "discover"}, nil)
		if e != nil {
			return e
		}
		term = ""
	}
	rows, e := results(ctx, q, db.ResultsParams{
		UseKeywords: keywords != nil && len(titleAny) == 0, KeywordIds: ids, Bucket: in.Bucket,
		SourceFilter: scope.sources, ScopedBoards: scope.boards, ScopedEmployers: scope.employers,
		NewOnly: in.NewOnly && in.Search != "", DueBy: dueBy, Skills: skills, Person: in.Profile, Search: in.Search,
		View: in.View, ProfileRev: person.Rev, Term: term, SkipRows: in.Offset,
	}, titleAny)
	if e != nil {
		return e
	}
	for _, r := range rows {
		fit := r.FitJson
		if in.Search == "" {
			fit = core.Fit{Route: "local"}
		} else if r.MatchedRev != r.Rev {
			fit = core.Match(r.Listing, selected.Criteria, "local", "")
			fit.Unknown = append(fit.Unknown, "Listing changed since last search")
		}
		if r.Stale && r.Source == find.PortalSource {
			fit.Unknown = append(fit.Unknown, "Waiting for a new EURES vacancy check")
		} else if r.Stale {
			fit.Unknown = append(fit.Unknown, "Not confirmed on the last board check")
		}
		fit = core.Personalize(fit, r.Listing, person.Candidate)
		j := displayListing(r.Source, r.Listing)
		if r.Quality == 3 && r.Source != "manual" {
			if quotes := j.SalaryQuotes(); len(quotes) > 0 {
				if pay := j.QuotedPay(quotes, selected.Criteria.Location); pay.Low > 0 {
					j.Pay = pay
				}
			}
		}
		j.Description = find.Short(j.Description, 260)
		out.Jobs = append(out.Jobs, Card{r.Bucket, r.ID, r.Rev, r.Source, r.Closed, r.Stale && !r.Closed, r.FirstSeen.Time.Format(time.RFC3339), r.LastSeen.Time.Format(time.RFC3339), j, fit, r.Stage, r.ApplicationRev, r.FollowUp, r.NextAction})
		out.Total = r.Total
	}
	return nil
}

// Catalog filters only need a count and the newest visible IDs. Keep the
// ranking and history query for saved searches and applications.
func results(ctx context.Context, q *db.Queries, p db.ResultsParams, titleAny []string) ([]db.ResultsRow, error) {
	if p.View != "discover" || p.Search != "" || slices.Contains(p.SourceFilter, "manual") || p.Bucket != "all" || p.NewOnly {
		return q.Results(ctx, p)
	}
	page, err := catalogPage(ctx, q, p, titleAny)
	if err != nil {
		return nil, err
	}
	rows := make([]db.ResultsRow, len(page))
	for i, r := range page {
		rows[i] = db.ResultsRow{
			ID: r.ID, Rev: r.Rev, Listing: r.Listing, Source: r.Source, Quality: r.Quality, Closed: r.Closed,
			FirstSeen: r.FirstSeen, LastSeen: r.LastSeen, Stage: r.Stage, ApplicationRev: r.ApplicationRev,
			FollowUp: r.FollowUp, NextAction: r.NextAction, Bucket: "all", Total: r.Total, Stale: r.Stale,
		}
	}
	return rows, nil
}

// A discovered Workday feed can predate its entry in the employer
// directory. Replace only the reader's exact placeholder on cached cards
// and details. A named subsidiary or operator label always wins.
func displayListing(source string, j core.Listing) core.Listing {
	if slug, ok := strings.CutPrefix(source, "workday:"); ok && slug == j.Company {
		j.Company = find.BoardName(core.Board{Provider: "workday", Slug: slug})
	}
	return j
}

func catalogPage(ctx context.Context, q *db.Queries, p db.ResultsParams, titleAny []string) ([]db.LatestRow, error) {
	// Small scopes can exhaust the global arrival index looking for a
	// page that doesn't exist. Let Latest use the board index instead.
	broad := len(p.SourceFilter) == 0 || len(p.SourceFilter) > 12
	if broad && !p.UseKeywords && len(titleAny) == 0 && p.Term == "" {
		rows, e := q.Browse(ctx, db.BrowseParams{Person: p.Person, SkipRows: p.SkipRows, Sources: p.SourceFilter, ScopedBoards: p.ScopedBoards, ScopedEmployers: p.ScopedEmployers})
		if e != nil {
			return nil, e
		}
		if len(rows) > 0 {
			page := make([]db.LatestRow, len(rows))
			for i, r := range rows {
				page[i] = db.LatestRow(r)
			}
			return page, nil
		}
		// An upgrade can still be building its projection. The original query
		// is authoritative throughout backfill, including an empty page.
	}
	return q.Latest(ctx, db.LatestParams{TitleAny: titleAny, Person: p.Person, SkipRows: p.SkipRows, Sources: p.SourceFilter, ScopedBoards: p.ScopedBoards, ScopedEmployers: p.ScopedEmployers, Term: p.Term, UseKeywords: p.UseKeywords, KeywordIds: p.KeywordIds})
}

func (a *App) Profile(ctx context.Context, in ProfileInput) (Receipt, error) {
	p := in.Candidate
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return Receipt{}, invalid("Enter a name for this profile.")
	}
	if p.Email != "" {
		if addr, e := mail.ParseAddress(p.Email); e != nil || addr.Address != p.Email {
			return Receipt{}, invalid("Enter a valid contact email.")
		}
	}
	q := db.New(a.Pool)
	if in.ID == "" {
		r, e := q.NewProfile(ctx, db.NewProfileParams{ID: uuid.NewString(), Candidate: p})
		return Receipt{ID: r.ID, Rev: r.Rev}, e
	}
	r, e := q.UpdateProfile(ctx, db.UpdateProfileParams{ID: in.ID, Candidate: p, Rev: in.Rev})
	if errors.Is(e, pgx.ErrNoRows) {
		return Receipt{}, conflict
	}
	return Receipt{ID: r.ID, Rev: r.Rev}, e
}

// Pinning does not change the criteria or repeat a public query.
func (a *App) Pin(ctx context.Context, in Pin) (Receipt, error) {
	n, err := db.New(a.Pool).PinSearch(ctx, db.PinSearchParams{ID: in.ID, Rev: in.Rev})
	if err == nil && n == 0 {
		return Receipt{}, conflict
	}
	return Receipt{ID: in.ID, Rev: in.Rev}, err
}

func (a *App) Archive(ctx context.Context, in Archive) (Receipt, error) {
	err := pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		var n int64
		var e error
		if in.Kind == "profile" {
			n, e = q.ArchiveProfile(ctx, db.ArchiveProfileParams{ID: in.ID, Rev: in.Rev})
		} else {
			s, err := q.LockSearch(ctx, in.ID)
			if err != nil {
				return err
			}
			n, e = q.ArchiveSearch(ctx, db.ArchiveSearchParams{ID: in.ID, Rev: in.Rev})
			if e == nil && n > 0 {
				_, e = q.FinishRun(ctx, db.FinishRunParams{ID: s.ActiveRun, Status: "cancelled"})
			}
		}
		if e != nil {
			return e
		}
		if n == 0 {
			return conflict
		}
		return nil
	})
	return Receipt{ID: in.ID}, err
}

func (a *App) Upload(ctx context.Context, in Upload) (Receipt, error) {
	data, e := base64.StdEncoding.Strict().DecodeString(in.Content)
	if e != nil {
		return Receipt{}, invalid("Choose a valid PDF up to 6 MB.")
	}
	return a.savePDF(ctx, in.Profile, in.Name, data)
}

func (a *App) savePDF(ctx context.Context, profile, name string, data []byte) (Receipt, error) {
	if strings.ToLower(filepath.Ext(name)) != ".pdf" || strings.ContainsAny(name, "/\\\n\r") {
		return Receipt{}, invalid("Choose a PDF document.")
	}
	if len(data) > 6<<20 || !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.Contains(data[max(0, len(data)-1024):], []byte("%%EOF")) {
		return Receipt{}, invalid("Choose a valid PDF up to 6 MB.")
	}
	sum := sha256.Sum256(data)
	q := db.New(a.Pool)
	if _, e := q.Profile(ctx, profile); e != nil {
		return Receipt{}, e
	}
	id, e := q.SaveDocument(ctx, db.SaveDocumentParams{ID: uuid.NewString(), Profile: profile, Name: name, Digest: hex.EncodeToString(sum[:]), Content: data})
	return Receipt{ID: id}, e
}
func (a *App) Preview(ctx context.Context, in Link) (Preview, error) {
	j, structured, e := a.Find.Preview(ctx, in.URL)
	if errors.Is(e, find.ErrPortal) {
		return Preview{}, invalid(find.ErrPortal.Error())
	}
	if e != nil {
		return Preview{}, invalid("Couldn’t read this listing. Check that the link is public and current, or enter its details manually.")
	}
	return Preview{j, structured}, nil
}

func (a *App) Import(ctx context.Context, in ImportInput) (receipt Receipt, err error) {

	j, e := find.Validate(in.Job)
	if errors.Is(e, find.ErrPortal) {
		return receipt, invalid(find.ErrPortal.Error())
	}
	if e != nil {
		return receipt, invalid("Check the role, HTTPS link and pay range.")
	}
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		ad := find.Ad{Job: j, Source: "manual", Native: find.Identity(j.URL), Quality: 2}
		q := db.New(tx)
		// Serialize competing imports before the opening exists. A manual
		// correction must target the exact revision the operator checked.
		if err := q.LockRequest(ctx, ad.Native); err != nil {
			return err
		}
		id, err := q.ResolveOpening(ctx, db.ResolveOpeningParams{Source: ad.Source, NativeID: ad.Native, Url: j.URL, Canonical: ad.Native})
		if err != nil {
			return err
		}
		o, err := q.EditOpening(ctx, id)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		switch {
		case in.ID != "":
			if err != nil || in.ID != id || o.Rev != in.Rev || o.Quality > 2 || o.Listing.URL != j.URL || o.Closed {
				return conflict
			}
		case in.Rev != 0:
			return conflict
		case err == nil && o.Quality >= 2:
			if o.Quality == 2 && !reflect.DeepEqual(o.Listing, j) {
				return invalid("This link is already in the catalog. Open the listing and choose Edit details.")
			}
			receipt = Receipt{ID: o.ID, Rev: o.Rev}
			return nil
		}
		o, err = saveAd(ctx, q, ad)
		if err != nil {
			return err
		}
		if o.ID != id {
			return conflict
		}
		receipt = Receipt{ID: o.ID, Rev: o.Rev}
		return nil
	})
	return receipt, err
}

func closed(o db.Opening) bool {
	return o.Closed || o.Expires.Valid && !time.Now().UTC().Before(o.Expires.Time.AddDate(0, 0, 1))
}

func (a *App) Details(ctx context.Context, in Open) (out Details, err error) {
	err = pgx.BeginTxFunc(ctx, a.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		q := db.New(tx)
		o, e := q.Opening(ctx, in.ID)
		if e != nil {
			return e
		}
		out.Job = displayListing(o.Source, o.Listing)
		if o.Listing.Pay.Low == 0 && o.Listing.Pay.High == 0 && len(o.Listing.Bands) == 0 {
			if o.Quality == 3 && o.Source != "manual" {
				out.SalaryQuotes = o.Listing.SalaryQuotes()
				if len(out.SalaryQuotes) == 0 {
					out.PayDisclosures = o.Listing.PayDisclosures()
				}
			}
			if len(out.SalaryQuotes) > 0 {
				if pay := o.Listing.QuotedPay(out.SalaryQuotes, ""); pay.Low > 0 {
					out.Job.Pay = pay
				}
			} else if len(out.PayDisclosures) == 0 {
				out.PayExcerpts = find.PayExcerpts(o.Listing.Description)
			}
		}
		out.Rev = o.Rev
		out.Source = o.Source
		out.Closed = closed(o)
		out.Unlisted = o.Unlisted && !out.Closed
		if !out.Closed && !out.Unlisted && strings.HasPrefix(o.Source, "oracle:") {
			out.Unlisted, e = q.OracleUnconfirmed(ctx, o.Source)
			if e != nil {
				return e
			}
		}
		if a.Crawl && !out.Closed && !out.Unlisted && o.Quality == 3 && o.Listing.Description == "" &&
			find.SupportsDescription(o.Source) && time.Since(o.LastSeen.Time) <= 14*24*time.Hour {
			out.DescriptionCheck, e = descriptionCheck(ctx, q, o)
			if e != nil {
				return e
			}
		}
		sources, e := q.Sources(ctx, o.ID)
		if e != nil {
			return e
		}
		for _, s := range sources {
			out.Sources = append(out.Sources, Source{s.Source, s.Url})
		}
		if o.Source == find.PortalSource && !out.Closed && !out.Unlisted && len(o.Listing.Description) >= 300 {
			related, e := q.RelatedPortalOffers(ctx, db.RelatedPortalOffersParams{Person: in.Profile, CurrentID: o.ID, Body: o.Listing.Description, Place: o.Listing.Location, Areas: o.Listing.Areas})
			if e != nil {
				return e
			}
			for _, r := range related {
				out.Related = append(out.Related, RelatedOffer{ID: r.ID, Title: r.Title, Company: r.Company, Stage: r.Stage})
			}
		} else if !out.Closed && !out.Unlisted && o.Quality == 3 && !strings.HasPrefix(o.Source, "eures:") && o.Listing.Location != "" {
			related, e := q.RelatedBoardOffers(ctx, db.RelatedBoardOffersParams{
				Person: in.Profile, CurrentSource: o.Source, Title: o.Listing.Title, Place: o.Listing.Location,
			})
			if e != nil {
				return e
			}
			for _, r := range related {
				out.Related = append(out.Related, RelatedOffer{ID: r.ID, Title: r.Title, Company: r.Company, Stage: r.Stage, Source: r.Source})
			}
		}
		if in.Profile == "" {
			return nil
		}
		p, e := q.Profile(ctx, in.Profile)
		if e != nil {
			return e
		}
		x := &Change{Profile: p.ID, ID: o.ID, Rev: o.Rev, ProfileRev: p.Rev, Stage: "saved"}
		out.Change = x
		t, e := q.Application(ctx, db.ApplicationParams{Profile: p.ID, Opening: o.ID})
		if errors.Is(e, pgx.ErrNoRows) {
			return nil
		}
		if e != nil {
			return e
		}
		out.Stale = out.Closed || t.ProfileRev != p.Rev || t.OpeningRev != o.Rev
		x.Stage = t.Stage
		x.ApplicationRev = t.Rev
		x.Notes = t.Notes
		x.Packet = t.Packet
		x.NextAction = t.NextAction
		x.FollowUp = t.FollowUp
		x.Approve = t.Approved && !out.Stale
		events, e := q.Timeline(ctx, db.TimelineParams{Profile: p.ID, Opening: o.ID})
		if e != nil {
			return e
		}
		for _, v := range events {
			out.History = append(out.History, Event{v.Event, v.Detail, v.Recorded.Time.Format(time.RFC3339)})
		}
		return nil
	})
	return out, err
}

func (a *App) Change(ctx context.Context, in Change) (receipt Receipt, err error) {
	if in.FollowUp != "" {
		if _, e := time.Parse(time.DateOnly, in.FollowUp); e != nil {
			return receipt, invalid("Choose a real date.")
		}
	}
	if in.Approve {
		if in.Stage != "preparing" {
			return receipt, invalid("Only a draft can be marked reviewed.")
		}
		if len(in.Packet.Answers) == 0 && strings.TrimSpace(in.Packet.Letter) == "" && in.Packet.Document == "" {
			return receipt, invalid("Add material before reviewing.")
		}
		for _, v := range in.Packet.Answers {
			if v.Required && strings.TrimSpace(v.Value) == "" {
				return receipt, invalid("Resolve all required questions first.")
			}
		}
	}
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		p, e := q.LockProfile(ctx, in.Profile)
		if e != nil {
			return e
		}
		o, e := q.LockOpening(ctx, in.ID)
		if e != nil {
			return e
		}
		if p.Rev != in.ProfileRev || o.Rev != in.Rev {
			return conflict
		}
		if closed(o) && in.Approve {
			return invalid("This listing has closed.")
		}
		if in.Packet.Document != "" {
			if _, e = q.Document(ctx, db.DocumentParams{Profile: p.ID, ID: in.Packet.Document}); e != nil {
				return invalid("Choose a document from this profile.")
			}
		}
		params := db.CreateApplicationParams{Profile: p.ID, Opening: o.ID, Stage: in.Stage, Notes: in.Notes, FollowUp: in.FollowUp, NextAction: in.NextAction, Packet: in.Packet, ProfileRev: p.Rev, OpeningRev: o.Rev, Approved: in.Approve}
		var rev int32
		if in.ApplicationRev == 0 {
			rev, e = q.CreateApplication(ctx, params)
		} else {
			rev, e = q.UpdateApplication(ctx, db.UpdateApplicationParams{Profile: p.ID, Opening: o.ID, Stage: in.Stage, Notes: in.Notes, FollowUp: in.FollowUp, NextAction: in.NextAction, Packet: in.Packet, ProfileRev: p.Rev, OpeningRev: o.Rev, Approved: in.Approve, Rev: in.ApplicationRev})
		}
		if errors.Is(e, pgx.ErrNoRows) {
			return conflict
		}
		if e != nil {
			return e
		}
		event := in.Stage
		if in.Approve {
			event = "reviewed"
		}
		receipt = Receipt{ID: o.ID, Rev: rev}
		return q.RecordEvent(ctx, db.RecordEventParams{Profile: p.ID, Opening: o.ID, Event: event, Detail: in.NextAction})
	})
	return receipt, err
}

// A proposal never persists until an explicit edit is saved.
func (a *App) Prepare(ctx context.Context, in Prepare) (core.Packet, error) {
	var packet core.Packet
	q := db.New(a.Pool)
	p, e := q.Profile(ctx, in.Profile)
	if e != nil {
		return packet, e
	}
	o, e := q.Opening(ctx, in.ID)
	if e != nil {
		return packet, e
	}
	if closed(o) || p.Rev != in.ProfileRev || o.Rev != in.Rev {
		return packet, conflict
	}
	if in.Action == "letter" {
		if strings.TrimSpace(in.Facts) == "" {
			return packet, invalid("Select facts to support this draft.")
		}
		for _, line := range strings.Split(in.Facts, "\n") {
			if !strings.Contains("\n"+p.Candidate.Facts+"\n", "\n"+line+"\n") {
				return packet, invalid("Use only saved facts from this profile.")
			}
		}
		packet.Letter, e = a.AI.Draft(ctx, o.Listing, in.Facts)
		if e != nil {
			return packet, &Problem{503, "Drafting is unavailable. You can still write and save a letter."}
		}
		return packet, nil
	}
	answers, e := a.Find.Questions(ctx, o.Listing.URL)
	if e != nil {
		return packet, invalid("This portal did not expose a supported form. Add questions manually.")
	}
	for i, v := range answers {
		switch core.Fold(v.Question) {
		case "full name", "name":
			answers[i].Value = p.Candidate.Name
		case "email", "email address":
			answers[i].Value = p.Candidate.Email
		case "phone", "phone number":
			answers[i].Value = p.Candidate.Phone
		case "current location", "location":
			answers[i].Value = p.Candidate.Home
		}
		if answers[i].Value != "" {
			answers[i].Evidence = "Profile"
		}
	}
	packet.Answers = answers
	return packet, nil
}

func (s *App) snapshot(ctx context.Context, f func(*db.Queries) error) error {
	return pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		return f(db.New(tx))
	})
}
