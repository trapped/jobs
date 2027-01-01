import { lazy, Suspense, useEffect, useState } from 'react'
import {
  ArrowRight,
  BrainCircuit,
  BookOpen,
  Check,
  ChevronRight,
  Clock3,
  CodeXml,
  FlaskConical,
  ListRestart,
  Network,
  Search,
  Shuffle,
  Sigma,
  SlidersHorizontal,
  Timer,
} from 'lucide-react'
import { api } from '../api'
import { Load } from '../Preparation'
import { type Notice, type Person, type Schema } from '../model'
import { Choice, Modal, SourceLink, Spinner } from '../ui'
import { PatternQuiz } from './PatternQuiz'
import { MockDialog, MockProgress, useRounds, type Rounds } from './Mock'
import { when } from './SessionTools'
import { Reference, skills } from './InterviewReview'
import { hasSimulation } from './Simulations'
import './training.css'

const Practice = lazy(() => import('./Practice'))
const Interview = lazy(() => import('./Interview'))
type Track = Schema['TrackProgress']['track']
type Role = 'all' | 'applied' | 'research' | 'infrastructure' | 'evals'
const names = { coding: 'LeetCode', 'system-design': 'System design', ai: 'AI & LLMs' }
const icons = { coding: <CodeXml />, 'system-design': <Network />, ai: <BrainCircuit /> }
const roles: Record<Role, string> = {
  all: 'All AI roles',
  applied: 'Applied AI',
  research: 'Research engineer',
  infrastructure: 'ML infrastructure',
  evals: 'Eval engineering',
}
type Props = {
  track: Track
  selectTrack: (track: Track) => void
  profile: Person
  ai: boolean
  lessonID: string
  selectLesson: (id: string) => void
  notice: Notice
  setDirty: (value: boolean) => void
}
type Unit = Schema['UnitProgress']
type Level = Unit['level']
type Filter =
  'all' | 'due' | 'draft' | 'new' | 'practiced' | 'weak' | 'retry' | 'solved' | 'lab' | 'debug' | 'simulation'
type Filters = { level: Level | 'all'; filter: Filter; term: string; role: Role; skill: number }
const all: Filters = { level: 'all', filter: 'all', term: '', role: 'all', skill: -1 }
const levels: Level[] = ['beginner', 'intermediate', 'advanced']
const evalSummaries: Record<Level, string> = {
  beginner: 'Build a test set, label examples and define a pass rule.',
  intermediate: 'Calibrate a judge, grade retrieval and agent traces, and gate a release.',
  advanced: 'Plan experiments, test safety and audit long-running agents.',
}
const summaries: Record<Track, Record<Level, string>> = {
  coding: {
    beginner: 'Build the basics with loops, lookups, pointers, stacks and trees.',
    intermediate: 'Choose a pattern, reason about trade-offs and combine data structures.',
    advanced: 'Prove your approach and optimize graphs, searches and dynamic programs.',
  },
  'system-design': {
    beginner: 'Set requirements, estimate load and design a reliable read or write path.',
    intermediate: 'Partition data, order events and handle partial failures across services.',
    advanced: 'Defend a design through outages, GPU contention and live migrations.',
  },
  ai: {
    beginner: 'Measure quality, trace a training step and implement causal attention.',
    intermediate: 'Evaluate models, debug training and design inference and tool workflows.',
    advanced: 'Plan experiments and reason about scaling, kernels and post-training.',
  },
}
const labels: Record<Level, string> = {
  beginner: 'Beginner',
  intermediate: 'Intermediate',
  advanced: 'Advanced',
}
function due(unit: Unit, now: number) {
  return !!unit.due && Date.parse(unit.due) <= now
}
function nextLesson(units: Unit[], now: number) {
  const reviews = units.filter((u) => due(u, now)).sort((a, b) => a.due.localeCompare(b.due))
  const drafts = units.filter((u) => u.inProgress).sort((a, b) => b.updated.localeCompare(a.updated))
  const pending = units.filter((u) => u.due).sort((a, b) => a.due.localeCompare(b.due))
  return reviews[0] ?? drafts[0] ?? units.find((u) => !u.attempts) ?? pending[0]
}
function status(unit: Unit, now: number) {
  if (unit.inProgress) return 'Resume draft'
  if (due(unit, now)) return 'Review due'
  if (unit.due) return 'Review ' + when(unit.due)
  return ''
}
export default function Training(props: Props) {
  const { profile, lessonID, selectLesson, track, selectTrack } = props
  const [mockID, startMock] = useState('')
  const { rounds, setRounds } = useRounds(profile.id, track)
  const [last, complete] = useState<Completed>()
  const [filters, setFilters] = useState<Filters>(() =>
    lessonID.startsWith('ai-eval-') ? { ...all, role: 'evals' } : all,
  )
  function finish(lesson?: Schema['Lesson'], language?: Schema['TrainingWork']['language']) {
    startMock('')
    props.setDirty(false)
    complete({ id: lessonID, lesson, language })
    selectLesson('')
  }
  function choose(id: string, mock = false) {
    startMock(mock ? id : '')
    complete(undefined)
    selectLesson(id)
  }
  if (lessonID)
    return (
      <Suspense
        fallback={
          <div className="loading">
            <Spinner />
            Loading practice…
          </div>
        }
      >
        <Load
          key={lessonID}
          get={(signal) => api.lesson({ profile: profile.id, lesson: lessonID }, signal)}
          recovery={
            <button className="text" onClick={() => choose('')}>
              Study plan
            </button>
          }
        >
          {(initial) => {
            const session = {
              initial,
              ai: props.ai,
              profile: profile.id,
              notice: props.notice,
              setDirty: props.setDirty,
              done: finish,
              back: () => choose(''),
            }
            const round = rounds.findIndex((r) => r.id === lessonID && r.attempts === initial.attempts) + 1
            return initial.lesson.interview ? (
              <Interview
                {...session}
                data={initial.lesson.interview}
                mock={mockID === lessonID || round > 0}
                round={round}
              />
            ) : (
              <Practice {...session} />
            )
          }}
        </Load>
      </Suspense>
    )
  return (
    <Load key={track} get={(signal) => api.training(profile.id, signal, track)}>
      {(plan) => (
        <Plan
          plan={plan}
          rounds={rounds}
          setRounds={setRounds}
          track={track}
          selectTrack={selectTrack}
          choose={choose}
          completed={last}
          filters={filters}
          update={(patch) => setFilters((previous) => ({ ...previous, ...patch }))}
        />
      )}
    </Load>
  )
}
type Completed = {
  id: string
  lesson: Schema['Lesson'] | undefined
  language: Schema['TrainingWork']['language'] | undefined
}
function Plan({
  plan,
  rounds,
  setRounds,
  track,
  selectTrack,
  choose,
  completed,
  filters,
  update,
}: {
  plan: Schema['TrainingPlan']
  rounds: Rounds
  setRounds: (rounds: Rounds) => void
  track: Track
  selectTrack: (track: Track) => void
  choose: (id: string, mock?: boolean) => void
  completed: Completed | undefined
  filters: Filters
  update: (patch: Partial<Filters>) => void
}) {
  const { level, filter, term, role } = filters
  const coding = track === 'coding'
  const [mock, showMock] = useState(false)
  const [guide, showGuide] = useState(false)
  const [reference, showReference] = useState(false)
  const [quiz, setQuiz] = useState<Unit[]>()
  const [now, setNow] = useState(() => Date.parse(plan.now))
  useEffect(() => {
    const offset = Date.parse(plan.now) - Date.now()
    const timer = setInterval(() => setNow(Date.now() + offset), 15000)
    return () => clearInterval(timer)
  }, [plan.now])
  const units = plan.units
  const evals = units.filter((u) => u.focus.includes('evals'))
  const evalFocus = role === 'evals'
  const path = evalFocus
    ? evals
    : units.filter((u) => role === 'all' || !u.focus.length || u.focus.includes(role))
  const gaps = skills.map((_, i) => path.filter((u) => u.lastRubric?.[i] === 0).length)
  const skill = gaps[filters.skill] ? filters.skill : -1
  const scope = path.filter(
    (u) => (level === 'all' || level === u.level) && (skill < 0 || u.lastRubric?.[skill] === 0),
  )
  const dueCount = units.filter((u) => due(u, now)).length
  const attempted = path.filter((u) => u.attempts > 0).length
  const retained = path.filter((u) => u.streak >= 3).length
  const solved = units.filter((u) => u.leetcodeStatus === 'solved').length
  const labs = path.filter((u) => u.handsOn)
  const last = units.find((u) => u.id === completed?.id)
  const shown = scope.filter(
    (u) =>
      [
        u.title,
        u.topic,
        u.id.replaceAll('-', ' '),
        u.focus.includes('evals') ? 'evals evaluation engineering' : '',
      ]
        .join(' ')
        .toLowerCase()
        .includes(term.trim().toLowerCase()) &&
      (filter === 'all' ||
        (filter === 'due' && due(u, now)) ||
        (filter === 'draft' && u.inProgress) ||
        (filter === 'new' && !u.attempts && !u.inProgress) ||
        (filter === 'practiced' && u.attempts > 0) ||
        (filter === 'retry' && (u.leetcodeStatus === 'working' || u.leetcodeStatus === 'revisit')) ||
        (filter === 'solved' && u.leetcodeStatus === 'solved') ||
        (filter === 'lab' && u.handsOn) ||
        (filter === 'simulation' && hasSimulation(u.id)) ||
        (filter === 'debug' && u.debug) ||
        (filter === 'weak' && u.attempts > 0 && !u.streak)),
  )
  const next = nextLesson(shown, now)
  const available = shown.filter((u) => !u.inProgress)
  const options: Filter[] = ['all', 'due', 'draft', 'new', 'practiced', 'weak']
  return (
    <div className="prep trainingPlan">
      <div className="trainingTracks" role="group" aria-label="Training track">
        {plan.tracks.map((t) => {
          const count = t.track === track ? dueCount : t.due
          return (
            <button key={t.track} aria-pressed={t.track === track} onClick={() => selectTrack(t.track)}>
              {icons[t.track]}
              <strong>{names[t.track]}</strong>
              <small className={count ? 'trackDue' : ''}>
                {count ? count + ' due' : t.practiced + ' of ' + t.total}
              </small>
            </button>
          )
        })}
      </div>
      {last && (
        <div className="practiceReceipt" role="status">
          <Check />
          <p>
            <strong>{last.title}</strong> · Attempt saved. Next review {when(last.due)}.
          </p>
          {completed?.lesson?.interview && (
            <button className="text" onClick={() => showReference(true)}>
              <BookOpen />
              Read worked answer
            </button>
          )}
        </div>
      )}
      {reference && completed?.lesson?.interview && completed.language && (
        <Modal title={completed.lesson.title} close={() => showReference(false)}>
          <div className="body">
            <Reference
              lesson={completed.lesson}
              data={completed.lesson.interview}
              language={completed.language}
            />
          </div>
        </Modal>
      )}
      {evals.length > 0 && (role === 'all' || evalFocus) && (
        <section className="evalPath" aria-label="Eval engineering">
          <div>
            <h3 className="inline">
              <FlaskConical /> Eval engineering
            </h3>
            <p>
              {evals.length} cases · {evals.filter((u) => u.handsOn).length} code labs ·{' '}
              {evals.filter((u) => hasSimulation(u.id)).length} simulations
            </p>
          </div>
          <button className="button" onClick={() => update({ ...all, role: evalFocus ? 'all' : 'evals' })}>
            {evalFocus ? 'Back to all AI' : 'Practice evals'}
            {!evalFocus && <ArrowRight />}
          </button>
        </section>
      )}
      <div className="trainingTop">
        {rounds.length > 0 ? (
          <MockProgress
            rounds={rounds}
            units={units}
            next={(id) => choose(id, true)}
            end={() => setRounds([])}
          />
        ) : next ? (
          <section className="nextPractice">
            <div>
              <div className="practiceLabel">
                <BookOpen />
                {due(next, now)
                  ? 'Due for review'
                  : next.inProgress
                    ? 'Continue your draft'
                    : next.attempts
                      ? 'Next review'
                      : 'Up next'}
              </div>
              <h2>{next.title}</h2>
              <p>
                {next.topic} · {labels[next.level]} · {next.minutes} min
              </p>
            </div>
            <div className="nextActions">
              <button className="button primary" onClick={() => choose(next.id)}>
                {next.inProgress
                  ? 'Resume lesson'
                  : due(next, now)
                    ? 'Start review'
                    : next.attempts
                      ? 'Practice early'
                      : 'Start lesson'}
                <ArrowRight />
              </button>
              {!coding && (
                <button className="text" disabled={!available.length} onClick={() => showMock(true)}>
                  <Timer />
                  Mock interview
                </button>
              )}
            </div>
          </section>
        ) : (
          <div className="nextPractice">
            <div>
              <ListRestart />
              <h2>{filter === 'due' ? 'No reviews due here' : 'No lessons match'}</h2>
            </div>
            <button className="button" onClick={() => update({ ...all, role })}>
              {role === 'all' ? 'Show the full course' : 'Show the full path'}
            </button>
          </div>
        )}
        <section className="planProgress" aria-label="Course progress">
          <header className="prepBar">
            <h2>Your progress</h2>
            <button className="text" disabled={!shown.length} onClick={() => setQuiz(shown)}>
              <Shuffle />
              Pattern quiz
            </button>
            <button className="text" onClick={() => showGuide(true)}>
              How it works
            </button>
          </header>
          <div className="progressTrack">
            <div style={{ width: (100 * attempted) / (path.length || 1) + '%' }} />
          </div>
          <div className="courseStats">
            <div>
              <strong>
                {attempted} / {path.length}
              </strong>
              <small>Practiced</small>
            </div>
            <button onClick={() => update({ ...all, role, filter: 'due' })}>
              <strong>{path.filter((u) => due(u, now)).length}</strong>
              <small>Due now</small>
            </button>
            <div>
              <strong>{retained}</strong>
              <small>Retained</small>
            </div>
            {coding ? (
              <button onClick={() => update({ ...all, filter: 'solved' })}>
                <strong>{solved}</strong>
                <small>LeetCode solved</small>
              </button>
            ) : (
              <button onClick={() => update({ ...all, role, filter: 'lab' })}>
                <strong>
                  {labs.filter((u) => u.attempts).length} / {labs.length}
                </strong>
                <small>Code labs</small>
              </button>
            )}
          </div>
        </section>
      </div>
      {!coding && gaps.some(Boolean) && (
        <section className="practiceGaps" aria-label="Skills to revisit">
          <div>
            <h3>Skills to revisit</h3>
            <p>
              {skills[skill]?.tip ?? 'Filter by the points you marked as missed on each case’s last attempt.'}
            </p>
          </div>
          <div className="actions">
            {skills.map((s, i) =>
              gaps[i] ? (
                <button
                  key={i}
                  className="button"
                  aria-pressed={i === skill}
                  onClick={() => update({ ...all, role, skill: skill === i ? -1 : i })}
                >
                  {i === skill && <Check />}
                  {s.name} · {gaps[i]}
                </button>
              ) : null,
            )}
          </div>
        </section>
      )}
      <div className="prepBar courseFilters">
        <div className="prepTabs" role="group" aria-label="Course level">
          <button aria-pressed={level === 'all'} onClick={() => update({ level: 'all' })}>
            All
          </button>
          {levels.map((l) => (
            <button key={l} aria-pressed={level === l} onClick={() => update({ level: l })}>
              {labels[l]}
            </button>
          ))}
        </div>
        <div className="actions">
          {track === 'ai' && (
            <Choice
              label="Role focus"
              value={role}
              options={['all', 'applied', 'research', 'infrastructure', 'evals']}
              labels={roles}
              onChange={(role) => update({ role, skill: -1 })}
            />
          )}
          <label className="lessonSearch">
            <Search />
            <input
              type="search"
              aria-label="Find a lesson"
              value={term}
              onChange={(event) => update({ term: event.target.value })}
              placeholder="Search"
            />
          </label>
          <Choice
            label="Show"
            value={filter}
            onChange={(filter) => update({ filter })}
            options={coding ? [...options, 'retry', 'solved'] : [...options, 'lab', 'debug', 'simulation']}
            labels={{
              all: 'All lessons',
              due: 'Due now',
              draft: 'Drafts',
              new: 'Not started',
              practiced: 'Practiced',
              weak: 'Needs work',
              retry: 'LeetCode to retry',
              solved: 'LeetCode solved',
              lab: 'With code labs',
              debug: 'Debugging labs',
              simulation: 'Simulations',
            }}
          />
        </div>
      </div>
      {role !== 'all' && (
        <p className="roleNote">
          {evalFocus
            ? 'Build an eval from scratch, find failure modes and defend a release decision.'
            : roles[role] + ' includes shared foundations and role-specific cases.'}{' '}
          Showing {shown.length} of {path.length} lessons in this path.
        </p>
      )}
      {levels.map((l, i) => {
        const items = shown.filter((u) => u.level === l)
        const group = path.filter((u) => u.level === l)
        return (
          items.length > 0 && (
            <section key={l} className="levelGroup" aria-label={labels[l] + ' lessons'}>
              <header>
                <div>
                  <h2>
                    <span>{i + 1}</span> {labels[l]}
                  </h2>
                  <p>{evalFocus ? evalSummaries[l] : summaries[track][l]}</p>
                </div>
                <small>
                  {group.filter((u) => u.attempts > 0).length} / {group.length} practiced
                </small>
              </header>
              <div className="unitList">
                {items.map((u) => (
                  <button className="unitRow" key={u.id} onClick={() => choose(u.id)}>
                    <span className={'unitIndex' + (u.streak > 0 ? ' complete' : '')}>
                      {u.streak > 0 ? <Check /> : String(path.indexOf(u) + 1).padStart(2, '0')}
                    </span>
                    <span className="unitName">
                      <strong>{u.title}</strong>
                      <small>
                        {u.topic}
                        {hasSimulation(u.id) && (
                          <span className="labLabel">
                            <SlidersHorizontal /> Simulation
                          </span>
                        )}
                        {!coding && u.handsOn && (
                          <span className="labLabel">
                            <CodeXml /> {u.debug ? 'Debugging lab' : 'Code lab'}
                          </span>
                        )}
                        {u.leetcodeStatus &&
                          ' · LeetCode ' +
                            (u.leetcodeStatus === 'solved'
                              ? 'solved'
                              : u.leetcodeStatus === 'working'
                                ? 'in progress'
                                : 'to retry')}
                      </small>
                    </span>
                    <span className={'unitStatus' + (due(u, now) ? ' due' : '')}>
                      {status(u, now)}
                      {u.attempts > 0 && (
                        <small>
                          {u.attempts} {u.attempts === 1 ? 'attempt' : 'attempts'} ·{' '}
                          {u.streak >= 3 ? 'Retained' : u.streak + ' clean'}
                        </small>
                      )}
                    </span>
                    <span className="unitTime">
                      <Clock3 />
                      {u.minutes} min
                    </span>
                    <ChevronRight />
                  </button>
                ))}
              </div>
            </section>
          )
        )
      })}
      {quiz && <PatternQuiz units={quiz} choose={choose} close={() => setQuiz(undefined)} />}
      {mock && (
        <MockDialog
          title={role === 'all' ? names[track] : roles[role]}
          units={available}
          role={role}
          close={() => showMock(false)}
          start={(id, items) => {
            setRounds(items)
            choose(id, true)
          }}
        />
      )}
      {guide && (
        <Modal title="How training works" close={() => showGuide(false)}>
          <div className="body stack">
            {coding ? (
              <>
                <h3 className="inline">
                  <BookOpen />
                  Learn one pattern
                </h3>
                <p>
                  Start at the beginning or select a level. Study the example one step at a time. Predict the
                  next step before revealing it and explain the checkpoint in your own words.
                </p>
                <h3 className="inline">
                  <Shuffle />
                  Choose the approach
                </h3>
                <p>
                  Filter the lessons and open Pattern quiz for up to five new scenarios. Choose a strategy
                  before the topic is revealed. Check the explanation, retry missed questions or open a
                  lesson. Quiz results last only for this session and leave your review dates unchanged.
                </p>
                <h3 className="inline">
                  <CodeXml />
                  Practice from memory
                </h3>
                <p>
                  Implement solve in Python or JavaScript. Run the tests on your device. Reveal one hint when
                  stuck. Take notes on the first mistake, then try the follow-up on LeetCode. Record your
                  result in the LeetCode log. The solved count comes from your entries.
                </p>
              </>
            ) : (
              <>
                <h3 className="inline">
                  <BookOpen />
                  Practice a case
                </h3>
                <p>
                  Learn from the example or start a timed mock. Ask clarifying questions before opening the
                  constraints. Show your math, explain your trade-offs and plan a test. Some cases include a
                  local Python or JavaScript lab. In a debugging lab, reproduce a failure and repair the
                  provided code. Choose Simulations under Show to find interactive examples in Learn. Use
                  Pattern quiz for a short recall round.
                </p>
                <h3 className="inline">
                  <Check />
                  Review your reasoning
                </h3>
                <p>
                  Respond to the follow-up, then check your answer against four criteria. The estimate,
                  checkpoint and lab have automatic checks. You assess the discussion, optionally with an AI
                  critique. For a clean attempt, cover all four criteria and get both the estimate and
                  checkpoint right on your first try. A repeat brings a different estimate and follow-up.
                </p>
                {track === 'ai' && (
                  <>
                    <h3 className="inline">
                      <BrainCircuit />
                      Prepare for AI lab interviews
                    </h3>
                    <p>
                      Choose a role focus to combine the foundations with applied work, research or
                      infrastructure. Choose Eval engineering for a dedicated sequence from writing test cases
                      to auditing autonomous agents. Practice in the interactive examples, then try a timed
                      mock with the same filters. These are original cases. Interview formats vary. Follow the
                      specific tool rules you receive.
                    </p>
                    <div className="actions">
                      <SourceLink url="https://openai.com/interview-guide/">
                        OpenAI interview guide
                      </SourceLink>
                      <SourceLink url="https://www.anthropic.com/careers">Anthropic interviews</SourceLink>
                      <SourceLink url="https://www.anthropic.com/candidate-ai-guidance">
                        AI use during hiring
                      </SourceLink>
                      <SourceLink url="https://deepmind.google/careers/">Google DeepMind careers</SourceLink>
                    </div>
                  </>
                )}
              </>
            )}
            <h3 className="inline">
              <ListRestart />
              Space out reviews
            </h3>
            <p>
              Again brings the lesson back in 10 minutes. Hard schedules it for tomorrow. For Good or Easy,
              pass every test, answer the checkpoint on the first try and work without hints or solutions. A
              first clean solve comes back in two or four days. Later intervals grow up to 90 days.
            </p>
            <h3 className="inline">
              <Sigma />
              Measure retention
            </h3>
            <p>
              Three consecutive clean solves on scheduled attempts count as retained. Early extra practice
              cannot raise the streak. A lapse or guided solve starts it over. Use Needs work to find these
              lessons. A saved draft never changes the schedule.
            </p>
          </div>
        </Modal>
      )}
    </div>
  )
}
