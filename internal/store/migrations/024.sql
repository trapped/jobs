-- This is a directory of public employers. It cannot create an opening,
-- activate a watchlist, issue an application or change a candidate.
ALTER TABLE crawl_control ADD COLUMN directory_version text NOT NULL DEFAULT '';
CREATE TABLE portfolio_companies(
 company text PRIMARY KEY, name text NOT NULL, domain text NOT NULL,
 funds text[] NOT NULL CHECK(cardinality(funds)>0),
 yc text NOT NULL DEFAULT '',
 probe boolean NOT NULL DEFAULT false, checked timestamptz, due timestamptz NOT NULL DEFAULT now(),
 report text NOT NULL DEFAULT '',
 CHECK (domain='' OR domain=company), CHECK (NOT probe OR domain<>'')
);
CREATE INDEX portfolio_due ON portfolio_companies(due,company) WHERE probe;
CREATE INDEX portfolio_yc ON portfolio_companies(yc) WHERE yc<>'';
CREATE INDEX portfolio_groups ON portfolio_companies USING gin(funds);
CREATE TABLE portfolio_boards(
 company text NOT NULL REFERENCES portfolio_companies(company) ON DELETE CASCADE,
 source text NOT NULL REFERENCES crawl_boards(source),
 via text NOT NULL CHECK(via IN ('directory','website','yc','investor')),
 PRIMARY KEY(company,source)
);
CREATE INDEX portfolio_by_source ON portfolio_boards(source,company);

-- A company can be an investment of several firms and have several boards.
-- Keep unconnected companies visible so missing coverage is measurable.
CREATE VIEW portfolio_status AS
 SELECT m.company, m.name, m.domain, m.funds, m.checked, m.report,
 count(b.source)::int AS boards,
 count(b.verified)::int AS verified,
 count(b.source) FILTER(WHERE b.checked IS NULL)::int AS pending,
 count(b.source) FILTER(WHERE b.failures>0)::int AS failing
 FROM portfolio_companies m
 LEFT JOIN portfolio_boards p ON p.company=m.company
 LEFT JOIN crawl_boards b ON b.source=p.source AND b.alias_of IS NULL AND NOT b.nonproduction
 GROUP BY m.company;

-- Refreshing a directory and verifying a company's board have distinct
-- schedules and failure domains. No refresh can withdraw a posting.
CREATE TABLE portfolio_feeds(
 fund text PRIMARY KEY, due timestamptz NOT NULL DEFAULT now(),
 retry_after timestamptz, checked timestamptz, report text NOT NULL DEFAULT ''
);
CREATE TABLE portfolio_profiles(
 fund text NOT NULL REFERENCES portfolio_feeds(fund), slug text NOT NULL,
 sample text NOT NULL DEFAULT '', due timestamptz NOT NULL DEFAULT now(), checked timestamptz,
 PRIMARY KEY(fund,slug)
);
CREATE INDEX profile_due ON portfolio_profiles(due,fund);
