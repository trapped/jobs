import { useEffect, useState } from 'react'
import {
  ArrowUpRight,
  BriefcaseBusiness,
  Check,
  ChevronDown,
  ClipboardCheck,
  FileUser,
  History,
  Import,
  NotebookText,
  Save,
  Sparkles,
  UserRoundCheck,
} from 'lucide-react'
import { api, RevisionConflict } from '../api'
import { type Workspace, type Person, type Schema, type Notice, type Refresh } from '../model'
import { ErrorNote, Field, Modal, Spinner, useTask } from '../ui'
import { Load } from '../Preparation'
import { CVEditor, LinkedInEditor, Preview } from './Editors'
import { Compare, ProposalDialog } from './Proposals'
import { Review, Verify, PreviousReview, type Reviews } from './Review'
import { TargetDialog } from './Target'
import { type Draft, type Destination } from './content'
import './career.css'

type Props = {
  profile: Person
  data: Workspace
  notice: Notice
  refresh: Refresh
  setDirty: (value: boolean) => void
}
type Dialog = 'import' | 'write' | 'revise' | 'copy' | 'history' | 'verify' | 'target' | null

export default function Career(props: Props) {
  return (
    <Load get={(signal) => api.career({ profile: props.profile.id, rev: 0 }, signal)}>
      {(initial) => <Studio {...props} initial={initial} />}
    </Load>
  )
}
function Studio({
  profile: person,
  data,
  notice,
  refresh,
  setDirty,
  initial,
}: Props & { initial: Schema['CareerState'] }) {
  const [saved, setSaved] = useState(initial)
  const [draft, setDraft] = useState(saved.draft)
  const [confirmed, setProfile] = useState(person)
  const profile = confirmed.rev > person.rev ? confirmed : person
  const [newer, checkEdition] = useState<Schema['CareerState']>()
  const [destination, setDestination] = useState<Destination>('cv')
  const [review, showReview] = useState(false)
  const [reviews, keep] = useState<Reviews>({})
  const [dialog, open] = useState<Dialog>(null)
  const [exportID, setExportID] = useState('')
  const exported = data.documents.find((file) => file.id === exportID)
  const task = useTask()
  const dirty = draft !== saved.draft
  const stale = profile.rev !== saved.profileRev
  useEffect(() => setDirty(dirty), [dirty, setDirty])
  const facts = Array.from(new Set(profile.candidate.facts.split('\n').filter((f) => f.trim())))
  const patch = (p: Partial<Draft>) => {
    setDraft((s) => ({ ...s, ...p }))
    task.clear()
  }
  const close = () => open(null)
  function switchTo(d: Destination) {
    showReview(false)
    setDestination(d)
    task.clear()
  }
  async function save() {
    if (!dirty && saved.rev) return saved.rev
    const edition = { ...draft, name: draft.name.trim(), title: draft.title.trim() }
    let receipt: Schema['Receipt']
    try {
      receipt = await api.saveCareer({
        profile: profile.id,
        profileRev: saved.profileRev,
        rev: saved.rev,
        draft: edition,
      })
    } catch (error) {
      if (!(error instanceof RevisionConflict)) throw error
      refresh()
      const current = await api.career({ profile: profile.id, rev: 0 })
      if (current.rev !== saved.rev) {
        checkEdition(current)
        throw Error('A newer edition is available. Compare both versions before saving.')
      }
      throw Error('The saved profile changed. Review the current details before saving this edition.')
    }
    const history = [
      { title: edition.title, created: new Date().toISOString(), rev: receipt.rev },
      ...saved.history,
    ].slice(0, 40)
    setDraft((current) => (current === draft ? edition : current))
    setSaved((s) => ({ ...s, rev: receipt.rev, draft: edition, history }))
    return receipt.rev
  }
  function exportPDF() {
    task.run(async () => {
      const rev = await save()
      const r = await api.exportCV({ profile: profile.id, rev })
      setExportID(r.id)
      refresh()
      notice('CV saved in Documents')
    })
  }
  return (
    <div className="prep careerWorkspace">
      <div className="prepBar">
        <div className="prepTabs" role="group" aria-label="Career tools">
          <button aria-pressed={!review && destination === 'cv'} onClick={() => switchTo('cv')}>
            <FileUser />
            CV
          </button>
          <button aria-pressed={!review && destination === 'linkedin'} onClick={() => switchTo('linkedin')}>
            <NotebookText />
            LinkedIn
          </button>
          <button
            aria-pressed={review}
            onClick={() => {
              showReview(true)
              task.clear()
            }}
          >
            <ClipboardCheck />
            Review
          </button>
        </div>
        <div className="actions">
          <button
            className="button"
            onClick={() => open('history')}
            disabled={task.pending || !saved.history.length}
          >
            <History />
            History
          </button>
          <button
            className="button primary"
            disabled={stale || task.pending || (!dirty && saved.rev > 0)}
            onClick={() =>
              task.run(async () => {
                await save()
                notice('Career edition saved')
              })
            }
          >
            {task.pending ? <Spinner /> : !dirty && saved.rev ? <Check /> : <Save />}
            {!dirty && saved.rev ? 'Saved · v' + saved.rev : 'Save edition'}
          </button>
        </div>
      </div>
      <details className="prepDisclosure target">
        <summary>
          <span>
            {draft.title || 'Untitled edition'}
            {dirty && ' · Unsaved'}
            <small>{draft.target.trim().split('\n')[0] || 'Set a target role or rename this edition'}</small>
          </span>
          <ChevronDown />
        </summary>
        <div className="stack">
          <Field
            label="Edition title"
            value={draft.title}
            max={100}
            onChange={(title) => patch({ title })}
            required
          />
          <Field
            label="Target role or job description"
            rows={4}
            max={6000}
            value={draft.target}
            onChange={(target) => patch({ target })}
            hint="Optional context for drafting and review. Omitted from the PDF and LinkedIn text."
          />
          <div className="actions">
            <button className="text" onClick={() => open('target')}>
              <BriefcaseBusiness />
              Use a saved job
            </button>
          </div>
        </div>
      </details>
      {!review && (
        <div className="prepBar prepTools">
          <div className="actions">
            <button className="button" onClick={() => open('import')}>
              <Import />
              Import PDF or text
            </button>
            {data.features.ai ? (
              <button className="button" onClick={() => open('write')}>
                <Sparkles />
                Draft with AI
              </button>
            ) : (
              <small>AI is off · Local tools available</small>
            )}
          </div>
          <button className="text" disabled={stale} onClick={() => open('verify')}>
            <UserRoundCheck />
            Update verified profile
          </button>
        </div>
      )}
      {stale && (
        <div className="stack">
          <ErrorNote message="The candidate profile changed. Your draft still has its own contact details. Check them before sharing." />
          {profile.rev > saved.profileRev ? (
            <button
              className="text"
              onClick={() => {
                setSaved((previous) => ({ ...previous, profileRev: profile.rev }))
                task.clear()
              }}
            >
              Use updated profile and keep draft
            </button>
          ) : (
            <button className="text" onClick={() => refresh()}>
              Refresh profile
            </button>
          )}
        </div>
      )}
      {!stale && <ErrorNote message={task.error} />}
      {newer && (
        <Compare
          proposal={{ cv: draft.cv, linkedin: draft.linkedin, contact: draft, metadata: draft }}
          source=""
          draft={newer.draft}
          mergeBase={saved.draft}
          close={() => checkEdition(undefined)}
          back={() => checkEdition(undefined)}
          apply={(next) => {
            setDraft(next)
            setSaved(newer)
            checkEdition(undefined)
            task.clear()
            notice('Latest edition loaded with your selections')
          }}
        />
      )}
      {exported && (
        <div className="cvReceipt">
          <Check />
          PDF in Documents
          <button className="text" onClick={() => task.run(() => api.document(profile.id, exported))}>
            Download {exported.name}
            <ArrowUpRight />
          </button>
        </div>
      )}
      {!review && reviews[destination] && (
        <details className="prepDisclosure">
          <summary>
            Last AI review of this {destination === 'cv' ? 'CV' : 'LinkedIn profile'}
            <ChevronDown />
          </summary>
          <div>
            <PreviousReview draft={draft} where={destination} reviews={reviews} />
          </div>
        </details>
      )}
      {review ? (
        <Review
          draft={draft}
          profile={profile}
          ai={data.features.ai}
          initial={destination}
          reviews={reviews}
          saveReview={(entry) => keep((previous) => ({ ...previous, ...entry }))}
          edit={switchTo}
          revise={(where) => {
            switchTo(where)
            open('revise')
          }}
        />
      ) : destination === 'cv' ? (
        <div className="prepSplit">
          <CVEditor draft={draft} patch={patch} facts={facts} fromLinkedIn={() => open('copy')} />
          <Preview
            draft={draft}
            patch={patch}
            exportPDF={exportPDF}
            pending={task.pending || stale}
            canExport={data.features.browser}
          />
        </div>
      ) : (
        <LinkedInEditor
          value={draft.linkedin}
          change={(linkedin) => patch({ linkedin })}
          notice={notice}
          fromCV={() => open('copy')}
        />
      )}
      {(dialog === 'import' || dialog === 'write' || dialog === 'copy' || dialog === 'revise') && (
        <ProposalDialog
          mode={dialog === 'revise' ? 'write' : dialog}
          revision={dialog === 'revise' ? reviews[destination]?.feedback : undefined}
          draft={draft}
          data={data}
          destination={destination}
          profile={profile}
          facts={facts}
          close={close}
          apply={(next) => {
            setDraft(next)
            close()
            notice('Changes applied to draft')
          }}
        />
      )}
      {dialog === 'target' && (
        <TargetDialog
          profile={profile.id}
          counts={data.counts}
          replacing={!!draft.target.trim()}
          close={close}
          apply={(target) => {
            patch({ target })
            close()
          }}
        />
      )}
      {dialog === 'verify' && (
        <Verify
          draft={draft}
          profile={profile}
          close={close}
          notice={notice}
          saved={(next) => {
            setProfile(next)
            setSaved((s) => ({ ...s, profileRev: next.rev }))
            refresh()
            close()
          }}
        />
      )}
      {dialog === 'history' && (
        <HistoryDialog
          profile={profile.id}
          history={saved.history}
          close={close}
          dirty={dirty}
          restore={(s) => {
            setDraft(s.rev === saved.rev ? saved.draft : s.draft)
            close()
            showReview(false)
            notice('Edition loaded into editor')
          }}
        />
      )}
    </div>
  )
}

function HistoryDialog({
  profile,
  history,
  close,
  dirty,
  restore,
}: {
  profile: string
  history: Schema['Edition'][]
  close: () => void
  dirty: boolean
  restore: (value: Schema['CareerState']) => void
}) {
  const task = useTask()
  return (
    <Modal title="Edition history" close={close}>
      <div className="body stack">
        <p>
          Load a saved CV and LinkedIn draft together. Saving a restored edition creates a new version. The
          latest 40 are listed here.
        </p>
        {history.map((v) => (
          <button
            key={v.rev}
            className="edition"
            disabled={task.pending}
            onClick={() => {
              if (dirty && !window.confirm('Replace unsaved changes with this edition?')) return
              task.run(async () => restore(await api.career({ profile, rev: v.rev })))
            }}
          >
            <span>
              <strong>
                {v.title} · v{v.rev}
              </strong>
              <small>{new Date(v.created).toLocaleString()}</small>
            </span>
            Load
          </button>
        ))}
        <ErrorNote message={task.error} />
      </div>
    </Modal>
  )
}
