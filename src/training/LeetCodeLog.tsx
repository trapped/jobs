import { useEffect, useState } from 'react'
import { BookOpenCheck, Save, Sparkles } from 'lucide-react'
import { api } from '../api'
import { Feedback } from '../Preparation'
import { type Notice, type Schema } from '../model'
import { Choice, ErrorNote, Field, Modal, SourceLink, Spinner, useTask } from '../ui'
import type { Language } from './runtime'

type Work = Schema['LeetCodeWork']
type Record = Pick<Schema['LeetCodeRecord'], 'rev' | 'work'>
type Props = {
  profile: string
  lesson: Schema['Lesson']
  language: Language
  ai: boolean
  notice: Notice
  setDirty: (value: boolean) => void
  initial: Record | undefined
  saved: (value: Record) => void
  close: () => void
}
const languages = {
  python: 'Python',
  javascript: 'JavaScript',
  typescript: 'TypeScript',
  java: 'Java',
  cpp: 'C++',
  go: 'Go',
  rust: 'Rust',
  csharp: 'C#',
}
const statuses = { working: 'In progress', revisit: 'Try again', solved: 'Solved' }

export function LeetCodeLog({
  profile,
  lesson,
  language,
  ai,
  notice,
  setDirty,
  initial,
  saved,
  close,
}: Props) {
  const [work, set] = useState<Work>(
    () => initial?.work ?? { language, status: 'working', brief: '', code: '', notes: '' },
  )
  const [changed, mark] = useState(false)
  const [question, ask] = useState('')
  const [feedback, review] = useState<Schema['Feedback']>()
  const submit = useTask()
  const coach = useTask()
  const pending = submit.pending || coach.pending
  useEffect(() => setDirty(changed), [changed, setDirty])
  function edit(patch: Partial<Work>) {
    set((prev) => ({ ...prev, ...patch }))
    mark(true)
    if (patch.code !== undefined || patch.language !== undefined || patch.brief !== undefined)
      review(undefined)
    submit.clear()
    coach.clear()
  }
  function dismiss() {
    if (!submit.pending && (!changed || window.confirm('Discard changes to the LeetCode log?'))) close()
  }
  function save() {
    submit.run(async () => {
      const receipt = await api.saveLeetCodeLog({ profile, lesson: lesson.id, rev: initial?.rev ?? 0, work })
      saved({ rev: receipt.rev, work })
      notice('LeetCode log saved')
      close()
    })
  }
  function request(action: 'leetcode-hint' | 'leetcode-review') {
    coach.run(async () => {
      const result = await api.coach({
        profile,
        lesson: lesson.id,
        action,
        question,
        brief: work.brief,
        code: work.code,
        language: work.language,
        testResult: '',
      })
      review(result)
    })
  }
  return (
    <Modal title="LeetCode log" wide close={dismiss}>
      <div className="body stack leetcodeLog">
        <div className="inline">
          <BookOpenCheck />
          <SourceLink url={'https://leetcode.com/problems/' + lesson.leetcode + '/'}>
            {lesson.leetcode.replaceAll('-', ' ')}
          </SourceLink>
        </div>
        <p className="muted">
          Try this related problem on LeetCode, then record how it went here. Only Jobs stores this log. Your
          local lesson, code and review schedule stay separate.
        </p>
        <div className="stack" inert={pending}>
          <div className="two">
            <Choice
              label="LeetCode status"
              value={work.status}
              onChange={(status) => edit({ status })}
              options={['working', 'revisit', 'solved']}
              labels={statuses}
            />
            <Choice
              label="Solution language"
              value={work.language}
              onChange={(language) => edit({ language })}
              options={['python', 'javascript', 'typescript', 'java', 'cpp', 'go', 'rust', 'csharp']}
              labels={languages}
            />
          </div>
          <Field
            label="Problem in your own words"
            value={work.brief}
            max={1800}
            rows={3}
            onChange={(brief) => edit({ brief })}
            placeholder="What are the inputs, expected output and constraints?"
          />
          <label className="field">
            Your LeetCode solution
            <textarea
              className="externalCode"
              spellCheck={false}
              autoCorrect="off"
              autoCapitalize="off"
              rows={8}
              value={work.code}
              onChange={(e) => edit({ code: e.target.value })}
              placeholder="Paste your own code here for review"
            />
            <small>Optional · This code is never executed by Jobs.</small>
          </label>
          {work.code.length > 16000 && <ErrorNote message="Shorten your solution to 16,000 characters." />}
          <Field
            label="LeetCode notes"
            value={work.notes}
            max={4000}
            rows={3}
            onChange={(notes) => edit({ notes })}
            placeholder="Which pattern transferred? What tripped you up?"
          />
          {ai && (
            <>
              <h3 className="inline">
                <Sparkles />
                Ask the coach
              </h3>
              <p className="muted">
                Add a brief summary above. Bifrost will receive the problem name, your summary, code, language
                and question. Your notes stay out of the request.
              </p>
              <Field
                label="Question about this solution"
                value={question}
                onChange={ask}
                max={1000}
                rows={2}
              />
              <div className="actions">
                <button
                  className="button"
                  disabled={!work.brief.trim() || pending || work.code.length > 16000}
                  onClick={() => request('leetcode-hint')}
                >
                  Ask for a hint
                </button>
                <button
                  className="button"
                  disabled={!work.brief.trim() || !work.code.trim() || pending || work.code.length > 16000}
                  onClick={() => request('leetcode-review')}
                >
                  Review LeetCode solution
                </button>
              </div>
            </>
          )}
        </div>
        {coach.pending && (
          <div className="inline" role="status">
            <Spinner />
            Waiting for feedback…
          </div>
        )}
        <ErrorNote message={coach.error} />
        {feedback && (
          <>
            <Feedback value={feedback} />
            <button
              className="text"
              disabled={
                pending ||
                work.notes.length + feedback.next.length + 1 > 4000 ||
                work.notes.includes(feedback.next)
              }
              onClick={() => edit({ notes: [work.notes, feedback.next].filter(Boolean).join('\n') })}
            >
              Add next step to notes
            </button>
          </>
        )}
        <ErrorNote message={submit.error} />
      </div>
      <footer>
        <button className="text" disabled={submit.pending} onClick={dismiss}>
          Cancel
        </button>
        <button
          className="button primary"
          disabled={pending || work.code.length > 16000 || (!changed && !!initial)}
          onClick={save}
        >
          {submit.pending ? <Spinner /> : <Save />}Save LeetCode log
        </button>
      </footer>
    </Modal>
  )
}
