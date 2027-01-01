import { lazy, Suspense, useState, useEffect, useRef } from 'react'
import { Play, RotateCcw, Square } from 'lucide-react'
import type { Schema } from '../model'
import { Choice, ErrorNote, Field, Spinner, useTask } from '../ui'
import { Results, summary, type Report } from './Results'
import { runCases } from './run'
import type { Language } from './runtime'

const Editor = lazy(() => import('./Editor'))

export function starter(lesson: Schema['Lesson'], language: Language) {
  const repair = lesson.interview?.repair
  if (repair) return repair[language]
  return language === 'python'
    ? 'def solve(' + lesson.parameters + '):\n    # Write your solution here\n    pass'
    : 'function solve(' + lesson.parameters + ') {\n  // Write your solution here\n}'
}

export function useWorkbench(
  lesson: Schema['Lesson'],
  work: Schema['TrainingWork'],
  change: (patch: Partial<Schema['TrainingWork']>) => void,
  locked: boolean,
  clearFeedbackError: () => void,
) {
  const run = useTask()
  const [editor, setEditor] = useState({ key: 0, initial: work.code })
  const [report, setReport] = useState<Report>()
  const [custom, setCustom] = useState('')
  const [mode, setMode] = useState<'tests' | 'custom'>('tests')
  const controller = useRef<AbortController | null>(null)
  const currentCode = useRef(work.code)
  const oversize = work.code.length > 16000
  const blocked = locked || run.pending || oversize
  useEffect(() => () => controller.current?.abort(), [])
  function edit(code: string, language = work.language) {
    currentCode.current = code
    change({ language, code, passed: -1 })
    setReport(undefined)
    run.clear()
    clearFeedbackError()
  }
  function reset(language: Language, code = starter(lesson, language)) {
    if (
      work.code !== starter(lesson, work.language) &&
      !window.confirm('Replace the code in the editor? Your notes will stay.')
    )
      return
    edit(code, language)
    setEditor((s) => ({ key: s.key + 1, initial: code }))
  }
  function execute() {
    if (blocked) return
    run.run(async () => {
      const local = mode === 'custom'
      let cases = lesson.tests
      if (local) {
        try {
          const args: unknown = JSON.parse(custom)
          if (!Array.isArray(args) || args.length !== lesson.parameters.split(',').length) throw Error()
          cases = [{ arguments: JSON.stringify(args), expected: '', focus: 'Custom input' }]
        } catch {
          throw Error(
            'Use a JSON array with one item per parameter, for example ' + lesson.tests[0]?.arguments + '.',
          )
        }
      }
      const task = new AbortController()
      controller.current = task
      const code = work.code
      setReport(undefined)
      if (!local) change({ passed: -1 })
      const results = await runCases({ language: work.language, code, cases }, task.signal)
      if (code !== currentCode.current || task.signal.aborted) return
      setReport({ results, cases, custom: local })
      if (!local) change({ passed: results.filter((r) => r.pass).length })
    })
  }

  return {
    resultText: report ? summary(report).slice(0, 1200) : '',
    currentCode,
    reset,
    blocked,
    codeEditor: (
      <section className="editorBlock">
        <header>
          <h3>Solution</h3>
          <div className="actions">
            <Choice
              label="Language"
              value={work.language}
              options={['python', 'javascript']}
              labels={{ python: 'Python', javascript: 'JavaScript' }}
              disabled={run.pending || locked}
              onChange={(language) => reset(language)}
            />
            <button
              className="icon"
              aria-label="Reset code"
              title="Reset code"
              disabled={run.pending || locked}
              onClick={() => reset(work.language)}
            >
              <RotateCcw />
            </button>
          </div>
        </header>
        <Suspense
          fallback={
            <div className="loading">
              <Spinner />
              Loading editor…
            </div>
          }
        >
          <Editor
            key={editor.key}
            initial={editor.initial}
            language={work.language}
            change={edit}
            run={execute}
          />
        </Suspense>
        <div className="editorFoot stack">
          <header>
            <button
              className="text"
              disabled={run.pending}
              onClick={() => {
                setMode(mode === 'tests' ? 'custom' : 'tests')
                run.clear()
                setReport(undefined)
              }}
            >
              {mode === 'tests' ? 'Custom input' : 'Use lesson tests'}
            </button>
            {run.pending ? (
              <button className="button" onClick={() => controller.current?.abort()}>
                <Square />
                Stop
              </button>
            ) : (
              <button className="button primary" disabled={blocked} onClick={execute}>
                <Play />
                {mode === 'tests' ? 'Run tests' : 'Run input'}
              </button>
            )}
          </header>
          {mode === 'custom' && (
            <Field
              label="Arguments as a JSON array"
              value={custom}
              max={2500}
              rows={2}
              placeholder={lesson.tests[0]?.arguments ?? '[]'}
              onChange={setCustom}
            />
          )}
          <small>
            Runs on this device · {work.language === 'python' ? 'Python subset · ' : ''}Ctrl / ⌘ + Enter to
            run. Press Esc then Tab to leave the editor.
          </small>
          {oversize && <ErrorNote message="Shorten your solution to 16,000 characters." />}
          <ErrorNote message={run.error} />
          {report && <Results report={report} />}
          {work.passed >= 0 && !report && (
            <p role="status">
              {work.passed} of {lesson.tests.length} tests passed in this draft.
            </p>
          )}
        </div>
      </section>
    ),
  }
}
