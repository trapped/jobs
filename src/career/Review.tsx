import { useState } from 'react'
import { CheckCircle2, CircleDashed, Sparkles } from 'lucide-react'
import { api } from '../api'
import { ErrorNote, Modal, Spinner, Switch, useTask } from '../ui'
import { Feedback } from '../Preparation'
import { type Notice, type Person, type Schema } from '../model'
import { cvText, filled, groupKeys, lines, linkedinText, type Destination, type Draft } from './content'
import { FactsPicker } from './Editors'
import { containsContact } from './extract'
import { TargetSkills } from './Target'

type Check = [boolean, string, string]
function checklist(d: Draft, where: Destination): Check[] {
  const cv = d.cv,
    network = d.linkedin,
    roles = cv.experience.filter(filled)
  const evidence = roles.concat(cv.projects).flatMap((e) => lines(e.details))
  if (where === 'linkedin')
    return [
      [
        !!network.headline.trim(),
        'Specific headline',
        'Name your role and a focus area. Put the strongest terms first.',
      ],
      [
        network.about.trim().length > 80,
        'About section',
        'Use the first few lines to explain who you help and why your work matters.',
      ],
      [
        !!network.experience.trim(),
        'Experience',
        'Describe one decision and its impact for every recent role.',
      ],
      [!!network.skills.trim(), 'Skills', 'Lead with the skills demonstrated in your examples.'],
      [
        !!(network.education.trim() || network.additional.trim()),
        'Education and credentials',
        'Consider relevant training, a qualification or a language you use at work.',
      ],
      [
        !!network.featured.trim(),
        'Work samples',
        'Add a link or description of public work you have permission to share.',
      ],
      [
        !containsContact(linkedinText(network)),
        'Contact privacy',
        'Check whether the email address or phone number in this text should be public.',
      ],
    ]
  return [
    [
      !!d.name.trim() && !!(d.phone.trim() || d.email.trim() || d.links.trim()),
      'Name and contact',
      'Give readers a reliable way to reach you.',
    ],
    [
      !!cv.headline.trim() && !!cv.summary.trim(),
      'Opening summary',
      'Connect your specialty to one relevant result.',
    ],
    [
      roles.length + cv.projects.filter(filled).length > 0,
      'Evidence of work',
      'Include a role or a project with an outcome.',
    ],
    [
      !roles.length || roles.every((e) => e.title.trim() && e.organization.trim() && e.dates.trim()),
      'Role details',
      'Check each title, organization and date range.',
    ],
    [
      evidence.length > 0 && evidence.every((line) => line.length <= 250),
      'Readable bullets',
      'Add concrete achievements. Split long bullets into action and outcome.',
    ],
    [
      evidence.some((line) => /\d/.test(line)),
      'Scale or impact',
      'Can you verify a useful number, timeframe or scope? Keep qualitative outcomes when no number is available.',
    ],
    [!!cv.skills.trim(), 'Skills', 'Name relevant tools and methods that you have used.'],
    [
      cvText(cv).split(/\s+/).length < 850,
      'Length',
      'Prioritize recent, relevant work and check the page count before sharing.',
    ],
  ]
}

export type Reviews = Partial<Record<Destination, { input: string; feedback: Schema['Feedback'] }>>
function reviewed(draft: Draft, where: Destination) {
  return JSON.stringify([draft.target, draft[where]])
}
export function PreviousReview({
  draft,
  where,
  reviews,
}: {
  draft: Draft
  where: Destination
  reviews: Reviews
}) {
  const result = reviews[where]
  if (!result) return null
  return (
    <>
      {result.input !== reviewed(draft, where) && (
        <p role="status">
          This feedback is for an earlier draft or target. Request another review to check your changes.
        </p>
      )}
      <Feedback value={result.feedback} />
    </>
  )
}

export function Review({
  draft,
  profile,
  ai,
  initial,
  edit,
  revise,
  reviews,
  saveReview,
}: {
  draft: Draft
  profile: Person
  ai: boolean
  initial: Destination
  edit: (where: Destination) => void
  revise: (where: Destination) => void
  reviews: Reviews
  saveReview: (entry: Reviews) => void
}) {
  const [where, choose] = useState(initial)
  const task = useTask()
  const checks = checklist(draft, where)
  const name = where === 'cv' ? 'CV' : 'LinkedIn'
  return (
    <div className="prepSplit">
      <section className="stack editorPanel">
        <div className="actions" role="group" aria-label="Review document">
          {(['cv', 'linkedin'] as const).map((key) => (
            <button
              key={key}
              className={'button' + (where === key ? ' primary' : '')}
              aria-pressed={where === key}
              disabled={task.pending}
              onClick={() => {
                choose(key)
                task.clear()
              }}
            >
              {key === 'cv' ? 'CV' : 'LinkedIn'}
            </button>
          ))}
        </div>
        <header>
          <h2>{name} checklist</h2>
          <button className="text" onClick={() => edit(where)}>
            Edit {name}
          </button>
        </header>
        <p className="muted">
          These local checks flag things to inspect. Verify the wording and every claim against your records.
        </p>
        <TargetSkills
          target={draft.target}
          document={where === 'cv' ? cvText(draft.cv) : linkedinText(draft.linkedin)}
          skills={profile.candidate.skills}
        />
        {checks.map(([pass, title, tip]) => (
          <div key={title} className={'reviewItem' + (pass ? ' passed' : '')}>
            {pass ? <CheckCircle2 aria-label="Present" /> : <CircleDashed aria-label="Check" />}
            <div>
              <h4>{title}</h4>
              {!pass && <p>{tip}</p>}
            </div>
          </div>
        ))}
      </section>
      <section className="stack editorPanel">
        <h2>AI review</h2>
        {ai ? (
          <>
            <p className="muted">
              Send the current {name} sections and target role through Bifrost for feedback. Remove sensitive
              text first. The review does not change your draft.
            </p>
            <button
              className="button primary"
              disabled={task.pending}
              onClick={() =>
                task.run(async () => {
                  const base = { profile: profile.id, profileRev: profile.rev, target: draft.target }
                  const out = await api.assistCareer(
                    where === 'cv'
                      ? { ...base, action: 'review-cv', cv: draft.cv }
                      : { ...base, action: 'review-linkedin', linkedin: draft.linkedin },
                  )
                  if (!out.review) throw Error('No review returned. Try again.')
                  saveReview({ [where]: { input: reviewed(draft, where), feedback: out.review } })
                })
              }
            >
              {task.pending ? <Spinner /> : <Sparkles />}Review {name} with AI
            </button>
          </>
        ) : (
          <p className="muted">Bifrost is off. You can use the checklist and edit your draft at any time.</p>
        )}
        <ErrorNote message={task.error} />
        <PreviousReview draft={draft} where={where} reviews={reviews} />
        {ai && reviews[where]?.input === reviewed(draft, where) && (
          <button className="button" disabled={task.pending} onClick={() => revise(where)}>
            <Sparkles />
            Revise from feedback
          </button>
        )}
      </section>
    </div>
  )
}

export function Verify({
  draft,
  profile,
  close,
  saved,
  notice,
}: {
  draft: Draft
  profile: Person
  close: () => void
  saved: (person: Person) => void
  notice: Notice
}) {
  const task = useTask()
  const c = profile.candidate
  const fields = [
    ['name', 'Name', draft.name],
    ['headline', 'Headline', draft.cv.headline],
    ['home', 'Home location', draft.location],
    ['phone', 'Phone', draft.phone],
    ['email', 'Email', draft.email],
    ['skills', 'Skills', draft.cv.skills],
  ] as const
  const different = fields.filter(([key, , value]) => value.trim() && value !== c[key])
  const previous = new Set(c.facts.split('\n').map((s) => s.trim()))
  const additions = Array.from(
    new Set(
      groupKeys.flatMap((k) => draft.cv[k].flatMap((e) => lines(e.details))).filter((s) => !previous.has(s)),
    ),
  )
  const [include, select] = useState<string[]>([])
  const [facts, setFacts] = useState<string[]>([])
  const [verified, verify] = useState(false)
  const next = { ...c, facts: [c.facts, ...facts].filter(Boolean).join('\n') }
  for (const [key, , value] of different) if (include.includes(key)) next[key] = value
  const tooLong = next.facts.length > 8000 || next.skills.length > 500 || next.headline.length > 160
  return (
    <Modal title="Update verified profile" close={close} wide>
      <div className="body stack">
        <p>
          Changes here affect {c.name}’s saved profile and require another review of their applications.
          Private preferences and existing facts are kept.
        </p>
        {!additions.length && !different.length && (
          <p className="muted">No new fields or achievement lines to add.</p>
        )}
        {different.map(([k, label, value]) => (
          <div key={k} className="proposalItem">
            <Switch
              checked={include.includes(k)}
              onChange={(ok) => {
                select(ok ? [...include, k] : include.filter((v) => v !== k))
                verify(false)
              }}
            >
              {label}
            </Switch>
            {c[k] && <p className="muted">Current value · {c[k]}</p>}
            <p>{value}</p>
          </div>
        ))}
        {additions.length > 0 && (
          <>
            <h3>Append career facts</h3>
            <p className="muted">
              Only select complete, verified statements. They will be available when drafting letters.
            </p>
            <FactsPicker
              facts={additions}
              chosen={facts}
              set={(s) => {
                setFacts(s)
                verify(false)
              }}
            />
          </>
        )}
        {tooLong && (
          <ErrorNote message="The profile allows 160 characters for a headline, 500 for skills and 8,000 for facts. Edit or deselect longer fields." />
        )}
        <Switch checked={verified} onChange={verify}>
          I verified each selected change against my records.
        </Switch>
        <ErrorNote message={task.error} />
      </div>
      <footer>
        <button className="text" onClick={close}>
          Cancel
        </button>
        <button
          className="button primary"
          disabled={task.pending || tooLong || !verified || !(facts.length + include.length)}
          onClick={() =>
            task.run(async () => {
              const receipt = await api.profile({ ...profile, candidate: next })
              saved({ id: receipt.id, rev: receipt.rev, candidate: next })
              notice('Verified profile updated')
            })
          }
        >
          {task.pending && <Spinner />}Update profile
        </button>
      </footer>
    </Modal>
  )
}
