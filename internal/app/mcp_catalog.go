package app

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
)

func (s *agents) catalogTools() {
	tool(s, "list_providers", "Inspect automatic discovery, last sync reports and board counts by provider. Providers include supported ATS, employer and EURES feeds.", read, s.providers)
	tool(s, "list_boards", "Browse registered feeds by company, provider or state, including health, counts and retry advice. Use board.provider:board.slug as a source in list_jobs. State defaults to all.", read, s.listBoards)
	tool(s, "suggest_boards", "Resolve a company name or public posting URL into supported board handles. This only checks the local directory and registered feeds.", read, s.Suggest)
	tool(s, "register_boards", "Add supported provider handles to the shared automatic crawl queue. Prefer handles returned by suggest_boards. Only verified provider postings can enter search results.", write|external|repeatable|replace, s.register)
	tool(s, "prioritize_board", "Move a pending feed ahead for its first scheduled check. Pass the exact firstCheck object from the board. Rate limits remain in force.", write|external, s.PrioritizeBoard)
	tool(s, "retry_board", "Request another scheduled check after a failure. Pass the exact retry object returned by the latest board status. A pause or intervening check requires a fresh read.", write|external, s.RetryBoard)
	tool(s, "list_portfolios", "Find funds and employer groups by name or ID. Inspect coverage, failed and pending feeds, and directory updates. Use portfolio:<id> in list_jobs.", read, s.listPortfolios)
	tool(s, "list_companies", "Browse a configured portfolio by fund ID, status or company name. Use each board's source in list_jobs, including shared board divisions.", read, s.listCompanies)
	tool(s, "list_eures", "Read the central EURES terms tracked for all profiles and the status of registered EURES feeds. Use source eures in list_jobs.", read, s.listEURES)
	tool(s, "track_eures", "Start or stop tracking a shared title or employer on EURES. Public search terms go to EURES. Never include contact data or private notes.", write|external|replace|repeatable, s.TrackPortal)
	tool(s, "request_description", "Prioritize a missing description for the current posting revision when get_job returns descriptionCheck. Recheck get_job later.", write|external, s.RequestDescription)
}

type providerInfo struct {
	Enabled            bool                     `json:"enabled"`
	Providers          agentPage[ProviderStats] `json:"providers"`
	LastDiscovery      string                   `json:"lastDiscovery"`
	LastHits           int32                    `json:"lastHits"`
	LastAdded          int32                    `json:"lastAdded"`
	LastReport         string                   `json:"lastReport"`
	PlatsbankenChecked string                   `json:"platsbankenChecked"`
	PlatsbankenFailed  bool                     `json:"platsbankenFailed"`
}

func (s *agents) providers(ctx context.Context, in PageRequest) (providerInfo, error) {
	out, e := s.providerStats(ctx, db.New(s.Pool))
	return providerInfo{out.Enabled, pageList(out.Providers, in), out.LastDiscovery, out.LastHits, out.LastAdded, out.LastReport, out.PlatsbankenChecked, out.PlatsbankenFailed}, e
}

type boardQuery struct {
	PageRequest
	Provider string `json:"provider,omitempty" maxLength:"36"`
	State    string `json:"state,omitempty" enum:"all,active,discovered,platsbanken,pending,failing"`
	Term     string `json:"term,omitempty" maxLength:"180"`
}

func (s *agents) listBoards(ctx context.Context, in boardQuery) (agentPage[CatalogBoard], error) {
	if in.State == "" {
		in.State = "all"
	}
	boards, total, e := s.browseBoards(ctx, db.New(s.Pool), CatalogQuery{Provider: in.Provider, State: in.State, Term: in.Term, Offset: in.Offset})
	return pageRows(boards, total, in.PageRequest), e
}

type boardAdd struct {
	Boards []core.Board `json:"boards" minItems:"1" maxItems:"64"`
}
type boardReceipt struct {
	Boards []core.Board `json:"boards"`
	Added  int64        `json:"added"`
}

func (s *agents) register(ctx context.Context, in boardAdd) (out boardReceipt, err error) {
	if !s.Crawl {
		return out, &Problem{409, "Automatic board checks are off."}
	}
	if e := validateBoards(in.Boards); e != nil {
		return out, e
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var e error
		out.Boards, out.Added, e = registerBoards(ctx, db.New(tx), in.Boards, "selected")
		return e
	})
	return out, err
}

type portfolioFilter struct {
	PageRequest
	Term string `json:"term,omitempty" maxLength:"180"`
}

func (s *agents) listPortfolios(ctx context.Context, in portfolioFilter) (out agentPage[NetworkCounts], err error) {
	err = s.snapshot(ctx, func(q *db.Queries) error {
		stats, e := networkStats(ctx, q)
		if e != nil {
			return e
		}
		term := core.Fold(strings.TrimSpace(in.Term))
		var results []NetworkCounts
		for _, r := range stats {
			if strings.Contains(core.Fold(r.Network.Name+" "+r.Network.ID), term) {
				results = append(results, r)
			}
		}
		out = pageList(results, in.PageRequest)
		return nil
	})
	return out, err
}

type companyQuery struct {
	PageRequest
	Fund  string `json:"fund" minLength:"1" maxLength:"50"`
	State string `json:"state,omitempty" enum:"all,hiring,verified,pending,unconnected,failing"`
	Term  string `json:"term,omitempty" maxLength:"180"`
}
type companyPage struct {
	Hiring    int32                       `json:"hiring"`
	Openings  int64                       `json:"openings"`
	Companies agentPage[PortfolioCompany] `json:"companies"`
}

func (s *agents) listCompanies(ctx context.Context, in companyQuery) (companyPage, error) {
	if in.State == "" {
		in.State = "all"
	}
	out, e := s.portfolios(ctx, PortfolioQuery{Fund: in.Fund, State: in.State, Term: in.Term, Offset: in.Offset}, false)
	return companyPage{out.Hiring, out.Openings, pageRows(out.Companies, out.Total, in.PageRequest)}, e
}

type euresInfo struct {
	Topics agentPage[PortalTopic] `json:"topics"`
	Boards []CatalogBoard         `json:"boards"`
}

func (s *agents) listEURES(ctx context.Context, in PageRequest) (out euresInfo, err error) {
	err = s.snapshot(ctx, func(q *db.Queries) error {
		topics, e := portalTopics(ctx, q)
		if e != nil {
			return e
		}
		out.Topics = pageList(topics, in)
		out.Boards, _, e = s.browseBoards(ctx, q, CatalogQuery{Provider: "eures", State: "all"})
		return e
	})
	return out, err
}
