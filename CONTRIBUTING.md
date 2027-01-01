# Development

Start with the [architecture](ARCHITECTURE.md) and [security model](SECURITY.md). Use a local test workspace and invented data. Please keep real applications, provider captures, account identifiers, credentials and environment files out of changes and bug reports.

## Setup

Install Go 1.27.5, Node.js 26 with npm, Make, Bash, Git, curl, tar and a SHA-256 checksum command (`sha256sum` or `shasum`). Run `make setup` from the repository root. This installs the UI and code generation dependencies and downloads Go modules.

The [sqlc wrapper](scripts/sqlc) verifies and installs sqlc v1.32.0 under `.tools` on Apple silicon macOS and Linux x86-64 or ARM64. On other systems, install that version and export `SQLC_BIN` with its absolute path. Keep the setting in your shell for subsequent commands.

Use `make demo` with local Docker and OpenSSL for disposable data, or [configure a dedicated database](docs/configuration.md). For UI development, start `make dev` and then `npm run dev` in another terminal. The Vite server on port 5173 proxies the local API on port 8000.

## Change and test

| Command | Purpose |
| --- | --- |
| `make generate` | Regenerate sqlc queries, OpenAPI, TypeScript definitions and runtime response guards. |
| `make format` | Apply gofmt and Prettier. |
| `make fast` | Check generated files, formatting, types, lint, Go vet and short tests. |
| `make audit` | Verify Go modules, check for module drift, run govulncheck and audit both npm lockfiles. |
| `make build` | Build browser assets and dependency notices in `dist/`. |
| `make verify` | Run the checks, production build, Go race tests, fuzz tests and desktop and mobile browser tests. |
| `make smoke` | Build the image locally and test startup, catalog import and restart on an isolated Docker network. Requires Docker and OpenSSL. Set `SMOKE_IMAGE` to use a different local tag. |

For a full run, set `JOBS_TEST_DATABASE_URL` to an **empty disposable PostgreSQL database whose name ends in `_test`**. The suite creates schemas and writes fixtures. Keep your regular `DATABASE_URL` out of the test environment. Leave `JOBS_PROBE` and `JOBS_EVAL` unset. Those explicitly enabled tests can send synthetic requests to external services.

~~~sh
npx playwright install --only-shell chromium webkit
make verify
~~~

On Linux, use Playwright’s `--with-deps` flag if browser prerequisites are missing. With `pg_virtualenv` installed, `pg_virtualenv -t tests/with-postgres.sh make verify` creates a temporary cluster for the suite.

Run `DRY_RUN=1 make prune` to preview cleanup. `make clean` removes the build and coverage directories. `make prune` also removes locally installed project dependencies and the downloaded sqlc executable.

## Review checklist

- Include tests for behavior, empty inputs and relevant failure paths. Mock provider responses. New adapters must work without changing a new installation’s enrollment.
- Keep SQL changes in [queries](internal/store/queries.sql) or a new numbered [migration](internal/store/migrations). Once a migration has shipped, its digest must remain stable.
- Review generated files, staged paths, diffs and the commit identity. Screenshots should show only fictional data. Keep deployment-specific URLs, provider lists and credentials outside the checkout.
- The [CI workflow](.github/workflows/check.yml) runs checks on hosted runners with read-only repository permissions. It has no publication or deployment step. Do not mix release credentials into pull request checks.
