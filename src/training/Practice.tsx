import { useEffect, useState } from 'react'
import {
  ArrowLeft,
  ArrowRight,
  BookOpen,
  BookOpenCheck,
  Check,
  ChevronDown,
  Clock3,
  CodeXml,
  History,
  Save,
  Sparkles,
} from 'lucide-react'
import { api } from '../api'
import { Feedback } from '../Preparation'
import type { Schema } from '../model'
import { ErrorNote, Field, Spinner, useTask } from '../ui'
import { Checkpoint, Learn, Problem } from './Learn'
import { LeetCodeLog } from './LeetCodeLog'
import { Countdown, ReviewButtons, when, type SessionProps } from './SessionTools'
import { starter, useWorkbench } from './Workbench'
import type { Language } from './runtime'

type Work = Schema['TrainingWork']
type Rating = Schema['TrainingInput']['rating']
type Page = 'learn' | 'problem' | 'history'
export default function Practice({ initial, profile, ai, notice, setDirty, done, back }: SessionProps) {
  const { lesson, history } = initial
  const original: Work = initial.draft ?? {
    language: initial.language,
    code: starter(lesson, initial.language),
    notes: '',
    hints: 0,
    solution: false,
    coached: false,
    missed: false,
    answer: -1,
    passed: -1,
  }
  const [rev, updateRev] = useState(initial.rev)
  const [saved, remember] = useState(original)
  const [work, set] = useState(original)

  const [page, go] = useState<Page>(history.length || initial.draft ? 'problem' : 'learn')
  const [question, ask] = useState('')
  const [feedback, review] = useState<{ code: string; language: Language; value: Schema['Feedback'] }>()
  const [readPast, showPast] = useState(-1)
  const [log, saveLog] = useState<Pick<Schema['LeetCodeRecord'], 'rev' | 'work'> | undefined>(
    initial.leetcodeLog,
  )
  const [showLog, toggleLog] = useState(false)
  const [logDirty, markLog] = useState(false)
  const save = useTask(),
    coach = useTask()
  const dirty = work !== saved
  const guided = work.hints > 0 || work.solution || work.coached || work.missed
  const attempted =
    guided ||
    work.answer >= 0 ||
    !!work.notes.trim() ||
    (!!work.code.trim() && work.code !== starter(lesson, work.language))
  const passed = work.passed === lesson.tests.length
  const clean = passed && !guided && work.answer === lesson.check.correct

  const key = { profile, lesson: lesson.id }

  useEffect(() => setDirty(dirty || logDirty), [dirty, logDirty, setDirty])

  const change = (patch: Partial<Work>) => {
    set((prev) => ({ ...prev, ...patch }))
    save.clear()
  }
  const { currentCode, resultText, reset, blocked, codeEditor } = useWorkbench(
    lesson,
    work,
    change,
    save.pending || coach.pending,
    coach.clear,
  )
  function record(rating: Rating) {
    save.run(async () => {
      const receipt = await api.saveTraining({ ...key, work, rev, rating })
      if (rating === 'draft') {
        remember(work)
        updateRev(receipt.rev)
        notice('Training draft saved')
      } else done()
    })
  }
  function request(action: 'hint' | 'review') {
    coach.run(async () => {
      const reply = await api.coach({
        ...key,
        action,
        question,
        language: work.language,
        code: work.code,
        testResult: resultText,
      })
      if (currentCode.current !== work.code) return
      if (action === 'hint' || !passed) change({ coached: true })
      review({ code: work.code, language: work.language, value: reply })
    })
  }

  function answerCheckpoint(answer: number) {
    change({ answer, missed: work.missed || (work.answer < 0 && answer !== lesson.check.correct) })
  }
  function checkpoint() {
    go(history.length ? 'problem' : 'learn')
    requestAnimationFrame(() => document.getElementById('checkpoint')?.scrollIntoView({ block: 'center' }))
  }
  function switchPage(dest: Page) {
    go(dest)
    if (matchMedia('(max-width:780px)').matches)
      document.getElementById('practiceTabs')?.scrollIntoView({ block: 'start' })
  }
  return (
    <div className="prep lessonPractice">
      <div className="prepBar">
        <button
          className="text"
          disabled={save.pending}
          onClick={() => {
            if (!dirty || window.confirm('Leave without saving this attempt?')) {
              setDirty(false)
              back()
            }
          }}
        >
          <ArrowLeft />
          Study plan
        </button>
        <div className="actions">
          <Countdown minutes={lesson.minutes} />
          <button className="button" disabled={blocked || !dirty} onClick={() => record('draft')}>
            {save.pending ? <Spinner /> : dirty ? <Save /> : <Check />}
            {!dirty && ((rev > 0 && initial.draft) || rev !== initial.rev) ? 'Draft saved' : 'Save draft'}
          </button>
        </div>
      </div>
      <header className="lessonHead">
        <div>
          <p>
            {lesson.level} · {lesson.minutes} min
            {initial.attempts > 0 ? ' · Attempt ' + (initial.attempts + 1) : ''}
          </p>
          <h2>{lesson.title}</h2>
        </div>
        <div className="stack lessonMeta">
          {initial.due && <small>Scheduled for {when(initial.due)}</small>}
          <button className="text" disabled={save.pending} onClick={() => toggleLog(true)}>
            <BookOpenCheck />
            LeetCode log
          </button>
        </div>
      </header>
      <div className="practiceGrid" inert={save.pending}>
        <div className="lessonLeft">
          <div className="prepTabs" id="practiceTabs" role="group" aria-label="Lesson steps">
            <button aria-pressed={page === 'learn'} onClick={() => switchPage('learn')}>
              <BookOpen />
              Learn
            </button>
            <button aria-pressed={page === 'problem'} onClick={() => switchPage('problem')}>
              <CodeXml />
              Problem
            </button>
            <button aria-pressed={page === 'history'} onClick={() => switchPage('history')}>
              <History />
              History
            </button>
          </div>
          {page === 'learn' ? (
            <Learn
              lesson={lesson}
              answer={work.answer}
              choose={answerCheckpoint}
              practice={() => switchPage('problem')}
              language={work.language}
            />
          ) : page === 'problem' ? (
            <>
              {history.length > 0 && (
                <div className="lessonText recallCheck">
                  <Checkpoint q={lesson.check} answer={work.answer} choose={answerCheckpoint} />
                </div>
              )}
              <Problem
                lesson={lesson}
                hints={work.hints}
                more={() => change({ hints: work.hints + 1 })}
                solution={work.solution}
                reveal={() => change({ solution: true })}
                language={work.language}
              />
            </>
          ) : (
            <div className="stack lessonText">
              <h3>Previous attempts</h3>
              {history.length ? (
                <p className="muted">
                  Last {history.length} of {initial.attempts}. Reading a previous solution makes this attempt
                  guided.
                </p>
              ) : (
                <p>
                  Rate an attempt to see your notes, results and solution here. Saving a draft keeps your
                  place without starting the review schedule.
                </p>
              )}
              {history.map((h, i) => (
                <div className="stack attemptHistory" key={h.recorded}>
                  <header>
                    <h4>
                      {h.rating} · {h.work.language}
                    </h4>
                    <small>{when(h.recorded)}</small>
                  </header>
                  <small>
                    {h.work.passed < 0
                      ? 'No test run'
                      : h.work.passed + ' of ' + lesson.tests.length + ' tests passed'}{' '}
                    · {h.work.hints} hints{h.work.coached ? ' · AI help' : ''}
                    {h.work.missed ? ' · Checkpoint missed' : ''}
                    {h.work.solution ? ' · Solution viewed' : ''}
                  </small>
                  {h.work.notes && <p className="preserve">{h.work.notes}</p>}
                  {readPast === i ? (
                    <>
                      <pre>{h.work.code}</pre>
                      <div className="actions">
                        <button
                          className="button"
                          disabled={blocked}
                          onClick={() => reset(h.work.language, h.work.code)}
                        >
                          Load into editor
                        </button>
                        <button className="text" onClick={() => showPast(-1)}>
                          Hide code
                        </button>
                      </div>
                    </>
                  ) : (
                    <button
                      className="text"
                      onClick={() => {
                        change({ solution: true })
                        showPast(i)
                      }}
                    >
                      Show previous code
                    </button>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
        <div className="stack workArea">
          {codeEditor}
          <details className="prepDisclosure coach">
            <summary>
              <span className="inline">
                <Sparkles />
                AI help &amp; review
              </span>
              <ChevronDown />
            </summary>
            <div className="stack">
              {ai ? (
                <>
                  <p className="muted">
                    Send the problem, language, code, question and latest test summary through Bifrost. Keep
                    sensitive data out. Hints and reviews before passing count as guided practice.
                  </p>
                  <Field
                    label="Question for the coach"
                    value={question}
                    onChange={ask}
                    max={1000}
                    placeholder="Why does the empty case fail?"
                    rows={2}
                  />
                  <div className="actions">
                    <button className="button" disabled={blocked} onClick={() => request('hint')}>
                      Ask for a hint
                    </button>
                    <button
                      className="button"
                      disabled={blocked || !work.code.trim()}
                      onClick={() => request('review')}
                    >
                      Review my code
                    </button>
                    {coach.pending && <Spinner />}
                  </div>
                  <ErrorNote message={coach.error} />
                  {feedback && (
                    <>
                      {(work.code !== feedback.code || work.language !== feedback.language) && (
                        <small>This feedback refers to an earlier version of your code.</small>
                      )}
                      <Feedback value={feedback.value} />
                      <button
                        className="text"
                        disabled={
                          work.notes.length + feedback.value.next.length + 1 > 4000 ||
                          work.notes.includes(feedback.value.next)
                        }
                        onClick={() =>
                          change({ notes: [work.notes, feedback.value.next].filter(Boolean).join('\n') })
                        }
                      >
                        Add next step to notes
                      </button>
                    </>
                  )}
                </>
              ) : (
                <p className="muted">
                  Bifrost is off. Open Problem for hints, an explained solution and complexity analysis.
                </p>
              )}
            </div>
          </details>
          <Field
            label="Reflection notes"
            max={4000}
            rows={3}
            value={work.notes}
            onChange={(notes) => change({ notes })}
            placeholder="What did you miss? Explain why the approach works and its time and space costs."
          />
          <section className="stack recall">
            <h3 className="inline">
              <Clock3 />
              Schedule your next review
            </h3>
            {!passed ? (
              <p>
                Run and pass the lesson tests to unlock longer intervals. Choose Again after an attempt or a
                note about what to revisit.
              </p>
            ) : guided ? (
              <p>
                Guided solve. Choose Hard for an independent attempt tomorrow, or Again for another try today.
              </p>
            ) : !clean ? (
              <button className="text" onClick={checkpoint}>
                Complete the checkpoint for longer intervals
                <ArrowRight />
              </button>
            ) : (
              <p>All checks passed. How confidently could you explain this without help?</p>
            )}
            {guided && (
              <small>
                Guided practice ·{' '}
                {[
                  work.hints ? 'Lesson hint' : '',
                  work.coached ? 'AI help' : '',
                  work.solution ? 'Solution viewed' : '',
                  work.missed ? 'Checkpoint missed' : '',
                ]
                  .filter(Boolean)
                  .join(' · ')}
              </small>
            )}
            <ReviewButtons
              initial={initial}
              attempted={attempted}
              passed={passed}
              clean={clean}
              blocked={blocked}
              record={record}
            />
          </section>
        </div>
      </div>
      <ErrorNote message={save.error} />
      {showLog && (
        <LeetCodeLog
          initial={log}
          lesson={lesson}
          profile={profile}
          language={work.language}
          ai={ai}
          setDirty={markLog}
          saved={saveLog}
          notice={notice}
          close={() => {
            toggleLog(false)
            markLog(false)
          }}
        />
      )}
    </div>
  )
}
