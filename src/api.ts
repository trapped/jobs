import createClient from 'openapi-fetch'
import type { paths } from './openapi'
import type { ResponseName } from './boundaries.generated'
import { conforms } from './contract'
import type { Schema } from './model'
const client = createClient<paths>({
  baseUrl: '/api/v1',
  redirect: 'error',
  cache: 'no-store',
  credentials: 'same-origin',
})
type Reply<T> =
  | { data: T; error?: never; response: Response }
  | { data?: never; error: Schema['Problem']; response: Response }
export class RevisionConflict extends Error {}
async function read<K extends ResponseName>(name: K, pending: Promise<Reply<Schema[K]>>): Promise<Schema[K]> {
  let reply: Reply<Schema[K]>
  try {
    reply = await pending
  } catch {
    throw Error('Can’t reach Jobs. Check your connection and try again.')
  }
  if (!reply.response.ok) {
    const message = conforms('Problem', reply.error) ? reply.error.detail : 'Could not complete this request.'
    if (reply.response.status === 409) throw new RevisionConflict(message)
    throw Error(message)
  }
  const value: unknown = reply.data
  if (!conforms(name, value)) throw Error('Your version of Jobs can’t read this data. Reload the page.')
  return value
}
async function pdf(pending: Promise<{ response: Response; data?: Blob }>) {
  const r = await pending
  if (!r.response.ok || !r.data || r.data.type !== 'application/pdf')
    throw Error('PDF is unavailable. Try again later.')
  return r.data
}
async function download(pending: Promise<Blob>, name: string) {
  const a = document.createElement('a')
  a.href = URL.createObjectURL(await pending)
  a.download = name
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 30000)
}
function documentBlob(profile: string, id: string) {
  return pdf(client.POST('/document', { body: { profile, document: id }, parseAs: 'blob' }))
}
export const api = {
  career: (body: Schema['CareerRequest'], signal?: AbortSignal) =>
    read('CareerState', client.POST('/career', { body, signal: signal ?? null })),
  saveCareer: (body: Schema['CareerInput']) => read('Receipt', client.POST('/save-career', { body })),
  assistCareer: (body: Schema['CareerAssist']) =>
    read('CareerProposal', client.POST('/assist-career', { body })),
  exportCV: (body: Schema['CVExport']) => read('Receipt', client.POST('/cv-pdf', { body })),
  training: (profile: string, signal: AbortSignal, track: Schema['TrackProgress']['track'] = 'coding') =>
    read('TrainingPlan', client.POST('/training', { body: { profile, track }, signal })),
  lesson: (body: Schema['LessonRequest'], signal: AbortSignal) =>
    read('LessonState', client.POST('/lesson', { body, signal })),
  saveTraining: (body: Schema['TrainingInput']) => read('Receipt', client.POST('/save-training', { body })),
  saveLeetCodeLog: (body: Schema['LeetCodeInput']) =>
    read('Receipt', client.POST('/save-leetcode-log', { body })),
  coach: (body: Schema['CoachRequest']) => read('Feedback', client.POST('/coach', { body })),
  coachInterview: (body: Schema['InterviewCoachRequest']) =>
    read('InterviewAdvice', client.POST('/coach-interview', { body })),
  documentBlob,
  portfolios: (body: Schema['PortfolioQuery'], signal: AbortSignal) =>
    read('Portfolios', client.POST('/portfolios', { body, signal })),
  boards: (term: string, signal: AbortSignal) =>
    read('Directory', client.POST('/boards', { body: { term }, signal })),
  catalog: (body: Schema['CatalogQuery'], signal: AbortSignal) =>
    read('Catalog', client.POST('/catalog', { body, signal })),
  prioritizeBoard: (body: Schema['FirstCheck']) =>
    read('QueuedCheck', client.POST('/prioritize-board', { body })),
  retryBoard: (body: Schema['BoardRetry']) => read('QueuedCheck', client.POST('/retry-board', { body })),
  requestDescription: (body: Schema['DescriptionRequest']) =>
    read('Receipt', client.POST('/request-description', { body })),
  eures: (body: Schema['PortalChange']) => read('Receipt', client.POST('/eures', { body })),
  progress: (body: Schema['WatchSearch'], signal: AbortSignal) =>
    read('SearchUpdate', client.POST('/search-progress', { body, signal })),
  workspace: (body: Schema['Selection'], signal: AbortSignal) =>
    read('Workspace', client.POST('/workspace', { body, signal })),
  details: (body: Schema['Open'], signal: AbortSignal) =>
    read('Details', client.POST('/details', { body, signal })),
  change: (body: Schema['Change']) => read('Receipt', client.POST('/change', { body })),
  search: (body: Schema['SearchInput']) => read('Receipt', client.POST('/search', { body })),
  pin: (body: Schema['Pin']) => read('Receipt', client.POST('/pin', { body })),
  archive: (body: Schema['Archive']) => read('Receipt', client.POST('/archive', { body })),
  profile: (body: Schema['ProfileInput']) => read('Receipt', client.POST('/profile', { body })),
  import: (body: Schema['ImportInput']) => read('Receipt', client.POST('/import', { body })),
  upload: (body: Schema['Upload']) => read('Receipt', client.POST('/upload', { body })),
  preview: (url: string) => read('Preview', client.POST('/preview', { body: { url } })),
  prepare: (body: Schema['Prepare']) => read('Packet', client.POST('/prepare', { body })),
  letter: (body: Schema['Letter']) =>
    download(pdf(client.POST('/letter', { body, parseAs: 'blob' })), 'Cover letter.pdf'),
  document: (profile: string, file: Schema['File']) => download(documentBlob(profile, file.id), file.name),
}
