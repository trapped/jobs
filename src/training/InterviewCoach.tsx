import { useState } from 'react'
import { ChevronDown, Sparkles } from 'lucide-react'
import type { Schema } from '../model'
import { Feedback } from '../Preparation'
import { ErrorNote, Field, Spinner } from '../ui'

type Action = Schema['InterviewCoachRequest']['action']
export type Critique = { response: Schema['InterviewResponse']; code: string; value: Schema['Feedback'] }

export function InterviewCoach({
  ai,
  work,
  feedback,
  request,
  pending,
  error,
  blocked,
  ready,
  addNote,
}: {
  ai: boolean
  work: Schema['TrainingWork'] & { interview: Schema['InterviewWork'] }
  feedback: Critique | undefined
  request: (action: Action, question: string) => void
  pending: boolean
  error: string
  blocked: boolean
  ready: boolean
  addNote: (notes: string) => void
}) {
  const [question, ask] = useState('')
  const { step, response } = work.interview
  const canDiscuss = !!response.approach.trim()
  const reviewing = step === 'review'
  return (
    <details
      className="prepDisclosure coach"
      open={reviewing || pending || !!feedback || !!error || undefined}
    >
      <summary>
        <span className="inline">
          <Sparkles />
          AI interviewer
        </span>
        <ChevronDown />
      </summary>
      <div className="stack">
        {ai ? (
          <>
            <p>
              Share the case, your responses, diagram, lab code, test summary and question through Bifrost.
              Keep sensitive details out. Your notes stay private.
            </p>
            <Field
              label="Question for the interviewer"
              max={1000}
              rows={2}
              placeholder="Which assumption should I stress-test?"
              value={question}
              onChange={ask}
            />
            <div className="actions">
              {!reviewing && (
                <button className="button" disabled={blocked} onClick={() => request('hint', question)}>
                  Ask for a hint
                </button>
              )}
              {step === 'adapt' && !response.probe && (
                <button
                  className="button"
                  disabled={blocked || !canDiscuss}
                  onClick={() => request('probe', question)}
                >
                  Ask me a follow-up
                </button>
              )}
              {reviewing && (
                <button
                  className="button"
                  disabled={blocked || !canDiscuss}
                  onClick={() => request('review', question)}
                >
                  <Sparkles />
                  Review my answer
                </button>
              )}
              {pending && <Spinner />}
            </div>
            {!canDiscuss && (reviewing || step === 'adapt') && (
              <small>Add your approach in Build to get a response.</small>
            )}
            {(!reviewing || !ready) && (
              <small>
                {reviewing
                  ? 'A critique before completing your answers and checks counts as guided practice.'
                  : 'Hints count as guided practice. An extra interviewer question leaves your rating options unchanged.'}
              </small>
            )}
            <ErrorNote message={error} />
            {feedback && (
              <>
                {(feedback.code !== work.code || feedback.response !== response) && (
                  <small>This feedback refers to an earlier version of your answer.</small>
                )}
                <Feedback value={feedback.value} />
                <button
                  className="text"
                  disabled={
                    work.notes.length + feedback.value.next.length + 1 > 4000 ||
                    work.notes.includes(feedback.value.next)
                  }
                  onClick={() => addNote([work.notes, feedback.value.next].filter(Boolean).join('\n'))}
                >
                  Add next step to notes
                </button>
              </>
            )}
          </>
        ) : (
          <p>Bifrost is off. You can use the lesson hints, worked answer and self-assessment without AI.</p>
        )}
      </div>
    </details>
  )
}
