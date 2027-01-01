import { useState } from 'react'
import { RefreshCw } from 'lucide-react'
import { api } from './api'
import { boardLabel, reason, type Schema } from './model'
import { ErrorNote } from './ui'

type Board = Schema['CatalogBoard'] | Schema['BoardReport'] | Schema['CompanyBoard']

export function localDate(value: string) {
  return new Date(value).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })
}

export function BoardTiming({ row, sync }: { row: Board; sync: boolean }) {
  const [submitted, setSubmitted] = useState<Schema['QueuedCheck']>()
  const [pending, setPending] = useState(false)
  const [error, fail] = useState('')
  const request = row.retry ?? row.firstCheck
  const first = !row.checked && !row.retry
  const queued = !!submitted || row.retryQueued
  const due = submitted?.due ?? ('due' in row ? row.due : row.nextCheck)

  async function enqueue(check: Schema['BoardRetry'] | Schema['FirstCheck']) {
    setPending(true)
    fail('')
    try {
      setSubmitted('checked' in check ? await api.retryBoard(check) : await api.prioritizeBoard(check))
    } catch (e: unknown) {
      fail(reason(e))
    } finally {
      setPending(false)
    }
  }

  return (
    <>
      {!!row.inventory && (row.inspected ?? 0) <= row.inventory && (
        <small>
          {(row.inspected ?? 0).toLocaleString()} of {row.inventory.toLocaleString()} source records checked.
        </small>
      )}
      {row.verified && <small>Last successful read · {localDate(row.verified)}</small>}
      {row.reading ? (
        <small>Checking this board now.</small>
      ) : row.retryAfter ? (
        <small>Provider pause until {localDate(row.retryAfter)}.</small>
      ) : row.continuing ? (
        <small>The next check will continue from the saved page.</small>
      ) : null}
      {sync && !row.reading && (
        <>
          {queued ? (
            <small role="status">
              {first ? 'First check prioritized' : 'Retry queued'}
              {due && Date.parse(due) > Date.now() ? ' for ' + localDate(due) + ' or later' : ''}. Refresh to
              see the latest check.
            </small>
          ) : (
            due &&
            (!row.retryAfter || Date.parse(due) > Date.parse(row.retryAfter)) && (
              <small>
                {Date.parse(due) > Date.now()
                  ? 'Next check due · ' + localDate(due)
                  : 'Waiting for an available worker.'}
              </small>
            )
          )}
          {request && !queued && !row.retryAfter && (
            <>
              {first && <small>Move this board ahead of routine checks. Provider pauses still apply.</small>}
              <button
                type="button"
                className="text queueRetry"
                disabled={pending}
                aria-label={
                  (first ? 'Prioritize first check for ' : 'Retry ') +
                  boardLabel('name' in row ? row.name : row.board.name || row.board.slug, row.board)
                }
                onClick={() => void enqueue(request)}
              >
                <RefreshCw /> {pending ? 'Queuing…' : first ? 'Prioritize first check' : 'Retry this board'}
              </button>
            </>
          )}
          {error && <ErrorNote message={error} />}
        </>
      )}
    </>
  )
}

export function BoardNotice({
  row,
  sync,
}: {
  row: Schema['CatalogBoard'] | Schema['CompanyBoard']
  sync: boolean
}) {
  if (
    !row.report &&
    !row.reading &&
    !row.retryQueued &&
    !row.retry &&
    !row.firstCheck &&
    !row.continuing &&
    !row.inventory
  )
    return null
  if (!sync && !row.reading && !row.retryAfter && !row.continuing && !row.inventory && !row.verified)
    return <small>{row.report}</small>
  return (
    <details className="checkDetails">
      <summary>
        {row.report || (!row.checked && !row.reading ? 'First check scheduled' : 'Check details')}
      </summary>
      <div>
        <BoardTiming key={row.retry?.checked} row={row} sync={sync} />
      </div>
    </details>
  )
}
