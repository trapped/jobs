import { useState } from 'react'
import { ArrowRight, Check, ChevronDown, Lightbulb, LockOpen, RotateCcw } from 'lucide-react'
import type { Schema } from '../model'
import { Modal, SourceLink } from '../ui'
import { Flow } from './Flow'
import { when } from './SessionTools'
import { Simulation } from './Simulations'

type Data = Schema['Interview']
type Lesson = Schema['Lesson']
type Work = Schema['TrainingWork']

// Criteria are worded for each case. Their order stays aligned across
// interviews so a learner can practice the same skill in a new setting.
export const skills = [
  {
    name: 'Framing',
    tip: 'State the goal, the constraint that matters most and what you still need to ask.',
  },
  { name: 'Approach', tip: 'Trace one concrete example. Compare your choice with one credible alternative.' },
  {
    name: 'Validation',
    tip: 'Name a possible failure, a test that would expose it and the result that would change your decision.',
  },
  {
    name: 'Follow-up',
    tip: 'Identify which assumption changed. Explain what you would keep, change and verify.',
  },
]

export function coverage(ratings: number[] = []) {
  const assessed = ratings.filter((value) => value >= 0)
  if (!assessed.length) return 'No self-assessment'
  const count = assessed.filter((value) => value === 1).length
  const skipped = ratings.length - assessed.length
  return count + ' of ' + ratings.length + ' covered' + (skipped ? ' · ' + skipped + ' unrated' : '')
}

export function Study({ lesson, data }: { lesson: Lesson; data: Data }) {
  const [step, advance] = useState(1)
  return (
    <div className="lessonText stack">
      <h3>{lesson.topic}</h3>
      <p>{lesson.concept}</p>
      <section className="walkthrough stack">
        <header>
          <h4>Worked example</h4>
          <small>
            {step} of {lesson.walkthrough.length}
          </small>
        </header>
        <ol className="reasoningSteps" aria-live="polite">
          {lesson.walkthrough.slice(0, step).map((text, index) => (
            <li key={index}>{text}</li>
          ))}
        </ol>
        {step < lesson.walkthrough.length ? (
          <button className="text" onClick={() => advance(step + 1)}>
            Next step
            <ArrowRight />
          </button>
        ) : (
          <button className="text" onClick={() => advance(1)}>
            <RotateCcw />
            Try from memory
          </button>
        )}
      </section>
      <Simulation id={lesson.id} />
      <div className="studyTip">
        <Lightbulb />
        <p>{lesson.pitfall}</p>
      </div>
      <SourceLink url={data.reading.url}>{data.reading.title}</SourceLink>
    </div>
  )
}

export function SelfAssessment({
  data,
  ratings,
  assess,
}: {
  data: Data
  ratings: number[]
  assess: (values: number[]) => void
}) {
  return (
    <section className="stack interviewRubric">
      <div>
        <h3>Assess your answer</h3>
        <p>Mark what you actually explained. A missed point gives you a focus for the next attempt.</p>
      </div>
      {data.rubric.map((criterion, i) => (
        <div className="criterion" key={criterion}>
          <p id={'criterion' + i}>
            <strong>{skills[i]?.name}</strong>
            {criterion}
          </p>
          <div className="prepTabs" role="group" aria-labelledby={'criterion' + i}>
            {(
              [
                ['Covered', 1],
                ['Missed', 0],
              ] as const
            ).map(([label, score]) => (
              <button
                key={label}
                aria-pressed={ratings[i] === score}
                onClick={() => assess(ratings.map((v, index) => (index === i ? score : v)))}
              >
                {ratings[i] === score && <Check />}
                {label}
              </button>
            ))}
          </div>
          {ratings[i] === 0 && <small>{skills[i]?.tip}</small>}
        </div>
      ))}
      <small role="status">
        {ratings.filter((v) => v === 1).length} of {data.rubric.length} covered ·{' '}
        {ratings.filter((v) => v === -1).length} left to assess
      </small>
    </section>
  )
}

export function Reference({
  data,
  lesson,
  language,
}: {
  data: Data
  lesson: Lesson
  language: Work['language']
}) {
  return (
    <section className="stack lessonText">
      <h3>One defensible approach</h3>
      <p className="preserve">{lesson.explanation}</p>
      <Flow links={data.flow} />
      <h4>{data.estimate.question}</h4>
      <p>
        <strong>
          {data.estimate.value} {data.estimate.unit}.
        </strong>{' '}
        {data.estimate.why}
      </p>
      <h4>{data.followUp.question}</h4>
      <p>{data.followUp.answer}</p>
      {data.implementation && (
        <>
          <h4>Reference implementation · {language === 'python' ? 'Python' : 'JavaScript'}</h4>
          <pre>{lesson[language]}</pre>
          <p>{lesson.cost}</p>
        </>
      )}
      <SourceLink url={data.reading.url}>{data.reading.title}</SourceLink>
    </section>
  )
}

export function ResponseSummary({
  work,
  challenge,
  unit,
  followUp,
}: {
  work: Work
  challenge: string
  unit: string
  followUp: string
}) {
  const book = work.interview
  if (!book) return null
  const r = book.response
  return (
    <div className="stack interviewResponse">
      <div>
        <h4>Scope</h4>
        <p className="preserve">{r.scope || 'No questions recorded.'}</p>
      </div>
      <div>
        <h4>{challenge}</h4>
        <p>{r.estimate.trim() ? [r.estimate.trim(), unit].filter(Boolean).join(' ') : 'No estimate.'}</p>
      </div>
      <div>
        <h4>Approach</h4>
        <p className="preserve">{r.approach || 'No approach recorded.'}</p>
      </div>
      <Flow links={r.flow} />
      {work.code && (
        <details className="prepDisclosure">
          <summary>
            Code · {work.language}
            <ChevronDown />
          </summary>
          <div>
            <pre>{work.code}</pre>
          </div>
        </details>
      )}
      <div>
        <h4>Validation</h4>
        <p className="preserve">{r.validation || 'No validation plan.'}</p>
      </div>
      <div>
        <h4>{followUp}</h4>
        <p className="preserve">{r.followUp || 'No follow-up recorded.'}</p>
      </div>
      {r.probe && (
        <div>
          <h4>{r.probe}</h4>
          <p className="preserve">{r.reply || 'No answer recorded.'}</p>
        </div>
      )}
    </div>
  )
}

export function InterviewHistory({
  initial,
  data,
  reveal,
  close,
}: {
  initial: Schema['LessonState']
  data: Data
  reveal: () => void
  close: () => void
}) {
  const [read, show] = useState(-1)
  return (
    <Modal title="Previous interviews" close={close}>
      <div className="body lessonText stack">
        <p>
          Last {initial.history.length} of {initial.attempts} attempts. Opening a previous answer counts as
          guided practice.
        </p>
        {initial.history.map((entry, i) => {
          const { work } = entry,
            book = work.interview
          if (!book) return null
          const gaps = data.rubric.filter((_, index) => book.rubric[index] === 0)
          return (
            <div key={entry.recorded} className="attemptHistory stack">
              <header>
                <h4>
                  {entry.rating} · {book.mode}
                </h4>
                <small>{when(entry.recorded)}</small>
              </header>
              <small>
                {coverage(book.rubric)}
                {work.passed >= 0
                  ? ' · ' + work.passed + ' of ' + initial.lesson.tests.length + ' tests passed'
                  : ''}
                {work.hints ? ' · ' + work.hints + ' hints' : ''}
                {work.coached ? ' · AI help' : ''}
                {work.missed ? ' · Missed a check' : ''}
                {work.solution ? ' · Reference viewed' : ''}
              </small>
              {work.notes && <p className="preserve">{work.notes}</p>}
              {gaps.length > 0 && (
                <div>
                  <h4>Revisit</h4>
                  <ul>
                    {gaps.map((gap) => (
                      <li key={gap}>{gap}</li>
                    ))}
                  </ul>
                </div>
              )}
              {read === i ? (
                <>
                  <ResponseSummary
                    work={work}
                    challenge={entry.challenge ?? ''}
                    unit={entry.estimateUnit ?? ''}
                    followUp={entry.followUp ?? ''}
                  />
                  <button className="text" onClick={() => show(-1)}>
                    Hide answer
                  </button>
                </>
              ) : (
                <button
                  className="text"
                  onClick={() => {
                    reveal()
                    show(i)
                  }}
                >
                  <LockOpen />
                  Show previous answer
                </button>
              )}
            </div>
          )
        })}
      </div>
    </Modal>
  )
}
