import { useState } from 'react'
import {
  ArrowDown,
  ArrowUp,
  Check,
  ChevronDown,
  Copy as CopyIcon,
  FileText,
  Plus,
  Printer,
  Trash2,
} from 'lucide-react'
import { Field, Choice, Switch } from '../ui'
import { type Notice } from '../model'
import {
  entry,
  filled,
  groupKeys,
  groups,
  join,
  lines,
  linkedinKeys,
  linkedinText,
  sections,
  type CV,
  type Draft,
  type Entry,
  type Group,
  type LinkedIn,
} from './content'
import '../../internal/app/print/cv.css'

function Facts({ facts, append }: { facts: string[]; append: (s: string) => void }) {
  if (!facts.length) return null
  return (
    <details className="prepDisclosure">
      <summary>
        Insert a verified fact
        <ChevronDown />
      </summary>
      <div>
        {facts.map((item, i) => (
          <button type="button" className="factButton" key={i} onClick={() => append(item)}>
            <Plus />
            {item}
          </button>
        ))}
      </div>
    </details>
  )
}
function Entries({
  group,
  entries,
  onChange,
  facts,
}: {
  group: Group
  entries: Entry[]
  onChange: (items: Entry[]) => void
  facts: string[]
}) {
  const g = groups[group]
  function update(index: number, patch: Partial<Entry>) {
    onChange(entries.map((e, i) => (i === index ? { ...e, ...patch } : e)))
  }
  function move(index: number, to: number) {
    const next = entries.slice()
    const item = next.splice(index, 1)[0]
    if (item) next.splice(to, 0, item)
    onChange(next)
  }
  return (
    <section className="stack cvGroup">
      <header>
        <h3>{g.label}</h3>
        <button
          className="text"
          disabled={entries.length >= g.max}
          onClick={() => onChange([...entries, { ...entry }])}
        >
          <Plus />
          Add {g.single}
        </button>
      </header>
      {!entries.length && group === 'experience' && (
        <p className="muted">Add your most recent role first. Include what changed because of your work.</p>
      )}
      {entries.map((item, i) => (
        <fieldset className="stack entryFields" key={i}>
          <legend>
            {g.label} {i + 1}
          </legend>
          <div className="two">
            <Field label={g.title} value={item.title} max={180} onChange={(title) => update(i, { title })} />
            <Field
              label={group === 'education' ? 'School' : 'Organization'}
              value={item.organization}
              onChange={(organization) => update(i, { organization })}
            />
            <Field
              label="Dates"
              value={item.dates}
              placeholder="2022 – Present"
              max={80}
              onChange={(dates) => update(i, { dates })}
            />
            <Field
              label="Location"
              value={item.location}
              max={120}
              onChange={(location) => update(i, { location })}
            />
          </div>
          <Field
            label={group === 'education' ? 'Highlights' : 'Achievements'}
            rows={4}
            max={2400}
            hint="One bullet per line. Include specific outcomes you can verify."
            value={item.details}
            onChange={(details) => update(i, { details })}
          />
          <Facts
            facts={facts.filter((f) => !item.details.includes(f) && item.details.length + f.length < 2400)}
            append={(f) => update(i, { details: [item.details, f].filter(Boolean).join('\n') })}
          />
          <header>
            <div className="actions">
              <button
                className="icon"
                aria-label={'Move ' + g.single + ' ' + (i + 1) + ' up'}
                disabled={!i}
                onClick={() => move(i, i - 1)}
              >
                <ArrowUp />
              </button>
              <button
                className="icon"
                aria-label={'Move ' + g.single + ' ' + (i + 1) + ' down'}
                disabled={i === entries.length - 1}
                onClick={() => move(i, i + 1)}
              >
                <ArrowDown />
              </button>
            </div>
            <button
              className="text red"
              onClick={() => {
                if (!filled(item) || window.confirm('Remove this ' + g.single + ' from the draft?'))
                  onChange(entries.filter((_, idx) => idx !== i))
              }}
            >
              <Trash2 />
              Remove {g.single}
            </button>
          </header>
        </fieldset>
      ))}
    </section>
  )
}

export function CVEditor({
  draft,
  patch,
  facts,
  fromLinkedIn,
}: {
  draft: Draft
  patch: (p: Partial<Draft>) => void
  facts: string[]
  fromLinkedIn: () => void
}) {
  const cv = draft.cv
  const change = (p: Partial<CV>) => patch({ cv: { ...cv, ...p } })
  return (
    <div className="stack editorPanel">
      <header className="cvEditorTitle">
        <h2>CV details</h2>
        {linkedinText(draft.linkedin) && (
          <button className="text" onClick={fromLinkedIn}>
            <FileText />
            Use LinkedIn sections
          </button>
        )}
      </header>
      <Field label="Full name" max={90} required value={draft.name} onChange={(name) => patch({ name })} />
      <Field
        label="Professional headline"
        max={180}
        value={cv.headline}
        placeholder="Role and area of expertise"
        onChange={(headline) => change({ headline })}
      />
      <details className="prepDisclosure">
        <summary>
          Contact &amp; links
          <ChevronDown />
        </summary>
        <div className="stack">
          <div className="two">
            <Field
              label="Email"
              type="email"
              max={200}
              value={draft.email}
              onChange={(email) => patch({ email })}
            />
            <Field
              label="Phone"
              type="tel"
              max={45}
              value={draft.phone}
              onChange={(phone) => patch({ phone })}
            />
          </div>
          <Field
            label="Location"
            max={120}
            value={draft.location}
            onChange={(location) => patch({ location })}
          />
          <Field
            label="Links"
            max={500}
            placeholder="Portfolio or LinkedIn URL"
            value={draft.links}
            onChange={(links) => patch({ links })}
          />
        </div>
      </details>
      <Field
        label="Professional summary"
        rows={4}
        placeholder="What you do, for whom and what you’ve delivered"
        max={1800}
        value={cv.summary}
        onChange={(summary) => change({ summary })}
      />
      <Facts
        facts={facts.filter((f) => !cv.summary.includes(f) && cv.summary.length + f.length < 1800)}
        append={(f) => change({ summary: [cv.summary, f].filter(Boolean).join(' ') })}
      />
      {groupKeys.map((key) => (
        <Entries
          group={key}
          entries={cv[key]}
          key={key}
          onChange={(items) => change({ [key]: items })}
          facts={facts}
        />
      ))}
      <Field
        label="Skills"
        rows={3}
        max={1000}
        value={cv.skills}
        hint="Separate specific skills with commas."
        onChange={(skills) => change({ skills })}
      />
      <Field
        label="Additional information"
        rows={3}
        max={1800}
        value={cv.additional}
        placeholder="Languages, certifications and awards"
        onChange={(additional) => change({ additional })}
      />
    </div>
  )
}

export function Preview({
  draft,
  patch,
  exportPDF,
  pending,
  canExport,
}: {
  draft: Draft
  patch: (p: Partial<Draft>) => void
  exportPDF: () => void
  pending: boolean
  canExport: boolean
}) {
  const { cv } = draft
  const contact = join(draft.location, draft.email, draft.phone, draft.links)
  return (
    <section className="previewPanel stack" aria-label="CV preview">
      <header>
        <h2>Live preview</h2>
        <Choice
          label="Layout"
          value={draft.style}
          options={['modern', 'classic']}
          onChange={(style) => patch({ style })}
        />
      </header>
      <div className="cvCanvas">
        <article className={'cvPage ' + draft.style}>
          <div className="cvIdentity">
            <h1>{draft.name}</h1>
            {cv.headline && <p className="cvHeadline">{cv.headline}</p>}
            {contact && <p className="cvContact">{contact}</p>}
          </div>
          {cv.summary && (
            <>
              <h2>Profile</h2>
              <p>{cv.summary}</p>
            </>
          )}
          {groupKeys.map((k) => {
            const items = cv[k].filter(filled)
            return (
              items.length > 0 && (
                <section key={k}>
                  <h2>{groups[k].label}</h2>
                  {items.map((e, i) => {
                    const title = join(e.title, e.organization),
                      meta = join(e.dates, e.location)
                    const bullets = lines(e.details)
                    return (
                      <div className="cvItem" key={i}>
                        {title && <h3>{title}</h3>}
                        {meta && <p className="cvMeta">{meta}</p>}
                        {bullets.length > 0 && (
                          <ul>
                            {bullets.map((line, index) => (
                              <li key={index}>{line}</li>
                            ))}
                          </ul>
                        )}
                      </div>
                    )
                  })}
                </section>
              )
            )
          })}
          {cv.skills && (
            <>
              <h2>Skills</h2>
              <p>{cv.skills}</p>
            </>
          )}
          {cv.additional && (
            <>
              <h2>Additional information</h2>
              <p>{cv.additional}</p>
            </>
          )}
        </article>
      </div>
      <div className="actions">
        <button className="button" onClick={() => window.print()}>
          <Printer />
          Print / Save as PDF
        </button>
        {canExport && (
          <button className="button primary" disabled={pending} onClick={exportPDF}>
            <FileText />
            Save PDF to profile
          </button>
        )}
      </div>
      <small>
        {canExport
          ? 'Saving a PDF keeps this edition in Documents for applications.'
          : 'Choose Save as PDF in the print dialog. Add the file under Profiles to use it in applications.'}
      </small>
    </section>
  )
}

export function Copy({ title, value, notice }: { title: string; value: string; notice: Notice }) {
  const [done, setDone] = useState(false)
  return (
    <button
      className="text"
      disabled={!value}
      onClick={() => {
        if (!navigator.clipboard) {
          notice('Select the text and copy it manually.')
          return
        }
        void navigator.clipboard
          .writeText(value)
          .then(() => {
            setDone(true)
            setTimeout(() => setDone(false), 1800)
          })
          .catch(() => notice('Select the text and copy it manually.'))
      }}
    >
      {done ? <Check /> : <CopyIcon />}
      {done ? 'Copied' : title}
    </button>
  )
}

export function LinkedInEditor({
  value,
  change,
  notice,
  fromCV,
}: {
  value: LinkedIn
  change: (p: LinkedIn) => void
  notice: Notice
  fromCV: () => void
}) {
  return (
    <div className="linkedinLayout">
      <div className="stack editorPanel">
        <header>
          <h2>LinkedIn profile</h2>
          <button className="button" onClick={fromCV}>
            <FileText />
            Use CV sections
          </button>
        </header>
        {linkedinKeys.map((k) => {
          const part = sections[k]
          return (
            <section key={k}>
              <Field
                label={part.label}
                value={value[k]}
                max={part.max}
                rows={part.rows}
                hint={part.hint}
                onChange={(v) => change({ ...value, [k]: v })}
              />
              <header className="counter">
                <small>
                  {value[k].length.toLocaleString()} / {part.max.toLocaleString()}
                </small>
                <Copy title={'Copy ' + part.label} value={value[k]} notice={notice} />
              </header>
            </section>
          )
        })}
      </div>
      <div className="stack linkedinPreview">
        <header>
          <h2>Profile preview</h2>
          <Copy title="Copy all" value={linkedinText(value)} notice={notice} />
        </header>
        <div className="linkedinPaper">
          {linkedinKeys.map((k) => (
            <div key={k} className={k === 'headline' ? 'networkHeadline' : ''}>
              <h3>{sections[k].label}</h3>
              {value[k] ? <p>{value[k]}</p> : <small>{sections[k].hint}</small>}
            </div>
          ))}
        </div>
        <p className="muted">
          Copy each section into your LinkedIn account. Jobs never signs in or publishes on your behalf.
        </p>
      </div>
    </div>
  )
}

export function FactsPicker({
  facts,
  chosen,
  set,
}: {
  facts: string[]
  chosen: string[]
  set: (s: string[]) => void
}) {
  return (
    <div className="stack factList">
      {facts.map((item, i) => (
        <Switch
          key={i}
          checked={chosen.includes(item)}
          onChange={(ok) => set(ok ? [...chosen, item] : chosen.filter((x) => x !== item))}
        >
          {item}
        </Switch>
      ))}
    </div>
  )
}
