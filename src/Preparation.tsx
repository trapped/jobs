import { useEffect, useState, type ReactNode } from 'react'
import { ArrowRight, Sparkles } from 'lucide-react'
import { reason, type Schema } from './model'
import { ErrorNote, Spinner } from './ui'
import './preparation.css'

// Key each resource by its owner and item. A detached request must never
// populate an editor for a different person.
export function Load<T>({
  get,
  children,
  recovery,
}: {
  get: (signal: AbortSignal) => Promise<T>
  children: (data: T) => ReactNode
  recovery?: ReactNode
}) {
  const [result, set] = useState<T>()
  const [error, fail] = useState('')
  const [retry, again] = useState(0)
  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    void get(signal)
      .then((value) => {
        if (!signal.aborted) set(value)
      })
      .catch((e: unknown) => {
        if (!signal.aborted) fail(reason(e))
      })
    return () => controller.abort()
  }, [retry])
  if (error)
    return (
      <div className="empty">
        <ErrorNote message={error} />
        <button
          className="button"
          onClick={() => {
            fail('')
            again((n) => n + 1)
          }}
        >
          Retry
        </button>
        {recovery}
      </div>
    )
  return result === undefined ? (
    <div className="loading" role="status">
      <Spinner />
      Loading…
    </div>
  ) : (
    children(result)
  )
}

export function Feedback({ value }: { value: Schema['Feedback'] }) {
  return (
    <section className="prepFeedback stack" aria-label="AI feedback">
      <h3 className="inline">
        <Sparkles />
        AI feedback
      </h3>
      <p>{value.summary}</p>
      {value.points.map((item, i) => (
        <div key={i}>
          <h4>{item.topic}</h4>
          <p>{item.finding}</p>
          <p className="prepAction">
            <ArrowRight />
            {item.action}
          </p>
        </div>
      ))}
      <div>
        <h4>Next step</h4>
        <p>{value.next}</p>
      </div>
    </section>
  )
}
