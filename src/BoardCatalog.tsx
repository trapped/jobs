import { useEffect, useRef, useState } from 'react'
import { ChevronLeft, ChevronRight, RefreshCw } from 'lucide-react'
import { BoardNotice } from './BoardTiming'
import { api } from './api'
import { boardLabel, label, reason, timeAgo, type Refresh, type Schema } from './model'
import { Choice, ErrorNote, Field, Modal, SourceLink, Spinner } from './ui'

type Query = Schema['CatalogQuery']
const states: Record<Query['state'], string> = {
  all: 'All boards',
  active: 'Verified',
  pending: 'Awaiting check',
  discovered: 'Discovered',
  platsbanken: 'Sweden · Platsbanken',
  failing: 'Last check failed',
}
const origins: Record<Schema['CatalogBoard']['origin'], string> = {
  selected: 'Watchlist',
  directory: 'Directory',
  discovery: 'Found via search',
}
const summaries = [
  ['active', 'verified', 'Verified boards'],
  ['pending', 'pending', 'Awaiting a check'],
  ['failing', 'failing', 'Last check failed'],
  ['discovered', 'discovered', 'Discovered'],
] as const
const pageSize = 40
export function BoardCatalog({ refresh, close }: { refresh: Refresh; close: () => void }) {
  const [query, select] = useState<Query>({ provider: '', term: '', state: 'all', offset: 0 })
  const [data, show] = useState<Schema['Catalog']>()
  const [error, fail] = useState('')
  const [loading, setLoading] = useState(true)
  const body = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const abort = new AbortController()
    const timer = setTimeout(
      () => {
        void api
          .catalog(query, abort.signal)
          .then((result) => {
            if (abort.signal.aborted) return
            show(result)
            setLoading(false)
            body.current?.scrollTo(0, 0)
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
  function change(patch: Partial<Query>) {
    fail('')
    setLoading(true)
    select({ ...query, offset: 0, ...patch })
  }
  const providers = data?.providers ?? []
  const providerNames: Record<string, string> = { '': 'All providers' }
  for (const row of providers)
    providerNames[row.provider] = label(row.provider) + ' · ' + row.verified.toLocaleString() + ' verified'
  const totals = providers
    .filter((p) => !query.provider || query.provider === p.provider)
    .reduce(
      (a, p) => ({
        failing: a.failing + p.failing,
        verified: a.verified + p.verified,
        pending: a.pending + p.pending,
        discovered: a.discovered + p.discovered,
      }),
      { failing: 0, verified: 0, pending: 0, discovered: 0 },
    )
  return (
    <Modal title="Board catalog" close={close} wide>
      <div className="body stack" ref={body}>
        <p className="muted">
          {!data?.enabled ? 'Automatic checks are off. ' : 'Jobs checks enabled boards on a schedule. '}
          Only openings confirmed by an employer or its hiring platform appear in search.
        </p>
        <div className="catalogTotals" role="group" aria-label="Board totals">
          {summaries.map(([state, key, caption]) => (
            <button
              type="button"
              key={key}
              aria-pressed={query.state === state}
              onClick={() => change({ state: query.state === state ? 'all' : state })}
            >
              <strong>{totals[key].toLocaleString()}</strong>
              <span>
                {caption}
                <ChevronRight aria-hidden="true" />
              </span>
            </button>
          ))}
        </div>
        <div className="two">
          <Choice
            label="Provider"
            value={query.provider}
            options={Object.keys(providerNames)}
            labels={providerNames}
            onChange={(provider) => change({ provider })}
          />
          <Choice
            label="Coverage"
            value={query.state}
            options={['all', 'active', 'pending', 'discovered', 'platsbanken', 'failing']}
            labels={states}
            onChange={(state) => change({ state })}
          />
        </div>
        <Field
          label="Find a board"
          value={query.term}
          onChange={(term) => change({ term })}
          placeholder="Company or board handle"
          max={180}
        />
        {data && query.state === 'platsbanken' ? (
          <p className="muted catalogDiscovery">
            <SourceLink url="https://data.arbetsformedlingen.se/dataset/job-ads/">
              Platsbanken open data
            </SourceLink>
            {' · '}
            {data.platsbankenFailed
              ? 'Discovery paused. We’ll retry automatically.'
              : data.platsbankenChecked
                ? 'Last checked ' + since(data.platsbankenChecked)
                : data.platsbankenEnabled
                  ? 'Waiting for first check'
                  : 'Platsbanken discovery is off'}
          </p>
        ) : (
          data && (
            <p className="muted catalogDiscovery">
              {data.lastReport ||
                (data.lastDiscovery
                  ? 'Last web search across all providers · ' +
                    timeAgo(data.lastDiscovery) +
                    ' · ' +
                    data.lastHits +
                    ' found · ' +
                    data.lastAdded +
                    ' new'
                  : data.discoveryEnabled
                    ? 'Waiting for first discovery'
                    : 'Web discovery is off')}
            </p>
          )
        )}
        <ErrorNote message={error} />
        {loading ? (
          <div className="catalogPending" role="status">
            <Spinner /> Reading boards…
          </div>
        ) : (
          !error &&
          data && (
            <>
              <ul className="boardChecks">
                {data.boards.map((row) => {
                  const b = row.board
                  const display = boardLabel(row.name, b)
                  const source = b.provider + ':' + b.slug
                  return (
                    <li key={source}>
                      <div>
                        <h3>
                          <SourceLink url={row.url}>{display}</SourceLink>
                        </h3>
                        <small>
                          {label(b.provider)} ·{' '}
                          {row.platsbanken
                            ? 'Platsbanken'
                            : row.discovered
                              ? 'Found via search'
                              : origins[row.origin]}
                        </small>
                        {row.checked && <small>Checked {since(row.checked)}</small>}
                        <BoardNotice row={row} sync={data.enabled} />
                      </div>
                      <div>
                        <span
                          className={row.complete || boardStatus(row) === 'Tracking' ? 'good' : 'pending'}
                        >
                          {boardStatus(row)}
                        </span>
                        {row.verified && <small>{row.cached.toLocaleString()} in catalog</small>}
                        {row.checked && (!row.complete || row.cached !== row.observed) && (
                          <small>{row.observed.toLocaleString()} listings read</small>
                        )}
                      </div>
                      <button
                        className="button"
                        type="button"
                        disabled={!row.verified}
                        aria-label={'Browse ' + display}
                        onClick={() => {
                          close()
                          refresh({ view: 'discover', search: '', term: '', source })
                        }}
                      >
                        Browse
                      </button>
                    </li>
                  )
                })}
              </ul>
              {data.boards.length === 0 && <p className="muted">No boards match this filter.</p>}
            </>
          )
        )}
      </div>
      <footer className="catalogPages">
        <button
          className="text"
          type="button"
          disabled={loading}
          onClick={() => change({ offset: query.offset })}
        >
          <RefreshCw />
          Refresh
        </button>
        <small>
          {data && data.total > 0 && !loading && !error
            ? (query.offset + 1).toLocaleString() +
              '–' +
              Math.min(query.offset + pageSize, data.total).toLocaleString() +
              ' of ' +
              data.total.toLocaleString()
            : ''}
        </small>
        <button
          className="icon"
          aria-label="Previous boards"
          disabled={loading || !query.offset}
          onClick={() => change({ offset: Math.max(0, query.offset - pageSize) })}
        >
          <ChevronLeft />
        </button>
        <button
          className="icon"
          aria-label="Next boards"
          disabled={loading || !data || query.offset + pageSize >= data.total}
          onClick={() => change({ offset: query.offset + pageSize })}
        >
          <ChevronRight />
        </button>
      </footer>
    </Modal>
  )
}

function since(stamp: string) {
  const label = timeAgo(stamp)
  return label === 'Just now' ? 'just now' : label
}
function boardStatus(row: Schema['CatalogBoard']) {
  if (
    row.board.provider === 'eures' &&
    row.board.slug === 'portal' &&
    row.checked &&
    row.checked === row.verified
  )
    return 'Tracking'
  return !row.checked
    ? 'Pending'
    : row.complete
      ? 'Verified'
      : row.continuing
        ? 'Syncing'
        : row.observed
          ? 'Partial'
          : 'Unavailable'
}

export function EuresCoverage({
  sync,
  topics,
  source,
  boards,
  refresh,
}: {
  topics: Schema['PortalTopic'][]
  sync: boolean
  source: string
  boards: Schema['CatalogBoard'][]
  refresh: Refresh
}) {
  const [open, show] = useState(false)
  const all = source === 'eures'
  const active = boards.filter((b) => all || source === 'eures:' + b.board.slug)
  const state = active.some((b) => b.continuing)
    ? 'Syncing'
    : active.some((b) => !b.complete && boardStatus(b) !== 'Tracking')
      ? 'Partial'
      : 'Coverage'
  function filter(value: string) {
    show(false)
    refresh({ source: value })
  }
  return (
    <>
      <button
        className="text"
        aria-label="EURES coverage"
        aria-description={label(source) + ' · ' + state}
        aria-haspopup="dialog"
        onClick={() => show(true)}
      >
        {label(source)} · {state}
      </button>
      {open && (
        <Modal title="EURES coverage" close={() => show(false)} wide>
          <div className="body stack">
            <p className="muted">
              Counts include current offers before your filters. When enabled, the crawler follows selected
              titles and employers on the central portal. European Job Days and EURES Slovakia are separate
              sources.
            </p>
            <ul className="boardChecks">
              {boards.map((row) => {
                const key = 'eures:' + row.board.slug
                return (
                  <li key={key}>
                    <div>
                      <h3>{label(key)}</h3>
                      <BoardNotice row={row} sync={sync} />
                      {row.checked && <small>Checked {since(row.checked)}</small>}
                    </div>
                    <div>
                      <span className={row.complete || boardStatus(row) === 'Tracking' ? 'good' : 'pending'}>
                        {boardStatus(row)}
                      </span>
                      {row.verified && <small>{row.cached.toLocaleString()} in catalog</small>}
                    </div>
                    <button
                      className="button"
                      disabled={!row.verified || source === key}
                      aria-label={'Browse ' + label(key)}
                      onClick={() => filter(key)}
                    >
                      {source === key ? 'Selected' : 'Browse'}
                    </button>
                  </li>
                )
              })}
            </ul>
            {boards.length === 0 && <p className="muted">Waiting for the first EURES board check.</p>}
            <PortalTopics topics={topics} refresh={refresh} />
          </div>
          <footer>
            <button type="button" className="text" onClick={() => refresh()}>
              <RefreshCw />
              Refresh
            </button>
            {!all && (
              <button className="button" onClick={() => filter('eures')}>
                All EURES boards
              </button>
            )}
            <button className="button primary" onClick={() => show(false)}>
              Done
            </button>
          </footer>
        </Modal>
      )}
    </>
  )
}

const fields = ['title', 'employer'] as const
function PortalTopics({ topics, refresh }: { topics: Schema['PortalTopic'][]; refresh: Refresh }) {
  const [field, choose] = useState<Schema['PortalChange']['field']>('title')
  const [term, type] = useState('')
  const [pending, setPending] = useState(false)
  const [error, fail] = useState('')
  const [note, announce] = useState('')
  async function change(input: Schema['PortalChange']) {
    setPending(true)
    fail('')
    announce('')
    try {
      await api.eures(input)
      if (input.track) type('')
      announce(
        input.track
          ? 'Tracking “' + input.term + '”. The crawler will check it on a scheduled visit.'
          : 'Stopped tracking “' + input.term + '”. Current offers stay in Jobs.',
      )
      refresh()
    } catch (e) {
      fail(reason(e))
    } finally {
      setPending(false)
    }
  }
  return (
    <details className="portalTopics">
      <summary>Tracked on the central portal ({topics.length})</summary>
      <p>
        These terms are shared across profiles. With background checks enabled, Jobs sends these terms to
        EURES. This check does not send your saved searches or profile details.
      </p>
      <form
        onSubmit={(event) => {
          event.preventDefault()
          if (!pending && term.trim()) void change({ field, term: term.trim(), track: true })
        }}
      >
        <Choice label="Track by" value={field} onChange={choose} options={fields} disabled={pending} />
        <Field
          label={field === 'title' ? 'Job title' : 'Employer name'}
          value={term}
          onChange={type}
          max={70}
          required
          placeholder={field === 'title' ? 'e.g. Data Analyst' : 'e.g. Example Studio'}
        />
        <button className="button primary" disabled={pending || !term.trim()}>
          Track
        </button>
      </form>
      {error && <ErrorNote message={error} />}
      {note && <p role="status">{note}</p>}
      {fields.map((scope) => {
        const tracked = topics.filter((row) => row.field === scope)
        return (
          tracked.length > 0 && (
            <section key={scope}>
              <h3>{scope === 'title' ? 'Job titles' : 'Employers'}</h3>
              <ul>
                {tracked.map((row) => (
                  <li key={row.term}>
                    <div>
                      {row.term}
                      <small>{row.checked ? 'Checked ' + since(row.checked) : 'Awaiting first check'}</small>
                    </div>
                    <button
                      className="text"
                      disabled={pending}
                      aria-label={'Stop tracking ' + row.term}
                      onClick={() => void change({ field: row.field, term: row.term, track: false })}
                    >
                      Stop tracking
                    </button>
                  </li>
                ))}
              </ul>
            </section>
          )
        )
      })}
    </details>
  )
}
