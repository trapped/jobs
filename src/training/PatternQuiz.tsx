import { useEffect, useRef, useState } from 'react'
import { ArrowRight, CheckCircle2, CircleX, RotateCcw, Shuffle } from 'lucide-react'
import type { Schema } from '../model'
import { Modal } from '../ui'

type Unit = Schema['UnitProgress']
type Prompt = { unit: Unit; options: number[] }
function shuffle<T>(values: T[]) {
  return values
    .map((value) => ({ value, rank: Math.random() }))
    .sort((a, b) => a.rank - b.rank)
    .map(({ value }) => value)
}
function draw(units: Unit[]): Prompt[] {
  return shuffle(units).map((unit) => ({
    unit,
    options: shuffle(unit.pattern.options.map((_, index) => index)),
  }))
}

export function PatternQuiz({
  units,
  choose,
  close,
}: {
  units: Unit[]
  choose: (id: string) => void
  close: () => void
}) {
  // Freeze the filtered selection when the quiz opens. A lesson becoming due
  // during the round must not change the question underneath the learner.
  const [deck, setDeck] = useState(() => draw(units))
  const [index, show] = useState(0)
  const [answers, record] = useState<number[]>([])
  const [retrying, retry] = useState(false)
  const questions = deck.slice(0, 5)
  const prompt = questions[index]
  const answer = answers[index]
  const missed = questions.filter((item, i) => answers[i] !== item.unit.pattern.correct)
  const body = useRef<HTMLDivElement>(null)
  const feedback = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (answer === undefined) {
      if (body.current) body.current.scrollTop = 0
      body.current?.querySelector('h3')?.focus({ preventScroll: true })
    } else feedback.current?.scrollIntoView({ block: 'nearest' })
  }, [index, answer])
  function start(next: Prompt[], redo = false) {
    setDeck(next)
    retry(redo)
    show(0)
    record([])
  }
  return (
    <Modal title="Pattern quiz" close={close}>
      {prompt ? (
        <>
          <div className="body stack quizRound" ref={body}>
            <h3 tabIndex={-1}>
              Question {index + 1} of {questions.length}
            </h3>
            <p>{prompt.unit.pattern.question}</p>
            <div className="stack checkpoint" role="group" aria-label="Choose an approach">
              {prompt.options.map((option, i) => {
                const right = option === prompt.unit.pattern.correct
                const selected = answer === option
                return (
                  <button
                    key={option}
                    aria-pressed={selected}
                    aria-disabled={answer !== undefined}
                    className={answer === undefined ? '' : right ? 'correct' : selected ? 'incorrect' : ''}
                    onClick={() => {
                      if (answer === undefined) record([...answers, option])
                    }}
                  >
                    <span>{String.fromCharCode(65 + i)}</span>
                    {prompt.unit.pattern.options[option]}
                    {answer !== undefined && right && <CheckCircle2 aria-label="Correct approach" />}
                    {selected && !right && <CircleX aria-label="Incorrect approach" />}
                  </button>
                )
              })}
            </div>
            {answer === undefined ? (
              <small>
                Pick an approach before seeing the topic. This quiz leaves your review schedule unchanged.
              </small>
            ) : (
              <div className="stack quizWhy" ref={feedback} role="status">
                <h4>
                  {answer === prompt.unit.pattern.correct ? 'Correct' : 'Review this approach'} ·{' '}
                  {prompt.unit.topic}
                </h4>
                {answer !== prompt.unit.pattern.correct && (
                  <p>{prompt.unit.pattern.options[prompt.unit.pattern.correct]}</p>
                )}
                <p>{prompt.unit.pattern.why}</p>
              </div>
            )}
          </div>
          <footer>
            <button className="text" onClick={close}>
              End quiz
            </button>
            <button
              className="button primary"
              disabled={answer === undefined}
              onClick={() => show(index + 1)}
            >
              {index === questions.length - 1 ? 'See results' : 'Next question'} <ArrowRight />
            </button>
          </footer>
        </>
      ) : (
        <>
          <div className="body stack quizRound" ref={body}>
            <h3 tabIndex={-1}>
              {questions.length - missed.length} of {questions.length} correct
            </h3>
            <p>
              {missed.length
                ? 'Revisit a missed pattern or try the questions again.'
                : 'You recognized every pattern. Try implementing one from memory.'}{' '}
              Choose a lesson to open it.
            </p>
            {questions.map(({ unit }, i) => {
              const correct = answers[i] === unit.pattern.correct
              return (
                <button className="quizTopic" key={unit.id} onClick={() => choose(unit.id)}>
                  {correct ? (
                    <CheckCircle2 className="good" aria-label="Correct" />
                  ) : (
                    <CircleX className="red" aria-label="Missed" />
                  )}
                  <span>
                    {unit.topic}
                    <small>{unit.title}</small>
                  </span>
                  <ArrowRight />
                </button>
              )
            })}
          </div>
          <footer>
            <button className="text" onClick={close}>
              Done
            </button>
            {missed.length > 0 && (
              <button className="button" onClick={() => start(draw(missed.map((item) => item.unit)), true)}>
                <RotateCcw /> Retry missed
              </button>
            )}
            <button
              className="button primary"
              onClick={() => start(retrying || deck.length <= 5 ? draw(units) : deck.slice(5))}
            >
              <Shuffle /> {retrying || deck.length <= 5 ? 'New round' : 'Next round'}
            </button>
          </footer>
        </>
      )}
    </Modal>
  )
}
