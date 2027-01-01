# How Jobs works

[Configuration](docs/configuration.md) · [Data flows](SECURITY.md#what-leaves-the-workspace) · [Development](CONTRIBUTING.md)

A single Go process serves the browser app, handles API requests and runs background workflows. PostgreSQL holds both the workspace and the workflow state. A fresh installation can track applications and run training without a crawler, AI service or automation client.

~~~mermaid
flowchart LR
  UI["Browser"] -->|same origin| API["Go API"]
  Agent["Optional MCP client"] -->|separate host and key| API
  API --> DB[("PostgreSQL")]
  API -->|enqueue| Worker["DBOS workers"]
  Worker <--> DB
  Catalog["Operator catalog"] -->|startup import| DB
  Worker -->|selected sources| Reader["Provider readers"]
  Reader -->|verified listings| DB
  API -.-> AI["Optional AI gateway"]
  Worker -.-> AI
  API -.-> Browser["Optional Browserless"]
  Reader -.-> Browser
~~~

## Request boundaries

The [HTTP handler](internal/app/http.go) serves static files from `dist` and expects an exact host. Browser API calls are same-origin POSTs under `/api/v1`. The host checks, CSP and origin checks complement the deployment’s [access controls](SECURITY.md#access). The application has no individual user login.

Go request and response types define [the API](internal/app/api.go). [Code generation](codegen/generate.ts) produces the [OpenAPI document](api/openapi.json), TypeScript definitions and response schemas. The [browser client](src/api.ts) checks responses before consuming them. The optional [MCP handler](internal/app/mcp.go) uses a separate authority, bearer key and tool schemas. Both interfaces call the same application services.

## From board to shortlist

1. **Register a source.** [The catalog loader](internal/find/catalog.go) separates supported URLs from enrollment. A local lookup recognizes provider handles. The operator can supply files, register a board through a search or opt in to discovery. Only explicitly configured investor feeds enter the profile queue.
2. **Check a board.** [Workers](internal/app/crawler.go) claim due providers with database leases. Explicit watchlists and background visits share cursors, cooldowns and failure handling. The [public HTTP client](internal/find/http.go) checks network destinations separately from trusted integrations. Search hits and investor listings can identify boards. Hiring providers supply the actual vacancy.
3. **Record the observation.** A completed batch can update listings, source checks and pagination in one transaction. Incomplete reads preserve earlier evidence. [Portfolio memberships](internal/app/portfolios.go) link employers to boards and narrow results. They can exist with no verified jobs.
4. **Run a search.** The [workflow](internal/app/workflow.go) records the criteria and enqueues a run in PostgreSQL. It checks any explicit watchlist, then evaluates the catalog locally. Exact keyword expressions stay local. Optional title assistance considers up to eight ambiguous titles. Cached decisions include the configured model in their key.
5. **Keep the user’s work.** A search result is a snapshot. Applications, saved materials and follow-ups belong to the selected profile. Revision checks guard concurrent edits. A changed listing or candidate can require a fresh review. The person submits the application outside Jobs.

## Career documents and training

The [CV editor](src/career) extracts text locally from PDFs. AI proposals are editable. Saved [editions](internal/app/career.go) retain the CV, LinkedIn fields and target. The browser can print the CV. An optional [rendering service](internal/app/browser.go) can produce a PDF for the workspace.

The [curriculum](internal/training) defines original lessons, labs, worked examples and rubrics. The [training UI](src/training) runs code exercises in a browser worker. The [training service](internal/app/training.go) records drafts, ratings, attempts and next review dates by profile and track. AI feedback never assigns the learner’s rating.

## Persistence and operations

[Numbered migrations](internal/store/migrations) run under an advisory lock. The [migration runner](internal/store/store.go) checks stored file digests. [SQL queries](internal/store/queries.sql) generate the typed database package with sqlc. Imported data and user changes live in the database even after an import file disappears.

Use `/healthz` for service readiness. It checks the frontend, workflow context and storage. Provider freshness is visible in **Board catalog**. A healthy server can have zero boards, no live AI connection and no recent provider observations.
