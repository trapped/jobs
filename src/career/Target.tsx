import { useState } from 'react'
import { ArrowLeft, ArrowRight, Check } from 'lucide-react'
import { api } from '../api'
import { company, starting, type Listing, type Workspace } from '../model'
import { Load } from '../Preparation'
import { ErrorNote, Field, Modal } from '../ui'
import { join } from './content'

type Scope = 'shortlist' | 'pipeline' | 'manual'
const scopes = { shortlist: 'Shortlist', pipeline: 'Pipeline', manual: 'Added by you' }

export function TargetDialog({
  profile,
  counts,
  replacing,
  apply,
  close,
}: {
  profile: string
  counts: Workspace['counts']
  replacing: boolean
  apply: (value: string) => void
  close: () => void
}) {
  const [scope, setScope] = useState<Scope>(
    counts.shortlist ? 'shortlist' : counts.pipeline ? 'pipeline' : 'manual',
  )
  const [offset, setOffset] = useState(0)
  const [term, search] = useState('')
  const [query, filter] = useState('')
  const [id, select] = useState('')
  const selection = {
    ...starting,
    profile,
    offset,
    term: query,
    view: scope === 'manual' ? ('discover' as const) : scope,
    source: scope === 'manual' ? 'manual' : '',
  }
  return (
    <Modal title="Use a saved job" close={close} wide>
      {id ? (
        <Load get={(signal) => api.details({ profile, id }, signal)} key={id}>
          {(details) => (
            <TargetText listing={details.job} replacing={replacing} back={() => select('')} apply={apply} />
          )}
        </Load>
      ) : (
        <>
          <div className="body stack">
            <p>
              Pick a listing to preview its title and description. Application notes and answers stay
              separate.
            </p>
            <div className="actions" role="group" aria-label="Job list">
              {(['shortlist', 'pipeline', 'manual'] as const).map((key) => (
                <button
                  key={key}
                  className={'button' + (scope === key ? ' primary' : '')}
                  aria-pressed={scope === key}
                  onClick={() => {
                    setScope(key)
                    setOffset(0)
                    search('')
                    filter('')
                  }}
                >
                  {scopes[key]}
                </button>
              ))}
            </div>
            <form
              className="targetSearch"
              onSubmit={(event) => {
                event.preventDefault()
                filter(term)
                setOffset(0)
              }}
            >
              <Field label="Find a job" type="search" value={term} max={1200} onChange={search} />
              <button className="button">Search</button>
            </form>
            <Load key={JSON.stringify(selection)} get={(signal) => api.workspace(selection, signal)}>
              {(results) => (
                <>
                  {results.filterError ? (
                    <ErrorNote message={results.filterError} />
                  ) : (
                    !results.jobs.length && (
                      <p>
                        No jobs found. Try a different list or paste a role directly into the target field.
                      </p>
                    )
                  )}
                  {results.jobs.map(({ id, job, closed }) => (
                    <button className="edition" key={id} onClick={() => select(id)}>
                      <span>
                        <strong>{job.title}</strong>
                        <small>{join(company(job), job.location, closed ? 'Closed' : '')}</small>
                      </span>
                      <ArrowRight />
                    </button>
                  ))}
                  {(offset > 0 || results.total > 40) && (
                    <div className="actions">
                      <button className="button" disabled={!offset} onClick={() => setOffset(offset - 40)}>
                        Previous
                      </button>
                      <button
                        className="button"
                        disabled={offset + 40 >= results.total}
                        onClick={() => setOffset(offset + 40)}
                      >
                        Next
                      </button>
                    </div>
                  )}
                </>
              )}
            </Load>
          </div>
          <footer>
            <button className="text" onClick={close}>
              Cancel
            </button>
          </footer>
        </>
      )}
    </Modal>
  )
}

function TargetText({
  listing,
  replacing,
  back,
  apply,
}: {
  listing: Listing
  replacing: boolean
  back: () => void
  apply: (value: string) => void
}) {
  const source = [join(listing.title, company(listing), listing.location), listing.description]
    .filter(Boolean)
    .join('\n\n')
  const [target, edit] = useState(() => source.slice(0, 6000).replace(/[\uD800-\uDBFF]$/, ''))
  return (
    <>
      <div className="body stack">
        <p>
          Review the job text before using it as context. You can edit it here. It will only be sent to
          Bifrost if you request a draft or review.
        </p>
        {source.length > 6000 && (
          <p className="muted">
            Showing the first 6,000 characters. Paste the most relevant requirements if they appear later in
            the listing.
          </p>
        )}
        <Field label="Job text" value={target} onChange={edit} rows={12} max={6000} />
      </div>
      <footer>
        <button className="text" onClick={back}>
          <ArrowLeft />
          Back
        </button>
        <button className="button primary" disabled={!target.trim()} onClick={() => apply(target.trim())}>
          <Check />
          {replacing ? 'Replace target' : 'Use as target'}
        </button>
      </footer>
    </>
  )
}

const terms = (s: string) =>
  ' ' +
  s
    .toLowerCase()
    .replace(/[^\p{L}\d+#.]+/gu, ' ')
    .replace(/\.(?= |$)/g, '') +
  ' '
export function TargetSkills({
  target,
  document,
  skills,
}: {
  target: string
  document: string
  skills: string
}) {
  const job = terms(target)
  const text = terms(document)
  const relevant = Array.from(
    new Set(
      skills
        .split(/[,;\n]/)
        .map((s) => s.trim())
        .filter((s) => s && job.includes(terms(s))),
    ),
  )
  if (!relevant.length) return null
  const mentioned = relevant.filter((s) => text.includes(terms(s)))
  const missing = relevant.filter((s) => !text.includes(terms(s)))
  return (
    <div className="stack targetSkills">
      <h3>Skills in the target role</h3>
      <p className="muted">
        Exact terms from your saved skills that appear in the job text. Check that you can support each one
        with an example.
      </p>
      {mentioned.length > 0 && (
        <p>
          <strong>In your draft</strong> · {mentioned.join(', ')}
        </p>
      )}
      {missing.length > 0 && (
        <p>
          <strong>Consider adding evidence</strong> · {missing.join(', ')}
        </p>
      )}
    </div>
  )
}
