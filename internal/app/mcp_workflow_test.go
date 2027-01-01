package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/trapped/jobs/internal/core"
	"github.com/trapped/jobs/internal/db"
	"github.com/trapped/jobs/internal/find"
)

// Exercise the MCP transport against PostgreSQL and the real DBOS worker.
// All outgoing requests are fixture reads. Use distinct tenants because
// integration tests share one disposable database and run in random order.
func TestMCPWorkflows(t *testing.T) {
	a := testApp(t)
	a.Crawl = true
	a.Browser = fakeRenderer(t, "%PDF-print\n%%EOF")
	tag := "agents" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	url := "https://boards.greenhouse.io/" + tag + "/jobs/123"
	manual := "https://example.org/careers/" + tag
	a.Find.Public = &http.Client{Transport: feed(func(r *http.Request) (*http.Response, error) {
		var body string
		switch {
		case r.Method != "GET":
			t.Error("attempted external write")
			return nil, io.ErrUnexpectedEOF
		case r.URL.Host == "boards-api.greenhouse.io" && r.URL.Path == "/v1/boards/"+tag+"/jobs":
			body = fmt.Sprintf(`{"jobs":[{"id":123,"title":"Proposal Engineer","company_name":"%s","absolute_url":"%s","location":{"name":"Spain"},"content":"In Spain, the Base compensation range for this role is EUR 96,846 – EUR 121,058."},{"id":124,"title":"Proposal Engineer II","company_name":"%s","absolute_url":"%s4","location":{"name":"Spain"}}],"meta":{"total":2}}`, tag, url, tag, url)
		case r.URL.Host == "boards-api.greenhouse.io" && r.URL.Path == "/v1/boards/"+tag+"/jobs/123" && r.URL.Query().Get("questions") == "true":
			body = `{"questions":[{"label":"Email","required":true},{"label":"Experience","required":true}]}`
		case r.URL.String() == manual:
			body = `<script type="application/ld+json">{"@type":"JobPosting","title":"Custom estimator","hiringOrganization":{"name":"Private Engineering"},"description":"Review and price detailed bids for process systems."}</script>`
		default:
			t.Error("unexpected request", r.URL)
			return nil, io.ErrUnexpectedEOF
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {"text/html"}}}, nil
	})}
	c := newAgentClient(t, a)
	status := agentCall[agentStatus](t, c, "status", struct{}{})
	if status.AutomaticSubmission || !status.Features.Sync || !status.Features.Browser || status.Build != "test" {
		t.Fatal(status)
	}
	p := ProfileInput{Candidate: core.Candidate{Name: tag, Headline: "Engineer", Email: "agent@example.org", Facts: "Designed process systems"}}
	one := agentCall[Receipt](t, c, "save_profile", p)
	p.ID, p.Rev = one.ID, one.Rev
	p.Candidate.Home = "Madrid"
	one = agentCall[Receipt](t, c, "save_profile", p)
	c.call(t, "save_profile", p, "409 ")
	two := agentCall[Receipt](t, c, "save_profile", ProfileInput{Candidate: core.Candidate{Name: tag + " Other"}})
	profiles := agentCall[agentPage[ProfileSummary]](t, c, "list_profiles", PageRequest{Limit: 1})
	if profiles.Total < 2 || len(profiles.Items) != 1 || profiles.NextOffset != 1 {
		t.Fatal(profiles)
	}
	profile := agentCall[profileInfo](t, c, "get_profile", profileQuery{Profile: one.ID})
	if profile.Candidate.Home != "Madrid" || profile.Rev != one.Rev || profile.Counts.Due != 0 {
		t.Fatal(profile)
	}
	q := db.New(a.Pool)
	board := core.Board{Provider: "greenhouse", Slug: tag, Name: tag}
	// The browser suite uses this database after the integration tests.
	// Its investor counts must include only its own portfolio fixtures.
	t.Cleanup(func() {
		c := context.WithoutCancel(t.Context())
		_, e := a.Pool.Exec(c, "DELETE FROM portfolio_companies WHERE company=$1", tag+".org")
		require(t, e)
		_, e = a.Pool.Exec(c, "DELETE FROM crawl_boards WHERE source IN ($1,$2)", "greenhouse:"+tag, "smartrecruiters:"+tag+"z")
		require(t, e)
	})
	request := SearchInput{Request: uuid.NewString(), Criteria: core.Filter{Name: tag, Role: `title:"Proposal Engineer"`, Assist: true, Work: "any", Contract: "any", Currency: "EUR", Cadence: "manual", OnlyBoards: true, Boards: []core.Board{board}}}
	search := agentCall[Receipt](t, c, "run_search", request)
	if retry := agentCall[Receipt](t, c, "run_search", request); retry != search {
		t.Fatal("replayed search duplicated")
	}
	request.Criteria.Name = "Changed"
	c.call(t, "run_search", request, "409 ")
	progress := runQuery{WatchSearch: WatchSearch{Run: search.Run}}
	begin := agentCall[runInfo](t, c, "search_status", progress)
	if begin.Run != search.Run || begin.ID != search.ID || !begin.Current || (begin.Status == "queued" || begin.Status == "running") && begin.Progress == nil {
		t.Fatal(begin)
	}
	waitFor(t, a, search.Run)
	done := agentCall[runInfo](t, c, "search_status", progress)
	if done.Status != "done" || done.Found != 2 || done.Boards.Total != 1 || done.Attention != 0 || done.Finished == "" || done.Progress != nil {
		t.Fatal(done)
	}
	key := Pin{ID: search.ID, Rev: search.Rev}
	agentCall[Receipt](t, c, "pin_search", key)
	x := agentCall[searchInfo](t, c, "get_search", searchKey{search.ID})
	if !x.Pinned || x.Criteria.Assist || !x.Criteria.Exact || x.Run != search.Run || len(x.Criteria.Boards) != 1 {
		t.Fatal(x)
	}
	all := agentCall[agentPage[briefSearch]](t, c, "list_searches", PageRequest{Limit: 40})
	if !slices.ContainsFunc(all.Items, func(v briefSearch) bool { return v.ID == search.ID && v.Found == 2 }) {
		t.Fatal("saved search missing")
	}
	browse := jobsQuery{Search: search.ID, Profile: one.ID, PageRequest: PageRequest{Limit: 1}, Term: `title:"Proposal Engineer" AND location:Spain`}
	first := agentCall[agentPage[Card]](t, c, "list_jobs", browse)
	if first.Total != 2 || first.NextOffset != 1 || len(first.Items) != 1 {
		t.Fatal(first)
	}
	browse.Offset = first.NextOffset
	second := agentCall[agentPage[Card]](t, c, "list_jobs", browse)
	if len(second.Items) != 1 || second.NextOffset != 0 || first.Items[0].ID == second.Items[0].ID {
		t.Fatal(second)
	}
	c.call(t, "list_jobs", jobsQuery{Term: `title:"unterminated`}, "422 ")
	opening := first.Items[0]
	if opening.Job.URL != url {
		opening = second.Items[0]
	}
	job := agentCall[jobInfo](t, c, "get_job", jobQuery{ID: opening.ID, Profile: one.ID})
	if job.Application == nil || job.Application.Version.ApplicationRev != 0 || job.Application.Stage != "" || job.Job.URL != url || len(job.SalaryQuotes) != 1 || job.Job.Pay.High != 121058 || job.Job.Pay.Period != "unknown" {
		t.Fatal(job)
	}
	testAgentApplication(t, c, job, one, two, manual)
	testAgentBoards(t, c, a, q, board)
	testAgentPreparation(t, c, a, one, two)
	fresh := agentCall[Receipt](t, c, "refresh_search", refreshInput{Pin: key, Request: uuid.NewString()})
	if fresh.Run == search.Run || fresh.ID != search.ID || fresh.Rev != search.Rev {
		t.Fatal(fresh)
	}
	waitFor(t, a, fresh.Run)
	prev := agentCall[runInfo](t, c, "search_status", progress)
	if prev.Current || prev.Boards.Total != 0 || prev.Status != "done" {
		t.Fatal(prev)
	}
	c.call(t, "archive", Archive{Kind: "search", ID: search.ID, Rev: search.Rev + 1}, "409 ")
	for _, r := range []Archive{{Kind: "profile", ID: one.ID, Rev: one.Rev}, {Kind: "profile", ID: two.ID, Rev: two.Rev}, {Kind: "search", ID: search.ID, Rev: search.Rev}} {
		agentCall[Receipt](t, c, "archive", r)
	}
	c.call(t, "get_profile", profileQuery{Profile: one.ID}, "404 ")
	c.call(t, "get_search", searchKey{search.ID}, "404 ")
	c.call(t, "get_career", CareerRequest{Profile: one.ID}, "404 ")
	c.call(t, "get_training", TrainingRequest{Profile: one.ID}, "404 ")
	for name := range c.in {
		if !c.called[name] {
			t.Errorf("untested tool %s", name)
		}
	}
}

func testAgentBoards(t *testing.T, c *agentClient, a *App, q *db.Queries, b core.Board) {
	t.Helper()
	ctx := t.Context()
	stats := agentCall[providerInfo](t, c, "list_providers", PageRequest{Limit: 40})
	if !stats.Enabled || stats.Providers.Total < 1 {
		t.Fatal(stats)
	}
	dir := agentCall[find.Directory](t, c, "suggest_boards", find.DirectoryQuery{Term: b.Slug})
	if len(dir.Employers) != 1 {
		t.Fatal(dir)
	}
	require(t, includeMembers(ctx, q, []find.Member{{Key: b.Slug + ".org", Name: b.Slug, Domain: b.Slug + ".org", Funds: []string{"frontier"}, Boards: []core.Board{b}}}, true))
	funds := agentCall[agentPage[NetworkCounts]](t, c, "list_portfolios", portfolioFilter{Term: "frontier"})
	if !slices.ContainsFunc(funds.Items, func(n NetworkCounts) bool { return n.Network.ID == "frontier" && n.Companies > 0 }) {
		t.Fatal(funds)
	}
	companies := agentCall[companyPage](t, c, "list_companies", companyQuery{Fund: "frontier", Term: b.Slug})
	if len(companies.Companies.Items) != 1 || len(companies.Companies.Items[0].Boards) != 1 {
		t.Fatal(companies)
	}
	jobs := agentCall[agentPage[Card]](t, c, "list_jobs", jobsQuery{Source: companies.Companies.Items[0].Boards[0].Source})
	if jobs.Total != 2 {
		t.Fatal(jobs)
	}
	pending := core.Board{Provider: "smartrecruiters", Slug: b.Slug + "z"}
	in := boardAdd{[]core.Board{pending}}
	c.call(t, "register_boards", boardAdd{[]core.Board{b, b}}, "422 ")
	if agentCall[boardReceipt](t, c, "register_boards", in).Added != 1 || agentCall[boardReceipt](t, c, "register_boards", in).Added != 0 {
		t.Fatal("registration replay")
	}
	query := boardQuery{Provider: pending.Provider, Term: pending.Slug}
	boards := agentCall[agentPage[CatalogBoard]](t, c, "list_boards", query)
	if len(boards.Items) != 1 || boards.Items[0].FirstCheck == nil {
		t.Fatal(boards)
	}
	first := *boards.Items[0].FirstCheck
	agentCall[QueuedCheck](t, c, "prioritize_board", first)
	c.call(t, "prioritize_board", first, "409 ")
	_, e := a.Pool.Exec(ctx, `UPDATE crawl_boards SET checked=now(),failures=1,report='failed',retry_requested=false WHERE source=$1`, first.Source)
	require(t, e)
	query.State = "failing"
	boards = agentCall[agentPage[CatalogBoard]](t, c, "list_boards", query)
	if len(boards.Items) != 1 || boards.Items[0].Retry == nil {
		t.Fatal(boards)
	}
	retry := *boards.Items[0].Retry
	agentCall[QueuedCheck](t, c, "retry_board", retry)
	c.call(t, "retry_board", retry, "409 ")
	_, e = a.Pool.Exec(ctx, `UPDATE crawl_boards SET checked=now(),verified=now(),failures=0,report='',retry_requested=false WHERE source=$1`, first.Source)
	require(t, e)
	record, e := saveAd(ctx, q, find.Ad{Job: core.Listing{Title: "Process Engineer", Company: b.Slug, Location: "Gent", URL: "https://jobs.smartrecruiters.com/" + pending.Slug + "/123", Work: "unknown", Contract: "unknown", Pay: core.Pay{Period: "unknown"}}, Source: first.Source, Native: b.Slug, Quality: 3})
	require(t, e)
	receipt := agentCall[Receipt](t, c, "request_description", DescriptionRequest{ID: record.ID, Rev: record.Rev})
	if receipt.ID != record.ID {
		t.Fatal(receipt)
	}
	topic := PortalChange{Field: "employer", Term: b.Slug, Track: true}
	agentCall[Receipt](t, c, "track_eures", topic)
	topics := agentCall[euresInfo](t, c, "list_eures", PageRequest{Limit: 40})
	if !slices.ContainsFunc(topics.Topics.Items, func(item PortalTopic) bool { return item.Term == topic.Term }) {
		t.Fatal(topics)
	}
	topic.Track = false
	agentCall[Receipt](t, c, "track_eures", topic)
}
func testAgentApplication(t *testing.T, c *agentClient, job jobInfo, one, two Receipt, manual string) {
	t.Helper()
	pdf := []byte("%PDF-test\n" + strings.Repeat("x", 13000) + "\n%%EOF")
	upload := Upload{Profile: one.ID, Name: "test.pdf", Content: base64.StdEncoding.EncodeToString(pdf)}
	doc := agentCall[Receipt](t, c, "upload_document", upload)
	if repeat := agentCall[Receipt](t, c, "upload_document", upload); repeat.ID != doc.ID {
		t.Fatal("duplicate PDF")
	}
	file := documentQuery{DocumentRequest: DocumentRequest{Profile: two.ID, Document: doc.ID}}
	c.call(t, "read_document", file, "404 ")
	file.Profile = one.ID
	var raw []byte
	for n := 0; n < 3; n++ {
		part := agentCall[pdfPart](t, c, "read_document", file)
		b, e := base64.StdEncoding.DecodeString(part.Content)
		require(t, e)
		raw = append(raw, b...)
		if part.NextOffset == 0 {
			break
		}
		file.Offset = part.NextOffset
	}
	if !bytes.Equal(raw, pdf) {
		t.Fatal("PDF did not round trip")
	}
	file.Offset = 1
	file.Length = 7
	chunk := agentCall[pdfPart](t, c, "read_document", file)
	if chunk.NextOffset != 8 || int(chunk.Size) != len(pdf) || chunk.Content != base64.StdEncoding.EncodeToString(pdf[1:8]) {
		t.Fatal("wrong byte range")
	}
	file.Offset = chunk.Size
	c.call(t, "read_document", file, "422 ")
	output := letterPDF{Profile: one.ID, FileName: "Letter.PDF", Letter: Letter{Name: "<img>", Letter: "<script>alert(1)</script>"}}
	written := agentCall[Receipt](t, c, "save_letter_pdf", output)
	if written.ID == doc.ID || written.ID == "" {
		t.Fatal(written)
	}
	version := job.Application.Version
	patch := applicationPatch{Version: version, Stage: "saved"}
	saved := agentCall[ApplicationVersion](t, c, "update_application", patch)
	c.call(t, "update_application", patch, "409 ")
	get := applicationQuery{ID: job.ID, Profile: one.ID}
	x := agentCall[applicationInfo](t, c, "get_application", get)
	if x.Stage != "saved" || x.Version != saved {
		t.Fatal(x)
	}
	other := agentCall[applicationInfo](t, c, "get_application", applicationQuery{ID: job.ID, Profile: two.ID})
	if other.Version.ApplicationRev != 0 || other.Notes != "" {
		t.Fatal("cross-profile leak")
	}
	c.call(t, "update_application", applicationPatch{Version: other.Version, Stage: "preparing", Document: &doc.ID}, "422 ")
	propose := proposalInput{Prepare: Prepare{Profile: one.ID, ProfileRev: one.Rev, ID: job.ID, Rev: job.Rev, Action: "questions"}}
	questions := agentCall[proposal](t, c, "prepare_application", propose)
	if questions.Answers.Total != 2 || questions.Answers.Items[0].Value != "agent@example.org" {
		t.Fatal(questions)
	}
	propose.Action = "letter"
	propose.Facts = "Not a saved fact"
	c.call(t, "prepare_application", propose, "422 ")
	propose.Facts = "Designed process systems"
	c.call(t, "prepare_application", propose, "503 ")
	notes, letter := "Do not forget deadline", "I worked on process systems."
	draft := applicationPatch{Version: saved, Stage: "preparing", Notes: &notes, Document: &doc.ID, Letter: &letter, Answers: &questions.Answers.Items}
	ver := agentCall[ApplicationVersion](t, c, "update_application", draft)
	c.call(t, "record_review", reviewInput{Version: ver, Reviewed: true}, "422 ")
	questions.Answers.Items[1].Value = "Process systems"
	ver = agentCall[ApplicationVersion](t, c, "update_application", applicationPatch{Version: ver, Answers: &questions.Answers.Items})
	ver = agentCall[ApplicationVersion](t, c, "record_review", reviewInput{Version: ver, Reviewed: true})
	get.Section = "materials"
	get.Limit = 1
	x = agentCall[applicationInfo](t, c, "get_application", get)
	if !x.Reviewed || x.Letter != letter || x.Answers == nil || x.Answers.NextOffset != 1 || x.Document != doc.ID {
		t.Fatal(x)
	}
	c.call(t, "update_application", json.RawMessage(fmt.Sprintf(`{"version":{"id":%q,"rev":%d,"profile":%q,"profileRev":%d,"applicationRev":%d},"notes":null}`, job.ID, job.Rev, one.ID, one.Rev, ver.ApplicationRev)), "422 ")
	ver = agentCall[ApplicationVersion](t, c, "record_review", reviewInput{Version: ver, Reviewed: false})
	date, next := "2000-01-01", "Send a follow up"
	ver = agentCall[ApplicationVersion](t, c, "update_application", applicationPatch{Version: ver, Stage: "interview", FollowUp: &date, NextAction: &next})
	get.Section = "summary"
	x = agentCall[applicationInfo](t, c, "get_application", get)
	if x.Notes != notes || x.Reviewed || x.AnswerCount != 2 || x.HasLetter == false || x.Document != doc.ID || x.NextAction != next || x.Version != ver {
		t.Fatal(x)
	}
	get.Section = "history"
	x = agentCall[applicationInfo](t, c, "get_application", get)
	if x.History == nil || x.History.Total != 6 || x.History.Items[0].Name != "interview" {
		t.Fatal(x)
	}
	due := agentCall[agentPage[Card]](t, c, "list_jobs", jobsQuery{Profile: one.ID, View: "pipeline", DueOnly: true})
	if due.Total != 1 || due.Items[0].ID != job.ID || due.Items[0].NextAction != next {
		t.Fatal(due)
	}
	clear := ""
	agentCall[ApplicationVersion](t, c, "update_application", applicationPatch{Version: ver, Stage: "dismissed", FollowUp: &clear})
	x = agentCall[applicationInfo](t, c, "get_application", get)
	if x.FollowUp != "" {
		t.Fatal("failed to clear date")
	}
	p := agentCall[Preview](t, c, "preview_listing", Link{URL: manual})
	if !p.Structured || p.Job.URL != manual || p.Job.Title != "Custom estimator" {
		t.Fatal(p)
	}
	p.Job.Description = strings.Repeat("ä", 6100)
	m := agentCall[Receipt](t, c, "import_listing", ImportInput{Job: p.Job})
	part := agentCall[jobInfo](t, c, "get_job", jobQuery{ID: m.ID})
	end := agentCall[jobInfo](t, c, "get_job", jobQuery{ID: m.ID, Offset: part.NextOffset})
	if part.NextOffset == 0 || end.NextOffset != 0 || part.Job.Description+end.Job.Description != p.Job.Description || part.Application != nil {
		t.Fatal("description page or profile leak")
	}
	if manualJobs := agentCall[agentPage[Card]](t, c, "list_jobs", jobsQuery{Source: "manual", Term: `title:"Custom estimator"`}); manualJobs.Total == 0 {
		t.Fatal("manual job missing")
	}
	if matches := agentCall[agentPage[Card]](t, c, "list_jobs", jobsQuery{Term: `title:"Custom estimator"`}); matches.Total != 0 {
		t.Fatal("manual job listed in provider results")
	}
}
