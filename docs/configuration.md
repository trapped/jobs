# Running Jobs

[Quick start](../README.md#run-locally) · [Catalog files](catalog.md) · [Security](../SECURITY.md)

## Choose a database

Use `make demo` for a temporary workspace. It starts a disposable PostgreSQL 19 container on loopback with a random password. It ignores integration settings and `DATABASE_URL`. Closing the app normally removes the database. Use fictional data in the demo.

For a persistent installation, create a **dedicated empty PostgreSQL database**. Give the app role ownership of that database. The application and its workflow engine share it. Jobs has been tested with PostgreSQL 17 and 19. Store your connection string in a secret manager or set it in the server process environment. The app does not load an environment file.

~~~sh
make setup
# Set DATABASE_URL in this shell before starting the server.
make dev
~~~

By default the web interface is at [127.0.0.1:8000](http://127.0.0.1:8000). The server checks its configured host and the browser origin. A different hostname, scheme or port requires a matching `BASE_URL`. Before making a remote connection, read the [access requirements](../SECURITY.md#access).

## Environment variables

| Name | Default and use |
| --- | --- |
| `DATABASE_URL` | Required PostgreSQL connection string for the persistent server. |
| `BIND`, `PORT` | The local executable listens on `127.0.0.1` and port `8000`. The container listens on all its interfaces. |
| `BASE_URL` | `http://127.0.0.1:8000`. Use an exact HTTPS origin for remote access. No path or trailing slash. |
| `DIST_DIR` | `dist`. Serve the assets produced by the same build as the executable. |
| `GIT_SHA` | Optional build label shown in the status response. Defaults to `local`. Keep private details out of it. |
| `JOBS_CRAWL` | `false`. Only `true` enables background board checks and imports. Saved search refreshes have their own schedule. |
| `JOBS_CATALOG_DIR` | Unset. Optional path to [catalog files](catalog.md) outside the checkout. The process reads and validates them at startup. |
| `SEARXNG_URL` | Unset. A trusted search endpoint such as `https://search.example.org/search` with JSON responses enabled. When crawling is on, discovery sends platform names and any configured discovery terms. |
| `BIFROST_URL`, `BIFROST_API_KEY`, `JOBS_AI_MODEL` | Unset. For AI features, supply all three. Use an HTTPS endpoint ending in `/v1`, a key restricted to the intended service and the model identifier as understood by that endpoint. |
| `BIFROST_CA` | Optional path to a PEM file for a private certificate authority. |
| `DECISIONS` | `off`. Use `on` with a compatible Bifrost virtual key to try Decisions for title matching. A failed or inconclusive decision can fall back to Responses. |
| `JOBS_BROWSERLESS_URL`, `JOBS_BROWSERLESS_TOKEN` | Unset. Set both for server-side PDF export and certain board readers. Use a private WebSocket endpoint with no query string. Prefer `wss://`. |
| `JOBS_MCP_HOST`, `JOBS_MCP_API_KEY` | Unset. Set both to enable [MCP access](../MCP.md#connect) on a separate host. |

The AI client uses structured Responses requests for drafting, extraction, reviews and coaching. Verify model support and retention settings with your provider. Browser PDF extraction, printing and local training tests work with these variables unset.

## Container

Build an image from this checkout with `docker build -t jobs:local .`. Give Jobs a private network where it can reach its database. Bind the host port to loopback, and keep other containers on that network trusted. This example assumes a Docker network named `jobs-private` already exists and the process environment supplies `DATABASE_URL` using a database hostname reachable on that network.

~~~sh
docker run --rm --name jobs --network jobs-private \
  --publish 127.0.0.1:8000:8000 \
  --read-only --cap-drop=ALL --security-opt=no-new-privileges:true \
  --env DATABASE_URL jobs:local
~~~

Mount optional catalogs read-only, with files readable by UID 1000. Keep credentials and databases out of the build context. The health check runs `/app/jobs health` against the loopback HTTP listener with the configured host.

## Backups and upgrades

Back up the full database, including the workflow schema. Keep a separate copy of your catalog and deployment configuration. Test restores in an isolated environment with outbound access disabled. A restored database can contain scheduled searches and pending work.

The migration runner verifies the digest of each previously applied SQL file. The earlier 021 variant with optional starter topics is recognized by its exact checksum. Its existing topics and migration record stay intact. Stop on any other mismatch. Use a compatible build or restore a known matching backup and investigate the difference. Never edit migration records to force an upgrade.

## Dependency notices

`make build` writes `dist/ui-notices.txt` and `dist/server-notices.txt`. Open `/ui-notices.txt` and `/server-notices.txt` on the running app to read them. The generators collect license files and accompanying notices from the installed packages, linked Go modules and Go toolchain. Check them against the exact artifact and any extra bundled material before redistributing a build. These notices do not set licensing terms for Jobs itself.
