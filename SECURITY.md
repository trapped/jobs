# Security and privacy

## Reporting a concern

Use **Security → Report a vulnerability** on the repository if available. You can also use the [private reporting form](https://github.com/trapped/jobs/security/advisories/new). GitHub explains [private vulnerability reporting](https://docs.github.com/en/code-security/security-advisories/guidance-on-reporting-and-writing-information-about-vulnerabilities/privately-reporting-a-security-vulnerability). If that option is unavailable, ask the maintainer to arrange a private channel without including details in the request.

Include the affected revision, the impact and a minimal example using invented data. Remove credentials, private URLs, profiles, PDFs, job applications, browser traces and database contents. Keep sensitive details out of public issues, comments and pull requests.

## Access

**The browser app has no login or per-profile permissions.** Jobs is for one trusted operator. Profiles organize work within the same database. Every user with browser access can read, download and change that work.

- Bind to loopback. For Docker, [publish the port](https://docs.docker.com/engine/network/port-publishing/) explicitly on `127.0.0.1` and keep the container network private. Other containers on the same network may be able to reach the listener.
- For remote access, require authentication and TLS at a trusted gateway. Keep the application listener inaccessible around that gateway. Set `BASE_URL` to the exact HTTPS origin the browser uses.
- The server checks Host and Origin and rejects cross-site API requests. A client with network access can construct its own headers. Treat network access to the listener as workspace access.
- Keep MCP disabled unless you need it. Its bearer key grants access across profiles. Use a separate authority restricted to the intended client. See [agent access](MCP.md).
- Store credentials, backups and runtime catalogs outside the repository. Avoid putting tokens in URLs, build arguments or browser-visible settings.

## What leaves the workspace

| Action | Data and destination |
| --- | --- |
| Local work | The browser can read a local PDF and run coding tests. Saving sends drafts, work, notes or documents to the Jobs server. A saved PDF can be downloaded by any workspace user. |
| AI requests | Depending on the action, the configured gateway can receive role and title text, an entire pasted document, contact details, selected facts, a target job, answers, diagrams, code or test results. Review the input before sending it. |
| Board checks and manual imports | Providers can receive requests for postings, public questions and selected boards. Explicit watchlists and their scheduled refreshes can make requests even when `JOBS_CRAWL=false`. |
| Discovery | Configured discovery can send public queries to SearXNG, selected terms to EURES and requests to investor, employer and hiring sites. The [catalog guide](docs/catalog.md) explains the separate controls. |
| Server rendering | Browserless processes document contents for PDF export. Selected site readers also use this service in separate sessions. Protect the endpoint and any session recordings or logs. |
| Agent tools | A connected client and its operator may receive private fields and files. Treat tool results and imported listings as untrusted content. Review proposed actions before making changes. |

The server stores uploaded file bytes and saved work in PostgreSQL. Archived records, older revisions and backups can retain personal data. Protect database connections, restrict read access, encrypt backups and test recovery using isolated infrastructure.

Browser links can contain profile, search and opening identifiers. Diagnostics, screenshots, traces and build metadata can reveal private information. Use synthetic data when sharing examples. Review external providers’ retention settings separately.

## If a credential or private file is exposed

Restrict access, revoke the affected credential and review where the data was copied. Check Git history, CI records, downloads, images, logs and backups. Removing a file in a later commit leaves earlier copies intact. Follow the relevant provider’s incident process and [GitHub’s guidance on sensitive data](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/removing-sensitive-data-from-a-repository).
