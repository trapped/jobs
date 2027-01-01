import { parseSource } from './extract'
import { useState } from 'react'
import { ArrowRight, Check, FileText, Sparkles, Upload } from 'lucide-react'
import { api } from '../api'
import { ErrorNote, Field, Modal, Spinner, Switch, useTask } from '../ui'
import type { Person, Schema, Workspace } from '../model'
import {
  changes,
  cvText,
  fromCV,
  linkedinText,
  unverifiedNumbers,
  type Destination,
  type Draft,
  type Proposal,
} from './content'
import { FactsPicker } from './Editors'

type Mode = 'import' | 'write' | 'copy'
export function ProposalDialog({
  mode,
  revision,
  destination,
  profile,
  data,
  draft,
  facts,
  close,
  apply,
}: {
  mode: Mode
  revision: Schema['Feedback'] | undefined
  destination: Destination
  profile: Person
  data: Workspace
  draft: Draft
  facts: string[]
  close: () => void
  apply: (d: Draft) => void
}) {
  const [text, setText] = useState('')
  const [file, setFile] = useState('')
  const [selected, setSelected] = useState<string[]>([])
  const cv = cvText(draft.cv)
  const linkedin = linkedinText(draft.linkedin)
  const [guidance, setGuidance] = useState(() =>
    revision ? [...revision.points.map((p) => p.topic + ' · ' + p.action), revision.next].join('\n') : '',
  )
  const [useCV, chooseCV] = useState(!!cv.trim() && (!revision || destination === 'cv'))
  const [useLinkedIn, chooseLinkedIn] = useState(!!linkedin.trim() && destination === 'linkedin')
  const [proposal, setProposal] = useState<Proposal | undefined>(() => {
    if (mode !== 'copy') return undefined
    if (destination === 'linkedin') return fromCV(draft.cv)
    const source = parseSource(linkedin)
    return { cv: source.cv, shortened: source.shortened.cv }
  })
  const task = useTask()
  const name = destination === 'cv' ? 'CV' : 'LinkedIn'
  const request = { profile: profile.id, profileRev: profile.rev }
  function read(name: string, blob: () => Promise<Blob>) {
    task.run(async () => {
      const { readPDF } = await import('./pdf')
      const source = await readPDF(await blob())
      setText(source)
      setFile(name)
    })
  }
  function analyze(ai: boolean) {
    task.run(async () => {
      const local = parseSource(text)
      const result = ai
        ? await api.assistCareer({
            ...request,
            action: destination === 'cv' ? 'extract-cv' : 'extract-linkedin',
            text,
          })
        : local
      const extra = ai ? { evidence: text } : { shortened: local.shortened[destination] }
      if (destination === 'cv' && result.cv) setProposal({ cv: result.cv, contact: local.contact, ...extra })
      else if (destination === 'linkedin' && result.linkedin)
        setProposal({ linkedin: result.linkedin, ...extra })
      else throw Error('Could not extract these sections. Try editing the source text.')
    })
  }
  function write() {
    task.run(async () => {
      const result = await api.assistCareer({
        ...request,
        action: destination === 'cv' ? 'write-cv' : 'write-linkedin',
        ...(useCV ? { cv: draft.cv } : {}),
        ...(useLinkedIn ? { linkedin: draft.linkedin } : {}),
        target: draft.target,
        facts: selected.join('\n'),
        ...(guidance.trim() ? { guidance: guidance.trim() } : {}),
      })
      setProposal({
        ...result,
        evidence: [useCV ? cv : '', useLinkedIn ? linkedin : '', ...selected].join('\n'),
      })
    })
  }
  if (proposal)
    return (
      <Compare
        proposal={proposal}
        source={mode === 'copy' ? (destination === 'cv' ? linkedin : cv) : text}
        draft={draft}
        close={close}
        back={mode === 'copy' ? close : () => setProposal(undefined)}
        apply={apply}
      />
    )
  return (
    <Modal
      title={mode === 'import' ? 'Import into ' + name : 'Draft ' + name + ' with AI'}
      wide
      close={close}
    >
      <div className="body stack">
        {mode === 'import' ? (
          <>
            <p>
              Use a CV or LinkedIn export. Check the extracted text before continuing. You can also paste text
              directly.
            </p>
            <div className="actions">
              <label className="upload">
                <Upload />
                Read PDF
                <input
                  type="file"
                  aria-label="Read PDF"
                  accept=".pdf,application/pdf"
                  disabled={task.pending}
                  onChange={(event) => {
                    const pdf = event.target.files?.[0]
                    event.target.value = ''
                    if (pdf) read(pdf.name, () => Promise.resolve(pdf))
                  }}
                />
              </label>
              <small>Up to 6 MB and 30 pages. Local files stay on this device.</small>
            </div>
            {data.documents.length > 0 && (
              <details className="prepDisclosure">
                <summary>Choose a saved PDF</summary>
                <div className="stack">
                  {data.documents.map((doc) => (
                    <button
                      className="file"
                      disabled={task.pending}
                      key={doc.id}
                      onClick={() => read(doc.name, () => api.documentBlob(profile.id, doc.id))}
                    >
                      <FileText />
                      {doc.name}
                      <ArrowRight />
                    </button>
                  ))}
                </div>
              </details>
            )}
            {file && <small>Read from {file}</small>}
            <label className="field">
              Source text
              <textarea
                rows={10}
                value={text}
                disabled={task.pending}
                onChange={(e) => setText(e.target.value)}
                placeholder="Paste your CV or LinkedIn profile here"
              />
              <small>
                Check column order, dates and contact details. Remove anything you want to keep private.
              </small>
            </label>
            {text.length > 24000 && (
              <ErrorNote message="The source is over 24,000 characters. Select the most relevant sections and try again." />
            )}
            <p className="muted">
              Local extraction uses common headings and keeps this text on your device.{' '}
              {data.features.ai
                ? 'AI extraction sends the entire text shown above through Bifrost.'
                : 'AI extraction is off. You can still extract sections locally.'}
            </p>
          </>
        ) : (
          <>
            <p>
              Jobs will send the selected sections, facts, target role and editing guidance to Bifrost.
              Contact fields, private preferences and files are excluded. Check every claim before using a
              suggestion.
            </p>
            <Field
              label="Editing guidance"
              value={guidance}
              onChange={setGuidance}
              max={6400}
              rows={revision ? 5 : 3}
              placeholder="For example, shorten the opening and emphasize the most recent role."
              hint={
                revision
                  ? 'Edit or remove review suggestions before sending. Supply evidence for new claims below.'
                  : 'Optional. Describe the tone, length or emphasis. Supply evidence for claims below.'
              }
            />
            {draft.target && (
              <details className="prepDisclosure">
                <summary>Target role</summary>
                <p>{draft.target}</p>
              </details>
            )}
            {cv.trim() && (
              <Switch checked={useCV} onChange={chooseCV}>
                Use current CV sections
              </Switch>
            )}
            {linkedin.trim() && (
              <Switch checked={useLinkedIn} onChange={chooseLinkedIn}>
                Use current LinkedIn sections
              </Switch>
            )}
            {facts.length > 0 && (
              <>
                <h3>Verified career facts</h3>
                <FactsPicker facts={facts} chosen={selected} set={setSelected} />
              </>
            )}
            {!useCV && !useLinkedIn && !selected.length && (
              <p className="muted">
                Add or select a source before drafting. A target role alone cannot establish your experience.
              </p>
            )}
          </>
        )}
        <ErrorNote message={task.error} />
      </div>
      <footer>
        <button className="text" onClick={close}>
          Cancel
        </button>
        {task.pending && <Spinner />}
        {mode === 'import' ? (
          <>
            <button
              className="button primary"
              disabled={!text.trim() || text.length > 24000 || task.pending}
              onClick={() => analyze(false)}
            >
              Extract locally
            </button>
            {data.features.ai && (
              <button
                className="button"
                disabled={!text.trim() || text.length > 24000 || task.pending}
                onClick={() => analyze(true)}
              >
                <Sparkles />
                Extract with AI
              </button>
            )}
          </>
        ) : (
          <button
            className="button primary"
            disabled={task.pending || (!useCV && !useLinkedIn && !selected.length)}
            onClick={write}
          >
            <Sparkles />
            Generate draft
          </button>
        )}
      </footer>
    </Modal>
  )
}

export function Compare({
  proposal,
  source,
  draft,
  apply,
  back,
  close,
  mergeBase,
}: {
  proposal: Proposal
  source: string
  draft: Draft
  apply: (d: Draft) => void
  back: () => void
  close: () => void
  mergeBase?: Draft
}) {
  const items = changes(draft, proposal, mergeBase).map((item) => ({
    ...item,
    numbers: unverifiedNumbers(item.after, proposal.evidence),
  }))
  const [chosen, setChosen] = useState(() => items.map((item) => item.selected && !item.numbers.length))
  const count = chosen.filter(Boolean).length
  return (
    <Modal title={mergeBase ? 'A newer edition was saved' : 'Review proposed changes'} close={close} wide>
      <div className="body stack">
        {mergeBase && (
          <p>
            Choose which of your edits to keep on top of the latest edition. If both editors changed a
            section, your version starts unchecked. Review the result before saving a new edition.
          </p>
        )}
        {!items.length ? (
          <p>
            {mergeBase
              ? 'Your changes are already in the latest edition.'
              : 'No new sections found. Try adding headings to the source or edit your draft directly.'}
          </p>
        ) : (
          <>
            {!mergeBase && (
              <p>
                Check dates, names and claims. Checked sections will replace the text in your draft. Existing
                sections and sections with unmatched numbers start unchecked. Your saved profile stays
                unchanged.
              </p>
            )}
            {proposal.shortened && (
              <ErrorNote message="Some text or entries exceeded the editor limits. Compare the shortened sections with the original before applying." />
            )}
            {source && (
              <details className="prepDisclosure">
                <summary>Compare with source</summary>
                <p className="preserve">{source}</p>
              </details>
            )}
            <div className="actions">
              <button className="text" onClick={() => setChosen(items.map(() => true))}>
                Select all
              </button>
              <button className="text" onClick={() => setChosen(items.map(() => false))}>
                Clear selection
              </button>
            </div>
            {items.map((item, i) => (
              <div className="proposalItem stack" key={item.label}>
                <Switch
                  checked={!!chosen[i]}
                  onChange={(ok) => setChosen(chosen.map((v, j) => (j === i ? ok : v)))}
                >
                  {item.label}
                </Switch>
                {item.numbers.length > 0 && (
                  <ErrorNote
                    message={
                      'Check numbers absent from your source material, including ' +
                      item.numbers.slice(0, 6).join(', ') +
                      '.'
                    }
                  />
                )}
                <div className={item.before || mergeBase ? 'two' : ''}>
                  {(item.before || mergeBase) && (
                    <div>
                      <small>{mergeBase ? 'Latest saved' : 'Current'}</small>
                      <p className="preserve">{item.before || 'Empty'}</p>
                    </div>
                  )}
                  <div>
                    <small>{mergeBase ? 'Your edit' : 'Proposed'}</small>
                    <p className="preserve">{item.after || 'Cleared'}</p>
                  </div>
                </div>
              </div>
            ))}
          </>
        )}
      </div>
      <footer>
        <button className="text" onClick={back}>
          Back
        </button>
        <button
          disabled={!count && !mergeBase}
          className="button primary"
          onClick={() =>
            apply(items.reduce((current, item, i) => (chosen[i] ? item.apply(current) : current), draft))
          }
        >
          <Check />
          {mergeBase && !count
            ? 'Use latest edition'
            : 'Apply ' + (count || '') + (count === 1 ? ' change' : ' changes')}
        </button>
      </footer>
    </Modal>
  )
}
