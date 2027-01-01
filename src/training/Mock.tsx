import { useState } from 'react'
import { ArrowRight, CheckCircle2, Timer } from 'lucide-react'
import type { Schema } from '../model'
import { Modal } from '../ui'
import { coverage, skills } from './InterviewReview'

type Unit = Schema['UnitProgress']
type Track = Schema['TrackProgress']['track']
type Round = Pick<Unit, 'id' | 'attempts'>
export type Rounds = Round[]

function isRound(value: unknown): value is Round {
  return (
    typeof value === 'object' &&
    value !== null &&
    'id' in value &&
    typeof value.id === 'string' &&
    /^(sd|ai)-[a-z0-9-]{1,57}$/.test(value.id) &&
    'attempts' in value &&
    typeof value.attempts === 'number' &&
    Number.isSafeInteger(value.attempts) &&
    value.attempts >= 0
  )
}

// Session storage only holds the draw and starting counters. The same
// profile-scoped lesson records back both individual cases and mock rounds.
export function useRounds(profile: string, track: Track) {
  const key = 'jobs.mock.' + profile + '.' + track
  const [rounds, replace] = useState<Rounds>(() => {
    if (track === 'coding') return []
    try {
      const raw = sessionStorage.getItem(key)
      const value: unknown = raw && JSON.parse(raw)
      if (
        Array.isArray(value) &&
        value.length === 3 &&
        value.every(isRound) &&
        new Set(value.map((v) => v.id)).size === 3
      )
        return value
    } catch {
      // Storage can be disabled. Practice still works in memory.
    }
    return []
  })
  function setRounds(next: Rounds) {
    const minimal = next.map(({ id, attempts }) => ({ id, attempts }))
    replace(minimal)
    try {
      if (minimal.length) sessionStorage.setItem(key, JSON.stringify(minimal))
      else sessionStorage.removeItem(key)
    } catch {
      // Each rated attempt and saved draft still resides on the server.
    }
  }
  return { rounds, setRounds }
}

function pick(units: Unit[]) {
  return units[Math.floor(Math.random() * units.length)]
}
function draw(units: Unit[], role: string) {
  const rounds: Unit[] = []
  function take(prefer: (u: Unit) => boolean) {
    const remaining = units.filter((u) => !rounds.includes(u))
    const matches = remaining.filter(prefer)
    const specialty = matches.filter((u) => u.focus.includes(role))
    const unit = pick(specialty) ?? pick(matches) ?? pick(remaining)
    if (unit) rounds.push(unit)
  }
  take((u) => u.handsOn)
  take((u) => !u.handsOn && u.level !== 'advanced')
  take((u) => u.level === 'advanced')
  return rounds
}

export function MockDialog({
  units,
  title,
  role,
  start,
  close,
}: {
  units: Unit[]
  title: string
  role: string
  start: (first: string, rounds: Rounds) => void
  close: () => void
}) {
  const [multiRound, setMultiRound] = useState(false)
  const [drawn] = useState(() => draw(units, role))
  const enough = drawn.length === 3
  return (
    <Modal title="Mock interview" close={close}>
      <div className="body stack">
        <h3>
          {title} · {units.length} eligible {units.length === 1 ? 'case' : 'cases'}
        </h3>
        <div className="prepTabs" aria-label="Mock length" role="group">
          <button aria-pressed={!multiRound} onClick={() => setMultiRound(false)}>
            One case
          </button>
          <button aria-pressed={multiRound} disabled={!enough} onClick={() => setMultiRound(true)}>
            Three rounds
          </button>
        </div>
        {multiRound ? (
          <>
            <p>
              Practice three different cases from these filters. When available, the draw mixes
              implementation, discussion and an advanced challenge. Pause between rounds and compare your work
              after each rating.
            </p>
            <strong>
              {drawn.reduce((sum, u) => sum + u.minutes, 0)} min total ·{' '}
              {drawn.map((u) => u.minutes + ' min').join(' / ')}
            </strong>
            <small>
              The round order stays in this tab when browser storage is available. Drafts and rated attempts
              save to your profile.
            </small>
          </>
        ) : (
          <p>
            Draw one case from the current filters. Saved drafts stay out of the draw.{' '}
            {enough ? '' : 'Select at least three eligible cases to try a longer mock.'}
          </p>
        )}
        <p>
          Clarify the brief, estimate, explain your decisions and respond to a new constraint. Hints and
          explanations stay hidden until review. The timer starts with each case. You can pause it and time
          running out won’t submit your work.
        </p>
        <button
          className="button primary"
          disabled={!units.length}
          onClick={() => {
            const selected = multiRound ? drawn[0] : pick(units)
            if (selected) start(selected.id, multiRound ? drawn : [])
          }}
        >
          <Timer />
          Start mock
        </button>
      </div>
    </Modal>
  )
}

export function MockProgress({
  rounds,
  units,
  next,
  end,
}: {
  rounds: Rounds
  units: Unit[]
  next: (id: string) => void
  end: () => void
}) {
  const items = rounds.map((r) => units.find((u) => u.id === r.id))
  const completed = items.map((u, i) => !!u && u.attempts > (rounds[i]?.attempts ?? 0))
  const remaining = completed.indexOf(false)
  const active = items[remaining]
  const done = remaining === -1
  const minutes = items.reduce((sum, u, i) => sum + (u && !completed[i] ? u.minutes : 0), 0)
  return (
    <section className="nextPractice mockProgress" aria-label="Mock progress">
      <div className="prepBar">
        <strong className="practiceLabel">
          <Timer />
          {done
            ? 'Mock complete'
            : active
              ? 'Round ' + (remaining + 1) + ' of ' + rounds.length
              : 'Case unavailable'}
        </strong>
        <button className="text" onClick={end}>
          {done ? 'Back to lessons' : 'End set'}
        </button>
      </div>
      {active && <h2>{active.title}</h2>}
      <ol>
        {items.map((u, i) => (
          <li key={i}>
            {completed[i] ? <CheckCircle2 /> : <span>{i + 1}</span>}
            {completed[i] ? (
              <div>
                <strong>{u?.title}</strong>
                <small>
                  {coverage(u?.lastRubric)}
                  {skills
                    .filter((_, k) => u?.lastRubric?.[k] === 0)
                    .map((g) => ' · Revisit ' + g.name)
                    .join('')}
                </small>
              </div>
            ) : (
              <span>
                {u
                  ? (u.debug ? 'Debugging lab' : u.handsOn ? 'Coding lab' : 'Discussion') +
                    ' · ' +
                    u.minutes +
                    ' min'
                  : 'Unavailable'}
              </span>
            )}
          </li>
        ))}
      </ol>
      {active && (
        <div className="prepBar">
          <button className="button primary" onClick={() => next(active.id)}>
            {active.inProgress ? 'Resume' : 'Start'} round {remaining + 1}
            <ArrowRight />
          </button>
          <small>{minutes} min scheduled across remaining rounds</small>
        </div>
      )}
      {done && (
        <p>
          All three attempts are saved. Review dates follow your ratings. The results here show your latest
          self-assessment for each case.
        </p>
      )}
    </section>
  )
}
