import { useEffect, useRef, useState } from 'react'
import {
  Bookmark,
  BriefcaseBusiness,
  Building2,
  Check,
  ChevronRight,
  CircleAlert,
  ChevronDown,
  Database,
  Globe2,
  MapPin,
  Quote,
  RefreshCw,
  Search as SearchIcon,
  SlidersHorizontal,
} from 'lucide-react'
import { api } from './api'
import { BoardCatalog } from './BoardCatalog'
import { PortfolioBrowser } from './Portfolios'
import { Keywords } from './Keywords'
import { BoardTiming } from './BoardTiming'
import { boundarySchemas } from './boundaries.generated'
import {
  active,
  boardLabel,
  contracts,
  currencies,
  emptyJob,
  emptySearch,
  reason,
  timeAgo,
  work,
  type Filter,
  type Listing,
  type Notice,
  type Refresh,
  type Schema,
  type Search,
  type Workspace,
} from './model'
import { Choice, ErrorNote, Field, Modal, SourceLink, Spinner, Switch, useTask } from './ui'

type Board = Schema['Board']
const names: Record<Board['provider'], string> = {
  tech: 'Big tech',
  yc: 'Y Combinator',
  rippling: 'Rippling',
  bamboohr: 'BambooHR',
  comeet: 'Comeet',
  pinpoint: 'Pinpoint',
  jazzhr: 'JazzHR',
  kula: 'Kula',
  freshteam: 'Freshteam',
  manatal: 'Manatal',
  deel: 'Deel',
  recruiterflow: 'Recruiterflow',
  paylocity: 'Paylocity',
  trakstar: 'Trakstar Hire',
  screenloop: 'Screenloop',
  join: 'JOIN',
  jobscore: 'JobScore',
  dover: 'Dover',
  lucca: 'Lucca',
  homerun: 'Homerun',
  humi: 'Humi',
  feishu: 'Feishu',
  hibob: 'HiBob',
  icims: 'iCIMS',
  omnihr: 'Omni HR',
  moka: 'Moka',
  talentio: 'Talentio',
  greeting: 'Greeting',
  werecruit: 'WeRecruit',
  pyjama: 'PyjamaHR',
  employmenthero: 'Employment Hero',
  keka: 'Keka',
  zoho: 'Zoho Recruit',
  polymer: 'Polymer',
  trinethire: 'TriNet Hire',
  adp: 'ADP Workforce Now',
  inhire: 'InHire',
  needle: 'Needle',
  hiringthing: 'HiringThing',
  ripplingats: 'HiringThing (Rippling ATS)',
  eures: 'EURES',
  gem: 'Gem',
  recruitee: 'Recruitee',
  breezy: 'Breezy HR',
  jobvite: 'Jobvite',
  workday: 'Workday',
  prospective: 'Prospective',
  employer: 'Employer careers',
  successfactors: 'SAP SuccessFactors',
  oracle: 'Oracle Recruiting',
  teamtailor: 'Teamtailor',
  phenom: 'Phenom',
  personio: 'Personio',
  factorial: 'Factorial',
  atom: 'Atom',
  careers: 'Structured careers',
  greenhouse: 'Greenhouse',
  ashby: 'Ashby',
  lever: 'Lever',
  'lever-eu': 'Lever EU',
  workable: 'Workable',
  smartrecruiters: 'SmartRecruiters',
}
function BoardPicker({ boards, choose }: { boards: Board[]; choose: (next: Board[]) => void }) {
  const [term, setTerm] = useState('')
  const [choices, show] = useState<Schema['Employer'][]>()
  const [error, fail] = useState('')
  const query = term.trim()
  useEffect(() => {
    if (query.length < 2) return
    const abort = new AbortController()
    const timer = setTimeout(() => {
      void api
        .boards(query, abort.signal)
        .then((dir) => {
          if (!abort.signal.aborted) show(dir.employers)
        })
        .catch((e: unknown) => {
          if (!abort.signal.aborted) fail(reason(e))
        })
    }, 250)
    return () => {
      clearTimeout(timer)
      abort.abort()
    }
  }, [query])
  function edit(value: string) {
    if (value.trim() !== query) {
      show(undefined)
      fail('')
    }
    setTerm(value)
  }
  function key(b: Board) {
    return (b.provider + ':' + b.slug).toLowerCase()
  }
  const limit = boundarySchemas.Filter.properties.boards.maxItems
  return (
    <details className="boardPicker">
      <summary>Choose specific boards{boards.length > 0 ? ' (' + boards.length + ')' : ''}</summary>
      <div className="stack">
        <p className="muted">
          Look up a company or public hiring board in this workspace. Running the search contacts the selected
          providers and adds these boards to the shared catalog. A saved search checks them again on refresh.
        </p>
        {boards.length > 0 && (
          <div role="group" aria-label="Selected boards" className="inline">
            {boards.map((b) => (
              <button
                type="button"
                className="pill selected"
                key={key(b)}
                aria-label={'Remove ' + (b.name || b.slug) + ' on ' + names[b.provider]}
                onClick={() => choose(boards.filter((row) => row !== b))}
              >
                {b.name || b.slug} · {names[b.provider]} ×
              </button>
            ))}
          </div>
        )}
        {boards.length >= limit ? (
          <p className="muted">This search has reached the limit of {limit} boards.</p>
        ) : (
          <>
            <Field
              label="Company or public board URL"
              placeholder="https://jobs.ashbyhq.com/example"
              value={term}
              max={boundarySchemas.DirectoryQuery.properties.term.maxLength}
              onChange={edit}
            />
            <ErrorNote message={error} />
            {query.length >= 2 && !error && (
              <div className="stack" aria-live="polite">
                {!choices ? (
                  <span className="muted">Looking up boards…</span>
                ) : choices.length === 0 ? (
                  <span className="muted">No supported board found. Try a public posting URL.</span>
                ) : (
                  choices.map(({ board, name }) => {
                    const selected = boards.some((b) => key(b) === key(board))
                    return (
                      <button
                        type="button"
                        key={key(board)}
                        disabled={selected}
                        className="button"
                        onClick={() => {
                          choose([...boards, { ...board, name }])
                          edit('')
                        }}
                      >
                        {selected ? 'Selected' : 'Select'} {name} · {names[board.provider]}
                        {name !== board.slug ? ' · ' + board.slug : ''}
                      </button>
                    )
                  })
                )}
              </div>
            )}
          </>
        )}
        {boards.length > 0 && (
          <button type="button" className="text" onClick={() => choose([])}>
            Search the full catalog
          </button>
        )}
      </div>
    </details>
  )
}

function Filters({
  networks,
  filter,
  config,
  save,
  close,
  source,
}: {
  source: boolean
  networks: Workspace['networks']
  filter: Filter
  config: Workspace['features']
  save: (f: Filter) => void
  close: () => void
}) {
  const [f, set] = useState(filter)
  const header = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    if (source) header.current?.focus()
  }, [source])
  function change(patch: Partial<Filter>) {
    set((v) => ({ ...v, ...patch }))
  }
  return (
    <Modal title="Search options" close={close}>
      <form
        className="modalForm"
        onSubmit={(e) => {
          e.preventDefault()
          save(f)
        }}
      >
        <div className="body stack">
          {!source && (
            <>
              <Field
                label="Search name"
                value={f.name ?? ''}
                onChange={(name) => change({ name })}
                max={70}
                placeholder="Optional name for the sidebar"
              />
              <Switch checked={!!f.titleOnly} onChange={(titleOnly) => change({ titleOnly })}>
                Search titles only unless a field is specified
              </Switch>
              <Field
                label="Title must also include"
                value={f.titleAny ?? ''}
                onChange={(titleAny) => change({ titleAny })}
                max={250}
                placeholder="Any of these words or phrases"
                hint="Separate alternatives with commas. Applies to catalog jobs."
              />
              <div className="two">
                <Choice
                  label="Workplace"
                  value={f.work}
                  options={['any', ...work]}
                  labels={{ any: 'Any workplace', onsite: 'On-site' }}
                  onChange={(work) => change({ work })}
                />
                <Choice
                  label="Employment"
                  value={f.contract}
                  options={['any', ...contracts]}
                  labels={{ any: 'Any type' }}
                  onChange={(contract) => change({ contract })}
                />
              </div>
              <div className="two">
                <label className="field">
                  Minimum annual pay
                  <input
                    type="number"
                    placeholder="No minimum"
                    min="0"
                    max="1000000000"
                    value={f.salary || ''}
                    onChange={(e) => change({ salary: Number(e.target.value) })}
                  />
                </label>
                <Choice
                  label="Currency"
                  value={f.currency}
                  options={currencies}
                  onChange={(currency) => change({ currency })}
                />
              </div>
              <p className="muted">
                Missing details stay visible for review. Pay is compared only in the selected currency.
              </p>
              <Switch checked={!!f.strictLocation} onChange={(strictLocation) => change({ strictLocation })}>
                Require a listed location match
              </Switch>
              <p className="muted">
                Separate places with commas. Leave Location empty for worldwide results.
              </p>
              {!f.strictLocation && (
                <Field
                  label="Wider areas to check"
                  value={f.regions ?? ''}
                  max={180}
                  placeholder="Europe, EMEA, Worldwide"
                  hint="When you specify a location, rank these regions next. They do not confirm eligibility. Used only for local ranking."
                  onChange={(regions) => change({ regions })}
                />
              )}
              <Field
                label="Required terms"
                value={f.require}
                max={360}
                placeholder="Separate with commas"
                onChange={(require) => change({ require })}
              />
              <Field
                label="Nice to have"
                value={f.prefer}
                max={360}
                placeholder="Skills, tools, industries"
                onChange={(prefer) => change({ prefer })}
              />
              <Field
                label="Flag these terms"
                value={f.exclude}
                max={360}
                placeholder="Agencies, industries, keywords"
                onChange={(exclude) => change({ exclude })}
              />
              <div className="divider" />
            </>
          )}
          <h3 ref={header} tabIndex={-1}>
            Sources and matching
          </h3>
          <p className="muted">
            Search the shared catalog or choose a portfolio or individual boards. Matching runs locally unless
            you use AI assistance.
          </p>
          <Choice
            label="Portfolio for this search"
            value={f.portfolio ?? ''}
            options={['', ...networks.map((n) => n.id)]}
            labels={{
              '': f.onlyBoards ? 'Watched boards' : 'All tracked boards',
              ...Object.fromEntries(networks.map((n) => [n.id, n.name])),
            }}
            onChange={(portfolio) => change({ portfolio, onlyBoards: false, boards: [] })}
          />
          {!f.portfolio && (
            <BoardPicker
              boards={f.boards}
              choose={(boards) => change({ boards, onlyBoards: boards.length > 0 })}
            />
          )}
          <div className="divider" />
          <Switch
            checked={f.assist && !f.exact}
            onChange={(assist) => change({ assist })}
            disabled={!config.ai || !!f.exact}
          >
            Compare ambiguous titles with AI
          </Switch>
          <p className="muted">
            {!config.ai
              ? 'AI is unavailable. Local matching stays on.'
              : f.exact
                ? 'Exact keywords use local matching. For AI comparison, turn off Exact keywords and use a plain role without quotes or operators.'
                : 'Send the role and up to eight job titles through Bifrost. Candidate details stay private.'}
          </p>
          <Choice
            label="Refresh saved search"
            value={f.cadence}
            options={['manual', 'daily', 'weekly']}
            labels={{ manual: 'Only when I refresh' }}
            onChange={(cadence) => change({ cadence })}
          />
        </div>
        <footer>
          <button
            type="button"
            className="text"
            onClick={() =>
              set(
                source
                  ? {
                      ...f,
                      boards: [],
                      portfolio: '',
                      onlyBoards: false,
                      assist: false,
                      cadence: 'manual',
                    }
                  : { ...emptySearch(), role: f.role, location: f.location },
              )
            }
          >
            {source ? 'Reset sources' : 'Reset filters'}
          </button>
          <button className="button primary">
            <Check />
            Apply options
          </button>
        </footer>
      </form>
    </Modal>
  )
}

export function SearchBox({
  euresSource,
  portfolioSource,
  current,
  data,
  refresh,
  notice,
}: {
  euresSource: string
  portfolioSource: string
  current: Search | undefined
  data: Workspace
  refresh: Refresh
  notice: Notice
}) {
  const [f, set] = useState(current?.criteria ?? emptySearch())
  const [options, show] = useState<
      'filters' | 'sources' | 'catalog' | 'portfolios' | 'keywords' | 'issue' | null
    >(null),
    [pin, setPin] = useState(current?.pinned ?? false)
  const [confirm, ask] = useState(false)
  const task = useTask()
  const running = active(current) || task.pending
  const dirty = current !== undefined && JSON.stringify(f) !== JSON.stringify(current.criteria)
  const save = pin || f.cadence !== 'manual'
  function submit(fork = false) {
    task.run(async () => {
      const updating = current && !fork
      const r = await api.search({
        id: updating ? current.id : '',
        rev: updating ? current.rev : 0,
        request: crypto.randomUUID(),
        pinned: save,
        criteria: f,
      })
      const unchanged = current && (current.criteria.portfolio ?? '') === (f.portfolio ?? '')
      refresh({
        view: 'discover',
        search: r.id,
        offset: 0,
        term: '',
        source: f.portfolio && !unchanged ? '' : euresSource || portfolioSource,
      })
    })
  }
  const count = [
    f.portfolio,
    f.titleOnly === false,
    f.strictLocation === false && f.location,
    f.titleAny,
    f.regions,
    f.onlyBoards,
    f.work !== 'any',
    f.contract !== 'any',
    f.salary,
    f.require,
    f.prefer,
    f.exclude,
    f.assist,
    f.cadence !== 'manual',
  ].filter(Boolean).length
  return (
    <>
      <form
        className="searchForm"
        onSubmit={(e) => {
          e.preventDefault()
          if (!running) submit(Boolean(current?.pinned && dirty))
        }}
      >
        <div className="searchBar">
          {f.name && f.role.length > 70 ? (
            <button
              type="button"
              className="namedQuery"
              onClick={() => show('keywords')}
              title="Edit keyword expression"
            >
              <SearchIcon />
              <span>{f.name}</span>
              <ChevronDown />
            </button>
          ) : (
            <label>
              <SearchIcon />
              <input
                title="Use commas for alternatives, double quotes for phrases or = for exact words"
                type="search"
                aria-label="Role or keywords"
                placeholder="Role or keywords"
                value={f.role}
                required
                maxLength={boundarySchemas.Filter.properties.role.maxLength}
                onChange={(e) => set({ ...f, role: e.target.value })}
              />
            </label>
          )}
          <label>
            <MapPin />
            <input
              type="search"
              aria-label="Location"
              placeholder="Anywhere"
              maxLength={120}
              value={f.location}
              onChange={(e) => set({ ...f, location: e.target.value })}
            />
          </label>
          <button className="button primary" disabled={running}>
            {running ? (
              <>
                <Spinner />
                Searching
              </>
            ) : current && !dirty ? (
              <>
                <RefreshCw />
                Refresh
              </>
            ) : (
              <>
                <SearchIcon />
                Search
              </>
            )}
          </button>
        </div>
        <div className="searchActions">
          <button
            type="button"
            className={'pill ' + (f.exact ? 'selected' : '')}
            onClick={() => show('keywords')}
          >
            <Quote />
            {f.exact ? 'Exact keywords' : 'Keywords'}
          </button>
          <button className="pill" type="button" onClick={() => show('filters')}>
            <SlidersHorizontal />
            Filters{count > 0 && <b>{count}</b>}
          </button>
          {(f.portfolio || f.onlyBoards) && (
            <button className="pill selected" type="button" onClick={() => show('sources')}>
              <BriefcaseBusiness />
              {f.portfolio ? data.networks.find((n) => n.id === f.portfolio)?.name : 'Watchlist'}
              <ChevronDown />
            </button>
          )}
          <button className="pill" type="button" onClick={() => show('catalog')}>
            <Database />
            Board catalog
          </button>
          <button
            className={'pill ' + (portfolioSource ? 'selected' : '')}
            type="button"
            aria-pressed={!!portfolioSource}
            title="Browse groups of employers and their hiring boards"
            onClick={() => show('portfolios')}
          >
            <Building2 />
            Portfolios
          </button>
          <button
            className={'pill ' + (euresSource ? 'selected' : '')}
            type="button"
            aria-pressed={!!euresSource}
            title="Filter local results to the EURES portal, European Job Days and EURES Slovakia"
            onClick={() =>
              refresh({ source: euresSource ? '' : 'eures', term: '', newOnly: false, bucket: 'all' })
            }
          >
            <Globe2 />
            EURES
          </button>
          <button
            className={'pill ' + (save ? 'selected' : '')}
            type="button"
            aria-pressed={save}
            disabled={task.pending}
            onClick={() => {
              if (current && !dirty) {
                if (current.pinned) {
                  ask(true)
                  return
                }
                task.run(async () => {
                  await api.pin({ id: current.id, rev: current.rev })
                  setPin(true)
                  refresh()
                  notice('Search saved')
                })
                return
              }
              setPin(!save)
              if (save) set({ ...f, cadence: 'manual' })
            }}
          >
            <Bookmark fill={save ? 'currentColor' : 'none'} />
            {save ? (current?.pinned && !dirty ? 'Saved' : 'Save on search') : 'Save search'}
          </button>
          {current?.pinned && dirty && (
            <button
              className="text"
              type="button"
              onClick={() => submit(false)}
              disabled={running || !f.role.trim()}
            >
              Update saved search
            </button>
          )}
          {current && (
            <button
              className="text clear"
              type="button"
              onClick={() => refresh({ search: '', term: '', offset: 0 })}
            >
              Clear
            </button>
          )}
        </div>
        <ErrorNote message={task.error} />
      </form>
      {current?.report && !data.boards.some(needsAttention) && (
        <StatusAction message={current.report} action="Review search" open={() => show('issue')} />
      )}
      {current && options === 'issue' && (
        <Modal title="Search details" close={() => show(null)}>
          <div className="body stack">
            <h3>{current.criteria.name || current.criteria.role}</h3>
            <p>{current.report}</p>
            {current.status === 'failed' ? (
              <p>The last run did not finish. You can try it again without changing the saved criteria.</p>
            ) : (
              <p>
                Review the available results or narrow the search with the title, workplace and portfolio
                filters.
              </p>
            )}
          </div>
          <footer>
            <button type="button" className="button" onClick={() => show('filters')}>
              Edit filters
            </button>
            <button
              type="button"
              className="button primary"
              disabled={running || dirty}
              onClick={() => {
                show(null)
                submit()
              }}
            >
              <RefreshCw />
              Retry search
            </button>
          </footer>
        </Modal>
      )}
      {options === 'keywords' && (
        <Keywords
          filter={f}
          close={() => show(null)}
          save={(x) => {
            set(x)
            show(null)
          }}
        />
      )}
      {options === 'portfolios' && (
        <PortfolioBrowser
          sync={data.features.sync}
          close={() => show(null)}
          refresh={refresh}
          source={portfolioSource || (f.portfolio ? 'portfolio:' + f.portfolio : '')}
          useForSearch={(portfolio) => set({ ...f, portfolio, boards: [], onlyBoards: false })}
          filtered={!!current}
        />
      )}
      {options === 'catalog' && <BoardCatalog close={() => show(null)} refresh={refresh} />}
      {(options === 'sources' || options === 'filters') && (
        <Filters
          networks={data.networks}
          source={options === 'sources'}
          filter={f}
          config={data.features}
          close={() => show(null)}
          save={(x) => {
            set(x)
            show(null)
          }}
        />
      )}
      {confirm && current && (
        <Modal title="Remove saved search?" close={() => ask(false)}>
          <div className="body">
            <p>
              Stop refreshing “{current.criteria.name || current.criteria.role}” and remove it from the
              sidebar. Your jobs and applications will stay in the catalog.
            </p>
            <ErrorNote message={task.error} />
          </div>
          <footer>
            <button className="button" onClick={() => ask(false)}>
              Cancel
            </button>
            <button
              className="button danger"
              disabled={task.pending}
              onClick={() =>
                task.run(async () => {
                  await api.archive({ kind: 'search', id: current.id, rev: current.rev })
                  refresh({ search: '', term: '', offset: 0 })
                  notice('Search removed')
                })
              }
            >
              Remove search
            </button>
          </footer>
        </Modal>
      )}
    </>
  )
}

function previewMessage(structured: boolean) {
  return structured
    ? 'Found structured job details. Check them before saving.'
    : 'This page provided limited details. Complete the listing below.'
}

export function ImportJob({
  close,
  saved,
  existing,
}: {
  close: () => void
  saved: (id: string) => void
  existing?: Schema['ImportInput'] & { structured?: boolean }
}) {
  const [job, set] = useState<Listing>(existing?.job ?? emptyJob)
  const [manual, edit] = useState(existing !== undefined),
    [info, explain] = useState(existing?.structured === undefined ? '' : previewMessage(existing.structured))
  const task = useTask()
  const patch = (p: Partial<Listing>) => set({ ...job, ...p })
  return (
    <Modal
      title={existing ? 'Review listing' : 'Add a job'}
      close={() => {
        if (!task.pending) close()
      }}
    >
      <form
        className="modalForm"
        onSubmit={(e) => {
          e.preventDefault()
          task.run(async () => {
            if (!manual) {
              const p = await api.preview(job.url)
              set(p.job)
              edit(true)
              explain(previewMessage(p.structured))
              return
            }
            const r = await api.import({ id: existing?.id ?? '', rev: existing?.rev ?? 0, job })
            saved(r.id)
          })
        }}
      >
        <div className="body stack">
          {existing ? (
            <div className="sourceEdit">
              <SourceLink url={job.url}>{new URL(job.url).hostname}</SourceLink>
              <p className="muted">
                Changes apply to all profiles. Previously reviewed materials will need another check.
              </p>
            </div>
          ) : (
            <Field
              type="url"
              required
              label="Public job link"
              max={2048}
              value={job.url}
              placeholder="https://…"
              onChange={(url) => patch({ url })}
            />
          )}
          {!manual && (
            <p className="muted">
              Paste a public HTTPS link without sign-in tokens. Jobs reads listing details from that page.
            </p>
          )}
          {info && <p className="hint">{info}</p>}
          {manual && (
            <>
              <Field
                label="Job title"
                required
                max={300}
                value={job.title}
                onChange={(title) => patch({ title })}
              />
              <div className="two">
                <Field label="Company" value={job.company} onChange={(company) => patch({ company })} />
                <Field
                  label="Location"
                  max={300}
                  value={job.location}
                  onChange={(location) => patch({ location })}
                />
              </div>
              <div className="two">
                <Choice
                  label="Workplace"
                  value={job.work}
                  options={['unknown', ...work]}
                  onChange={(work) => patch({ work })}
                />
                <Choice
                  label="Employment"
                  value={job.contract}
                  options={['unknown', ...contracts]}
                  onChange={(contract) => patch({ contract })}
                />
              </div>
              <details>
                <summary>Compensation</summary>
                <div className="two">
                  <Field
                    type="number"
                    label="Minimum"
                    value={String(job.pay.low || '')}
                    onChange={(v) => patch({ pay: { ...job.pay, low: Number(v) } })}
                  />
                  <Field
                    type="number"
                    label="Maximum"
                    value={String(job.pay.high || '')}
                    onChange={(v) => patch({ pay: { ...job.pay, high: Number(v) } })}
                  />
                  <Field
                    label="Currency"
                    max={3}
                    value={job.pay.currency}
                    placeholder="EUR"
                    onChange={(v) => patch({ pay: { ...job.pay, currency: v.toUpperCase() } })}
                  />
                  <Choice
                    label="Period"
                    value={job.pay.period}
                    options={['unknown', 'year', 'month', 'week', 'day', 'hour']}
                    onChange={(period) => patch({ pay: { ...job.pay, period } })}
                  />
                </div>
              </details>
              <Field
                label="Description"
                value={job.description}
                max={24000}
                rows={6}
                onChange={(description) => patch({ description })}
              />
            </>
          )}
          <ErrorNote message={task.error} />
        </div>
        <footer>
          {!manual ? (
            <button
              className="text"
              type="button"
              disabled={task.pending}
              onClick={() => {
                task.clear()
                edit(true)
              }}
            >
              Enter manually
            </button>
          ) : (
            <button className="text" type="button" disabled={task.pending} onClick={close}>
              Cancel
            </button>
          )}
          <button className="button primary" disabled={task.pending}>
            {task.pending && <Spinner />}
            {manual ? 'Save to catalog' : 'Read listing'}
          </button>
        </footer>
      </form>
    </Modal>
  )
}

function StatusAction({ message, action, open }: { message: string; action: string; open: () => void }) {
  return (
    <button type="button" aria-haspopup="dialog" className="hint statusAction" onClick={open}>
      <CircleAlert aria-hidden="true" />
      <span>{message}</span>
      <strong>
        {action}
        <ChevronRight aria-hidden="true" />
      </strong>
    </button>
  )
}

function needsAttention(b: Schema['BoardReport']) {
  return b.current && (!b.complete || !!b.report)
}
function BoardDiagnosis({ row: r, sync }: { row: Schema['BoardReport']; sync: boolean }) {
  const updated = r.latestCheck && (!r.checked || Date.parse(r.latestCheck) > Date.parse(r.checked))
  return (
    <>
      {r.report && <p>{r.report}</p>}
      {r.latestComplete ? (
        <p>Jobs has since read the full board. Browse the latest listings or refresh this search.</p>
      ) : updated && r.latestReport ? (
        <p>Latest check · {r.latestReport}</p>
      ) : null}
      <BoardTiming key={r.retry?.checked} row={r} sync={sync} />
    </>
  )
}

export function BoardChecks({
  boards,
  sync,
  search,
  newOnly,
  refresh,
}: {
  newOnly: boolean
  sync: boolean
  boards: Schema['BoardReport'][]
  search: Search
  refresh: Refresh
}) {
  const [open, show] = useState(false)
  const [query, filter] = useState('')
  const [attention, setAttention] = useState(false)
  const checked = boards.filter((b) => b.current)
  const issues = boards.filter(needsAttention)
  const healthy = checked.length - issues.length
  const total = checked.reduce((sum, b) => sum + b.observed, 0)
  const added = checked.reduce((sum, b) => sum + b.added, 0)
  const results = boards
    .filter(
      (b) =>
        (!attention || needsAttention(b)) &&
        [b.name, b.board.slug, names[b.board.provider]]
          .join(' ')
          .toLowerCase()
          .includes(query.trim().toLowerCase()),
    )
    .sort(
      (a, b) =>
        Number(a.current && a.complete) - Number(b.current && b.complete) || a.name.localeCompare(b.name),
    )
  return (
    <>
      <div className="watchSummary" role="status">
        <span>
          {active(search)
            ? checked.length + ' of ' + boards.length + ' boards checked'
            : healthy + ' of ' + boards.length + ' boards complete'}{' '}
          · {total.toLocaleString()} listings
        </span>
        <button
          type="button"
          className="text"
          aria-pressed={newOnly}
          onClick={() => refresh({ newOnly: !newOnly })}
        >
          New this run
        </button>
        <button
          type="button"
          className="text"
          onClick={() => {
            filter('')
            setAttention(false)
            show(true)
          }}
        >
          Board status
        </button>
      </div>
      {search.report && issues.length > 0 && (
        <StatusAction
          message={search.report}
          action={'Review ' + issues.length + (issues.length === 1 ? ' source' : ' sources')}
          open={() => {
            filter('')
            setAttention(true)
            show(true)
          }}
        />
      )}
      {open && (
        <Modal wide title="Board status" close={() => show(false)}>
          <div className="body stack">
            <p className="muted">
              {search.criteria.cadence === 'manual'
                ? 'Manual'
                : search.criteria.cadence === 'daily'
                  ? 'Daily'
                  : 'Weekly'}{' '}
              refresh · {added.toLocaleString()} new listings across all roles this run. Counts are before
              search filters. Failed or incomplete reads keep older listings.
            </p>
            {attention && (
              <p className="hint">
                {sync ? 'Jobs retries automatically and respects provider pauses. ' : ''}
                Open an employer’s site to check the source, or browse its last confirmed listings.
              </p>
            )}
            <Field
              label="Find a board"
              value={query}
              onChange={filter}
              placeholder="Company, platform or handle"
            />
            <Switch checked={attention} onChange={setAttention}>
              Needs attention only
            </Switch>
            <ul className="boardChecks">
              {results.map((r) => {
                const b = r.board
                const display = boardLabel(r.name, b)
                const source = b.provider + ':' + b.slug
                return (
                  <li key={source}>
                    <div>
                      <h3>
                        <SourceLink url={r.url}>{display}</SourceLink>
                      </h3>
                      <small>
                        {names[b.provider]} · {r.checked ? timeAgo(r.checked) : 'Not checked'}
                      </small>
                      {needsAttention(r) ? (
                        <BoardDiagnosis row={r} sync={sync} />
                      ) : (
                        r.report && <p>{r.report}</p>
                      )}
                    </div>
                    <div>
                      <span className={r.current && r.complete ? 'good' : 'pending'}>
                        {!r.current
                          ? active(search)
                            ? 'Waiting'
                            : 'Not refreshed'
                          : r.complete
                            ? 'Complete'
                            : r.observed
                              ? 'Partial'
                              : 'Unavailable'}
                      </span>
                      <small>
                        {r.observed.toLocaleString()} listings
                        {r.current && r.added > 0 ? ' · ' + r.added + ' new' : ''}
                      </small>
                    </div>
                    <button
                      type="button"
                      aria-label={'Browse ' + display}
                      disabled={!r.verified && !r.observed && !r.complete}
                      className="button"
                      onClick={() => {
                        show(false)
                        refresh({ view: 'discover', search: '', term: '', source })
                      }}
                    >
                      Browse
                    </button>
                  </li>
                )
              })}
            </ul>
            {results.length === 0 && <p className="muted">No boards match this filter.</p>}
          </div>
          <footer>
            <button type="button" className="button" onClick={() => refresh()}>
              <RefreshCw />
              Reload status
            </button>
          </footer>
        </Modal>
      )}
    </>
  )
}
