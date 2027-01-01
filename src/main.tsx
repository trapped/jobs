import { lazy, Suspense, useEffect, useRef, useState, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import {
  Activity,
  Bookmark,
  BriefcaseBusiness,
  CalendarClock,
  Check,
  ChevronLeft,
  ChevronRight,
  ChevronsUpDown,
  ClipboardCheck,
  GraduationCap,
  FileUser,
  Compass,
  FilePlus2,
  Globe2,
  Inbox,
  Menu,
  Plus,
  RefreshCw,
  Search as SearchIcon,
  NotebookPen,
  UserRound,
  UsersRound,
  X,
} from 'lucide-react'
import '@fontsource-variable/dm-sans/standard.css'
import './styles.css'
import { api } from './api'
import { boundarySchemas } from './boundaries.generated'
import {
  active,
  initials,
  euresFilter,
  linkedSource,
  portfolioFilter,
  reason,
  starting,
  timeAgo,
  type Refresh,
  type Schema,
  type View,
  type Search,
  type Workspace,
} from './model'
import { BoardChecks, ImportJob, SearchBox } from './Search'
import { SearchProgress } from './SearchProgress'
import { EuresCoverage } from './BoardCatalog'
import { Inspector, Row } from './Opening'
import { Profiles, System } from './Profiles'
import { ErrorNote, Spinner } from './ui'
import { Landscape } from './Landscape'

const Career = lazy(() => import('./career/Career'))
const Training = lazy(() => import('./training/Training'))

function linkedLesson() {
  const params = new URLSearchParams(location.hash.slice(1))
  const id = params.get('lesson')
  return params.get('view') === 'training' && id && /^[a-z][a-z0-9-]{0,59}$/.test(id) ? id : ''
}
function linkedTrack(): Schema['TrackProgress']['track'] {
  const lesson = linkedLesson()
  if (lesson) return lesson.startsWith('sd-') ? 'system-design' : lesson.startsWith('ai-') ? 'ai' : 'coding'
  const params = new URLSearchParams(location.hash.slice(1))
  const track = params.get('track')
  return params.get('view') === 'training' && (track === 'system-design' || track === 'ai') ? track : 'coding'
}

type Sheet = 'people' | 'new' | 'add' | 'system' | null
const navigation: [View, string, ReactNode][] = [
  ['discover', 'Discover', <Compass />],
  ['shortlist', 'Shortlist', <Bookmark />],
  ['pipeline', 'Pipeline', <BriefcaseBusiness />],
  ['review', 'Review', <ClipboardCheck />],
  ['career', 'CV & LinkedIn', <FileUser />],
  ['training', 'Interview training', <GraduationCap />],
]
const titles: Record<View, string> = {
  career: 'CV & LinkedIn',
  training: 'Interview training',
  discover: 'Discover jobs',
  shortlist: 'Shortlist',
  pipeline: 'Pipeline',
  review: 'For review',
  dismissed: 'Dismissed',
}
const subheads: Record<View, string> = {
  career: 'Build your CV, prepare your LinkedIn profile and review both before sharing.',
  training: 'Learn a skill, practice an interview and revisit it from memory.',
  discover: 'Search openings synced from employer job boards.',
  shortlist: 'Keep promising roles together and prepare your application.',
  pipeline: 'Track applications, interviews and next steps.',
  review: 'Check drafts and revisit changed applications.',
  dismissed: 'Return roles to your shortlist at any time.',
}
const blank: Record<Exclude<View, 'career' | 'training'>, string> = {
  discover: 'No listings yet',
  shortlist: 'Your shortlist is empty',
  review: 'Nothing needs review',
  pipeline: 'No applications tracked',
  dismissed: 'No dismissed listings',
}
const groups: Record<Schema['Card']['bucket'], string> = {
  all: 'All results',
  match: 'Matches',
  check: 'Needs checking',
  flagged: 'Flagged',
}
const smallGroups = { ...groups, all: 'All', check: 'To check' }
function linkedOpening(): string | null {
  const opening = new URLSearchParams(location.hash.slice(1)).get('opening')
  return opening && /^[a-f0-9]{64}$/.test(opening) ? opening : null
}
function linkedSearch(): Schema['Selection'] {
  const fields = new URLSearchParams(location.hash.slice(1))
  const id = (key: string) => {
    const v = fields.get(key) ?? ''
    return /^[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}$/i.test(v) ? v : ''
  }
  const view = fields.get('view')
  if (view === 'career' || view === 'training') return { ...starting, profile: id('profile'), view }
  return {
    ...starting,
    profile: id('profile'),
    search: id('search'),
    source: linkedSource(fields.get('source')),
  }
}
function Jobs() {
  const [sel, update] = useState(linkedSearch)
  const [lesson, setLesson] = useState(linkedLesson)
  const [track, setTrack] = useState(linkedTrack)
  const [dirty, setDirty] = useState(false)
  const preparing = sel.view === 'career' || sel.view === 'training'
  const canLeave = () => !dirty || window.confirm('Leave without saving your changes?')
  useEffect(() => {
    if (!dirty) return
    const warn = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])
  const [state, render] = useState<{ selection: Schema['Selection']; data: Workspace }>()
  const [tick, reload] = useState(0),
    [message, notify] = useState(''),
    [error, fail] = useState('')
  const [sheet, open] = useState<Sheet>(null),
    [drawer, menu] = useState(false)
  const [fresh, setFresh] = useState(0)
  const [opened, select] = useState(linkedOpening)
  const [mobile, resize] = useState(() => matchMedia('(max-width: 1000px)').matches)
  const viewport = useRef<HTMLDivElement>(null)
  const data = state?.data
  const selected = data?.searches.find((s) => s.id === sel.search)
  const busy = active(selected) && sel.view === 'discover'
  const current = state?.selection === sel
  const ready = current || state?.selection.profile === sel.profile
  const jobs = data?.jobs ?? []
  const id = preparing ? undefined : (opened ?? (!mobile && current ? jobs[0]?.id : undefined))
  const refresh: Refresh = (patch) => {
    if (!patch) {
      reload((t) => t + 1)
      return
    }
    if (
      preparing &&
      ((patch.view && patch.view !== sel.view) ||
        (patch.profile !== undefined && patch.profile !== sel.profile))
    ) {
      if (!canLeave()) return
      setDirty(false)
      setLesson('')
    }
    update((s) => ({
      ...s,
      offset: 0,
      dueOnly: patch.view === undefined && patch.profile === undefined && !!s.dueOnly,
      newOnly: patch.search !== undefined ? false : !!s.newOnly,
      source: patch.search !== undefined ? '' : (s.source ?? ''),
      bucket: patch.search !== undefined && patch.search !== s.search ? 'all' : (s.bucket ?? 'all'),
      ...patch,
    }))
    if (!patch.profile || sel.view !== 'discover') select(null)
    menu(false)
    viewport.current?.scrollTo(0, 0)
  }
  function go(view: View) {
    if (view === 'training' && sel.view === 'training' && lesson) {
      if (!canLeave()) return
      setDirty(false)
      setLesson('')
    }
    refresh({ view, search: '', term: '' })
  }
  // Following a second shared link in this tab changes only the fragment.
  // Keep the address copyable without placing filters or names in it.
  const knownHash = useRef(location.hash)
  useEffect(() => {
    // A link may have arrived between rendering and subscribing to hashchange.
    // Never overwrite that navigation with the previous selection.
    if (knownHash.current !== location.hash) return
    const ids = new URLSearchParams()
    if (sel.search) ids.set('search', sel.search)
    if (sel.profile) ids.set('profile', sel.profile)
    if (sel.source && linkedSource(sel.source)) ids.set('source', sel.source)
    if (opened && !preparing) ids.set('opening', opened)
    if (preparing) ids.set('view', sel.view)
    if (sel.view === 'training' && track !== 'coding') ids.set('track', track)
    if (sel.view === 'training' && lesson) ids.set('lesson', lesson)
    const hash = ids.size ? '#' + ids.toString() : ''
    if (location.hash !== hash) history.replaceState(null, '', location.pathname + location.search + hash)
    knownHash.current = location.hash
  }, [sel.search, sel.profile, sel.source, sel.view, opened, lesson, track])
  useEffect(() => {
    const follow = () => {
      if (knownHash.current === location.hash) return
      if (!canLeave()) {
        history.replaceState(null, '', location.pathname + location.search + knownHash.current)
        return
      }
      knownHash.current = location.hash
      setDirty(false)
      setLesson(linkedLesson())
      setTrack(linkedTrack())
      update(linkedSearch())
      menu(false)
      open(null)
      select(linkedOpening())
      setFresh((v) => v + 1)
      viewport.current?.scrollTo(0, 0)
    }
    window.addEventListener('hashchange', follow)
    follow()
    return () => window.removeEventListener('hashchange', follow)
  }, [dirty])
  useEffect(() => {
    const abort = new AbortController()
    const timer = setTimeout(
      () => {
        void api
          .workspace(sel, abort.signal)
          .then((data) => {
            if (!abort.signal.aborted) {
              render({ selection: sel, data })
              fail('')
            }
          })
          .catch((e: unknown) => {
            if (!abort.signal.aborted) fail(reason(e))
          })
      },
      sel.term ? 160 : 0,
    )
    return () => {
      clearTimeout(timer)
      abort.abort()
    }
  }, [sel, tick])
  useEffect(() => {
    if (!busy || !current || !state) return
    const run = state.data.progress?.run
    const abort = new AbortController()
    // Use the last published page while this run advances. Only a terminal
    // or replaced run needs a fresh result set. A failed poll also falls
    // back to the workspace so a stale tab can recover after a deployment.
    const resync = () => {
      if (!abort.signal.aborted) reload((v) => v + 1)
    }
    const timer = setTimeout(() => {
      if (!run) return resync()
      void api
        .progress({ run }, abort.signal)
        .then(({ progress, boards }) => {
          if (abort.signal.aborted) return
          if (!progress || progress.run !== run) return resync()
          render((previous) => {
            if (previous !== state) return previous
            const searches = state.data.searches.map((s): Search =>
              s.id === sel.search ? { ...s, status: progress.stage === 'queued' ? 'queued' : 'running' } : s,
            )
            return { selection: sel, data: { ...state.data, searches, progress, boards } }
          })
        })
        .catch(resync)
    }, 1500)
    return () => {
      clearTimeout(timer)
      abort.abort()
    }
  }, [busy, current, sel, state])
  useEffect(() => {
    if (!message) return
    const timer = setTimeout(() => notify(''), 3200)
    return () => clearTimeout(timer)
  }, [message])
  useEffect(() => {
    const screen = matchMedia('(max-width: 1000px)')
    const change = () => {
      resize(screen.matches)
      menu(false)
    }
    screen.addEventListener('change', change)
    return () => screen.removeEventListener('change', change)
  }, [])
  useEffect(() => {
    function key(e: KeyboardEvent) {
      if (document.querySelector('dialog[open]')) return
      if (e.key === 'Escape') {
        menu(false)
        select(null)
      }
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  }, [])
  useEffect(() => {
    document.title = titles[sel.view] + ' · Jobs'
  }, [sel.view])
  // A background refresh must not unmount an editor and discard its draft.
  if (!data || !ready || (error && !preparing))
    return (
      <main className="loading full">
        {error ? (
          <>
            <ErrorNote message={error} />
            <button
              className="button"
              onClick={() => {
                fail('')
                reload((v) => v + 1)
              }}
            >
              Retry
            </button>
            <button
              className="text"
              onClick={() => {
                fail('')
                refresh(starting)
              }}
            >
              Return to Explore
            </button>
          </>
        ) : (
          <Spinner />
        )}
      </main>
    )
  const profile = data.profile?.candidate
  const pinned = data.searches.filter((s) => s.pinned)
  const show = (s: Sheet) => {
    menu(false)
    open(s)
  }
  const personNeeded = !profile && sel.view !== 'discover'
  const mobileDetail = Boolean(mobile && id && current)
  const count = (view: View) =>
    view === 'shortlist' || view === 'pipeline' || view === 'review' ? data.counts[view] : 0
  const newUser = !data.profiles.length
  const noJobs = !jobs.length && !busy && current
  const bucket = sel.bucket ?? 'all'
  const filtered = !!sel.term || !!sel.source || !!sel.newOnly || !!sel.dueOnly || bucket !== 'all'
  const recent = data.searches.filter((s) => !s.pinned).slice(0, 4)
  return (
    <div className="shell">
      {drawer && <button className="veil" aria-label="Close navigation" onClick={() => menu(false)} />}
      <aside className={'rail' + (drawer ? ' shown' : '')} inert={mobile && !drawer}>
        <header className="brand">
          <img src="/mark.svg" width="32" height="32" alt="" />
          Jobs
          <button aria-label="Hide navigation" className="icon mobile" onClick={() => menu(false)}>
            <X />
          </button>
        </header>
        <nav aria-label="Workspace">
          {navigation.map(([v, title, icon]) => (
            <button
              key={v}
              className={sel.view === v && sel.source !== 'manual' ? 'here' : ''}
              aria-current={sel.view === v && sel.source !== 'manual' ? 'page' : undefined}
              onClick={() => go(v)}
            >
              {icon}
              {title}
              {count(v) > 0 && <b>{count(v)}</b>}
            </button>
          ))}
          <button
            onClick={() => refresh({ view: 'discover', search: '', term: '', source: 'manual' })}
            className={sel.source === 'manual' ? 'here' : ''}
          >
            <NotebookPen />
            Added by you
          </button>
          <button onClick={() => show('people')}>
            <UsersRound />
            Profiles
          </button>
        </nav>
        <div className="divider" />
        <section className="saved">
          <header>
            <h4>Saved searches</h4>
            <button
              className="icon"
              aria-label="Create search"
              onClick={() => {
                go('discover')
                setFresh((v) => v + 1)
                requestAnimationFrame(() =>
                  document.querySelector<HTMLInputElement>('.searchBar input')?.focus(),
                )
              }}
            >
              <Plus />
            </button>
          </header>
          {pinned.length === 0 && <p>Save a search to revisit it here.</p>}
          <nav aria-label="Saved searches">
            {pinned.map((s) => (
              <button
                className={sel.search === s.id ? 'here' : ''}
                key={s.id}
                onClick={() => refresh({ search: s.id, view: 'discover', term: '' })}
              >
                <SearchIcon />
                <span>
                  {s.criteria.name || s.criteria.role}
                  {s.criteria.location && <small>{s.criteria.location}</small>}
                </span>
                {active(s) && <Spinner />}
              </button>
            ))}
          </nav>
          {recent.length > 0 && (
            <>
              <h4>Recent</h4>
              <nav aria-label="Recent searches">
                {recent.map((s) => (
                  <button
                    key={s.id}
                    className={s.id === sel.search ? 'here' : ''}
                    onClick={() => refresh({ search: s.id, view: 'discover', term: '' })}
                  >
                    <SearchIcon />
                    <span>{s.criteria.name || s.criteria.role}</span>
                  </button>
                ))}
              </nav>
            </>
          )}
        </section>
        <div className="account">
          <button className="activity" onClick={() => show('system')}>
            <Activity />
            Activity
          </button>
          <button className="person" onClick={() => show('people')}>
            <span className="avatar">{profile ? initials(profile.name) : <Globe2 />}</span>
            <span>
              {profile?.name ?? 'Explore'}
              <small>{profile ? 'Switch profile' : 'Choose a profile'}</small>
            </span>
            <ChevronsUpDown />
          </button>
        </div>
      </aside>
      <main className="main" inert={drawer || mobileDetail}>
        <div className="mobileTop">
          <button className="icon" aria-label="Open navigation" onClick={() => menu(true)}>
            <Menu />
          </button>
          <span>
            <img src="/mark.svg" alt="" />
            Jobs
          </span>
          <button
            aria-label="Select profile"
            title={profile?.name}
            className="avatar"
            onClick={() => show('people')}
          >
            <UserRound />
          </button>
        </div>
        <div className="page" ref={viewport}>
          <section className={'mast' + (sel.view === 'discover' ? ' discover' : '')}>
            {sel.view === 'discover' && <Landscape />}
            <header>
              <div>
                <h1>{titles[sel.view]}</h1>
                <p>{subheads[sel.view]}</p>
              </div>
              {preparing ? (
                <button className="button add" onClick={() => show(newUser ? 'new' : 'people')}>
                  <UserRound />
                  {profile?.name ?? 'Choose profile'}
                </button>
              ) : (
                <button className="button add" onClick={() => show('add')}>
                  <Plus />
                  Add job
                </button>
              )}
            </header>
            {preparing && error && (
              <div className="actions">
                <ErrorNote message={error} />
                <button className="text" onClick={() => refresh()}>
                  Retry refresh
                </button>
              </div>
            )}
            {sel.view === 'discover' && (
              <SearchBox
                euresSource={euresFilter(sel.source)}
                portfolioSource={portfolioFilter(sel.source)}
                key={sel.search + '-' + (selected?.rev ?? 0) + '-' + fresh}
                current={selected}
                data={data}
                refresh={refresh}
                notice={notify}
              />
            )}
          </section>
          {sel.view === 'career' || sel.view === 'training' ? (
            data.profile ? (
              <Suspense
                fallback={
                  <div className="loading">
                    <Spinner />
                    Loading…
                  </div>
                }
              >
                {sel.view === 'career' ? (
                  <Career
                    key={sel.profile}
                    profile={data.profile}
                    data={data}
                    refresh={refresh}
                    notice={notify}
                    setDirty={setDirty}
                  />
                ) : (
                  <Training
                    key={sel.profile + track}
                    track={track}
                    selectTrack={(value) => {
                      setTrack(value)
                      viewport.current?.scrollTo(0, 0)
                    }}
                    profile={data.profile}
                    ai={data.features.ai}
                    lessonID={lesson}
                    selectLesson={(key) => {
                      setLesson(key)
                      viewport.current?.scrollTo(0, 0)
                    }}
                    notice={notify}
                    setDirty={setDirty}
                  />
                )}
              </Suspense>
            ) : (
              <div className="empty">
                <UsersRound />
                <h2>{newUser ? 'Create your first profile' : 'Choose a candidate'}</h2>
                <p>
                  {sel.view === 'career'
                    ? 'CV editions, LinkedIn drafts and PDFs belong to one person.'
                    : 'Each person has a separate study plan, practice history and review schedule.'}
                </p>
                <button className="button primary" onClick={() => show(newUser ? 'new' : 'people')}>
                  {newUser ? 'Create profile' : 'Choose profile'}
                </button>
              </div>
            )
          ) : (
            <div className="results">
              <header className="resultBar">
                <div>
                  <h2>
                    {sel.view === 'discover'
                      ? sel.search
                        ? 'Search results'
                        : sel.source === 'manual'
                          ? 'Added by you'
                          : sel.source
                            ? data.network
                              ? 'Portfolio jobs'
                              : 'Board jobs'
                            : 'All jobs'
                      : 'Jobs'}
                  </h2>
                  {current && !busy && <b>{data.total}</b>}
                  {current && selected && !busy && <small>{timeAgo(selected.started)}</small>}
                </div>
                <div className="tools">
                  {sel.view === 'shortlist' && (
                    <button className="text" onClick={() => go('dismissed')}>
                      Dismissed
                    </button>
                  )}
                  {(data.total > 0 || sel.term) && (
                    <label className="quick">
                      <SearchIcon />
                      <input
                        type="search"
                        maxLength={1200}
                        title='Use "quoted phrases", =words, field names, AND, OR or NOT'
                        aria-label="Filter results"
                        placeholder={mobile ? 'Filter' : 'Filter results'}
                        value={sel.term}
                        onChange={(e) => refresh({ term: e.target.value })}
                      />
                    </label>
                  )}
                  <button className="icon" aria-label="Reload results" onClick={() => refresh()}>
                    <RefreshCw />
                  </button>
                </div>
              </header>
              {current && busy && selected && data.progress && (
                <SearchProgress
                  snapshot={data.progress}
                  search={selected}
                  boards={data.boards}
                  previous={jobs.length > 0}
                />
              )}
              {selected && (data.total > 0 || filtered) && (
                <div className="groups" role="group" aria-label="Filter by match">
                  {boundarySchemas.Card.properties.bucket.enum.map((v) => (
                    <button
                      key={v}
                      aria-label={groups[v]}
                      aria-pressed={bucket === v}
                      onClick={() => refresh({ bucket: v })}
                    >
                      {mobile ? smallGroups[v] : groups[v]}
                    </button>
                  ))}
                </div>
              )}
              {current && selected && data.boards.length > 0 && (
                <BoardChecks
                  key={selected.id}
                  boards={data.boards}
                  search={selected}
                  newOnly={!!sel.newOnly}
                  refresh={refresh}
                  sync={data.features.sync}
                />
              )}
              {sel.source && (
                <div className="watchSummary">
                  {euresFilter(sel.source) ? (
                    <EuresCoverage
                      sync={data.features.sync}
                      source={sel.source}
                      refresh={refresh}
                      boards={data.coverage ?? []}
                      topics={data.portalTopics ?? []}
                    />
                  ) : (
                    <span>
                      {sel.source === 'manual'
                        ? 'Added by you · excluded from job searches'
                        : data.network?.name ||
                          data.employer ||
                          data.searches
                            .flatMap((x) => x.criteria.boards)
                            .find((b) => b.provider + ':' + b.slug === sel.source)?.name ||
                          sel.source}
                    </span>
                  )}
                  <button className="text" onClick={() => refresh({ source: '' })}>
                    All boards
                  </button>
                </div>
              )}
              {sel.view === 'pipeline' && (data.counts.due > 0 || sel.dueOnly) && (
                <button
                  type="button"
                  className="hint statusAction"
                  aria-pressed={!!sel.dueOnly}
                  onClick={() => refresh({ dueOnly: !sel.dueOnly })}
                >
                  <CalendarClock aria-hidden="true" />
                  <span>
                    {data.counts.due.toLocaleString()} {data.counts.due === 1 ? 'follow-up' : 'follow-ups'}{' '}
                    due
                  </span>
                  <strong>
                    {sel.dueOnly ? 'Show pipeline' : 'Show due'} <ChevronRight aria-hidden="true" />
                  </strong>
                </button>
              )}
              {data.filterError ? (
                <p className="error" role="alert">
                  {data.filterError}
                </p>
              ) : personNeeded ? (
                <div className="empty">
                  <UsersRound />
                  <h2>Choose a candidate</h2>
                  <p>Each profile has its own shortlist, applications and review queue.</p>
                  <button className="button primary" onClick={() => show(newUser ? 'new' : 'people')}>
                    {newUser ? 'Create profile' : 'Choose profile'}
                  </button>
                </div>
              ) : noJobs && !opened ? (
                <div className="empty">
                  <div className="emptyMark">{sel.term || selected ? <SearchIcon /> : <Inbox />}</div>
                  <h2>
                    {filtered ? 'No matching jobs' : selected ? 'No results this time' : blank[sel.view]}
                  </h2>
                  {filtered ? (
                    <button
                      className="text"
                      onClick={() =>
                        refresh({ term: '', bucket: 'all', source: '', newOnly: false, dueOnly: false })
                      }
                    >
                      Clear filter
                    </button>
                  ) : sel.view === 'discover' ? (
                    <>
                      <p>
                        {selected
                          ? 'Try a broader title or remove the location filter.'
                          : data.features.sync
                            ? 'New listings appear as company boards are checked. See Board catalog for progress.'
                            : 'Automatic checks are off. Add a listing from a link or choose specific boards in Filters.'}
                      </p>
                      <div className="actions">
                        <button className="button" onClick={() => show('add')}>
                          <FilePlus2 />
                          Add from a link
                        </button>
                        {newUser && (
                          <button className="button" onClick={() => show('new')}>
                            <UserRound />
                            Create profile
                          </button>
                        )}
                      </div>
                    </>
                  ) : (
                    <button className="text" onClick={() => go('discover')}>
                      Discover jobs
                      <ChevronRight />
                    </button>
                  )}
                </div>
              ) : current && !jobs.length && busy && data.progress ? null : !current ||
                (!jobs.length && busy) ? (
                <div className="loading" role="status">
                  <Spinner />
                  Loading results…
                </div>
              ) : (
                <div className="split">
                  <section className="list" aria-label="Jobs">
                    {jobs.map((j) => (
                      <Row
                        key={j.id}
                        job={j}
                        search={!!selected}
                        select={() => select(j.id)}
                        selected={id === j.id}
                      />
                    ))}
                    {(sel.offset > 0 || data.total > 40) && (
                      <div className="pager">
                        <button
                          className="icon"
                          aria-label="Previous results"
                          disabled={!sel.offset}
                          onClick={() => refresh({ offset: Math.max(0, sel.offset - 40) })}
                        >
                          <ChevronLeft />
                        </button>
                        {sel.offset + 1}–{sel.offset + jobs.length} of {data.total}
                        <button
                          className="icon"
                          aria-label="Next results"
                          disabled={sel.offset + 40 >= data.total}
                          onClick={() => refresh({ offset: sel.offset + 40 })}
                        >
                          <ChevronRight />
                        </button>
                      </div>
                    )}
                  </section>
                  {!mobile && id && (
                    <Inspector
                      key={sel.profile + id}
                      id={id}
                      job={jobs.find((j) => j.id === id)}
                      inspect={select}
                      data={data}
                      refresh={() => refresh()}
                      notice={notify}
                      close={() => select(null)}
                      choose={() => show(newUser ? 'new' : 'people')}
                    />
                  )}
                </div>
              )}
            </div>
          )}
        </div>
        <nav className="bottom" aria-label="Mobile workspace">
          {navigation.map(([view, name, icon]) => (
            <button
              key={view}
              aria-label={name}
              className={sel.view === view ? 'here' : ''}
              onClick={() => go(view)}
            >
              {icon}
              {view === 'career' ? 'CV' : view === 'training' ? 'Training' : name}
            </button>
          ))}
        </nav>
      </main>
      {mobileDetail && id && (
        <div className="mobileDetail">
          <Inspector
            key={sel.profile + id}
            id={id}
            job={jobs.find((j) => j.id === id)}
            inspect={select}
            data={data}
            refresh={() => refresh()}
            notice={notify}
            close={() => select(null)}
            choose={() => show(newUser ? 'new' : 'people')}
          />
        </div>
      )}
      {(sheet === 'people' || sheet === 'new') && (
        <Profiles
          data={data}
          create={sheet === 'new'}
          returnView={preparing ? sel.view : 'discover'}
          refresh={refresh}
          notice={notify}
          close={() => open(null)}
        />
      )}
      {sheet === 'add' && (
        <ImportJob
          close={() => open(null)}
          saved={(id) => {
            open(null)
            refresh({ view: 'discover', term: '', search: '', source: 'manual' })
            select(id)
            notify('Listing saved')
          }}
        />
      )}
      {sheet === 'system' && <System data={data} refresh={refresh} close={() => open(null)} />}
      {message && (
        <div className="toast" role="status">
          <Check />
          {message}
        </div>
      )}
    </div>
  )
}
const root = document.getElementById('root')
if (root) createRoot(root).render(<Jobs />)
