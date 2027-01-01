# Choosing what Jobs checks

[User guide](guide.md) · [Provider identifiers](providers.md) · [Server configuration](configuration.md)

Jobs starts with an empty registry. It knows how to recognize supported hiring sites, but background checks, web discovery and directory imports start off. Review the provider’s terms and your permission to retrieve, store and reuse its data before adding a source.

## Start with one employer

1. Open **Discover → Filters → Choose specific boards**. Paste a public careers board or posting URL. Lookup checks known formats and names in your workspace.
2. Select the employer, apply the options and enter a role. Running the search registers the selected boards and can read them directly, even with background crawling off. Up to 64 boards can be selected.
3. Save the search for repeat visits. A daily or weekly saved search can contact providers and request any AI comparison you selected. Use manual refresh when you want to decide when each check happens.

Clearing the selection changes the search scope. Registered boards and cached postings remain in the database. You can also add a listing by hand without creating a watchlist.

## Schedule checks

Set `JOBS_CRAWL=true` on the server to check registered boards in the background. The scheduler respects provider cooldowns and resumes partial reads. A checked board may have no current vacancies. **Board catalog** shows which boards are pending, verified or failing.

On a new installation you can supply a private starting list outside the checkout. Use a directory that only the server operator can edit. The following example writes a **fictional** board and validates the file locally. Replace it with a permitted provider handle before enabling checks.

~~~sh
umask 077
export JOBS_CATALOG_DIR="$(mktemp -d)"
printf 'greenhouse\tstudio-sample\tExample Studio\n' > "$JOBS_CATALOG_DIR/directory.tsv"
go run ./cmd/jobs catalog-check
~~~

Expect `boards=1` and zero companies. Boards are hiring endpoints. Companies here count separate portfolio records. This command checks file structure and identifiers without opening a database or contacting providers. It cannot confirm that a provider will serve the board.

For persistent use, store the directory in a permanent protected location. Set `JOBS_CATALOG_DIR` and `DATABASE_URL` in the server environment, then run `JOBS_CRAWL=true make dev`. The server validates the directory on startup and imports it transactionally when crawling is enabled. Restart to pick up file changes.

## Import without running the scheduler

To provision a database before starting Jobs, set `DATABASE_URL` and `JOBS_CATALOG_DIR` and run `go run ./cmd/jobs catalog-import`. This explicit command applies schema migrations and imports the configured catalog without starting a web server, workers or provider requests. It works with background checks off. Use `catalog-check` for a read-only preview.

Use a full, verified snapshot and back up the database before replacing a directory. Imported employer links managed by the directory can be removed when absent from a replacement containing new links. Domain corrections can merge records. Individual board registrations and saved searches survive. Keep the directory mounted for runtime discovery, naming, feed selection and scheduling.

## Files

Each file is optional. A configured directory needs at least one recognized nonempty file. Use regular UTF-8 files of at most 8 MiB each. Use literal tabs between columns, no header or comments, one row per line. The parser accepts LF and CRLF. Unknown filenames are ignored. Invalid rows stop startup, and errors omit the offending values.

| File | Format and effect |
| --- | --- |
| `directory.tsv` | Provider, handle, optional display name. Example fields are `greenhouse`, `studio-sample` and `Example Studio`. See the [provider guide](providers.md). |
| `priority.tsv` | Same format. Enrolls the board and gives it an earlier first check when due. A board in both files keeps the directory label. |
| `topics.tsv` | Field (`title` or `employer`) and search text. Up to 64 distinct terms of up to eight words and 70 characters each. Enrolls the EURES central portal. |
| `discovery.txt` | Up to 256 additional public search phrases, one per line. With `SEARXNG_URL` set, discovery rotates through platform-only queries and these phrases. Keep names and contact information out of searches. |
| `portfolios.tsv` | Six columns described below. An employer membership is a filter. Only a provider can confirm an opening. |
| `employer_aliases.tsv` | Old domain and current domain, without schemes or paths. Each old domain must be unique. Chains and cycles are rejected. Only use when both domains refer to the same employer. |
| `cider.txt` | Optional historical posting hints for the Cider reader. One 19-digit posting ID per line, up to 4,096. Imports preserve these hints in PostgreSQL for later fallback checks. This file alone does not enroll a board. |
| `settings.json` | A JSON object configuring additional sources and scheduling preferences. Unknown fields and duplicate JSON keys are rejected. |

The initial EURES terms are applied only on the first catalog import if no user terms exist. After that, manage terms under **Discover → EURES → EURES coverage → Tracked on the central portal**. Removing a term there survives later catalog updates. The generic recent-offers cursor has no search text. A portal check can still read recent offers when the portal is registered.

## Portfolios

For a fictitious employer that uses a single board, the six fields can be written with this command inside the example directory.

~~~sh
printf 'studio.example.org\tExample Studio\ttech\t\tgreenhouse:studio-sample\t-\n' > "$JOBS_CATALOG_DIR/portfolios.tsv"
go run ./cmd/jobs catalog-check
~~~

1. Use a unique employer domain. The importer also understands historical opaque keys. Prefer plain domains for new entries.
2. Enter a display name of up to 120 characters.
3. Supply comma-separated group IDs from [the network definitions](../internal/find/portfolios.go). The `tech`, `swiss` and `frontier` groups accept your own membership lists.
4. Leave the historical directory slug empty.
5. Supply zero or more comma-separated `provider:handle` references. A leading `?` registers a board without assigning it to the employer.
6. Set `-` to skip employer website discovery. With permission, `+` requests a website check and `*` indicates a previous visit. Discovery can add hiring boards to the registry.

The importer can retain historical YC associations. New direct YC searches, scheduled reads and investor feed activation are disabled. The public HTTP client blocks requests to Y Combinator domains. Review the [provider terms](https://www.ycombinator.com/legal/#tou) before using any associated data.

## Settings

This example keeps additional sources off and gives newly imported technology companies an earlier board check.

~~~json
{
  "includeAdapters": false,
  "investorFeeds": [],
  "platsbanken": false,
  "firstCheckFunds": ["tech"]
}
~~~

- `includeAdapters` enrolls the fixed employer adapters listed in [the directory code](../internal/find/directory.go), including future additions. Leave it off to control individual boards.
- `investorFeeds` accepts an explicit list of supported [feed IDs](../internal/find/investors.go). There is no wildcard. A feed can lead to company profile, website and hiring board requests. `platsbanken` enables discovery from the Swedish public employment service.
- `firstCheckFunds` and `refreshFunds` prioritize eligible boards for specified membership groups. `firstVisitFunds` and `nextVisitFunds` influence which employer websites are visited first. These fields use group IDs, which can differ from feed IDs.
- The flags default to `false` and the lists default to empty. A blank object `{}` is valid.

## Changes and removal

Treat an import as an update to a persistent registry. Deleting a file or removing a line does not purge registered boards, past listings or search schedules. Disabling an investor feed stops new directory reads for that feed. Previously registered boards and companies may still be checked.

To suspend activity, disable background checks, remove scheduled search refreshes and avoid manual provider requests. For a strict offline environment, block outbound traffic at the network boundary as well. If you need a completely empty catalog, use a separate database. Back up the current one before changes.
