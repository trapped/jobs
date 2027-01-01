import type { components } from './openapi'
export type Schema = components['schemas']
export type Workspace = Schema['Workspace']
export type View = Schema['Selection']['view']
export type Stage = Schema['Change']['stage']
export type Filter = Schema['Filter']
export type Listing = Schema['Listing']
export type Job = Schema['Card']
export type Person = Schema['ProfileInput']
export type Search = Schema['SearchSummary']
export type Edit = Schema['Change']
export type Notice = (message: string) => void
export type Refresh = (patch?: Partial<Schema['Selection']>) => void
export function euresFilter(source: string | null | undefined) {
  return source === 'eures' ||
    source === 'eures:portal' ||
    source === 'eures:job-days' ||
    source === 'eures:slovakia'
    ? source
    : ''
}
export function portfolioFilter(source: string | null | undefined) {
  return source && /^portfolio:[a-z0-9][a-z0-9-]{0,49}$/.test(source) ? source : ''
}
export function linkedSource(source: string | null | undefined) {
  const special = euresFilter(source) || portfolioFilter(source)
  if (special) return special
  if (source && /^division:@team:[a-z0-9][a-z0-9-]{0,49}$/.test(source)) return source
  return source &&
    /^[a-z][a-z-]{1,34}:[a-zA-Z0-9][a-zA-Z0-9_. -]{0,119}$/.test(source) &&
    !/^(?:web|manual|eures|portfolio):/.test(source)
    ? source
    : ''
}
export const emptySearch = (): Filter => ({
  role: '',
  location: '',
  strictLocation: true,
  titleOnly: true,
  exact: true,
  work: 'any',
  contract: 'any',
  prefer: '',
  require: '',
  exclude: '',
  salary: 0,
  currency: 'EUR',
  assist: false,
  cadence: 'manual',
  boards: [],
})
export const emptyProfile: Person = {
  id: '',
  rev: 0,
  candidate: {
    name: '',
    headline: '',
    home: '',
    email: '',
    phone: '',
    skills: '',
    facts: '',
    preferences: '',
  },
}
export const emptyJob: Listing = {
  title: '',
  company: '',
  location: '',
  work: 'unknown',
  contract: 'unknown',
  url: '',
  description: '',
  published: '',
  pay: { low: 0, high: 0, period: 'unknown', currency: '' },
}
export const starting: Schema['Selection'] = {
  profile: '',
  search: '',
  view: 'discover',
  term: '',
  offset: 0,
}
export const stages: Record<Stage, string> = {
  saved: 'Shortlisted',
  preparing: 'Preparing',
  applied: 'Applied',
  interview: 'Interview',
  offer: 'Offer',
  rejected: 'Rejected',
  withdrawn: 'Withdrawn',
  dismissed: 'Dismissed',
}
export function company(j: Listing) {
  return j.company || new URL(j.url).hostname.replace(/^www\./, '')
}
export function pay(j: Listing) {
  if (j.bands?.length) return j.bands.length + ' salary bands'
  return formatPay(j.pay) + (j.pay.symbol ? ' · Currency unconfirmed' : '')
}
export function formatPay(p: Schema['Pay']) {
  if (!p.high && !p.low) return ''
  const money = (n: number) => (p.symbol ?? '') + n.toLocaleString('en-GB')
  const value =
    p.low === p.high
      ? money(p.low)
      : p.low && p.high
        ? money(p.low) + '–' + money(p.high)
        : p.low
          ? money(p.low) + '+'
          : 'Up to ' + money(p.high)
  return [value, p.currency, p.period === 'unknown' ? '' : '/ ' + p.period].filter(Boolean).join(' ')
}
export function timeAgo(value: string) {
  const min = Math.max(0, Math.floor((Date.now() - Date.parse(value)) / 60000))
  if (min < 1) return 'Just now'
  if (min < 60) return min + 'm ago'
  if (min < 1440) return Math.floor(min / 60) + 'h ago'
  if (min < 10080) return Math.floor(min / 1440) + 'd ago'
  return new Date(value).toLocaleDateString(undefined, { month: 'short', day: 'numeric' })
}
// The same employer can have separately scheduled campus and general
// boards. Keep the distinction on the link and its accessible actions.
export function boardLabel(name: string, board: Schema['Board']) {
  const campus =
    (board.provider === 'feishu' && board.slug.endsWith('-campus')) ||
    (board.provider === 'moka' && board.slug.split('.')[1] === 'campus')
  return campus ? name + ' · Campus' : name
}
export function label(source: string) {
  const name = source.split(':')[0] ?? source
  if (source === 'eures:job-days') return 'EURES · European Job Days'
  if (source === 'eures:portal') return 'EURES · Central portal'
  if (source === 'eures:slovakia') return 'EURES · Slovakia'
  if (name === 'eures') return 'EURES'
  if (name === 'tech') return 'Company careers'
  if (name === 'yc') return 'Y Combinator'
  if (name === 'zoho') return 'Zoho Recruit'
  if (name === 'employmenthero') return 'Employment Hero'
  if (name === 'homerun') return 'Homerun'
  if (name === 'feishu') return 'Feishu'
  if (name === 'hibob') return 'HiBob'
  if (name === 'icims') return 'iCIMS'
  if (name === 'humi') return 'Humi'
  if (name === 'omnihr') return 'Omni HR'
  if (name === 'werecruit') return 'WeRecruit'
  if (name === 'moka') return 'Moka'
  if (name === 'pyjama') return 'PyjamaHR'
  if (name === 'jazzhr') return 'JazzHR'
  if (name === 'bamboohr') return 'BambooHR'
  if (name === 'freshteam') return 'Freshteam'
  if (name === 'successfactors') return 'SAP SuccessFactors'
  if (name === 'employer') return 'Employer careers'
  if (name === 'lever-eu') return 'Lever EU'
  if (name === 'smartrecruiters') return 'SmartRecruiters'
  if (name === 'breezy') return 'Breezy HR'
  if (name === 'phenom') return 'Phenom'
  if (name === 'oracle') return 'Oracle Recruiting'
  return name === 'manual' ? 'Added by you' : name.charAt(0).toUpperCase() + name.slice(1)
}
export const reason = (e: unknown) => (e instanceof Error ? e.message : 'Could not complete the request.')
export function initials(s: string) {
  return s
    .trim()
    .split(/\s+/)
    .slice(0, 2)
    .map((p) => p.charAt(0))
    .join('')
    .toUpperCase()
}
export function active(s: Search | undefined) {
  return s?.status === 'running' || s?.status === 'queued'
}
export const work = ['remote', 'hybrid', 'onsite'] as const
export const contracts = ['full-time', 'part-time', 'contract', 'internship', 'temporary'] as const
export const currencies = [
  'EUR',
  'USD',
  'GBP',
  'CAD',
  'AUD',
  'CHF',
  'INR',
  'JPY',
  'BRL',
  'PLN',
  'SEK',
  'NOK',
  'DKK',
  'MXN',
  'SGD',
] as const
