import { useState } from 'react'
import {
  Activity,
  Archive,
  ArrowRight,
  Check,
  Download,
  FileText,
  Globe2,
  Plus,
  Upload,
  UserRound,
} from 'lucide-react'
import { api } from './api'
import {
  emptyProfile,
  initials,
  type Notice,
  type Person,
  type Refresh,
  type Schema,
  type Workspace,
} from './model'
import { ErrorNote, Field, Modal, Spinner, useTask } from './ui'

type Mode = 'list' | 'new' | 'edit' | 'archive'

function encode(file: File): Promise<string> {
  if (file.size > 6 * 1024 * 1024 || !file.name.toLowerCase().endsWith('.pdf'))
    throw Error('Choose a PDF up to 6 MB.')
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onerror = () => reject(Error('Could not read the file.'))
    reader.onload = () => {
      if (typeof reader.result === 'string') {
        resolve(reader.result.substring(reader.result.indexOf(',') + 1))
      } else reject(Error('Could not read the file.'))
    }
    reader.readAsDataURL(file)
  })
}

export function Profiles({
  data,
  refresh,
  close,
  notice,
  create,
  returnView,
}: {
  data: Workspace
  refresh: Refresh
  close: () => void
  notice: Notice
  create: boolean
  returnView: Schema['Selection']['view']
}) {
  const [mode, setMode] = useState<Mode>(create ? 'new' : 'list')
  const [person, set] = useState<Person>(create ? emptyProfile : (data.profile ?? emptyProfile))
  const c = person.candidate
  const task = useTask()
  const change = (patch: Partial<Schema['Candidate']>) => set({ ...person, candidate: { ...c, ...patch } })
  const choose = (profile: string) => {
    refresh({ profile, view: profile ? returnView : 'discover', offset: 0, term: '' })
    close()
  }
  const back = () => {
    task.clear()
    setMode('list')
  }
  const titles = { list: 'Profiles', new: 'New profile', edit: 'Edit profile', archive: 'Archive profile?' }
  return (
    <Modal title={titles[mode]} close={close}>
      {mode === 'list' ? (
        <>
          <div className="body stack">
            <p className="muted">
              Each person has a separate shortlist, career drafts, documents, training progress and
              application history. Public listings and saved searches are shared.
            </p>
            <div className="people">
              <button className="person" onClick={() => choose('')}>
                <span className="avatar">
                  <Globe2 />
                </span>
                <span>
                  Explore<small>Search without a candidate</small>
                </span>
                {!data.profile && <Check />}
              </button>
              {data.profiles.map((p) => (
                <button key={p.id} className="person" onClick={() => choose(p.id)}>
                  <span className="avatar tinted">{initials(p.name)}</span>
                  <span>
                    {p.name}
                    <small>{p.headline}</small>
                  </span>
                  {data.profile?.id === p.id ? <Check /> : <ArrowRight />}
                </button>
              ))}
            </div>
            {data.profile && (
              <>
                <div className="divider" />
                <header>
                  <h3>{data.profile.candidate.name}</h3>
                  <button
                    className="text"
                    onClick={() => {
                      if (data.profile) set(data.profile)
                      setMode('edit')
                    }}
                  >
                    Edit profile
                  </button>
                </header>
                <div className="actions">
                  <button
                    className="button"
                    onClick={() => {
                      refresh({ view: 'career', search: '', term: '' })
                      close()
                    }}
                  >
                    Build CV &amp; LinkedIn
                    <ArrowRight />
                  </button>
                  <button
                    className="button"
                    onClick={() => {
                      refresh({ view: 'training', search: '', term: '' })
                      close()
                    }}
                  >
                    Start training
                    <ArrowRight />
                  </button>
                </div>
                <h4>Documents</h4>
                {data.documents.map((file) => (
                  <button
                    className="file"
                    key={file.id}
                    disabled={task.pending}
                    onClick={() =>
                      task.run(async () => {
                        if (data.profile) await api.document(data.profile.id, file)
                      })
                    }
                  >
                    <FileText />
                    {file.name}
                    <Download />
                  </button>
                ))}
                <label className="upload">
                  <Upload />
                  Add PDF
                  <input
                    type="file"
                    aria-label="Add PDF"
                    accept=".pdf,application/pdf"
                    disabled={task.pending}
                    onChange={(e) => {
                      const file = e.target.files?.[0]
                      e.target.value = ''
                      if (!file || !data.profile) return
                      const profile = data.profile.id
                      task.run(async () => {
                        await api.upload({ profile, name: file.name, content: await encode(file) })
                        refresh()
                        notice('Document saved')
                      })
                    }}
                  />
                </label>
                <small>Up to 6 MB per file. Anyone with workspace access can read uploaded documents.</small>
              </>
            )}
            <ErrorNote message={task.error} />
          </div>
          <footer>
            <button
              className="button primary"
              disabled={task.pending}
              onClick={() => {
                set(emptyProfile)
                setMode('new')
              }}
            >
              <Plus />
              Add profile
            </button>
          </footer>
        </>
      ) : mode === 'archive' ? (
        <>
          <div className="body stack">
            <p>
              Hide {c.name} and their application history from the workspace. The underlying records will be
              retained.
            </p>
            <ErrorNote message={task.error} />
          </div>
          <footer>
            <button className="button" onClick={back}>
              Cancel
            </button>
            <button
              className="button danger"
              disabled={task.pending}
              onClick={() =>
                task.run(async () => {
                  await api.archive({ kind: 'profile', id: person.id, rev: person.rev })
                  choose('')
                  notice('Profile archived')
                })
              }
            >
              Archive profile
            </button>
          </footer>
        </>
      ) : (
        <form
          className="modalForm"
          onSubmit={(e) => {
            e.preventDefault()
            task.run(async () => {
              const r = await api.profile(person)
              choose(r.id)
              notice('Profile saved')
            })
          }}
        >
          <div className="body stack">
            <Field
              label="Full name"
              max={90}
              required
              value={c.name}
              onChange={(name) => change({ name })}
              placeholder="Candidate name"
            />
            <Field
              label="Headline"
              max={160}
              value={c.headline}
              onChange={(headline) => change({ headline })}
              placeholder="Role or career focus"
            />
            <div className="two">
              <Field
                label="Email"
                type="email"
                max={200}
                value={c.email}
                onChange={(email) => change({ email })}
              />
              <Field
                label="Phone"
                type="tel"
                max={45}
                value={c.phone}
                onChange={(phone) => change({ phone })}
              />
            </div>
            <Field label="Home location" max={120} value={c.home} onChange={(home) => change({ home })} />
            <Field
              label="Skills"
              max={500}
              hint="Separate skills with commas. Matches are highlighted locally."
              value={c.skills}
              onChange={(skills) => change({ skills })}
            />
            <Field
              label="Verified career facts"
              rows={5}
              max={8000}
              value={c.facts}
              hint="One fact per line. You can select individual facts when drafting a letter."
              onChange={(facts) => change({ facts })}
            />
            <Field
              label="Private preferences"
              rows={3}
              max={1000}
              value={c.preferences}
              onChange={(preferences) => change({ preferences })}
              hint="Reference notes for your review. Use search filters for hard requirements."
            />
            {mode === 'edit' && (
              <button type="button" className="text red" onClick={() => setMode('archive')}>
                <Archive />
                Archive profile
              </button>
            )}
            <ErrorNote message={task.error} />
          </div>
          <footer>
            <button className="button" type="button" onClick={back}>
              Back
            </button>
            <button className="button primary" disabled={task.pending}>
              {task.pending && <Spinner />}Save profile
            </button>
          </footer>
        </form>
      )}
    </Modal>
  )
}

export function System({ data, close, refresh }: { data: Workspace; close: () => void; refresh: Refresh }) {
  const services: [string, boolean][] = [
    ['Board sync', data.features.sync],
    ['Board discovery · SearXNG', data.features.discovery],
    ['Writing and coaching · Bifrost', data.features.ai],
    ['Title matching · Decisions', data.features.decisions],
    ['PDF export · Chromium', data.features.browser],
  ]
  return (
    <Modal title="Activity" close={close}>
      <div className="body stack">
        <h3>Connections</h3>
        {services.map(([name, on]) => (
          <div className="stat" key={name}>
            <span>{name}</span>
            <b className={on ? 'good' : ''}>{on ? 'Configured' : 'Off'}</b>
          </div>
        ))}
        <p className="hint">
          <UserRound />
          Applications are submitted manually. Reviewing a draft does not contact an employer.
        </p>
        <h3>AI usage · last 7 days</h3>
        {!data.stats.length && <p className="muted">No calls recorded.</p>}
        {data.stats.map((row) => (
          <div key={row.route + row.outcome} className="metric">
            <Activity />
            <div>
              <b>
                {row.route} · {row.outcome}
              </b>
              <small>
                {row.count} calls · {row.millis} ms average · {row.input} in · {row.cached} cached ·{' '}
                {row.output} out
              </small>
            </div>
          </div>
        ))}
        <h3>Recent searches</h3>
        {!data.searches.length && <p className="muted">Run a search to see its results here.</p>}
        {data.searches.slice(0, 8).map((s) => (
          <button
            type="button"
            className="activitySearch"
            key={s.id}
            onClick={() => {
              close()
              refresh({ view: 'discover', search: s.id, term: '', bucket: 'all', newOnly: false, source: '' })
            }}
          >
            <span className="stat">
              <strong>{s.criteria.name || s.criteria.role}</strong>
              <span>
                {s.status}
                {s.status === 'queued' || s.status === 'running' ? '' : ' · ' + s.found}
              </span>
              <ArrowRight aria-hidden="true" />
            </span>
            <small>
              {new Date(s.started).toLocaleString()} {s.report}
            </small>
          </button>
        ))}
        <small>Jobs · {data.build.slice(0, 12)}</small>
      </div>
    </Modal>
  )
}
