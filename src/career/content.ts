import type { Schema } from '../model'

export type Draft = Schema['CareerDraft']
export type CV = Schema['CVSections']
export type Entry = Schema['CareerEntry']
export type LinkedIn = Schema['LinkedInProfile']
export type Destination = 'cv' | 'linkedin'
export type Group = 'experience' | 'education' | 'projects'
export const groups: Record<Group, { label: string; single: string; title: string; max: number }> = {
  experience: { label: 'Experience', single: 'role', title: 'Job title', max: 18 },
  education: { label: 'Education', single: 'qualification', title: 'Degree or course', max: 10 },
  projects: { label: 'Projects', single: 'project', title: 'Project name', max: 10 },
}
export const sections: Record<keyof LinkedIn, { label: string; max: number; rows: number; hint: string }> = {
  headline: {
    label: 'Headline',
    max: 220,
    rows: 2,
    hint: 'Name your specialty and the work you want to do.',
  },
  about: {
    label: 'About',
    max: 2600,
    rows: 7,
    hint: 'Open in your own voice. Show who you help, what you build and one concrete result.',
  },
  experience: {
    label: 'Experience',
    max: 8000,
    rows: 8,
    hint: 'Keep roles separate. Explain scope, decisions and outcomes for each.',
  },
  education: {
    label: 'Education',
    max: 3000,
    rows: 4,
    hint: 'List the school, qualification, field and dates for each program.',
  },
  skills: { label: 'Skills', max: 1000, rows: 3, hint: 'Put the skills you want to be found for first.' },
  featured: {
    label: 'Featured',
    max: 2000,
    rows: 5,
    hint: 'Include work you can share publicly and why it matters.',
  },
  additional: {
    label: 'Additional information',
    max: 1800,
    rows: 4,
    hint: 'Prepare certifications, languages and awards for their individual LinkedIn sections.',
  },
}
export const linkedinKeys = [
  'headline',
  'about',
  'experience',
  'education',
  'skills',
  'featured',
  'additional',
] as const
export const groupKeys = ['experience', 'projects', 'education'] as const
export const entry: Entry = { title: '', organization: '', dates: '', location: '', details: '' }
export const join = (...fields: string[]) =>
  fields
    .map((s) => s.trim())
    .filter(Boolean)
    .join(' · ')
export const lines = (value: string) =>
  value
    .split('\n')
    .map((s) => s.trim().replace(/^[•*-]+\s*/, ''))
    .filter(Boolean)
export const filled = (e: Entry) => Boolean(join(e.title, e.organization, e.dates, e.location, e.details))
export const formatEntries = (entries: Entry[]) =>
  entries
    .filter(filled)
    .map((e) =>
      [join(e.title, e.organization), join(e.dates, e.location), e.details].filter(Boolean).join('\n'),
    )
    .join('\n\n')
export const cvText = (cv: CV) =>
  [cv.headline, cv.summary, ...groupKeys.map((key) => formatEntries(cv[key])), cv.skills, cv.additional]
    .filter(Boolean)
    .join('\n\n')
export const linkedinText = (profile: LinkedIn) =>
  linkedinKeys
    .map((key) => profile[key] && sections[key].label + '\n' + profile[key])
    .filter(Boolean)
    .join('\n\n')
export function fromCV(cv: CV) {
  const experience = formatEntries(cv.experience)
  const education = formatEntries(cv.education)
  const featured = formatEntries(cv.projects)
  const linkedin: LinkedIn = {
    headline: cv.headline,
    about: cv.summary,
    experience: experience.slice(0, 8000).replace(/[\uD800-\uDBFF]$/, ''),
    education: education.slice(0, 3000).replace(/[\uD800-\uDBFF]$/, ''),
    skills: cv.skills,
    featured: featured.slice(0, 2000).replace(/[\uD800-\uDBFF]$/, ''),
    additional: cv.additional,
  }
  return {
    linkedin,
    shortened: experience.length > 8000 || education.length > 3000 || featured.length > 2000,
  }
}

export type ContactKey = 'name' | 'email' | 'phone' | 'location' | 'links'
export type Contact = Partial<Pick<Draft, ContactKey>>
export type Proposal = {
  cv?: CV
  linkedin?: LinkedIn
  contact?: Contact
  shortened?: boolean
  evidence?: string
  metadata?: Pick<Draft, 'title' | 'style' | 'target'>
}
const numbers = (text: string) => text.match(/\d+(?:[.,]\d+)*%?/g) ?? []
export function unverifiedNumbers(proposed: string, evidence: string | undefined) {
  if (evidence === undefined) return []
  const known = new Set(numbers(evidence))
  return [...new Set(numbers(proposed).filter((n) => !known.has(n)))]
}
export type Change = {
  label: string
  before: string
  after: string
  apply: (d: Draft) => Draft
  selected: boolean
}
export const contactLabels: Record<ContactKey, string> = {
  name: 'Full name',
  location: 'Location',
  email: 'Email',
  phone: 'Phone',
  links: 'Links',
}
// A title and an organization can have the same text. Keep field names
// visible so a correction to which field contains it survives a merge.
const describeEntries = (group: Group, entries: Entry[]) =>
  entries
    .filter(filled)
    .map((e) =>
      [
        e.title && join(groups[group].title, e.title),
        e.organization && join('Organization', e.organization),
        e.dates && join('Dates', e.dates),
        e.location && join('Location', e.location),
        e.details && join('Details', e.details),
      ]
        .filter(Boolean)
        .join('\n'),
    )
    .join('\n\n')
// An import only fills empty fields by default. When reconciling two editors,
// offer local changes only and preselect those untouched in the newer edition.
export function changes(d: Draft, p: Proposal, base?: Draft) {
  const items: Change[] = []
  const add = (label: string, before: string, after: string, apply: Change['apply'], original?: string) => {
    if (original !== undefined) {
      if (after !== original && after !== before)
        items.push({ label, before, after, apply, selected: original === before })
    } else if (after.trim() && before.trim() !== after.trim())
      items.push({ label, before, after, apply, selected: !before.trim() })
  }
  if (p.metadata) {
    for (const [k, label] of [
      ['title', 'Edition title'],
      ['style', 'Layout'],
      ['target', 'Target'],
    ] as const) {
      const value = p.metadata[k]
      add(label, d[k], value, (current) => ({ ...current, [k]: value }), base?.[k])
    }
  }
  for (const k of ['name', 'email', 'phone', 'location', 'links'] as const) {
    const value = p.contact?.[k]
    if (value !== undefined)
      add(contactLabels[k], d[k], value, (current) => ({ ...current, [k]: value }), base?.[k])
  }
  if (p.cv) {
    for (const [k, label] of [
      ['headline', 'Headline'],
      ['summary', 'Summary'],
      ['skills', 'Skills'],
      ['additional', 'Additional information'],
    ] as const) {
      const value = p.cv[k]
      add(
        (base ? 'CV · ' : '') + label,
        d.cv[k],
        value,
        (current) => ({ ...current, cv: { ...current.cv, [k]: value } }),
        base?.cv[k],
      )
    }
    for (const k of groupKeys) {
      const value = p.cv[k]
      add(
        (base ? 'CV · ' : '') + groups[k].label,
        describeEntries(k, d.cv[k]),
        describeEntries(k, value),
        (current) => ({
          ...current,
          cv: { ...current.cv, [k]: value },
        }),
        base ? describeEntries(k, base.cv[k]) : undefined,
      )
    }
  }
  if (p.linkedin) {
    for (const k of linkedinKeys) {
      const value = p.linkedin[k]
      add(
        (base ? 'LinkedIn · ' : '') + sections[k].label,
        d.linkedin[k],
        value,
        (current) => ({
          ...current,
          linkedin: { ...current.linkedin, [k]: value },
        }),
        base?.linkedin[k],
      )
    }
  }
  return items
}
