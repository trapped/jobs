import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { ArrowRight, ChevronLeft, ChevronRight } from 'lucide-react'
import { BoardNotice, localDate } from './BoardTiming'
import { api } from './api'
import { boardLabel, label, reason, timeAgo, type Refresh, type Schema } from './model'
import { Choice, ErrorNote, Field, Modal, SourceLink, Spinner } from './ui'

type Query = Schema['PortfolioQuery']
const coverage: Record<Query['state'], string> = {
  all: 'All companies',
  hiring: 'Hiring now',
  verified: 'Verified board',
  pending: 'Awaiting a check',
  unconnected: 'No linked board',
  failing: 'Last check failed',
}
const size = 40

function status(row: Schema['CompanyBoard']) {
  if (row.cached > 0) return row.cached.toLocaleString() + (row.cached === 1 ? ' job' : ' jobs')
  if (!row.checked) return 'Awaiting check'
  if (row.complete) return 'No current jobs'
  if (row.continuing) return 'Syncing'
  return 'No verified jobs'
}

function WebsiteStatus({ company, directory }: { company: Schema['PortfolioCompany']; directory: string }) {
  const report = company.report || 'No linked board yet'
  const due = company.websiteDue
  if (!company.website && !directory && !due && !company.checked) return <small>{report}</small>
  return (
    <details className="websiteStatus">
      <summary>{report}</summary>
      {company.checked && <small>Last website check · {localDate(company.checked)}</small>}
      {due && (
        <small>
          {Date.parse(due) > Date.now()
            ? 'Next check due · ' + localDate(due)
            : 'Waiting for the next website check.'}
        </small>
      )}
      <small>
        When enabled, the crawler adds supported boards automatically. Listings appear once the provider
        confirms them.
      </small>
      {company.website ? (
        <SourceLink url={company.website}>Visit {company.domain}</SourceLink>
      ) : (
        directory && <SourceLink url={directory}>View investor directory</SourceLink>
      )}
    </details>
  )
}

function Memberships({
  company,
  names,
  focus,
}: {
  company: Schema['PortfolioCompany']
  names: Record<string, string>
  focus: (fund: string) => void
}) {
  const members = company.funds.filter((fund) => names[fund])
  const links = (
    <div className="companyFunds">
      {members.map((fund) => (
        <button
          key={fund}
          className="text"
          type="button"
          aria-label={'Show ' + company.name + ' in ' + names[fund]}
          onClick={() => focus(fund)}
        >
          {names[fund]}
        </button>
      ))}
    </div>
  )
  if (members.length <= 4) return links
  return (
    <details className="allFunds">
      <summary className="text">{members.length} portfolios</summary>
      {links}
    </details>
  )
}

export function PortfolioBrowser({
  sync,
  close,
  refresh,
  source,
  filtered,
  useForSearch,
}: {
  close: () => void
  refresh: Refresh
  source: string
  sync: boolean
  filtered: boolean
  useForSearch: (portfolio: string) => void
}) {
  const [query, select] = useState<Query>({
    fund: source.startsWith('portfolio:') ? source.slice('portfolio:'.length) : 'all',
    state: 'all',
    term: '',
    offset: 0,
  })
  const [data, show] = useState<Schema['Portfolios']>()
  const [error, fail] = useState('')
  const [loading, setLoading] = useState(true)
  const body = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const abort = new AbortController()
    const timer = setTimeout(
      () => {
        void api
          .portfolios(query, abort.signal)
          .then((result) => {
            if (abort.signal.aborted) return
            show(result)
            setLoading(false)
          })
          .catch((e: unknown) => {
            if (!abort.signal.aborted) {
              fail(reason(e))
              setLoading(false)
            }
          })
      },
      query.term ? 180 : 0,
    )
    return () => {
      clearTimeout(timer)
      abort.abort()
    }
  }, [query])
  const filters = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const panel = body.current,
      fields = filters.current
    if (loading || !panel || !fields) return
    if (query.term || query.offset || query.state !== 'all') {
      // Scroll after React has replaced the spinner with the new page.
      // Let the browser clamp short pages to the last visible company.
      panel.scrollTop += fields.getBoundingClientRect().top - panel.getBoundingClientRect().top - 16
    } else panel.scrollTop = 0
  }, [loading, query])
  function change(patch: Partial<Query>) {
    fail('')
    setLoading(true)
    select({ ...query, offset: 0, ...patch })
  }
  function choose(fund: string) {
    change({ fund, state: 'all', term: '' })
  }
  function browse(board: string, term = '') {
    close()
    refresh({ view: 'discover', source: board, search: '', term })
  }
  const selected = data?.networks.find((row) => row.network.id === query.fund)
  const current = data?.fund === query.fund ? data : undefined
  const names: Record<string, string> = {}
  for (const row of data?.networks ?? []) names[row.network.id] = row.network.name
  const available = (data?.networks ?? []).filter(
    ({ network, companies }) => network.id === 'all' || companies > 0,
  )
  const shortcuts = available
    .toSorted((a, b) => b.companies - a.companies)
    .slice(0, 6)
    .map((row) => row.network)
  if (current && !loading && !error && !available.some((row) => row.companies > 0)) {
    return (
      <Modal title="Portfolios" close={close}>
        <div className="body stack">
          <h3>No portfolio companies yet</h3>
          <p>
            Portfolios group employers so you can search their openings together. Load a catalog or enable an
            investor feed to add companies.
          </p>
          <p className="muted">You can still add a job or follow an individual hiring board from Discover.</p>
        </div>
      </Modal>
    )
  }
  const scope = 'portfolio:' + query.fund
  return (
    <Modal title="Portfolios" wide close={close}>
      <div className="body stack" ref={body}>
        <div role="group" aria-label="Largest portfolios" className="portfolioTabs">
          {shortcuts.map((row) => (
            <button
              type="button"
              className={'pill ' + (query.fund === row.id ? 'selected' : '')}
              key={row.id}
              aria-pressed={query.fund === row.id}
              onClick={() => choose(row.id)}
            >
              {row.name}
            </button>
          ))}
        </div>
        <Choice
          label="Portfolio"
          value={query.fund}
          options={(data?.networks ?? [])
            .filter(
              (row) =>
                row.companies > 0 ||
                row.network.id === query.fund ||
                row.network.id === 'all' ||
                row.updated ||
                row.report ||
                row.unchecked > 0,
            )
            .map((row) => row.network.id)}
          labels={names}
          onChange={choose}
        />
        {selected && (
          <>
            <div className="catalogTotals" role="group" aria-label="Portfolio totals">
              <div>
                <strong>{selected.companies.toLocaleString()}</strong>Companies
              </div>
              <div>
                <strong>{current?.hiring.toLocaleString() ?? '—'}</strong>Hiring now
              </div>
              <div>
                <strong>{current?.openings.toLocaleString() ?? '—'}</strong>Open jobs
              </div>
            </div>
            <p className="muted portfolioNote">
              {selected.connected.toLocaleString()} {selected.connected === 1 ? 'company' : 'companies'} with
              a board · {selected.verified.toLocaleString()} verified.{' '}
              {query.fund === 'all' ? (
                'Each posting counts once, even when an employer belongs to several portfolios.'
              ) : query.fund === 'tech' ? (
                'Technology employers in this catalog.'
              ) : query.fund === 'frontier' ? (
                'Model research labs in this catalog. Jobs on shared boards must name the employer, program or team.'
              ) : query.fund === 'swiss' ? (
                'Totals include all locations. Browse Swiss jobs to filter by country and city.'
              ) : (
                <>
                  View the <SourceLink url={selected.network.directory}>company directory</SourceLink>
                  {selected.updated && <> · checked {timeAgo(selected.updated)}</>}.
                </>
              )}
              {selected.unchecked > 0 && (
                <>
                  {' '}
                  {selected.unchecked.toLocaleString()} company{' '}
                  {selected.unchecked === 1 ? 'profile awaits' : 'profiles await'} review.
                </>
              )}
              {selected.report && <> {selected.report}</>}
            </p>
            <div className="portfolioActions">
              <button
                className="button primary"
                type="button"
                disabled={loading || !!error}
                onClick={() => browse(scope, query.fund === 'swiss' ? 'place:Switzerland' : '')}
              >
                {query.fund === 'swiss' ? 'Browse Swiss jobs' : 'Browse portfolio jobs'} <ArrowRight />
              </button>
              {query.fund === 'swiss' && (
                <button
                  type="button"
                  className="button"
                  disabled={loading || !!error}
                  onClick={() => browse(scope)}
                >
                  All locations
                </button>
              )}
              <button
                type="button"
                className="button"
                disabled={loading || !!error}
                onClick={() => {
                  useForSearch(query.fund)
                  close()
                }}
              >
                Use in search
              </button>
              {filtered && (
                <button
                  className="text"
                  type="button"
                  disabled={loading || !!error}
                  onClick={() => {
                    close()
                    refresh({ source: scope, newOnly: false, bucket: 'all' })
                  }}
                >
                  Filter this search
                </button>
              )}
            </div>
          </>
        )}
        <div className="two" ref={filters}>
          <Field
            label="Find a company"
            max={180}
            value={query.term}
            onChange={(term) => change({ term })}
            placeholder="Name or website"
          />
          <Choice
            label="Company coverage"
            options={['all', 'hiring', 'verified', 'pending', 'unconnected', 'failing']}
            labels={coverage}
            value={query.state}
            onChange={(state) => change({ state })}
          />
        </div>
        <ErrorNote message={error} />
        {loading ? (
          <div className="catalogPending" role="status">
            <Spinner />
            Reading companies…
          </div>
        ) : (
          !error &&
          data && (
            <>
              {data.companies.length === 0 && <p className="muted">No companies match this filter.</p>}
              <ul className="portfolioList">
                {data.companies.map((company) => (
                  <li key={company.id}>
                    <div>
                      <h3>{company.name}</h3>
                      {company.domain && <small>{company.domain}</small>}
                      {query.fund === 'all' && (
                        <Memberships
                          company={company}
                          names={names}
                          focus={(fund) =>
                            change({
                              fund,
                              state: 'all',
                              term: (company.domain || company.name).slice(0, 180),
                            })
                          }
                        />
                      )}
                    </div>
                    {company.boards.length === 0 && (
                      <WebsiteStatus company={company} directory={selected?.network.directory ?? ''} />
                    )}
                    {company.boards.map((row) => {
                      const key = row.source
                      const display = boardLabel(label(row.board.provider), row.board)
                      return (
                        <div key={key} className="companySource">
                          <div>
                            <SourceLink url={row.url}>{display}</SourceLink>
                            {row.employer && (
                              <small>
                                {company.id.startsWith('@team:')
                                  ? 'Only jobs that name this team'
                                  : row.employer + ' · shared board'}
                              </small>
                            )}
                            <small>
                              {row.checked ? 'Checked ' + timeAgo(row.checked) : 'In the crawl queue'}
                            </small>
                            <BoardNotice row={row} sync={sync} />
                          </div>
                          <button
                            type="button"
                            className="button"
                            disabled={!row.cached}
                            aria-label={'Browse ' + company.name + ' on ' + display}
                            onClick={() => browse(key)}
                          >
                            {status(row)}
                            {row.cached > 0 && <ArrowRight />}
                          </button>
                        </div>
                      )
                    })}
                  </li>
                ))}
              </ul>
            </>
          )
        )}
      </div>
      <footer className="catalogPages">
        <button
          className="text"
          type="button"
          onClick={() => change({ offset: query.offset })}
          disabled={loading}
        >
          Refresh
        </button>
        <small>
          {data && data.total > 0 && !loading && !error
            ? (query.offset + 1).toLocaleString() +
              '–' +
              Math.min(query.offset + size, data.total).toLocaleString() +
              ' of ' +
              data.total.toLocaleString()
            : ''}
        </small>
        <button
          className="icon"
          aria-label="Previous companies"
          disabled={loading || !query.offset}
          onClick={() => change({ offset: Math.max(0, query.offset - size) })}
        >
          <ChevronLeft />
        </button>
        <button
          className="icon"
          aria-label="Next companies"
          disabled={loading || !data || query.offset + size >= data.total}
          onClick={() => change({ offset: query.offset + size })}
        >
          <ChevronRight />
        </button>
      </footer>
    </Modal>
  )
}
