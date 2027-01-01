import { useEffect, useState } from 'react'
import {
  Bookmark,
  BookmarkCheck,
  BriefcaseBusiness,
  CalendarDays,
  Check,
  ChevronRight,
  CircleAlert,
  CircleCheck,
  Download,
  FileText,
  History,
  ListPlus,
  MapPin,
  Pencil,
  Plus,
  Sparkles,
  Trash2,
  X,
} from 'lucide-react'
import { api } from './api'
import { ImportJob } from './Search'
import {
  company,
  label,
  pay,
  formatPay,
  reason,
  stages,
  timeAgo,
  type Edit,
  type Job,
  type Notice,
  type Schema,
  type Stage,
  type Workspace,
} from './model'
import { Badge, Choice, ErrorNote, Field, Modal, SourceLink, Spinner, Switch, useTask } from './ui'

const payLabels = {
  target: 'On-target earnings',
  total: 'Total compensation',
  compensation: 'Compensation',
  regional: 'Regional pay',
  base: 'Base pay',
} satisfies Record<Schema['PayDisclosure']['kind'], string>

const publishedDate = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
  timeZone: 'UTC',
})

// Dates without times are calendar days in the provider's listing. Preserve
// the displayed day even when the operator is in a different time zone.
function publishedOn(value: string) {
  const day = value.slice(0, 10)
  if (!/^\d{4}-\d{2}-\d{2}$/.test(day)) return ''
  const date = new Date(day)
  if (!Number.isFinite(date.getTime()) || date.toISOString().slice(0, 10) !== day) return ''
  return publishedDate.format(date)
}

// A fresh observation confirms visibility. It does not change the date
// on which the employer first posted a role.
function olderPosting(job: Job) {
  if (job.closed || job.source === 'manual' || !publishedOn(job.job.published)) return false
  return Date.parse(job.seen) - Date.parse(job.job.published.slice(0, 10)) >= 180 * 86400000
}

function sourceDate(job: Job, detailed = false) {
  const published = publishedOn(job.job.published)
  const updated = timeAgo(job.seen).replace(/^Just/, 'just')
  if (job.source === 'manual') return 'Updated ' + updated
  const seen = 'Last seen ' + updated
  const expiry = publishedOn(job.job.expires ?? '')
  const dates = [
    published && 'Posted ' + published,
    expiry && (job.closed ? 'Deadline ' : 'Closes ') + expiry,
    (!published || detailed) && seen,
  ]
  return dates.filter(Boolean).join(' · ')
}

type Details = Schema['Details']
export function Row({
  job,
  select,
  selected,
  search,
}: {
  job: Job
  select: () => void
  selected: boolean
  search: boolean
}) {
  const j = job.job
  const currency = j.bands?.[0]?.pay.currency
  const salary =
    currency && job.fit.annualLow && job.bucket === 'match'
      ? 'From ' + job.fit.annualLow.toLocaleString('en-GB') + ' ' + currency + ' / year · ' + pay(j)
      : pay(j)
  return (
    <button className={'row' + (selected ? ' current' : '')} aria-pressed={selected} onClick={select}>
      <Badge job={j} />
      <span className="rowInfo">
        <span className="org">{company(j)}</span>
        <strong>{j.title}</strong>
        <span className="location">
          {[
            j.location,
            j.work !== 'unknown' && !j.location.toLowerCase().includes(j.work) ? j.work : '',
            salary,
          ]
            .filter(Boolean)
            .join(' · ')}
        </span>
        <span className="sourceLine">
          {label(job.source)} · {sourceDate(job)}
        </span>
        <span className="tags">
          {job.closed && <span className="tag warn">Closed</span>}
          {job.unconfirmed && <span className="tag warn">Check availability</span>}
          {olderPosting(job) && <span className="tag warn">Posted 180+ days ago</span>}
          {job.stage && <span className="tag stage">{stages[job.stage]}</span>}
          {job.followUp && (
            <span className="tag">
              <CalendarDays />
              {job.followUp}
            </span>
          )}
          {job.nextAction && <span className="action">{job.nextAction}</span>}
          {search &&
            !job.stage &&
            !job.unconfirmed &&
            (job.bucket === 'flagged' ? (
              <span className="tag warn">Flagged</span>
            ) : job.bucket === 'match' ? (
              <span className="tag positive">Role match</span>
            ) : job.bucket === 'check' ? (
              <span className="tag">Needs checking</span>
            ) : null)}
          {search && job.fit.locationHit && <span className="tag">{job.fit.locationHit} listed</span>}
          {search && job.fit.regionHit && (
            <span className="tag">{job.fit.regionHit} · check eligibility</span>
          )}
        </span>
      </span>
      <span className="rowRight">
        {job.stage === 'saved' || job.stage === 'preparing' ? <BookmarkCheck /> : <ChevronRight />}
      </span>
    </button>
  )
}

const stageNames = [
  'saved',
  'preparing',
  'applied',
  'interview',
  'offer',
  'rejected',
  'withdrawn',
  'dismissed',
] as const
function Editor({
  details,
  data,
  close,
  done,
}: {
  details: Details & { change: Edit }
  data: Workspace
  close: () => void
  done: () => void
}) {
  const [edit, set] = useState(details.change)
  const [confirm, ask] = useState(false)
  const [facts, select] = useState<string[]>([])
  const [dirty, touch] = useState(false)
  const [printing, print] = useState(false)
  const [discard, warn] = useState(false)
  const { packet } = edit
  const task = useTask()
  function patch(changes: Partial<Edit>) {
    touch(true)
    set((v) => ({ ...v, ...changes, approve: false }))
  }
  function update(delta: Partial<Schema['Packet']>) {
    patch({ packet: { ...packet, ...delta } })
  }
  function change(i: number, values: Partial<Schema['Answer']>) {
    update({ answers: packet.answers.map((v, k) => (k === i ? { ...v, ...values } : v)) })
  }
  function prepare(action: 'letter' | 'questions') {
    task.run(async () => {
      const result = await api.prepare({
        id: edit.id,
        profile: edit.profile,
        profileRev: edit.profileRev,
        rev: edit.rev,
        action,
        facts: action === 'letter' ? facts.join('\n') : '',
      })
      if (action === 'letter') {
        update({ letter: result.letter })
        ask(false)
      } else {
        const fresh = result.answers.filter(
          (a) => !packet.answers.some((original) => original.question === a.question),
        )
        if (!fresh.length) throw Error('All available questions are already in the draft.')
        update({ answers: [...packet.answers, ...fresh] })
      }
    })
  }
  const profile = data.profile?.candidate
  const lines = Array.from(new Set(profile?.facts.split('\n').filter((s) => s.trim()) ?? []))
  const canReview = edit.stage === 'preparing' && !details.closed
  const reviewed = edit.approve && canReview
  const exit = () => {
    if (task.pending) return
    if (dirty && !discard) {
      warn(true)
      return
    }
    close()
  }
  return (
    <Modal title="Application" close={exit} wide>
      <form
        className="modalForm"
        onSubmit={(e) => {
          e.preventDefault()
          task.run(async () => {
            await api.change({ ...edit, approve: reviewed })
            done()
          })
        }}
      >
        <div className="body">
          <fieldset className="stack" disabled={task.pending}>
            <div className="ident">
              <Badge job={details.job} />
              <div>
                <h3>{details.job.title}</h3>
                <span>
                  {company(details.job)} · {profile?.name}
                </span>
              </div>
            </div>
            {details.stale && (
              <p className="hint">The profile or listing changed. Check all materials again.</p>
            )}
            <div className="two">
              <Choice
                label="Stage"
                value={edit.stage}
                options={stageNames}
                labels={stages}
                onChange={(stage: Stage) => patch({ stage })}
              />
              <Field
                label="Follow up"
                type="date"
                value={edit.followUp}
                onChange={(followUp) => patch({ followUp })}
              />
            </div>
            <Field
              label="Next action"
              value={edit.nextAction}
              onChange={(nextAction) => patch({ nextAction })}
              placeholder="What needs to happen next?"
            />
            <Field
              label="Private notes"
              rows={3}
              max={8000}
              value={edit.notes}
              onChange={(notes) => patch({ notes })}
            />
            {profile?.preferences && <p className="hint">{profile.preferences}</p>}
            <div className="divider" />
            <header>
              <h3>Application materials</h3>
              {edit.stage === 'saved' && (
                <button type="button" className="text" onClick={() => patch({ stage: 'preparing' })}>
                  Start preparing
                  <ChevronRight />
                </button>
              )}
            </header>
            {data.documents.length > 0 ? (
              <label className="field">
                Document
                <select value={packet.document} onChange={(e) => update({ document: e.target.value })}>
                  <option value="">No attachment</option>
                  {data.documents.map((doc) => (
                    <option key={doc.id} value={doc.id}>
                      {doc.name} · {doc.digest.slice(0, 6)}
                    </option>
                  ))}
                </select>
              </label>
            ) : (
              <p className="muted">Add a PDF in Profiles to attach it here.</p>
            )}
            <Field
              label="Cover letter"
              value={packet.letter}
              max={9000}
              rows={7}
              onChange={(letter) => update({ letter })}
              placeholder="Write a draft here…"
            />
            <div className="actions">
              {data.features.ai && (
                <button type="button" className="button" onClick={() => ask(!confirm)}>
                  <Sparkles />
                  Draft with AI
                </button>
              )}
              {packet.letter && data.features.browser && profile && (
                <button
                  type="button"
                  className="button"
                  onClick={() =>
                    task.run(async () => {
                      print(true)
                      try {
                        await api.letter({
                          name: profile.name,
                          contact: [profile.email, profile.phone].filter(Boolean).join(' · '),
                          letter: packet.letter,
                        })
                      } finally {
                        print(false)
                      }
                    })
                  }
                >
                  {printing ? <Spinner /> : <Download />}
                  {printing ? 'Preparing PDF…' : 'Export PDF'}
                </button>
              )}
            </div>
            {printing && (
              <p className="muted" role="status">
                Starting Chromium can take about a minute.
              </p>
            )}
            {confirm && (
              <section className="subtle stack">
                <h4>Choose career facts</h4>
                <p className="muted">
                  Jobs sends the selected facts and job details to your configured AI gateway. The draft
                  replaces this letter. Verify each claim before use.
                </p>
                {!lines.length && <p>Add verified facts to this profile first.</p>}
                {lines.map((line) => (
                  <Switch
                    key={line}
                    checked={facts.includes(line)}
                    onChange={(on) => select(on ? [...facts, line] : facts.filter((x) => x !== line))}
                  >
                    {line}
                  </Switch>
                ))}
                <button
                  type="button"
                  className="button primary"
                  disabled={!facts.length}
                  onClick={() => prepare('letter')}
                >
                  Generate draft
                </button>
              </section>
            )}
            <div className="divider" />
            <header>
              <h3>Questions</h3>
              {new URL(details.job.url).hostname.endsWith('.greenhouse.io') && (
                <button type="button" className="text" onClick={() => prepare('questions')}>
                  <ListPlus />
                  Read form
                </button>
              )}
            </header>
            {packet.answers.map((a, i) => (
              <div className="answer stack" key={i}>
                <header>
                  <h4>Question {i + 1}</h4>
                  <button
                    type="button"
                    className="icon"
                    aria-label="Remove question"
                    onClick={() => update({ answers: packet.answers.filter((_, k) => k !== i) })}
                  >
                    <Trash2 />
                  </button>
                </header>
                <Field
                  label="Question"
                  value={a.question}
                  required
                  max={600}
                  onChange={(question) => change(i, { question, evidence: '' })}
                />
                <Field
                  label="Answer"
                  rows={2}
                  max={4000}
                  value={a.value}
                  onChange={(value) => change(i, { value, evidence: 'Operator' })}
                />
                <Field
                  label="Source"
                  max={500}
                  value={a.evidence}
                  onChange={(evidence) => change(i, { evidence })}
                />
                <Switch checked={a.required} onChange={(required) => change(i, { required })}>
                  Required
                </Switch>
              </div>
            ))}
            <button
              type="button"
              className="button"
              disabled={packet.answers.length >= 80}
              onClick={() =>
                update({
                  answers: [...packet.answers, { question: '', value: '', evidence: '', required: true }],
                })
              }
            >
              <Plus />
              Add question
            </button>
            {canReview && (
              <Switch
                checked={reviewed}
                onChange={(approve) => {
                  touch(true)
                  set({ ...edit, approve })
                }}
              >
                I reviewed these materials for {profile?.name}
              </Switch>
            )}
            <p className="muted">This records your progress only. Use the original listing to apply.</p>
          </fieldset>
        </div>
        <ErrorNote message={task.error} />
        {discard ? (
          <footer>
            <span>Discard unsaved changes?</span>
            <button type="button" className="text" onClick={() => warn(false)}>
              Keep editing
            </button>
            <button type="button" className="button danger" onClick={close}>
              Discard
            </button>
          </footer>
        ) : (
          <footer>
            <button type="button" className="button" onClick={exit}>
              Cancel
            </button>
            <button className="button primary" disabled={task.pending}>
              {task.pending && !printing ? <Spinner /> : <Check />}Save changes
            </button>
          </footer>
        )}
      </form>
    </Modal>
  )
}

function Evidence({ job }: { job: Job }) {
  const f = job.fit
  const reasons = [...f.reasons, ...f.unknown, ...f.conflicts]
  if (!reasons.length) return null
  return (
    <section className="evidence">
      {f.reasons.length > 0 && (
        <div>
          <CircleCheck />
          <span>{f.reasons.join(' · ')}</span>
        </div>
      )}
      {f.unknown.length > 0 && (
        <div className="uncertain">
          <CircleAlert />
          <span>{f.unknown.join(' · ')}</span>
        </div>
      )}
      {f.conflicts.length > 0 && (
        <div className="red">
          <CircleAlert />
          <span>{f.conflicts.join(' · ')}</span>
        </div>
      )}
      {f.route !== 'local' && <small>Title check · {f.route}</small>}
    </section>
  )
}

function DescriptionQueue({
  status,
  id,
  rev,
  reload,
}: {
  status: Schema['DescriptionCheck']
  id: string
  rev: number
  reload: () => void
}) {
  const task = useTask()
  const message = status.failed
    ? 'Jobs couldn’t verify the description on the last check.'
    : status.queued
      ? 'The board supplied a summary. Jobs will check for the full description.'
      : 'The board supplied a summary. Jobs checks for the full description in the background.'
  return (
    <section className="subtle" aria-label="Description status">
      <div role="status">
        <p>{message}</p>
        {status.requested && <p>This job is in the priority queue.</p>}
        {status.earliest && (
          <p>
            Jobs can check again after{' '}
            {new Date(status.earliest).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })}
            .
          </p>
        )}
      </div>
      <div className="inline">
        {!status.requested && (
          <button
            type="button"
            className="button"
            disabled={task.pending}
            onClick={() =>
              task.run(async () => {
                await api.requestDescription({ id, rev })
                reload()
              })
            }
          >
            {task.pending && <Spinner />} Prioritize description
          </button>
        )}
        <button type="button" className="text" disabled={task.pending} onClick={reload}>
          Reload details
        </button>
      </div>
      <ErrorNote message={task.error} />
    </section>
  )
}

export function Inspector({
  id,
  inspect,
  job,
  data,
  choose,
  close,
  refresh,
  notice,
}: {
  id: string
  inspect: (id: string) => void
  job: Job | undefined
  data: Workspace
  choose: () => void
  close: () => void
  refresh: () => void
  notice: Notice
}) {
  const [details, load] = useState<Details>(),
    [error, fail] = useState(''),
    [edit, show] = useState(false),
    [listing, revise] = useState<Schema['ImportInput'] & { structured?: boolean }>(),
    [version, reload] = useState(0)
  const task = useTask()
  const profile = data.profile?.id ?? ''
  useEffect(() => {
    const abort = new AbortController()
    void api
      .details({ profile, id }, abort.signal)
      .then((result) => {
        if (!abort.signal.aborted) {
          load(result)
          fail('')
        }
      })
      .catch((e: unknown) => {
        if (!abort.signal.aborted) fail(reason(e))
      })
    return () => abort.abort()
  }, [id, profile, version, job?.rev, job?.applicationRev, job?.closed, data.profile?.rev])
  if (error)
    return (
      <section className="inspector">
        <button className="icon" aria-label="Close listing" onClick={close}>
          <X />
        </button>
        <ErrorNote message={error} />
      </section>
    )
  if (!details)
    return (
      <div className="inspector loading">
        <Spinner />
      </div>
    )
  const j = details.job,
    x = details.change
  const done = (msg: string) => {
    notice(msg)
    show(false)
    reload((v) => v + 1)
    refresh()
  }
  function mark(stage: Stage) {
    if (!x) return
    task.run(async () => {
      await api.change({ ...x, stage, approve: false })
      done(stages[stage])
      if (stage === 'dismissed') close()
    })
  }
  const meta = [
    j.location,
    j.work === 'unknown' || j.location.toLowerCase().includes(j.work) ? '' : j.work,
    j.contract === 'unknown' ? '' : j.contract,
    pay(j),
  ].filter(Boolean)
  return (
    <article className="inspector" aria-label="Opening details">
      <div className="inspectBody">
        <header>
          <div className="ident">
            <Badge job={j} />
            <div>
              <strong>{company(j)}</strong>
              <small>
                {label(details.source)}
                {job && job.rev === details.rev && ' · ' + sourceDate(job, true)}
                {details.closed ? ' · Closed' : ''}
              </small>
            </div>
          </div>
          <button className="icon closeJob" aria-label="Close listing" onClick={close}>
            <X />
          </button>
        </header>
        {details.unlisted && (
          <p className="muted">
            {details.source === 'eures:portal'
              ? 'EURES no longer returns this posting. Check its availability before applying.'
              : 'The employer’s latest complete job list no longer includes this role. Confirm availability before applying.'}
          </p>
        )}
        {job && job.rev === details.rev && olderPosting(job) && (
          <p className="muted">
            This posting is at least 180 days old. Confirm availability with the employer.
          </p>
        )}
        <h2>{j.title}</h2>
        {!!meta.length && (
          <div className="jobMeta">
            <MapPin />
            {meta.join(' · ')}
          </div>
        )}
        <div className="actions">
          <SourceLink url={j.url}>View listing</SourceLink>
          {!x ? (
            <button className="button" onClick={choose}>
              <Bookmark />
              Choose profile
            </button>
          ) : (
            <>
              {(!x.applicationRev || x.stage === 'dismissed') && (
                <button className="button" disabled={task.pending} onClick={() => mark('saved')}>
                  <Bookmark />
                  Shortlist
                </button>
              )}
              <button className="button" onClick={() => show(true)} disabled={task.pending}>
                {x.applicationRev ? <Pencil /> : <BriefcaseBusiness />}
                {x.applicationRev ? 'Manage' : 'Track'}
              </button>
              {!x.applicationRev && (
                <button className="text" disabled={task.pending} onClick={() => mark('dismissed')}>
                  Dismiss
                </button>
              )}
            </>
          )}
        </div>
        <ErrorNote message={task.error} />
        {details.source === 'manual' && !details.closed && (
          <button className="text" onClick={() => revise({ id, rev: details.rev, job: j })}>
            <Pencil />
            Edit details
          </button>
        )}
        {x && x.applicationRev > 0 && (
          <div className="subtle stack">
            <header>
              <strong>
                {stages[x.stage]} · {data.profile?.candidate.name}
              </strong>
              {x.approve && <span className="tag positive">Reviewed</span>}
            </header>
            {x.nextAction && <p>{x.nextAction}</p>}
            {x.followUp && (
              <p className="inline">
                <CalendarDays />
                {x.followUp}
              </p>
            )}
            {details.stale && <p>Details have changed since your last update.</p>}
            {x.notes && <p className="copy">{x.notes}</p>}
            {x.packet.letter && (
              <button className="text" onClick={() => show(true)}>
                <FileText />
                View draft
              </button>
            )}
          </div>
        )}
        {details.related && details.related.length > 0 && (
          <section
            className="related"
            aria-label={details.source === 'eures:portal' ? 'Similar EURES listings' : 'Other job boards'}
          >
            <strong>
              {details.source === 'eures:portal'
                ? 'Same description and location'
                : 'Same title and location on another board'}
            </strong>
            {details.related.map((other) => (
              <button type="button" className="text" key={other.id} onClick={() => inspect(other.id)}>
                <span>
                  {other.source ? label(other.source) : other.title} · {other.company}
                  {other.stage && ' · ' + stages[other.stage]}
                </span>
                <ChevronRight />
              </button>
            ))}
          </section>
        )}
        {job && <Evidence job={job} />}
        {j.bands && j.bands.length > 0 && (
          <section className="salaryBands">
            <h3>Published base salary</h3>
            {j.bands.map((band, index) => (
              <div key={index}>
                <span>{band.label}</span>
                <strong>{formatPay(band.pay)}</strong>
              </div>
            ))}
            <p className="muted">Check which level and location apply. Equity and bonuses are separate.</p>
          </section>
        )}
        {details.salaryQuotes && details.salaryQuotes.length > 0 && (
          <section className="salaryBands excerpts">
            <h3>Salary from the description</h3>
            {details.salaryQuotes.map((quote, i) => (
              <section className="salaryQuote" key={i}>
                <div>
                  <span>{quote.region || 'Published range'}</span>
                  <strong>{formatPay(quote.pay)}</strong>
                </div>
                <p>{quote.text}</p>
                {quote.pay.symbol && (
                  <small>
                    The employer uses {quote.pay.symbol} without naming the currency. This range is excluded
                    from salary comparisons.
                  </small>
                )}
                {quote.pay.period === 'unknown' && (
                  <small>
                    The employer did not specify a pay period. This range cannot confirm an annual salary.
                  </small>
                )}
              </section>
            ))}
            {details.salaryQuotes.length > 1 && (
              <p className="muted">
                Each range applies separately. Check the location and level before comparing offers.
              </p>
            )}
          </section>
        )}
        {details.payDisclosures && details.payDisclosures.length > 0 && (
          <section className="salaryBands excerpts">
            <h3>Compensation from the description</h3>
            {details.payDisclosures.map((item, index) => (
              <section className="salaryQuote" key={index}>
                <div>
                  <span>{payLabels[item.kind]}</span>
                  <strong>{formatPay(item.pay)}</strong>
                </div>
                <p>{item.text}</p>
                {item.pay.symbol && (
                  <small>The employer did not specify which dollar currency applies.</small>
                )}
                {item.pay.period === 'unknown' && <small>Pay period unspecified.</small>}
              </section>
            ))}
            <p className="muted">
              These ranges cannot confirm your annual base pay. They stay out of salary comparisons.
            </p>
          </section>
        )}
        {details.payExcerpts && details.payExcerpts.length > 0 && (
          <section className="salaryBands excerpts">
            <h3>Pay in the description</h3>
            {details.payExcerpts.map((line, index) => (
              <p key={index}>{line}</p>
            ))}
            <p className="muted">
              Check the currency, period and location. These excerpts are excluded from the salary comparison.
            </p>
          </section>
        )}
        {j.areas && (
          <details className="areas">
            <summary>Other locations and eligible regions</summary>
            <p>{j.areas}</p>
          </details>
        )}
        <h3>
          {details.source === 'tech:ibm'
            ? 'Summary from IBM Careers'
            : details.source.startsWith('moka:')
              ? 'Summary from Moka'
              : 'About the role'}
        </h3>
        <div className="description">
          {j.description ? (
            j.description.split(/\n+/).map((text, i) => <p key={i}>{text}</p>)
          ) : details.descriptionCheck ? (
            <DescriptionQueue
              id={id}
              rev={details.rev}
              status={details.descriptionCheck}
              reload={() => reload((v) => v + 1)}
            />
          ) : (
            <p>See the original listing for details.</p>
          )}
        </div>
        {details.sources.length > 1 && (
          <details>
            <summary>Sources</summary>
            {details.sources.map((s) => (
              <SourceLink key={s.url + s.source} url={s.url}>
                {label(s.source)}
              </SourceLink>
            ))}
          </details>
        )}
        {details.history.length > 0 && (
          <section className="history">
            <h3>
              <History />
              Timeline
            </h3>
            {details.history.map((v, i) => (
              <div key={i}>
                <strong>{v.name}</strong>
                <time>{new Date(v.when).toLocaleString()}</time>
                <p>{v.detail}</p>
              </div>
            ))}
          </section>
        )}
      </div>
      {listing && (
        <ImportJob
          existing={listing}
          close={() => revise(undefined)}
          saved={() => {
            revise(undefined)
            done('Listing updated')
          }}
        />
      )}
      {edit && x && (
        <Editor
          details={{ ...details, change: x }}
          data={data}
          close={() => show(false)}
          done={() => done('Application saved')}
        />
      )}
    </article>
  )
}
