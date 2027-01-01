package app

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/dbos-inc/dbos-transact-golang/dbos"
	"github.com/jackc/pgx/v5"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

// ImportCatalog is also used by the offline catalog-import command. Serialize
// version checks with registration even when two operators import together.
func (a *App) ImportCatalog(ctx context.Context) error {
	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := q.LockRegistry(ctx); err != nil {
			return err
		}
		return seedDirectory(ctx, q)
	})
}

// A registry update and its memberships commit together. Canonicalizing a
// provider's tenant once preserves existing cursors, cooldowns and searches.
func seedDirectory(ctx context.Context, q *db.Queries) error {
	if find.RegistryVersion() == "" {
		return nil
	}
	if err := q.EnsureFeeds(ctx, find.Policy().InvestorFeeds); err != nil {
		return err
	}
	version, err := q.DirectoryVersion(ctx)
	if err != nil {
		return err
	}
	current := find.RegistryVersion()
	if version == current {
		return nil
	}
	// Bootstrap only the first catalog import. A removed topic must not
	// reappear when an unrelated list or application version changes.
	if version == "" && len(find.InitialTopics()) > 0 {
		current, err := q.PortalTopics(ctx)
		if err != nil {
			return err
		}
		if len(current) == 0 {
			for _, topic := range find.InitialTopics() {
				if err := q.AddPortalTopic(ctx, db.AddPortalTopicParams{Field: topic.Field, Term: topic.Term}); err != nil {
					return err
				}
			}
		}
	}
	if hints := find.InitialPostingHints(); len(hints) > 0 {
		if err := q.ImportPostingHints(ctx, db.ImportPostingHintsParams{Source: "tech:cider", Ids: hints}); err != nil {
			return err
		}
	}
	members, err := find.Members()
	if err != nil {
		return err
	}
	if _, _, err = registerBoards(ctx, q, find.Seeds(), "directory"); err != nil {
		return err
	}
	if err = includeMembers(ctx, q, members, true); err != nil {
		return err
	}
	var aliases db.MergeEmployerDomainsParams
	for before, after := range find.EmployerAliases() {
		aliases.PreviousSites = append(aliases.PreviousSites, before)
		aliases.CurrentSites = append(aliases.CurrentSites, after)
	}
	if err = q.MergeEmployerDomains(ctx, aliases); err != nil {
		return err
	}
	if err = detachFormerCompanies(ctx, q, members); err != nil {
		return err
	}
	if err = q.AnalyzeDirectory(ctx); err != nil {
		return err
	}
	var owners db.ReconcileA16ZOwnersParams
	for profile, domain := range find.A16ZOwners() {
		owners.Profiles = append(owners.Profiles, profile)
		owners.Domains = append(owners.Domains, domain)
	}
	if err = q.ReconcileA16ZOwners(ctx, owners); err != nil {
		return err
	}
	if err = q.ReconcileYC(ctx); err != nil {
		return err
	}
	if err = q.ConnectYC(ctx); err != nil {
		return err
	}
	if err = q.PortfolioNames(ctx); err != nil {
		return err
	}
	return q.MarkDirectory(ctx, current)
}

func detachFormerCompanies(ctx context.Context, q *db.Queries, members []find.Member) error {
	current := make(map[string][]string, len(members))
	for _, m := range members {
		if m.Domain != "" {
			current[m.Domain] = m.Funds
		}
	}
	var p db.DetachFormerCompaniesParams
	for _, m := range members {
		site := m.FormerSite()
		// Move only memberships present at the verified new domain.
		// NodThera changed its name to Rezera. The old domain is still
		// published in some otherwise current investor directories.
		if m.Domain == "rezera.com" {
			site = "nodthera.com"
		}
		if site != "" {
			for _, f := range m.Funds {
				if !slices.Contains(current[site], f) {
					p.Sites = append(p.Sites, site)
					p.Investors = append(p.Investors, f)
				}
			}
		}
	}
	if len(p.Sites) == 0 {
		return nil
	}
	return q.DetachFormerCompanies(ctx, p)
}

func includeMembers(ctx context.Context, q *db.Queries, members []find.Member, snapshot bool) error {
	input := db.IncludeCompaniesParams{Snapshot: snapshot}
	via := "investor"
	if snapshot {
		via = "directory"
	}
	var companies []string
	var boards, unassigned []core.Board
	for _, m := range members {
		input.Companies = append(input.Companies, m.Key)
		input.Names = append(input.Names, m.Name)
		input.Domains = append(input.Domains, m.Domain)
		input.Memberships = append(input.Memberships, strings.Join(m.Funds, ","))
		input.Handles = append(input.Handles, m.YC)
		input.Probes = append(input.Probes, m.Probe)
		input.Visited = append(input.Visited, m.Visited)
		unassigned = append(unassigned, m.Unassigned...)
		for _, b := range m.Boards {
			companies = append(companies, m.Key)
			boards = append(boards, b)
		}
	}
	if err := q.IncludeCompanies(ctx, input); err != nil {
		return err
	}
	if err := linkCompanies(ctx, q, companies, boards, via); err != nil {
		return err
	}
	_, _, err := registerBoards(ctx, q, unassigned, "directory")
	return err
}

func linkCompanies(ctx context.Context, q *db.Queries, companies []string, boards []core.Board, via string) error {
	if len(boards) == 0 {
		return nil
	}
	canonical, _, err := registerBoards(ctx, q, boards, "directory")
	if err != nil {
		return err
	}
	p := db.IncludeLinksParams{Companies: companies, Via: via}
	for i, b := range canonical {
		p.Sources = append(p.Sources, b.Provider+":"+b.Slug)
		p.Employers = append(p.Employers, find.BoardEmployer(companies[i], b))
	}
	if via == "directory" {
		if err := q.ReconcileDirectoryLinks(ctx, db.ReconcileDirectoryLinksParams{Companies: p.Companies, Sources: p.Sources}); err != nil {
			return err
		}
	}
	return q.IncludeLinks(ctx, p)
}

func (a *App) portfolioTick(ctx dbos.Context, _ dbos.ScheduledWorkflowInput) (int, error) {
	if !a.Crawl {
		return 0, nil
	}
	return dbos.RunAsStep(ctx, a.explorePortfolios, dbos.WithStepName("discover-employer-boards"))
}

func (a *App) explorePortfolios(ctx context.Context) (int, error) {
	if a.busy() {
		return 0, nil
	}
	q := db.New(a.Pool)
	deadline := time.Now().Add(40 * time.Second)
	// The catalog remains readable from its original table until every row
	// has been indexed. Keep backfill windows short on a shared host.
	for i := 0; i < 4 && time.Now().Before(deadline); i++ {
		count, err := q.BuildCatalog(ctx, 2000)
		if err != nil {
			return 0, err
		}
		if count == 0 {
			break
		}
	}
	if time.Now().Before(deadline) {
		if err := a.refreshTotals(ctx, q); err != nil {
			return 0, err
		}
	}
	if a.busy() || !time.Now().Before(deadline) {
		return 0, nil
	}
	// A directory read can outlast the scheduling window. Claim two
	// independent companies while it runs. The pool releases each claim
	// before HTTP starts. Each website can take up to 22 seconds, so stop
	// starting new visits 25 seconds before the next tick.
	var wg sync.WaitGroup
	var counts [2]int
	var errs [2]error
	for i := range counts {
		wg.Go(func() {
			counts[i], errs[i] = a.visitEmployers(ctx, q, deadline.Add(-5*time.Second), i)
		})
	}
	err := a.refreshInvestors(ctx, q, false, deadline)
	wg.Wait()
	return counts[0] + counts[1], errors.Join(err, errs[0], errs[1])
}

func (a *App) visitEmployers(ctx context.Context, q *db.Queries, deadline time.Time, slot int) (int, error) {
	var n int
	for n < 5 && time.Now().Before(deadline) && !a.busy() {
		employer, err := q.NextCompany(ctx, db.NextCompanyParams{FirstVisit: firstVisitTurn(deadline, slot+n), FirstVisitFunds: a.policy.FirstVisitFunds, NextVisitFunds: a.policy.NextVisitFunds})
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			return n, err
		}
		boards, probeErr := a.Find.EmployerBoards(ctx, employer.Domain)
		result := db.MarkCompanyParams{Company: employer.Company}
		if probeErr != nil {
			report, after := find.WebsiteFailure(probeErr)
			result.Report = report
			result.RetryAfter = timestamp(after)
		}
		member := find.Member{Name: employer.Name, Domain: employer.Domain, YC: employer.Yc}
		member.Attach(boards)
		companies := make([]string, len(member.Boards))
		for i := range companies {
			companies[i] = employer.Company
		}
		err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
			// Lock the company before the board registry, as includeMembers does.
			txq := db.New(tx)
			if e := txq.MarkCompany(ctx, result); e != nil {
				return e
			}
			if _, _, e := registerBoards(ctx, txq, member.Unassigned, "directory"); e != nil {
				return e
			}
			return linkCompanies(ctx, txq, companies, member.Boards, "website")
		})
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// A shared board is read once even when several of its brands are in
// the portfolio. Unrestricted membership in the parent wins. The two
// parallel slices are bound as pairs by every catalog/search query.
type boardScope struct {
	sources, boards, employers []string
}

func portfolioScope(ctx context.Context, q *db.Queries, group string) (boardScope, error) {
	rows, err := q.PortfolioSources(ctx, group)
	if err != nil {
		return boardScope{}, err
	}
	var scope boardScope
	full := make(map[string]bool, len(rows))
	for _, r := range rows {
		if _, ok := full[r.Source]; !ok {
			scope.sources = append(scope.sources, r.Source)
		}
		full[r.Source] = full[r.Source] || r.Employer == ""
	}
	for _, r := range rows {
		if !full[r.Source] {
			scope.boards = append(scope.boards, r.Source)
			scope.employers = append(scope.employers, r.Employer)
		}
	}
	return scope, nil
}

type PortfolioQuery struct {
	Fund   string `json:"fund" minLength:"1" maxLength:"50"`
	State  string `json:"state" enum:"all,hiring,verified,pending,unconnected,failing"`
	Term   string `json:"term" maxLength:"180"`
	Offset int32  `json:"offset" minimum:"0" maximum:"1000000"`
}
type NetworkCounts struct {
	Network   find.Network `json:"network"`
	Companies int32        `json:"companies"`
	Connected int32        `json:"connected"`
	Verified  int32        `json:"verified"`
	Pending   int32        `json:"pending"`
	Failing   int32        `json:"failing"`
	Updated   string       `json:"updated"`
	Unchecked int32        `json:"unchecked"`
	Report    string       `json:"report"`
}
type CompanyBoard struct {
	CheckStatus
	Source     string     `json:"source"`
	Employer   string     `json:"employer"`
	Board      core.Board `json:"board"`
	URL        string     `json:"url"`
	Checked    string     `json:"checked"`
	Verified   string     `json:"verified"`
	Complete   bool       `json:"complete"`
	Continuing bool       `json:"continuing"`
	Report     string     `json:"report"`
	Due        string     `json:"due"`
	Cached     int32      `json:"cached"`
}
type PortfolioCompany struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Domain     string         `json:"domain"`
	Website    string         `json:"website,omitempty" pattern:"^https://"`
	WebsiteDue string         `json:"websiteDue,omitempty"`
	Checked    string         `json:"checked"`
	Report     string         `json:"report"`
	Funds      []string       `json:"funds"`
	Boards     []CompanyBoard `json:"boards"`
}
type Portfolios struct {
	Fund      string             `json:"fund"`
	Hiring    int32              `json:"hiring"`
	Openings  int64              `json:"openings"`
	Networks  []NetworkCounts    `json:"networks"`
	Companies []PortfolioCompany `json:"companies"`
	Total     int64              `json:"total"`
}

type boardBrand struct{ source, employer string }

// Count each opening once even if two directory entries point at the
// same tenant or a fund includes both a parent and one of its brands.
// The list of hiring companies counts directory memberships separately.
func (out *Portfolios) availability(rows []db.PortfolioAvailabilityRow) (map[boardBrand]int32, []string) {
	counts := make(map[boardBrand]int32, len(rows))
	active := map[string]bool{}
	for _, r := range rows {
		counts[boardBrand{r.Source, r.Employer}] = r.Cached
		if r.Cached > 0 {
			for _, company := range r.Companies {
				active[company] = true
			}
		}
	}
	for key, n := range counts {
		if _, parent := counts[boardBrand{source: key.source}]; key.employer == "" || !parent {
			out.Openings += int64(n)
		}
	}
	hiring := slices.Collect(maps.Keys(active))
	out.Hiring = int32(len(hiring))
	return counts, hiring
}

func networkStats(ctx context.Context, q *db.Queries) (out []NetworkCounts, err error) {
	overview, err := q.PortfolioSummary(ctx)
	if err != nil {
		return nil, err
	}
	checks, err := q.DirectoryChecks(ctx)
	if err != nil {
		return nil, err
	}
	stats := map[string]db.PortfolioSummaryRow{}
	for _, row := range overview {
		stats[row.Fund] = row
	}
	for _, n := range find.PortfolioFilters {
		f := stats[n.ID]
		row := NetworkCounts{Network: n, Companies: f.Companies, Connected: f.Connected, Verified: f.Verified, Pending: f.Pending, Failing: f.Failing}
		for _, check := range checks {
			if find.InvestorFund(check.Fund) != n.ID {
				continue
			}
			if updated := instant(check.Checked); updated > row.Updated {
				row.Updated = updated
			}
			if check.Report != "" {
				row.Report = check.Report
			}
			if check.RetryAfter.Valid && check.RetryAfter.Time.After(time.Now()) {
				row.Report = "Directory checks paused." + retryNote(check.RetryAfter.Time)
			}
			row.Unchecked += check.Unchecked
		}
		out = append(out, row)
	}
	return out, nil
}

func (a *App) Portfolios(ctx context.Context, in PortfolioQuery) (Portfolios, error) {
	return a.portfolios(ctx, in, true)
}

func (a *App) portfolios(ctx context.Context, in PortfolioQuery, withStats bool) (out Portfolios, err error) {
	if _, ok := find.LookupPortfolio(in.Fund); !ok {
		return out, invalid("Choose a listed portfolio.")
	}
	err = pgx.BeginTxFunc(ctx, a.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		q := db.New(tx)
		if withStats {
			out.Networks, err = networkStats(ctx, q)
			if err != nil {
				return err
			}
		}
		availability, err := q.PortfolioAvailability(ctx, in.Fund)
		if err != nil {
			return err
		}
		out.Fund = in.Fund
		counts, hiring := out.availability(availability)
		companies, err := q.PortfolioCompanies(ctx, db.PortfolioCompaniesParams{
			Fund: in.Fund, Term: strings.TrimSpace(in.Term), State: in.State, Hiring: hiring, SkipRows: in.Offset,
		})
		if err != nil {
			return err
		}
		var ids []string
		for _, c := range companies {
			ids = append(ids, c.Company)
		}
		boards, err := q.PortfolioBoardList(ctx, ids)
		if err != nil {
			return err
		}
		byCompany := map[string][]CompanyBoard{}
		for _, b := range boards {
			board := core.Board{Provider: b.Provider, Slug: b.Slug, Name: b.Name}
			msg, due := boardNotice(b.Report, b.Due, b.RetryAfter)
			source := b.Provider + ":" + b.Slug
			cached := counts[boardBrand{source, b.Employer}]
			if b.Employer != "" {
				source = "division:" + b.Company
			}
			byCompany[b.Company] = append(byCompany[b.Company], CompanyBoard{
				CheckStatus: a.checkStatus(b.Provider+":"+b.Slug, b.Checked, b.Failures > 0, CheckStatus{
					RetryQueued: b.RetryRequested, Reading: b.Reading, RetryAfter: instant(b.RetryAfter),
					Inspected: b.Inspected, Inventory: b.Inventory,
				}),
				Source: source, Employer: b.Employer, Board: board, URL: find.BoardURL(board), Checked: instant(b.Checked),
				Verified: instant(b.Verified), Due: due, Complete: b.Complete,
				Continuing: b.NextOffset > 0 && b.Failures == 0 && !b.RetryAfter.Valid, Report: msg, Cached: cached,
			})
		}
		for _, c := range companies {
			out.Total = c.Total
			boards := byCompany[c.Company]
			if len(boards) == 0 && c.ProbeEnabled && c.Report == "" {
				c.Report = "Website check queued"
				if c.Checked.Valid {
					c.Report = "No supported board found on the website"
				}
			}
			company := PortfolioCompany{ID: c.Company, Name: c.Name, Domain: c.Domain, Funds: c.Funds, Checked: instant(c.Checked), Report: c.Report, Boards: boards}
			if len(boards) == 0 {
				company.Website, _ = find.EmployerURL(c.Domain)
				if c.ProbeEnabled && c.Checked.Valid {
					company.WebsiteDue = instant(c.WebsiteDue)
				}
			}
			out.Companies = append(out.Companies, company)
		}
		return nil
	})
	return out, err
}

// Count only after the card projection is complete. A writer must either
// commit before we lock its source (so the following statement sees the
// changes) or invalidate the result after we release the lock.
func (a *App) refreshTotals(ctx context.Context, q *db.Queries) error {
	if err := q.PrimeTotals(ctx); err != nil {
		return err
	}
	return pgx.BeginTxFunc(ctx, a.Pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		pending := db.New(tx)
		sources, err := pending.LockTotals(ctx)
		if err != nil || len(sources) == 0 {
			return err
		}
		return pending.FillTotals(ctx, sources)
	})
}
