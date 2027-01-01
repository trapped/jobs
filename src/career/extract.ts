import {
  entry,
  formatEntries,
  groups,
  lines,
  type Contact,
  type CV,
  type Entry,
  type Group,
  type LinkedIn,
} from './content'

type Section = 'summary' | 'skills' | Group | 'additional' | 'heading' | 'headline'
const markers: [Section, RegExp][] = [
  ['heading', /^(?:contact|contact information|contatti|dati personali)$/i],
  ['headline', /^(?:headline|professional headline|titolo professionale|sommario)$/i],
  [
    'summary',
    /^(?:profile|personal profile|professional summary|career summary|summary|about(?: me)?|profilo(?: personale| professionale)?|informazioni|chi sono|resumen|profil|acerca de)$/i,
  ],
  [
    'experience',
    /^(?:(?:professional|work|employment|relevant) )?(?:experience|experiences|history|esperienz[ae](?: lavorativ[ae]| professional[ei])?|expérience(?: professionnelle)?|experiencia(?: laboral| profesional)?)$/i,
  ],
  [
    'skills',
    /^(?:(?:key|top|technical|core|professional) )?(?:skills|technologies|competencies|competenze(?: tecniche| principali)?|capacità|habilidades|compétences)$/i,
  ],
  ['projects', /^(?:projects?|selected projects|featured|progetti|proyectos|in primo piano)$/i],
  [
    'education',
    /^(?:education(?: and training)?|formazione|istruzione(?: e formazione)?|studi|educación|études)$/i,
  ],
  [
    'additional',
    /^(?:languages?|certifications?|awards?|licenses(?: & certifications)?|lingue|certificazioni|additional information|pubblicazioni|publications|honors|honours|idiomas)$/i,
  ],
]
const mail = /[\w.+-]+@[\w.-]+\.[a-z]{2,}/i
const phone = /(?:^|[\s·|:])(\+?\d[\d ().-]{6,30}\d)(?=$|[\s·|,;.!?])/gm
const url = /(?:https?:\/\/|www\.|(?:[a-z]{2}\.)?linkedin\.com\/in\/|github\.com\/)[^\s|·,]+/gi
const bullet = /^(?:[•▪◦*]|[-–]\s)/
const columns = /\s*[|·]\s*|\s{3,}/
const period =
  /^(?:(?:dal?|from)\s+)?(?:\p{L}{3,10}\.?\s+|\d{1,2}[./-])?(?:19|20)\d{2}(?:\s*(?:[-–—]|to|al?)\s*(?:(?:\p{L}{3,10}\.?\s+|\d{1,2}[./-])?(?:19|20)\d{2}|present|current|now|oggi|presente|in corso|attuale))?(?:\s*\([^)]{1,45}\))?$/iu
const location = /^[\p{L}.'’ -]{2,50}(?:,\s*[\p{L}.'’ -]{2,50}){1,2}$/u
const person = /^[\p{L}.'’ -]{2,90}$/u
const headerLabel =
  /^(?:contact(?: information)?|curriculum vitae|cv|resume|résumé|contatti|dati personali)\s*:?$/i
type Limit = (value: string, max: number) => string

function phoneNumber(text: string) {
  for (const match of text.matchAll(phone)) {
    const number = match[1]
    if (number && !period.test(number) && number.replace(/\D/g, '').length >= 7) return number
  }
  return ''
}
export function containsContact(text: string) {
  return mail.test(text) || !!phoneNumber(text)
}

function identity(header: string[], limit: Limit) {
  const text = header.join('\n')
  const contact: Contact = {}
  const email = text.match(mail)?.[0]
  const number = phoneNumber(text)
  const links = text.match(url)
  if (email) contact.email = limit(email, 200)
  if (number) contact.phone = number
  if (links) contact.links = limit([...new Set(links)].join(' · '), 500)
  const intro: string[] = []
  for (const s of header) {
    if (headerLabel.test(s)) continue
    const rest = s
      .replace(mail, '')
      .replace(url, '')
      .replace(contact.phone ?? '', '')
      .replace(
        /\b(?:e-?mail|phone|mobile|cellulare|tel(?:efono)?|linkedin|website|portfolio)\b\.?\s*:\s*|\((?:mobile|linkedin|work|personal)\)/gi,
        '',
      )
      .replace(/^[ |·,]+|[ |·,]+$/g, '')
      .trim()
    if (!rest) continue
    const place = rest.match(/^(?:location|based in|sede|residenza|località|città)\s*:?\s+(.+)$/i)?.[1]
    if (
      place ||
      location.test(rest) ||
      (rest !== s && !contact.location && intro.length > 0 && person.test(rest))
    ) {
      contact.location = limit(place ?? rest, 120)
    } else if (!contact.name && /^(?:full name|name|nome)\s*:/i.test(rest)) {
      contact.name = limit(rest.slice(rest.indexOf(':') + 1).trim(), 90)
    } else intro.push(rest)
  }
  const first = intro[0] ?? ''
  if (!contact.name && person.test(first) && first.split(/\s+/).length <= 6)
    contact.name = intro.shift() ?? ''
  const headline = intro[0] && intro[0].length <= 220 ? (intro.shift() ?? '') : ''
  return { contact, headline, intro }
}

function splitTitle(s: string) {
  // Keep a date range together even when its separator is a spaced hyphen.
  const fields = s.split(columns)
  const first = fields.shift() ?? ''
  if (period.test(first)) return [first, ...fields]
  const match = /^(.+?)\s+(?:at|presso|@|[-–—])\s+(.+)$/i.exec(first)
  if (!match) return [first, ...fields]
  const [, title = '', org = ''] = match
  const tail = /^(.+?)\s+[-–—]\s+(.+)$/.exec(org)
  if (tail && period.test(tail[2] ?? '')) return [title, tail[1] ?? '', tail[2] ?? '', ...fields]
  return [title, org, ...fields]
}
function dateLine(s: string) {
  return s.length <= 300 && !bullet.test(s) && splitTitle(s).some((x) => period.test(x))
}
function titleLine(s: string) {
  return !!s && s.length <= 180 && !bullet.test(s) && !/[.!?]$/.test(s) && !dateLine(s)
}

// Each dated header starts a new entry. An ambiguous line stays in the
// details for inspection. We never infer a company or a date from a bullet.
function entries(
  raw: string[],
  group: Group,
  linkedin: boolean,
  limit: Limit,
  overflow: () => void,
): Entry[] {
  const blocks: string[][] = []
  let hasDate = false,
    hasBullet = false
  for (const [i, s] of raw.entries()) {
    const current = blocks.at(-1)
    const fields = splitTitle(s)
    const paired = fields.length > 1 && !period.test(fields[0] ?? '') && !/[.!?]$/.test(s)
    const next = raw[i + 1] ?? ''
    const beforeDate =
      titleLine(s) &&
      (period.test(next.split(columns)[0] ?? '') ||
        (titleLine(next) && splitTitle(next).length === 1 && dateLine(raw[i + 2] ?? '')))
    if (!current || (!bullet.test(s) && (hasDate || hasBullet) && (beforeDate || paired))) {
      blocks.push([s])
      hasDate = false
      hasBullet = false
    } else current.push(s)
    hasDate ||= dateLine(s)
    hasBullet ||= bullet.test(s)
  }
  const max = groups[group].max
  if (blocks.length > max) overflow()
  return blocks.slice(0, max).map(([first = '', ...rest]) => {
    if (bullet.test(first)) return { ...entry, details: limit([first, ...rest].join('\n'), 2400) }
    const fields = splitTitle(first)
    let dateIndex = rest.slice(0, 2).findIndex(dateLine)
    if (dateIndex === 1 && fields.length === 1 && titleLine(rest[0] ?? '')) {
      fields.push(rest.shift() ?? '')
      if (linkedin) fields.reverse()
      dateIndex--
    }
    if (dateIndex === 0) fields.push(...(rest.shift() ?? '').split(columns))
    const idx = fields.findIndex((s) => period.test(s))
    const dates = idx < 0 ? '' : (fields.splice(idx, 1)[0] ?? '')
    const title = fields.shift() ?? ''
    const organization = idx === 1 ? '' : (fields.shift() ?? '')
    const place = fields.join(' · ') || (dates && location.test(rest[0] ?? '') ? (rest.shift() ?? '') : '')
    return {
      title: limit(title, 180),
      organization: limit(organization, 180),
      dates: limit(dates, 80),
      location: limit(place, 120),
      details: limit(rest.join('\n'), 2400),
    }
  })
}

export function parseSource(value: string) {
  const parts: Record<Section, string[]> = {
    heading: [],
    headline: [],
    summary: [],
    experience: [],
    education: [],
    projects: [],
    skills: [],
    additional: [],
  }
  let section: Section = 'heading'
  const rows = value.split(/\r\n?|\n/).map((s) => s.trim().replaceAll('\u00a0', ' '))
  const sidebar =
    rows.some((s) => /^(?:top skills|competenze principali)$/i.test(s)) &&
    rows.some((s) => /^(?:contact|contact information|contatti)$/i.test(s))
  for (const s of rows) {
    if (!s || /^(?:page |pagina )?\d+\s*(?:\/|of |di )\s*\d+$/i.test(s)) continue
    const colon = s.indexOf(':')
    const heading = colon < 0 ? s : s.slice(0, colon).trim()
    const found = markers.find(([, re]) => re.test(heading))
    if (!found) {
      parts[section].push(s)
      continue
    }
    // LinkedIn exports often put the left column (skills, languages) ahead
    // of the name, headline and location in the extracted reading order.
    if (
      sidebar &&
      (found[0] === 'summary' || found[0] === 'experience') &&
      (section === 'skills' || section === 'additional')
    ) {
      const side = parts[section]
      if (side.length >= 3 && location.test(side.at(-1) ?? '') && person.test(side.at(-3) ?? ''))
        parts.heading.push(...side.splice(-3))
    }
    section = found[0]
    if (section === 'additional' && !/^additional information$/i.test(heading)) parts[section].push(heading)
    if (colon >= 0 && s.slice(colon + 1).trim()) parts[section].push(s.slice(colon + 1).trim())
  }
  const shortened = { cv: false, linkedin: false }
  const bound =
    (key: keyof typeof shortened): Limit =>
    (s, max) => {
      if (s.length <= max) return s
      shortened[key] = true
      return s
        .slice(0, max)
        .replace(/[\uD800-\uDBFF]$/, '')
        .trimEnd()
    }
  const limit = bound('cv'),
    social = bound('linkedin')
  const { contact, headline: inferred, intro } = identity(parts.heading, limit)
  const headline = parts.headline.join(' ') || inferred
  const summary = [...intro, ...parts.summary].join('\n')
  const skills = lines(parts.skills.join('\n')).join(', ')
  const group = (key: Group) =>
    entries(parts[key], key, sidebar && key !== 'projects', limit, () => {
      shortened.cv = true
    })
  const cv: CV = {
    headline: limit(headline, 180),
    summary: limit(summary, 1800),
    skills: limit(skills, 1000),
    additional: limit(parts.additional.join('\n'), 1800),
    experience: group('experience'),
    education: group('education'),
    projects: group('projects'),
  }
  // A LinkedIn export lists the company first. Preserve the field meanings
  // when moving a section to the CV later, even after the sidebar is gone.
  // Retain the source verbatim when CV limits would shorten a longer entry.
  const socialRoles = (key: 'experience' | 'education') =>
    sidebar && !shortened.cv ? formatEntries(cv[key]) : parts[key].join('\n')
  const linkedin: LinkedIn = {
    headline: social(headline, 220),
    about: social(summary, 2600),
    skills: social(skills, 1000),
    experience: social(socialRoles('experience'), 8000),
    education: social(socialRoles('education'), 3000),
    featured: social(parts.projects.join('\n'), 2000),
    additional: social(parts.additional.join('\n'), 1800),
  }
  return { cv, linkedin, contact, shortened }
}
