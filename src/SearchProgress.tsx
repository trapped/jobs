import { Check, Timer } from 'lucide-react'
import type { Schema, Search, Workspace } from './model'

type Snapshot = Schema['SearchProgress']
type Phase = Snapshot['stage']

const phases: Record<Phase, { name: string; heading: string }> = {
  queued: { name: 'Start', heading: 'Search queued' },
  boards: { name: 'Boards', heading: 'Checking watched boards' },
  catalog: { name: 'Find', heading: 'Finding openings' },
  ranking: { name: 'Rank', heading: 'Checking fit' },
  comparing: { name: 'AI', heading: 'Comparing ambiguous titles' },
  publishing: { name: 'Results', heading: 'Saving results' },
}
function amount(n: number, noun: string) {
  return n.toLocaleString() + ' ' + noun + (n === 1 ? '' : 's')
}
function elapsed(seconds: number) {
  const minutes = Math.floor(seconds / 60)
  return (minutes ? minutes + 'm ' : '') + (seconds % 60) + 's'
}

export function SearchProgress({
  snapshot: p,
  search,
  boards,
  previous,
}: {
  snapshot: Snapshot
  search: Search
  boards: Workspace['boards']
  previous: boolean
}) {
  const steps: Phase[] = ['queued']
  if (boards.length) steps.push('boards')
  steps.push('catalog', 'ranking')
  if (search.criteria.assist || p.comparing) steps.push('comparing')
  steps.push('publishing')
  const index = steps.indexOf(p.stage)
  const checked = boards.filter((b) => b.current)
  let detail: string
  let count: { value: number; total: number; label: string } | undefined
  switch (p.stage) {
    case 'queued':
      detail = 'Waiting for a search worker. You can leave this page and return to the search.'
      break
    case 'boards':
      detail =
        checked.length +
        ' of ' +
        boards.length +
        ' boards processed · ' +
        amount(
          checked.reduce((sum, b) => sum + b.observed, 0),
          'listing',
        ) +
        ' read'
      count = { value: checked.length, total: boards.length, label: 'Boards processed' }
      break
    case 'catalog':
      detail = p.scanned
        ? amount(p.scanned, 'posting') + ' checked · ' + p.candidates.toLocaleString() + ' keyword matches'
        : search.criteria.portfolio
          ? 'Searching the selected portfolio.'
          : search.criteria.onlyBoards
            ? 'Searching the saved watchlist.'
            : 'Searching the shared job catalog.'
      break
    case 'ranking':
      detail =
        p.evaluated.toLocaleString() +
        ' of ' +
        amount(p.candidates, 'posting') +
        ' reviewed · ' +
        p.matched.toLocaleString() +
        ' results so far'
      count = { value: p.evaluated, total: p.candidates, label: 'Postings reviewed' }
      break
    case 'comparing':
      detail = 'Reviewing ' + amount(p.comparing, 'title') + ' through Bifrost.'
      break
    case 'publishing':
      detail = 'Preparing ' + amount(p.matched, 'result') + ' for your search.'
      break
  }
  return (
    <section className="searchProgress" aria-label="Search progress">
      <div className="progressHeader">
        <h3 role="status">{phases[p.stage].heading}</h3>
        <span className="elapsed">
          <Timer aria-hidden="true" />
          {elapsed(p.elapsed)}
        </span>
      </div>
      <p>{detail}</p>
      {count && count.total > 0 && (
        <progress aria-label={count.label} max={count.total} value={count.value} />
      )}
      <ol aria-label="Search steps">
        {steps.map((key, i) => {
          const skipped = key === 'comparing' && index > i && !p.comparing
          const current = i === index
          return (
            <li
              key={key}
              aria-current={current ? 'step' : undefined}
              className={skipped ? 'skipped' : i < index ? 'done' : ''}
            >
              <span aria-hidden="true">
                {skipped ? '–' : i < index ? <Check /> : current ? <i /> : i + 1}
              </span>
              {phases[key].name}
              {skipped && <span className="progressA11y">skipped</span>}
            </li>
          )
        })}
      </ol>
      {previous && <small>Showing the previous results until this refresh finishes.</small>}
    </section>
  )
}
