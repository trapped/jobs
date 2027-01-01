# Jobs

Jobs is a self-hosted workspace for your job search. Find a role on an employer’s hiring board, tailor your CV to the listing and practice the interview. Keep a shortlist and track the applications you send yourself.

[Run locally](#run-locally) · [Try a workflow](#try-a-workflow) · [User guide](docs/guide.md) · [Crawler](docs/catalog.md) · [Development](CONTRIBUTING.md)

> **Keep the running app private.** Jobs has no login. Anyone with access can read and change every profile, application and uploaded document. Start on your own machine and keep the service off the public internet.

![The shortlist with a platform engineering role, its posted salary and matching skills](docs/images/shortlist.png)

*The profile and listings shown here are fictional. A new workspace starts empty.*

## Run locally

Use Go 1.27.5, Node.js 26 with npm, Make, Bash, Git, curl, tar and either `sha256sum` or `shasum`. The [setup notes](CONTRIBUTING.md#setup) cover supported systems and installing sqlc separately.

For a **temporary demo**, use a local Docker engine and OpenSSL. Run these commands from the repository root.

~~~sh
make setup
make demo
~~~

Open [Jobs on this machine](http://127.0.0.1:8000) once the server is ready. The demo builds the app, creates a password-protected PostgreSQL container on loopback and leaves optional integrations off. **Ctrl+C stops the demo and deletes its database.** If the port is busy, use `JOBS_DEMO_PORT=8010 make demo` and open port 8010.

To **keep your work**, run `make setup` once, set `DATABASE_URL` to a dedicated empty PostgreSQL database owned by the app role and run `make dev`. Jobs applies its [schema migrations](internal/store/migrations) on startup. See [configuration and backups](docs/configuration.md).

## Try a workflow

1. Under **Profiles**, add a person, a few skills and one career fact per line. Use **Add job** to enter a listing and save it to **Shortlist**.
2. In **CV & LinkedIn**, import a text-based PDF or paste text. Check the extraction, tailor an edition to the role and print the CV to PDF.
3. In **Interview training**, choose **LeetCode** and open *Track a running balance*. Step through the example, write a solution, run the tests and rate your attempt to schedule the next review.

The courses include 30 original coding lessons, 18 system design cases and 49 AI engineering cases. Mock interviews add time limits and follow-up questions.

For [eval engineering](docs/evals.md), choose **AI & LLMs → Practice evals**. Build a test suite, catch a false pass and decide whether to release an agent. The 25 cases include 15 coding labs and six interactive examples.

| [CV & LinkedIn](docs/images/career.png) | [Coding](docs/images/lesson.png) |
| --- | --- |
| [![CV editor and printable preview](docs/images/career.png)](docs/images/career.png) | [![Python exercise with a worked example and five passing tests](docs/images/lesson.png)](docs/images/lesson.png) |
| **[System design](docs/images/design.png)** | **[AI & LLMs](docs/images/training.png)** |
| [![A short link design interview with guided steps](docs/images/design.png)](docs/images/design.png) | [![Eval engineering path in the AI interview study plan](docs/images/training.png)](docs/images/training.png) |

## Add a hiring board

Open **Discover → Filters → Choose specific boards**. Paste a public board URL, select the employer and apply the options. Enter a role and run the search. Looking up the address uses the local directory. Running or refreshing the search can contact the provider and registers the board in your shared catalog.

Background crawling is **off by default**. To schedule checks, choose permitted sources and follow the [catalog guide](docs/catalog.md). There are no preselected companies, tracked terms or investor feeds.

## Data and privacy

- PostgreSQL stores profiles, files, applications and training progress. Archiving keeps the underlying data. Protect backups as carefully as the live database.
- Local PDF extraction and coding tests run in the browser. Optional AI features can send documents, job descriptions, contact details or code to your configured gateway. Server-side PDF export sends the rendered document to Browserless.
- Optional [MCP tools](MCP.md) can read and change the entire workspace. See the [security guide](SECURITY.md) before connecting an agent or sharing access.

## Development

Jobs uses Go, PostgreSQL, React and TypeScript. Run `make fast` for generated files, formatting, types, lint and short tests. The [contribution guide](CONTRIBUTING.md) explains how to run the full suite against a disposable database.

[Architecture](ARCHITECTURE.md) · [OpenAPI](api/openapi.json) · [Dependency notices](docs/configuration.md#dependency-notices) · [MIT license](LICENSE)
