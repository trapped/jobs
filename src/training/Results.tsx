import { CheckCircle2, CircleX } from 'lucide-react'
import type { Schema } from '../model'
import type { Result } from './runtime'

export type Report = { results: Result[]; cases: Schema['Case'][]; custom: boolean }
export function summary(report: Report) {
  const { results, cases, custom } = report
  const passed = results.filter((r) => r.pass).length
  const bad = results.findIndex((r) => !r.pass)
  const result = results[bad],
    test = cases[bad]
  return (
    (custom ? 'Custom run' : passed + ' of ' + cases.length + ' passed') +
    (test && result
      ? ' · ' +
        test.focus +
        '\nArguments ' +
        test.arguments +
        (test.expected ? '\nExpected ' + test.expected : '') +
        '\n' +
        (result.error || 'Received ' + result.actual)
      : '')
  )
}
export function Results({ report }: { report: Report }) {
  const { cases, results, custom } = report
  const passed = results.filter((r) => r.pass).length
  const first = results.findIndex((r) => !r.pass)
  return (
    <section className="testReport" aria-label="Test results">
      <h4 role="status">{custom ? 'Custom result' : passed + ' of ' + cases.length + ' tests passed'}</h4>
      {results.map((r, i) => {
        const t = cases[i]
        if (!t) return null
        return (
          <details key={i} open={i === first || custom}>
            <summary>
              {r.pass ? (
                <CheckCircle2 className="good" />
              ) : (
                (!custom || r.error) && <CircleX className="red" />
              )}
              {t.focus}
            </summary>
            <div>
              <code tabIndex={t.arguments.length > 256 ? 0 : undefined}>
                solve({t.arguments.slice(1, -1)})
              </code>
              {!custom && (
                <p>
                  Expected <code>{t.expected}</code>
                </p>
              )}
              {r.error ? (
                <pre className="red">{r.error}</pre>
              ) : (
                <p>
                  Returned <code>{r.actual}</code>
                </p>
              )}
              {r.log && (
                <pre>
                  Output{'\n'}
                  {r.log}
                </pre>
              )}
            </div>
          </details>
        )
      })}
      {results.length < cases.length && <small>Stopped at the first error. Fix it and run again.</small>}
    </section>
  )
}
