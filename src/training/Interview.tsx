import { useEffect, useRef, useState } from 'react'
import {
  ArrowLeft,
  ArrowRight,
  Check,
  ChevronDown,
  Clock3,
  CodeXml,
  History,
  Lightbulb,
  LockOpen,
  Save,
  Timer,
} from 'lucide-react'
import { api } from '../api'
import type { Schema } from '../model'
import { ErrorNote, Field, Spinner, useTask } from '../ui'
import { Checkpoint, Primer } from './Learn'
import { Countdown, ReviewButtons, when, type SessionProps } from './SessionTools'
import { starter, useWorkbench } from './Workbench'
import { FlowEditor } from './Flow'
import { InterviewHistory, Reference, ResponseSummary, SelfAssessment, Study } from './InterviewReview'
import { InterviewCoach, type Critique } from './InterviewCoach'
import './interview.css'

type Book = Schema['InterviewWork']
type Response = Book['response']
type Work = Schema['TrainingWork'] & { interview: Book }
type Step = Book['step']
type Props = SessionProps & { data: Schema['Interview']; mock: boolean; round: number }
const steps: Step[] = ['learn', 'scope', 'build', 'adapt', 'review']
const labels: Record<Step, string> = {
  learn: 'Learn',
  scope: 'Scope',
  build: 'Build',
  adapt: 'Adapt',
  review: 'Review',
}
const empty: Response = {
  scope: '',
  estimate: '',
  approach: '',
  validation: '',
  followUp: '',
  flow: [],
  probe: '',
  reply: '',
}

function start({ initial, mock, data }: Props): Work {
  if (initial.draft?.interview) return { ...initial.draft, interview: initial.draft.interview }
  return {
    language: initial.language,
    code: data.implementation ? starter(initial.lesson, initial.language) : '',
    notes: '',
    hints: 0,
    coached: false,
    solution: false,
    missed: false,
    answer: -1,
    passed: -1,
    interview: {
      mode: mock ? 'mock' : 'guided',
      step: mock || initial.attempts ? 'scope' : 'learn',
      seconds: initial.lesson.minutes * 60,
      response: empty,
      calculated: false,
      rubric: data.rubric.map(() => -1),
    },
  }
}

export default function Interview(props: Props) {
  const { initial, profile, ai, notice, setDirty, done, back, data } = props
  const { lesson } = initial
  const [work, set] = useState(() => start(props))
  const [saved, remember] = useState(work.interview)
  const [dirty, markEdited] = useState(false)
  const [savingDraft, setSavingDraft] = useState(false)
  const [rev, updateRev] = useState(initial.rev)
  const [history, showHistory] = useState(false)
  const [reference, showReference] = useState(false)
  const [mathHelp, showMath] = useState(false)
  const [feedback, review] = useState<Critique>()
  const book = work.interview
  const { step, response: r, rubric } = book
  const clock = useRef(book.seconds)
  const nav = useRef<HTMLDivElement>(null)
  const probeField = useRef<HTMLDivElement>(null)
  const save = useTask(),
    coach = useTask()
  const canSave = dirty || book.step !== saved.step || book.mode !== saved.mode
  const busy = save.pending || coach.pending
  const timed = book.mode === 'mock'
  const inMock = timed && step !== 'review'
  const system = data.track === 'system-design'
  const evaluation = lesson.id.startsWith('ai-eval-')
  const track = system ? 'System design' : evaluation ? 'AI & LLMs · Eval engineering' : 'AI & LLMs'
  const lab = !!data.implementation
  const { estimate, followUp } = data
  const digits = /^[0-9]+$/.test(r.estimate.trim())
  const correct = digits && Number(r.estimate) === estimate.value
  const calculated = book.calculated && correct
  const guided = work.coached || work.solution || work.missed || work.hints > 0
  const answers = !!(r.scope.trim() && r.approach.trim() && r.validation.trim() && r.followUp.trim())
  const tested = !lab || (work.passed === lesson.tests.length && !!work.code.trim())
  const ready = answers && calculated && tested
  const passed = ready && rubric.every((v) => v >= 0)
  const clean = passed && !guided && work.answer === lesson.check.correct && rubric.every((v) => v === 1)
  const attempted =
    guided ||
    work.answer >= 0 ||
    !!(work.notes + r.scope + r.estimate + r.approach + r.validation + r.followUp + r.reply).trim() ||
    r.flow.length > 0 ||
    (lab && !!work.code.trim() && work.code !== starter(lesson, work.language))

  useEffect(() => setDirty(dirty), [dirty, setDirty])
  function change(patch: Partial<Schema['TrainingWork']>, fields: Partial<Book> = {}, edited = true) {
    set((prev) => ({ ...prev, ...patch, interview: { ...prev.interview, ...fields } }))
    if (edited) markEdited(true)
    save.clear()
  }
  function respond(patch: Partial<Response>) {
    const changed = [
      patch.scope,
      patch.approach ?? patch.flow,
      patch.validation,
      patch.followUp ?? patch.reply,
    ]
    change(
      {},
      {
        response: { ...r, ...patch },
        calculated: patch.estimate === undefined && book.calculated,
        rubric: rubric.map((score, i) => (changed[i] === undefined ? score : -1)),
      },
    )
    coach.clear()
  }
  const { codeEditor, blocked } = useWorkbench(lesson, work, change, busy, coach.clear)
  const resultText = work.passed < 0 ? '' : work.passed + ' of ' + lesson.tests.length + ' checks passed'
  function checkEstimate() {
    if (digits) change({ missed: work.missed || !correct }, { calculated: true })
  }
  function go(next: Step, mode = book.mode) {
    const checking = next === 'review' && mode === 'mock' && digits
    // Let learners bookmark a step. Only warn on exit if they would
    // actually lose work or a newly checked answer.
    change(
      { missed: work.missed || (checking && !correct) },
      { step: next, mode, calculated: book.calculated || checking },
      checking && !book.calculated,
    )
    setTimeout(() => {
      nav.current?.scrollIntoView({ block: 'start' })
      nav.current?.querySelector<HTMLButtonElement>('[aria-pressed=true]')?.focus({ preventScroll: true })
    }, 0)
  }
  function saveAttempt(rating: Schema['TrainingInput']['rating']) {
    save.run(async () => {
      setSavingDraft(rating === 'draft')
      const snapshot = { ...work, interview: { ...book, seconds: clock.current } }
      const receipt = await api.saveTraining({ profile, lesson: lesson.id, rev, rating, work: snapshot })
      if (rating === 'draft') {
        remember(snapshot.interview)
        markEdited(false)
        updateRev(receipt.rev)
        notice('Interview draft saved')
      } else done(lesson, work.language)
    })
  }
  function request(action: Schema['InterviewCoachRequest']['action'], question: string) {
    coach.run(async () => {
      const reply = await api.coachInterview({
        profile,
        lesson: lesson.id,
        rev,
        response: r,
        action,
        question,
        ...(lab ? { language: work.language, code: work.code, testResult: resultText } : {}),
      })
      if (action === 'probe' && reply.probe) {
        respond({ probe: reply.probe.question, reply: '' })
        setTimeout(() => probeField.current?.querySelector('textarea')?.focus(), 0)
      } else if (reply.feedback) {
        if (action === 'hint' || !ready) change({ coached: true })
        review({ response: r, code: work.code, value: reply.feedback })
      } else throw Error('The interviewer returned no feedback. Try again.')
    })
  }

  const checkpoint = (
    <Checkpoint
      q={lesson.check}
      answer={work.answer}
      choose={(answer) => change({ answer, missed: work.missed || answer !== lesson.check.correct })}
    />
  )
  const brief = (
    <section className="caseBrief stack">
      <h3>Interview brief</h3>
      <p>{lesson.problem}</p>
      {step !== 'scope' && (
        <>
          <h4>Interviewer’s constraints</h4>
          <p>{data.context}</p>
        </>
      )}
    </section>
  )
  const hints = (
    <section className="stack hintLadder">
      <h3 className="inline">
        <Lightbulb />
        Hints
      </h3>
      {lesson.hints.slice(0, work.hints).map((text, i) => (
        <p key={i}>{text}</p>
      ))}
      {work.hints < lesson.hints.length && (
        <button className="text" onClick={() => change({ hints: work.hints + 1 })}>
          Reveal hint {work.hints + 1} of {lesson.hints.length}
        </button>
      )}
      {!work.hints && <small>Opening a hint makes this a guided attempt.</small>}
    </section>
  )
  const math = (
    <section className="caseMath stack">
      <h3>Estimate</h3>
      <p>{estimate.question}</p>
      <div className="actions">
        <label className="field">
          {estimate.unit}
          <input
            aria-label={'Estimate in ' + estimate.unit}
            maxLength={24}
            inputMode="numeric"
            placeholder="Whole number"
            value={r.estimate}
            onChange={(e) => respond({ estimate: e.target.value })}
          />
        </label>
        {!inMock && (
          <button className="button" disabled={!digits || book.calculated} onClick={checkEstimate}>
            Check estimate
          </button>
        )}
      </div>
      {r.estimate && !digits ? (
        <small>Enter digits only, without separators or units.</small>
      ) : inMock ? (
        <small>Checked when you finish the mock. Include your reasoning in your approach.</small>
      ) : book.calculated ? (
        <p className={correct ? 'estimateRight' : 'estimateWrong'} role="status">
          {correct
            ? 'Correct. ' + estimate.why
            : 'Try again. Check the units and your assumptions. This attempt now counts as guided.'}
        </p>
      ) : (
        <small>Show your math in your approach. A missed estimate makes this a guided attempt.</small>
      )}
      {!inMock &&
        !calculated &&
        work.missed &&
        (mathHelp ? (
          <p className="estimateRight">{estimate.why}</p>
        ) : (
          <button
            className="text"
            onClick={() => {
              showMath(true)
              change({ solution: true })
            }}
          >
            Walk through the estimate
            <ArrowRight />
          </button>
        ))}
    </section>
  )
  const cleanConditions = work.answer === lesson.check.correct && rubric.every((v) => v === 1)
  return (
    <div className="prep lessonPractice interviewPractice">
      <div className={'prepBar interviewTools' + (inMock ? ' timed' : '')}>
        <button
          className="text"
          disabled={busy}
          onClick={() => {
            if (!dirty || window.confirm('Leave without saving this interview?')) {
              setDirty(false)
              back()
            }
          }}
        >
          <ArrowLeft />
          Study plan
        </button>
        <div className="actions">
          <Countdown
            key={book.mode}
            minutes={lesson.minutes}
            start={saved.mode === book.mode ? saved.seconds : lesson.minutes * 60}
            auto={timed && step !== 'review'}
            clock={clock}
            paused={step === 'review'}
          />
          <button className="button" disabled={blocked || !canSave} onClick={() => saveAttempt('draft')}>
            {save.pending && savingDraft ? <Spinner /> : canSave ? <Save /> : <Check />}
            {!canSave && (initial.draft || initial.rev !== rev) ? 'Draft saved' : 'Save draft'}
          </button>
        </div>
        {savingDraft && <ErrorNote message={save.error} />}
      </div>
      <header className="lessonHead">
        <div>
          <p>
            {track} · {lesson.level} · {lesson.minutes} min
            {initial.attempts ? ' · Attempt ' + (initial.attempts + 1) : ''}
          </p>
          <h2>{lesson.title}</h2>
        </div>
        <div className="lessonMeta stack">
          {initial.due && <small>Scheduled for {when(initial.due)}</small>}
          {initial.history.length > 0 && !inMock && (
            <button className="text" disabled={busy} onClick={() => showHistory(true)}>
              <History />
              History
            </button>
          )}
        </div>
      </header>
      <div className="stack interviewBody" inert={busy}>
        <div className="interviewNav prepBar" ref={nav}>
          <div className="prepTabs" role="group" aria-label="Interview steps">
            {steps
              .filter((s) => s !== 'learn' || !timed)
              .map((s, i) => (
                <button
                  key={s}
                  aria-pressed={s === step}
                  disabled={inMock && s === 'review' && step !== 'adapt'}
                  onClick={() => {
                    if (step !== s) go(s)
                  }}
                >
                  <span>{i + 1}</span>
                  {labels[s]}
                </button>
              ))}
          </div>
          {timed ? (
            <div className="actions">
              <strong className="inline">
                <Timer />
                {props.round ? 'Mock interview · Round ' + props.round + ' of 3' : 'Mock interview'}
              </strong>
              <button className="text" onClick={() => go(step, 'guided')}>
                Switch to guided
              </button>
            </div>
          ) : (
            step === 'learn' &&
            !attempted && (
              <button className="text" onClick={() => go('scope', 'mock')}>
                <Timer />
                Start timed mock
              </button>
            )
          )}
        </div>
        {step === 'learn' && (
          <div className="practiceGrid">
            <Study lesson={lesson} data={data} />
            <div className="caseStudyNext stack lessonText">
              {checkpoint}
              <div className="stack casePreview">
                <h3>In this interview</h3>
                <p>
                  {evaluation
                    ? 'Name the decision and the failure to catch. Give a concrete test case, calculate a metric and defend your rule. Then adapt it to a new constraint.'
                    : 'Clarify the brief before seeing the constraints, work through an estimate and explain how you’d test your approach. Then respond to a change and assess your answer.'}
                </p>
                {lab && (
                  <strong className="inline">
                    <CodeXml />
                    {data.repair ? 'Includes a debugging lab' : 'Includes a local coding lab'}
                  </strong>
                )}
                <button className="button primary" onClick={() => go('scope')}>
                  Start case
                  <ArrowRight />
                </button>
              </div>
            </div>
          </div>
        )}
        {step === 'scope' && (
          <div className="practiceGrid lessonText">
            <div className="stack">
              {brief}
              <p>
                Start by asking the interviewer what you need to know. Put your assumptions on the record
                before reading the constraints.
              </p>
            </div>
            <div className="stack">
              <Field
                label="Clarifying questions and assumptions"
                value={r.scope}
                onChange={(scope) => respond({ scope })}
                max={2400}
                rows={7}
                placeholder={
                  system
                    ? 'Who uses it? What must stay correct? How much traffic and downtime should I plan for?'
                    : evaluation
                      ? 'Which user outcome should the eval predict? Who labels it? What would block release?'
                      : 'What decision are we making? Which data, metric, baseline and budget can I assume?'
                }
              />
              <button className="button primary" onClick={() => go('build')}>
                Reveal constraints
                <ArrowRight />
              </button>
            </div>
          </div>
        )}
        {step === 'build' && (
          <>
            <div className="practiceGrid lessonText">
              <div className="stack">
                {brief}
                {math}
                {!inMock && hints}
              </div>
              <div className="stack">
                <Field
                  label="Your approach and trade-offs"
                  max={8000}
                  value={r.approach}
                  onChange={(approach) => respond({ approach })}
                  rows={10}
                  placeholder={
                    system
                      ? 'Trace the read and write paths. Show your math and explain a choice you rejected.'
                      : evaluation
                        ? 'Write a test input, expected behavior and a near miss. Show your metric, how you sample and where your grader could be wrong.'
                        : 'Explain the mechanism and your calculations. Compare alternatives and state what would change your mind.'
                  }
                />
                <Field
                  label="How would you validate it?"
                  max={3000}
                  rows={5}
                  value={r.validation}
                  onChange={(validation) => respond({ validation })}
                  placeholder={
                    system
                      ? 'How would you stress it? Name a failure mode, a metric and a recovery plan.'
                      : evaluation
                        ? 'What result would change your decision? Describe a held-out check, a high-risk group and a release rule.'
                        : 'Name a control, an edge case, a metric and a decision rule.'
                  }
                />
              </div>
            </div>
            <FlowEditor links={r.flow} change={(flow) => respond({ flow })} />
          </>
        )}
        {lab && (
          <div hidden={step !== 'build'} className="caseLab">
            <div className="practiceGrid">
              <div className="lessonText stack">
                <h3 className="inline">
                  <CodeXml />
                  {data.repair ? 'Debugging lab' : 'Code lab'}
                </h3>
                {data.repair && (
                  <div className="studyTip">
                    <Lightbulb />
                    <p>
                      Run the starter code first. Pick a failing input and explain the bug in your approach.
                      Test your fix against the rest of the cases.
                    </p>
                  </div>
                )}
                <p>{data.implementation}</p>
                <div className="examples">
                  {lesson.tests.slice(0, 2).map((t) => (
                    <div key={t.arguments}>
                      <small>{t.focus}</small>
                      <pre tabIndex={t.arguments.length > 256 ? 0 : undefined}>
                        solve({t.arguments.slice(1, -1)}) → {t.expected}
                      </pre>
                    </div>
                  ))}
                </div>
                {lesson.level === 'beginner' && !inMock && <Primer language={work.language} />}
              </div>
              {codeEditor}
            </div>
          </div>
        )}
        {step === 'build' && (
          <div className="prepBar">
            <button className="text" onClick={() => go('scope')}>
              <ArrowLeft />
              Back to scope
            </button>
            <button className="button primary" onClick={() => go('adapt')}>
              Get follow-up
              <ArrowRight />
            </button>
          </div>
        )}
        {step === 'adapt' && (
          <div className="practiceGrid lessonText">
            <div className="stack">
              <section className="caseBrief stack">
                <h3>Follow-up</h3>
                <p>{followUp.question}</p>
              </section>
              <details className="prepDisclosure">
                <summary>
                  Original brief and approach
                  <ChevronDown />
                </summary>
                <div className="stack">
                  <p>{data.context}</p>
                  <p className="preserve">{r.approach || 'Return to Build to explain your approach.'}</p>
                </div>
              </details>
              {!inMock && hints}
            </div>
            <div className="stack">
              <Field
                label="Response to the follow-up"
                value={r.followUp}
                rows={6}
                max={3000}
                onChange={(followUp) => respond({ followUp })}
                placeholder="What changes? Which assumptions or guarantees still hold? How would you verify them?"
              />
              {inMock && ai && !r.probe && (
                <div className="stack mockExtra">
                  <small>
                    Optional · Ask Bifrost for another question about your answer. This shares the case, your
                    responses, diagram, lab code and pass count. Notes stay out of the request. You won’t get
                    hints or feedback until review.
                  </small>
                  <button
                    className="button"
                    disabled={blocked || !r.approach.trim() || !r.followUp.trim()}
                    onClick={() => request('probe', '')}
                  >
                    {coach.pending && <Spinner />}Ask me a follow-up
                  </button>
                  <ErrorNote message={coach.error} />
                </div>
              )}
              {r.probe && (
                <div ref={probeField} className="stack">
                  <h3>Interviewer’s question</h3>
                  <p>{r.probe}</p>
                  <Field
                    label="Response to the AI interviewer"
                    value={r.reply}
                    rows={5}
                    max={2400}
                    onChange={(reply) => respond({ reply })}
                  />
                </div>
              )}
              <button className="button primary" onClick={() => go('review')}>
                {inMock ? 'Finish mock' : 'Review attempt'}
                <ArrowRight />
              </button>
            </div>
          </div>
        )}
        {step === 'review' && (
          <div className="practiceGrid lessonText">
            <div className="stack">
              <h3>Your answer</h3>
              <ResponseSummary
                work={work}
                challenge={estimate.question}
                unit={estimate.unit}
                followUp={followUp.question}
              />
              {!answers && (
                <small>Fill in your scope, approach, validation and follow-up to move beyond Again.</small>
              )}
              {!calculated ? math : <p className="estimateRight">Estimate correct. {estimate.why}</p>}
              {lab && (
                <div className="prepBar">
                  <strong>
                    {work.passed < 0
                      ? 'Code lab pending'
                      : work.passed + ' of ' + lesson.tests.length + ' tests passed'}
                  </strong>
                  <button className="text" onClick={() => go('build')}>
                    Open lab
                    <ArrowRight />
                  </button>
                </div>
              )}
            </div>
            <div className="stack">
              <SelfAssessment data={data} ratings={rubric} assess={(rubric) => change({}, { rubric })} />
              {checkpoint}
            </div>
          </div>
        )}
        {step !== 'learn' && !inMock && (
          <InterviewCoach
            ai={ai}
            work={work}
            feedback={feedback}
            request={request}
            error={coach.error}
            pending={coach.pending}
            blocked={blocked}
            ready={ready}
            addNote={(notes) => change({ notes })}
          />
        )}
        {step !== 'learn' && !inMock && (
          <div className="caseReference stack">
            <div className="actions">
              <button
                className="text"
                onClick={() => {
                  if (!reference && !work.solution) change({ solution: true })
                  showReference(!reference)
                }}
              >
                <LockOpen />
                {reference ? 'Hide reference answer' : 'Reveal reference answer'}
              </button>
              {!work.solution && <small>Counts as guided practice. You can also read it after rating.</small>}
            </div>
            {reference && <Reference data={data} lesson={lesson} language={work.language} />}
          </div>
        )}
        {step !== 'learn' && (
          <Field
            label="Private reflection notes"
            value={work.notes}
            onChange={(notes) => change({ notes })}
            max={4000}
            rows={3}
            placeholder="What should you remember on the next attempt? These notes stay out of AI requests."
          />
        )}
        {step === 'review' && (
          <section className="stack recall">
            <h3 className="inline">
              <Clock3 />
              Schedule your next review
            </h3>
            <p>
              {!passed
                ? 'Complete the four responses, check your estimate, finish any lab and assess each criterion for Hard. You can choose Again after an attempt or a note.'
                : guided
                  ? 'This was a guided attempt. Choose Hard for an independent attempt tomorrow or Again to retry today.'
                  : !cleanConditions
                    ? 'For Good or Easy, cover every criterion and pass the checkpoint without help.'
                    : 'All checks complete. How confidently could you repeat this interview?'}
            </p>
            {guided && (
              <small>
                Guided practice ·{' '}
                {[
                  work.hints ? 'Lesson hint' : '',
                  work.coached ? 'AI help' : '',
                  work.solution ? 'Reference viewed' : '',
                  work.missed ? 'Missed a check' : '',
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
              record={saveAttempt}
            />
            {!savingDraft && <ErrorNote message={save.error} />}
          </section>
        )}
      </div>
      {history && (
        <InterviewHistory
          initial={initial}
          data={data}
          reveal={() => change({ solution: true })}
          close={() => showHistory(false)}
        />
      )}
    </div>
  )
}
