import { useState } from 'react'
import {
  ArrowLeft,
  ArrowRight,
  CheckCircle2,
  ChevronDown,
  Lightbulb,
  LockOpen,
  Play,
  RotateCcw,
} from 'lucide-react'
import { SourceLink } from '../ui'
import type { Schema } from '../model'
import type { Language } from './runtime'

type Lesson = Schema['Lesson']
export function Primer({ language }: { language: Language }) {
  const py = language === 'python'
  return (
    <details className="prepDisclosure">
      <summary>
        New to {py ? 'Python' : 'JavaScript'}? Start here
        <ChevronDown />
      </summary>
      <div className="stack lessonText">
        <p>
          A function takes input and returns an answer. Edit the body of <code>solve</code>. The runner
          supplies the arguments each time, so you only write the function. Here is a different task that
          counts positive numbers.
        </p>
        <pre>
          {py
            ? `def solve(values):
    count = 0
    for value in values:
        if value > 0:
            count += 1
    return count`
            : `function solve(values) {
  let count = 0;
  for (const value of values) {
    if (value > 0) count += 1;
  }
  return count;
}`}
        </pre>
        <p>
          For [2, -1, 3], the loop runs three times. The condition succeeds on 2 and 3, so count ends at 2. A
          return inside the loop would stop after the first item.
        </p>
        <p>
          {py
            ? 'Indent by four spaces after each colon. Use len(values) for length, values[0] for the first item and values[-1] for the last.'
            : 'Braces group statements. Use values.length for length, values[0] for the first item and values.at(-1) for the last.'}
        </p>
        <p>
          Trace variables on paper first. Use <code>{py ? 'print(count)' : 'console.log(count)'}</code> to
          inspect an intermediate value. Return the final answer.
        </p>
      </div>
    </details>
  )
}
export function Checkpoint({
  q,
  answer,
  choose,
}: {
  q: Lesson['check']
  answer: number
  choose: (i: number) => void
}) {
  return (
    <section className="stack checkpoint" id="checkpoint">
      <h3>Checkpoint</h3>
      <p>{q.question}</p>
      {q.options.map((o, i) => (
        <button
          key={i}
          aria-pressed={i === answer}
          className={answer === i ? (i === q.correct ? 'correct' : 'incorrect') : ''}
          onClick={() => choose(i)}
        >
          <span>{String.fromCharCode(65 + i)}</span>
          {o}
          {answer === i && i === q.correct && <CheckCircle2 />}
        </button>
      ))}
      {answer >= 0 ? (
        <p role="status">
          <strong>{answer === q.correct ? 'Correct. ' : 'Try again. '}</strong>
          {q.why}
        </p>
      ) : (
        <small>Try from memory. A missed checkpoint makes this attempt guided.</small>
      )}
    </section>
  )
}

export function Learn({
  lesson,
  answer,
  choose,
  practice,
  language,
}: {
  lesson: Lesson
  answer: number
  choose: (i: number) => void
  practice: () => void
  language: Language
}) {
  const [step, advance] = useState(0)
  return (
    <div className="stack lessonText">
      {lesson.level === 'beginner' && <Primer language={language} />}
      <h3>{lesson.topic}</h3>
      <p>{lesson.concept}</p>
      <section className="walkthrough">
        <header>
          <h4>Worked example</h4>
          <small>
            Step {step + 1} of {lesson.walkthrough.length}
          </small>
        </header>
        <p className="exampleStart">{lesson.walkthrough[0]}</p>
        <table className="exampleTrace" aria-label="Worked example values">
          <thead>
            <tr>
              {lesson.trace.columns.map((title) => (
                <th key={title} scope="col">
                  {title}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {lesson.trace.rows.slice(0, step + 1).map((row, i) => (
              <tr key={i} aria-current={i === step ? 'step' : undefined}>
                {row.map((cell, j) => (
                  <td key={j}>{cell}</td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
        <div aria-live="polite" className="exampleStep">
          {step > 0 && <p>{lesson.walkthrough[step]}</p>}
          {step < lesson.walkthrough.length - 1 && <small>Predict the next row before you reveal it.</small>}
        </div>
        <header>
          <button className="text" disabled={step === 0} onClick={() => advance(step - 1)}>
            <ArrowLeft />
            Back a step
          </button>
          {step < lesson.walkthrough.length - 1 ? (
            <button className="text" onClick={() => advance(step + 1)}>
              Next step
              <ArrowRight />
            </button>
          ) : (
            <button className="text" onClick={() => advance(0)}>
              <RotateCcw />
              Replay
            </button>
          )}
        </header>
      </section>
      <div className="studyTip">
        <Lightbulb />
        <p>{lesson.pitfall}</p>
      </div>
      <Checkpoint q={lesson.check} answer={answer} choose={choose} />
      <button className="button primary" onClick={practice}>
        <Play />
        Practice this pattern
      </button>
    </div>
  )
}

export function Problem({
  lesson,
  hints,
  more,
  solution,
  reveal,
  language,
}: {
  lesson: Lesson
  hints: number
  more: () => void
  solution: boolean
  reveal: () => void
  language: Language
}) {
  const [confirm, ask] = useState(false)
  const [visible, show] = useState(false)
  return (
    <div className="stack lessonText">
      <h3>Practice problem</h3>
      <p>{lesson.problem}</p>
      <div className="examples">
        {lesson.tests.slice(0, 2).map((t, i) => (
          <div key={i}>
            <small>
              Example {i + 1} · {t.focus}
            </small>
            <pre>
              solve({t.arguments.slice(1, -1)}) → {t.expected}
            </pre>
          </div>
        ))}
      </div>
      <div className="stack hintLadder">
        <header>
          <h3>Hints</h3>
          <small>
            {hints} of {lesson.hints.length} used
          </small>
        </header>
        {lesson.hints.slice(0, hints).map((h, i) => (
          <div className="studyTip" key={i}>
            <Lightbulb />
            <p>{h}</p>
          </div>
        ))}
        {hints < lesson.hints.length && (
          <button className="button" onClick={more}>
            <Lightbulb />
            {hints ? 'Next hint' : 'Show first hint'}
          </button>
        )}
        {hints === 0 && !solution && (
          <small>Hints and worked solutions make this a guided attempt. Try it on your own first.</small>
        )}
      </div>
      {visible ? (
        <section className="stack workedSolution">
          <header>
            <h3>Worked solution</h3>
            <button className="text" onClick={() => show(false)}>
              Hide
            </button>
          </header>
          <p>{lesson.explanation}</p>
          <pre>{lesson[language]}</pre>
          <h4>Time and space</h4>
          <p>{lesson.cost}</p>
        </section>
      ) : confirm && !solution ? (
        <div className="stack subtle">
          <p>
            Seeing the solution marks this attempt as guided. Explain it back to yourself before trying again.
          </p>
          <div className="actions">
            <button
              className="button"
              onClick={() => {
                reveal()
                show(true)
              }}
            >
              Reveal solution
            </button>
            <button className="text" onClick={() => ask(false)}>
              Keep trying
            </button>
          </div>
        </div>
      ) : (
        <button className="text" onClick={() => (solution ? show(true) : ask(true))}>
          <LockOpen />
          View worked solution
        </button>
      )}
      <section className="stack transfer">
        <h3>Take it further</h3>
        <p>{lesson.extension}</p>
        <SourceLink url={'https://leetcode.com/problems/' + lesson.leetcode + '/'}>
          Practice on LeetCode
        </SourceLink>
        <small>Optional related problem · {lesson.leetcode.split('-').join(' ')}</small>
      </section>
    </div>
  )
}
