import { test, expect, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import axe from 'axe-core'
import { conforms } from '../src/contract'
import type { Schema } from '../src/model'
declare global {
  interface Window {
    axe: typeof axe
  }
}

// The last save can trigger a background workspace refresh. Drain any
// outstanding route handlers before Playwright disposes the API context.
test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: 'wait' })
})

function button(page: Page, name: string) {
  return page.getByRole('button', { name, exact: true })
}
const short = () => randomUUID().slice(0, 8)
async function changePerson(page: Page, mobile: boolean) {
  if (mobile) await button(page, 'Select profile').click()
  else await button(page, 'Profiles').click()
}
async function create(page: Page, mobile: boolean, name: string) {
  await changePerson(page, mobile)
  await button(page, 'Add profile').click()
  await page.getByLabel('Full name').fill(name)
  await page.getByLabel('Skills').fill('Typography, layout')
  await page.getByLabel('Verified career facts').fill('Designed signage for a museum.')
  await button(page, 'Save profile').click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(page.getByRole('button', { name: /Select profile|Switch profile/ })).toBeVisible()
}
async function add(page: Page, title: string) {
  await button(page, 'Add job').click()
  await page.getByLabel('Public job link').fill('https://example.org/careers/' + short())
  await button(page, 'Enter manually').click()
  await page.getByLabel('Job title').fill(title)
  await page.getByLabel('Company', { exact: true }).fill('Example Arts')
  await page.getByRole('dialog').getByLabel('Location', { exact: true }).fill('Lisboa')
  await page.getByLabel('Description').fill('Typography and illustration for public spaces.')
  await button(page, 'Save to catalog').click()
  await expect(page.getByRole('heading', { name: title })).toBeVisible()
}
test('search, prepare, review and track independently', async ({ page }, info) => {
  const mobile = info.project.name === 'mobile'
  const name = 'Alex ' + short(),
    second = 'Taylor ' + short(),
    title = 'Designer ' + short()
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  await page.goto('/')
  await create(page, mobile, name)
  await add(page, title)
  await button(page, 'Shortlist').last().click()
  await expect(button(page, 'Manage')).toBeVisible()
  await button(page, 'Manage').click()
  await button(page, 'Start preparing').click()
  await page.getByLabel('Cover letter').fill('A private, verifiable draft.')
  await button(page, 'Add question').click()
  await page.getByLabel('Question', { exact: true }).fill('Favourite discipline?')
  await page.getByLabel('Answer', { exact: true }).fill('Typography')
  await page.getByRole('checkbox', { name: /I reviewed/ }).check({ force: true })
  await button(page, 'Save changes').click()
  await expect(page.getByText('Reviewed', { exact: true }).first()).toBeVisible()
  if (mobile) await button(page, 'Close listing').click()
  await page.getByLabel('Role or keywords').fill(title)
  await button(page, 'Save search').click()
  await button(page, 'Search').click()
  await expect(page.getByRole('heading', { name: 'Search results' })).toBeVisible()
  await expect(button(page, 'Refresh')).toBeVisible()
  await expect(page.getByText('No results this time')).toBeVisible()
  if (mobile) await button(page, 'Open navigation').click()
  await button(page, 'Added by you').click()
  await expect(page.getByRole('region', { name: 'Jobs' }).getByText(title, { exact: true })).toBeVisible()
  if (mobile) await page.getByText(title, { exact: true }).last().click()
  await button(page, 'Manage').click()
  await page.getByRole('combobox', { name: 'Stage', exact: true }).selectOption('interview')
  await page.getByLabel('Next action').fill('Interview prep')
  await page.getByLabel('Follow up').fill('2020-03-01')
  await button(page, 'Save changes').click()
  // Assert the saved state fetched by the inspector. A transient toast can
  // disappear before an overloaded browser worker gets CPU time again.
  await expect(page.getByText(`Interview · ${name}`, { exact: true })).toBeVisible()
  if (mobile) await button(page, 'Close listing').click()
  await page
    .getByRole('navigation', { name: mobile ? 'Mobile workspace' : 'Workspace', exact: true })
    .getByRole('button', { name: /^Pipeline/ })
    .click()
  const due = page.getByRole('button', { name: /1 follow-up due/ })
  await expect(due).toContainText('Show due')
  await due.click()
  await expect(due).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByRole('region', { name: 'Jobs' }).getByText('Interview prep')).toBeVisible()
  await due.click()
  await expect(due).toHaveAttribute('aria-pressed', 'false')
  await create(page, mobile, second)
  if (mobile) await button(page, 'Open navigation').click()
  await button(page, 'Added by you').click()
  await page.getByLabel('Filter results').fill(title)
  await page.getByRole('region', { name: 'Jobs' }).getByText(title, { exact: true }).click()
  await expect(button(page, 'Track')).toBeVisible()
  await button(page, 'Track').click()
  await expect(page.getByLabel('Cover letter')).toHaveValue('')
  await expect(page.getByLabel('Next action')).toHaveValue('')
  await button(page, 'Cancel').click()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
    page.viewportSize()?.width ?? 0,
  )
  expect(errors).toEqual([])
})
test('keyboard, forms and layout', async ({ page }, info) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Discover jobs' })).toBeVisible()
  await button(page, 'Filters').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toBeVisible()
  await dialog.getByLabel('Workplace').selectOption('hybrid')
  await dialog.getByLabel('Minimum annual pay').fill('40000')
  await button(page, 'Apply options').click()
  await expect(page.getByRole('button', { name: /Filters.*2/ })).toBeVisible()
  await page.getByLabel('Role or keywords').fill('Médica ' + short())
  await button(page, 'Search').click()
  await expect(page.getByText('No results this time')).toBeVisible()
  if (info.project.name === 'mobile') {
    await button(page, 'Open navigation').click()
    await button(page, 'Activity').click()
    await expect(dialog.getByText('Connections')).toBeVisible()
    await button(page, 'Close dialog').click()
  }
  const widths = await page.evaluate(() => [document.documentElement.scrollWidth, innerWidth])
  expect(widths[0]).toBe(widths[1])
})
test('accessible discovery', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'All jobs' })).toBeVisible()
  await page.evaluate(axe.source)
  const errors = await page.evaluate(async () => {
    const results = await window.axe.run(document)
    return results.violations
      .filter((v) => v.impact === 'critical' || v.impact === 'serious')
      .map((v) => ({ id: v.id, targets: v.nodes.slice(0, 3).map((n) => n.target) }))
  })
  expect(errors).toEqual([])
})

test('search filters need no board enrollment and explain exact title matching', async ({ page }) => {
  await page.route('**/api/v1/workspace', async (route) => {
    const response = await route.fetch()
    const value: unknown = await response.json()
    if (!conforms('Workspace', value)) throw Error('Missing fixture')
    value.features.ai = true
    await route.fulfill({ response, json: value })
  })
  await page.goto('/')
  await page.getByLabel('Role or keywords').fill('Guide')
  await expect(button(page, 'Add a board')).toHaveCount(0)
  await button(page, 'Filters').click()
  const dialog = page.getByRole('dialog', { name: 'Search options' })
  await expect(dialog.getByText('Company boards')).toHaveCount(0)
  await expect(dialog.getByLabel('Portfolio for this search').locator('option:checked')).toHaveText(
    'All tracked boards',
  )
  await expect(dialog.getByText(/Add [0-9]+ boards/)).toHaveCount(0)
  await expect(dialog.getByText('Search all tracked boards')).toHaveCount(0)
  const ai = dialog.getByRole('checkbox', { name: 'Compare ambiguous titles with AI' })
  await expect(ai).toBeDisabled()
  await expect(dialog.getByText(/turn off Exact keywords/)).toBeVisible()
  await button(page, 'Reset filters').click()
  await button(page, 'Apply options').click()
  await expect(page.getByLabel('Role or keywords')).toHaveValue('Guide')
  await button(page, 'Exact keywords').click()
  await page.getByRole('checkbox', { name: 'Exact keywords' }).uncheck()
  await button(page, 'Apply keywords').click()
  await button(page, 'Filters').click()
  await expect(ai).toBeEnabled()
  await ai.check()
  await expect(ai).toBeChecked()
})

test('a board lookup previews the source before a search registers it', async ({ page, isMobile }) => {
  const requests: string[] = []
  page.on('request', (req) => {
    if (
      req.url().endsWith('/search') ||
      (new URL(req.url()).origin !== new URL(page.url()).origin && page.url() !== 'about:blank')
    )
      requests.push(req.url())
  })
  await page.goto('/')
  if (isMobile) await page.setViewportSize({ width: 320, height: 680 })
  await button(page, 'Filters').click()
  const dialog = page.getByRole('dialog', { name: 'Search options' })
  await dialog.getByText('Choose specific boards').click()
  const input = dialog.getByLabel('Company or public board URL')
  await input.fill('https://www.ycombinator.com/companies/studio')
  await expect(dialog.getByText(/No supported board/)).toBeVisible()
  await input.fill('https://jobs.ashbyhq.com/studio-sample')
  await button(page, 'Select studio-sample · Ashby').click()
  await expect(dialog.getByRole('group', { name: 'Selected boards' })).toBeVisible()
  await input.fill('https://jobs.ashbyhq.com/studio-sample')
  await expect(button(page, 'Selected studio-sample · Ashby')).toBeDisabled()
  expect(await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBeTruthy()
  await button(page, 'Apply options').click()
  await button(page, 'Watchlist').click()
  await dialog.getByText(/Choose specific boards/).click()
  await button(page, 'Remove studio-sample on Ashby').click()
  await button(page, 'Apply options').click()
  await expect(button(page, 'Watchlist')).toHaveCount(0)
  expect(requests).toEqual([])
})

test('editing a manual listing keeps its identity and the new details', async ({ page }) => {
  const original = 'Museum technician ' + short()
  await page.goto('/')
  await add(page, original)
  await button(page, 'Edit details').click()
  const modal = page.getByRole('dialog')
  await expect(modal.getByRole('link', { name: 'example.org' })).toBeVisible()
  await modal.getByLabel('Job title').fill(original + ' II')
  await modal.getByLabel('Description').fill('Care for artifacts.\nBase salary €70,000–95,000 plus bonus.')
  await button(page, 'Save to catalog').click()
  await expect(modal).toHaveCount(0)
  await expect(page.getByRole('heading', { name: original + ' II', exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Pay in the description' })).toBeVisible()
  await expect(page.getByText(/These excerpts are excluded/)).toBeVisible()
  await button(page, 'Edit details').click()
  await expect(modal.getByLabel('Job title')).toHaveValue(original + ' II')
  await button(page, 'Cancel').click()
})

test('draft and export controls scroll clear of the application footer', async ({ page }, info) => {
  // Keep the real API and database, stubbing the two outbound services only.
  const fact = 'Designed signage for a museum.'
  const draft = 'I designed signage for a museum.'
  let prepared = 0,
    rendered = 0
  await page.route('**/api/v1/workspace', async (route) => {
    const response = await route.fetch()
    const workspace: unknown = await response.json()
    if (!conforms('Workspace', workspace)) throw Error('Invalid workspace fixture')
    workspace.features.ai = true
    workspace.features.browser = true
    await route.fulfill({ response, json: workspace })
  })
  await page.route('**/api/v1/prepare', async (route) => {
    const proposal: unknown = route.request().postDataJSON()
    expect(proposal).toMatchObject({ facts: fact, action: 'letter' })
    prepared++
    const packet: Schema['Packet'] = { letter: draft, answers: [], document: '' }
    await route.fulfill({ json: packet })
  })
  await page.route('**/api/v1/letter', async (route) => {
    const payload: unknown = route.request().postDataJSON()
    expect(payload).toMatchObject({ letter: draft })
    rendered++
    await route.fulfill({ contentType: 'application/pdf', body: '%PDF-test' })
  })
  const mobile = info.project.name === 'mobile'
  if (!mobile) await page.setViewportSize({ width: 1370, height: 910 })
  await page.goto('/')
  await create(page, mobile, 'Candidate ' + short())
  await add(page, 'Exhibition designer ' + short())
  await button(page, 'Track').click()
  await button(page, 'Start preparing').click()
  await button(page, 'Draft with AI').click()
  await expect(button(page, 'Generate draft')).toBeDisabled()
  await page.getByText(fact, { exact: true }).click()
  await button(page, 'Generate draft').click()
  await expect(page.getByLabel('Cover letter')).toHaveValue(draft)
  const download = page.waitForEvent('download', { timeout: 15000 })
  await button(page, 'Export PDF').click()
  const file = await download
  expect(file.suggestedFilename()).toBe('Cover letter.pdf')
  await file.delete()
  expect(prepared).toBe(1)
  expect(rendered).toBe(1)
  await button(page, 'Save changes').click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await button(page, 'Manage').click()
  await expect(page.getByLabel('Cover letter')).toHaveValue(draft)
  await expect(page.getByRole('checkbox', { name: /I reviewed/ })).not.toBeChecked()
})

test('open a shared watchlist, inspect coverage and browse the full board', async ({ page }) => {
  const search = randomUUID()
  const profile = randomUUID()
  const company: Schema['Board'] = { provider: 'ashby', slug: 'one.school', name: 'School' }
  const directory: Schema['Board'] = { provider: 'gem', slug: 'studio', name: 'Studio' }
  const lab: Schema['Board'] = { provider: 'greenhouse', slug: 'art-lab', name: 'Art Lab' }
  const initial = await page.request.post('/api/v1/workspace', {
    headers: { Origin: 'http://127.0.0.1:' + (process.env['JOBS_TEST_PORT'] ?? '8773') },
    data: { profile: '', view: 'discover', search: '', term: '', offset: 0 },
  })
  const base: unknown = await initial.json()
  if (!conforms('Workspace', base)) throw Error('Missing workspace fixture')
  const started = new Date().toISOString()
  const criteria: Schema['Filter'] = {
    name: 'Weekly art',
    role: 'Curator',
    location: 'Lisboa',
    work: 'any',
    contract: 'any',
    prefer: '',
    require: '',
    exclude: '',
    salary: 0,
    currency: 'EUR',
    assist: false,
    cadence: 'weekly',
    boards: [company, directory, lab],
    onlyBoards: true,
    titleOnly: true,
  }
  const data: Schema['Workspace'] = {
    ...base,
    features: { ...base.features, sync: true },
    total: 0,
    jobs: [],
    searches: [
      {
        id: search,
        rev: 1,
        criteria,
        pinned: true,
        started,
        status: 'partial',
        found: 0,
        report: '2 sources need attention. Previous listings kept.',
      },
    ],
    boards: [
      {
        board: company,
        name: 'School',
        url: 'https://jobs.ashbyhq.com/one.school',
        checked: started,
        current: true,
        complete: true,
        observed: 51,
        added: 1,
        report: '',
      },
      {
        board: directory,
        name: 'Studio',
        url: 'https://jobs.gem.com/studio',
        checked: started,
        current: true,
        complete: false,
        observed: 0,
        added: 0,
        report: 'Not available',
        retryAfter: new Date(Date.now() + 3600000).toISOString(),
      },
      {
        board: lab,
        name: 'Art Lab',
        url: 'https://job-boards.greenhouse.io/art-lab',
        checked: started,
        current: true,
        complete: false,
        observed: 2,
        added: 0,
        verified: started,
        report: 'Incomplete board. Previous listings kept.',
        inspected: 120,
        inventory: 503,
        continuing: true,
      },
    ],
  }
  await page.route('**/api/v1/workspace', async (route) => {
    const body: unknown = JSON.parse(route.request().postData() ?? 'null')
    if (!conforms('Selection', body)) throw Error('Unexpected request')
    expect(body.profile).toBe(profile)
    if (body.search) {
      expect(body.search).toBe(search)
      await route.fulfill({ json: data })
    } else {
      expect(body.source).toBe('ashby:one.school')
      await route.fulfill({ json: { ...data, boards: [] } })
    }
  })
  await page.goto('/#search=' + search + '&profile=' + profile)
  await expect(page.getByText('1 of 3 boards complete · 53 listings')).toBeVisible()
  await page.getByRole('button', { name: /^Filters/ }).click()
  await expect(page.getByLabel('Portfolio for this search').locator('option:checked')).toHaveText(
    'Watched boards',
  )
  await button(page, 'Close dialog').click()
  await page.getByRole('button', { name: /2 sources need attention/ }).click()
  const problems = page.getByRole('dialog', { name: 'Board status' })
  await expect(problems.getByLabel('Needs attention only')).toBeChecked()
  await expect(problems.getByRole('listitem')).toHaveCount(2)
  await expect(problems.getByText(/Provider pause until/)).toBeVisible()
  await expect(button(page, 'Retry Studio')).toHaveCount(0)
  await expect(problems.getByText(/Last successful read/)).toBeVisible()
  await expect(problems.getByText(/continue from the saved page/)).toBeVisible()
  await expect(problems.getByText('120 of 503 source records checked.')).toBeVisible()
  await expect(problems.getByRole('link', { name: 'Studio' })).toHaveAttribute(
    'href',
    'https://jobs.gem.com/studio',
  )
  await expect(button(page, 'Browse School')).toHaveCount(0)
  await button(page, 'Reload status').click()
  await expect(problems.getByRole('listitem')).toHaveCount(2)
  await button(page, 'Close dialog').click()
  const newListings = button(page, 'New this run')
  await expect(newListings).toHaveAttribute('aria-pressed', 'false')
  await newListings.click()
  await expect(newListings).toHaveAttribute('aria-pressed', 'true')
  await newListings.click()
  await expect(newListings).toHaveAttribute('aria-pressed', 'false')
  await button(page, 'Board status').click()
  const dialog = page.getByRole('dialog', { name: 'Board status' })
  await expect(dialog.getByText('Not available')).toBeVisible()
  await expect(dialog.getByLabel('Needs attention only')).not.toBeChecked()
  await expect(dialog.getByText(/web links|web leads/i)).toHaveCount(0)
  await dialog.getByLabel('Needs attention only').check()
  await expect(button(page, 'Browse School')).toHaveCount(0)
  await dialog.getByLabel('Needs attention only').uncheck()
  await dialog.getByLabel('Find a board').fill('school')
  await button(page, 'Browse School').click()
  await expect(button(page, 'All boards')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Board jobs' })).toBeVisible()
})

test('exact words, locations and quoted phrases work across the whole catalog', async ({ page }) => {
  const token = 'Exhibit',
    title = 'Process Engineer ' + token
  await page.goto('/')
  await page.getByLabel('Location', { exact: true }).fill('Switzerland')
  await button(page, 'Exact keywords').click()
  await button(page, 'Data analysis').click()
  const query = page.getByLabel('Keyword expression')
  await expect(query).toHaveValue(/analyst/)
  await query.fill('title:"process engineer" AND ' + token + ' -senior')
  await button(page, 'Apply keywords').click()
  await button(page, 'Search').click()
  await expect(page.getByRole('heading', { name: 'Search results' })).toBeVisible()
  await expect(button(page, 'Refresh')).toBeVisible()
  const row = page.getByRole('region', { name: 'Jobs' }).getByText(title, { exact: true })
  await expect(row).toBeVisible()
  await expect(page.getByRole('region', { name: 'Jobs' }).getByText('Prague, CZ')).toHaveCount(0)
  await expect(page.getByRole('region', { name: 'Jobs' }).getByText(/96,846–121,058 CHF/)).toBeVisible()
  const share = page.url()
  expect(new URL(share).hash).toMatch(/^#search=[0-9a-f-]{36}$/)
  await page.goto('/#')
  await expect(page.getByRole('heading', { name: 'All jobs' })).toBeVisible()
  await page.goto(share)
  await expect(page.getByRole('heading', { name: 'Search results' })).toBeVisible()
  await expect(page.getByLabel('Role or keywords', { exact: true })).toHaveValue(
    'title:"process engineer" AND ' + token + ' -senior',
  )
  await expect(row).toBeVisible()
  await button(page, 'Flagged').click()
  await expect(page.getByText('No matching jobs')).toBeVisible()
  await button(page, 'Matches').click()
  await expect(row).toBeVisible()
  await expect(button(page, 'Exact keywords')).toBeVisible()
  const filter = page.getByLabel('Filter results')
  await filter.fill('=engineering')
  await expect(page.getByText('No matching jobs')).toBeVisible()
  await filter.fill('title:(engineer* OR process) company:"Example Arts"')
  await expect(row).toBeVisible()
  await filter.fill('"unfinished')
  await expect(page.getByText(/Close the double quote/)).toBeVisible()
  await filter.fill('')
  await expect(row).toBeVisible()
  await page.getByLabel('Role or keywords').fill('(engineer OR')
  await button(page, 'Search').click()
  await expect(page.getByText(/Expected a keyword/)).toBeVisible()
})
test('a standard engineering search uses the shared catalog across employers', async ({ page }) => {
  await page.goto('/')
  await page.getByLabel('Role or keywords').fill('title:"process engineer exhibit"')
  const outgoing = page.waitForRequest((r) => r.url().endsWith('/api/v1/search'))
  await button(page, 'Search').click()
  const payload: unknown = JSON.parse((await outgoing).postData() ?? 'null')
  if (
    !payload ||
    typeof payload !== 'object' ||
    !('criteria' in payload) ||
    !conforms('Filter', payload.criteria)
  )
    throw Error('Search payload')
  expect(payload.criteria.boards).toEqual([])
  expect(payload.criteria.onlyBoards).toBeFalsy()
  expect(payload.criteria.portfolio).toBeFalsy()
  const jobs = page.getByRole('region', { name: 'Jobs' })
  await expect(jobs.getByText('Process Engineer Exhibit', { exact: true })).toHaveCount(2)
  await expect(jobs.getByText('Visp, CH', { exact: false })).toBeVisible()
  await expect(jobs.getByText('Prague, CZ')).toBeVisible()
  await expect(page.getByText('Company boards')).toHaveCount(0)
  await jobs.getByText('Visp, CH', { exact: false }).first().click()
  await expect(page.getByRole('heading', { name: 'Salary from the description' })).toBeVisible()
  await expect(page.getByText(/did not specify a pay period/)).toBeVisible()
  await expect(page.getByText(/excerpts are excluded/)).toHaveCount(0)
})

test('on-target earnings stay separate from base pay', async ({ page }) => {
  await page.goto('/')
  await page.getByLabel('Filter results').fill('title:"process engineer exhibit" company:"Other Arts"')
  const jobs = page.getByRole('region', { name: 'Jobs' })
  const card = jobs.getByRole('button', { name: /Prague, CZ/ })
  await expect(card).toBeVisible()
  await expect(card).not.toContainText('2,180,000')
  await card.click()
  await expect(page.getByRole('heading', { name: 'Compensation from the description' })).toBeVisible()
  const disclosure = page.locator('.salaryQuote')
  await expect(disclosure.getByText('On-target earnings')).toBeVisible()
  await expect(disclosure.locator('strong')).toHaveText('2,050,000–2,180,000 CZK')
  await expect(disclosure.locator('small')).toHaveText('Pay period unspecified.')
  await expect(page.getByText(/stay out of salary comparisons/)).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Salary from the description' })).toHaveCount(0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy()
})

test('an annual amount with a dollar sign needs a currency check', async ({ page }) => {
  await page.goto('/')
  await page.getByLabel('Filter results').fill('title:"downstream frontline engineer"')
  const jobs = page.getByRole('region', { name: 'Jobs' })
  const card = jobs.getByRole('button', { name: /Downstream Frontline Engineer II/ })
  await expect(card).toContainText('$93,000–$155,000 / year · Currency unconfirmed')
  await card.click()
  const quote = page.locator('.salaryQuote')
  await expect(quote.locator('strong')).toHaveText('$93,000–$155,000 / year')
  await expect(quote.locator('small')).toContainText('excluded from salary comparisons')
  await expect(quote.locator('p')).toHaveText(
    'The full-time base annual salary for this position is expected to range between $93,000 to $155,000',
  )
  await expect(quote).not.toContainText('USD')
  await expect(page.getByRole('heading', { name: 'Pay in the description' })).toHaveCount(0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy()
})

test('EURES filters cached offers and keeps searches in Jobs', async ({ page }) => {
  const external: string[] = []
  await page.route('https://**', async (route) => {
    external.push(route.request().url())
    await route.abort()
  })
  await page.goto('/')
  const eures = button(page, 'EURES')
  const jobs = page.getByRole('region', { name: 'Jobs' })
  const result = jobs.getByText('Quotation Engineer Torino', { exact: true })
  const words = page.getByLabel('Role or keywords', { exact: true })
  await words.fill('“quotation engineer”')
  await page.getByLabel('Location', { exact: true }).fill('Italy')
  await eures.click()
  await expect(eures).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByRole('heading', { name: 'Board jobs' })).toBeVisible()
  await expect(result).toBeVisible()
  await expect(jobs.getByText(/Closes 31 Dec 2099/)).toBeVisible()
  await expect(jobs.getByText('C++ Software Engineer Aalborg')).toBeVisible()
  await expect(jobs.getByText(/EURES · Slovakia.*Closes 30 Dec 2099/)).toBeVisible()
  await expect(jobs.getByText(/Process Engineer Exhibit/)).toHaveCount(0)
  const coverage = button(page, 'EURES coverage')
  await coverage.click()
  const modal = page.getByRole('dialog', { name: 'EURES coverage' })
  await expect(modal.getByText('1 in catalog')).toHaveCount(2)
  await expect(modal.getByText('2 in catalog')).toBeVisible()
  await expect(modal.getByText('Tracking', { exact: true })).toBeVisible()
  await button(page, 'Browse EURES · Central portal').click()
  const central = jobs.getByText('Proposal Engineer Gent', { exact: true })
  await expect(central).toBeVisible()
  await expect(result).toHaveCount(0)
  expect(new URLSearchParams(new URL(page.url()).hash.slice(1)).get('source')).toBe('eures:portal')
  await coverage.click()
  await button(page, 'Browse EURES · Slovakia').click()
  await expect(jobs.getByText('C++ Software Engineer Aalborg')).toBeVisible()
  await expect(result).toHaveCount(0)
  await coverage.click()
  await button(page, 'All EURES boards').click()
  await expect(result).toBeVisible()
  await expect(words).toHaveValue('“quotation engineer”')
  await button(page, 'Search').click()
  await expect(page.getByRole('heading', { name: 'Search results' })).toBeVisible()
  await expect(result).toBeVisible()
  const url = new URL(page.url())
  expect(new URLSearchParams(url.hash.slice(1)).get('source')).toBe('eures')
  expect(url.hash).not.toContain('quotation')
  await page.reload()
  await expect(result).toBeVisible()
  await expect(eures).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  const filter = page.getByLabel('Filter results')
  await filter.fill('title:=quotations')
  await expect(page.getByText('No matching jobs')).toBeVisible()
  await filter.fill('title:"quotation engineer" location:Italy')
  await expect(result).toBeVisible()
  await button(page, 'All boards').click()
  await expect(eures).toHaveAttribute('aria-pressed', 'false')
  await page.goto('/#source=eures%3Aslovakia')
  await page.reload()
  await expect(jobs.getByText('C++ Software Engineer Aalborg')).toBeVisible()
  await expect(result).toHaveCount(0)
  await page.goto('/#source=eures%3Ajob-days')
  await page.reload()
  await expect(result).toBeVisible()
  await expect(jobs.getByText('C++ Software Engineer Aalborg')).toHaveCount(0)
  expect(page.context().pages()).toHaveLength(1)
  expect(external).toEqual([])
})

test('compare EURES listings without losing the source or opening a new tab', async ({ page, isMobile }) => {
  await page.goto('/#source=eures%3Aportal')
  const jobs = page.getByRole('region', { name: 'Jobs' })
  const selected = (title: string) => page.getByRole('heading', { name: title, exact: true })
  const related = page.getByRole('region', { name: 'Similar EURES listings' })
  const first = 'Proposal Engineer Gent'
  const second = 'Junior Proposal Engineer Gent'
  await jobs.getByText(first, { exact: true }).click()
  await expect(selected(first)).toBeVisible()
  await expect(page).toHaveURL(/#source=eures%3Aportal&opening=[a-f0-9]{64}$/)
  const original = page.url()
  await expect(related.getByText('Same description and location')).toBeVisible()
  await related.getByRole('button', { name: second + ' · Sample Instruments' }).click()
  await expect(selected(second)).toBeVisible()
  await expect(page).not.toHaveURL(original)
  await page.reload()
  await expect(selected(second)).toBeVisible()
  await page.goto(original)
  await expect(selected(first)).toBeVisible()
  if (isMobile) await button(page, 'Close listing').click()
  else await page.keyboard.press('Escape')
  await expect(page).toHaveURL(/#source=eures%3Aportal$/)
  expect(page.context().pages()).toHaveLength(1)
})

test('track a shared central EURES topic without changing a saved search', async ({ page }) => {
  const external: string[] = []
  await page.route('https://**', async (route) => {
    external.push(route.request().url())
    await route.abort()
  })
  await page.goto('/#source=eures%3Aportal')
  await expect(
    page.getByRole('region', { name: 'Jobs' }).getByText('Proposal Engineer Gent', { exact: true }),
  ).toBeVisible()
  await button(page, 'EURES coverage').click()
  const dialog = page.getByRole('dialog', { name: 'EURES coverage' })
  const edit = async () => dialog.getByText(/Tracked on the central portal/).click()
  await edit()
  const title = 'Water Analyst ' + short()
  await dialog.getByLabel('Job title', { exact: true }).fill(title)
  await button(page, 'Track').click()
  const stop = button(page, 'Stop tracking ' + title)
  await expect(stop).toBeAttached()
  await page.reload()
  await button(page, 'EURES coverage').click()
  await edit()
  await expect(stop).toBeVisible()
  await stop.click()
  await expect(stop).toHaveCount(0)
  await button(page, 'Done').click()
  expect(page.context().pages()).toHaveLength(1)
  expect(external).toEqual([])
})

test('browse a verified board found by discovery', async ({ page }) => {
  await page.goto('/')
  await button(page, 'Board catalog').click()
  const dialog = page.getByRole('dialog', { name: 'Board catalog' })
  await expect(dialog.getByText('Verified boards')).toBeVisible()
  const provider = dialog.getByRole('combobox', { name: 'Provider' })
  await expect(provider.getByRole('option', { name: /Greenhouse/ })).toHaveCount(1)
  await provider.selectOption('greenhouse')
  await dialog.getByLabel('Coverage').selectOption('platsbanken')
  await expect(dialog.getByRole('link', { name: 'Platsbanken open data' })).toHaveAttribute(
    'href',
    'https://data.arbetsformedlingen.se/dataset/job-ads/',
  )
  await expect(
    dialog.getByRole('listitem').filter({ hasText: 'Example Arts' }).getByText('Greenhouse · Platsbanken'),
  ).toBeVisible()
  await dialog.getByRole('button', { name: /Discovered/ }).click()
  await expect(dialog.getByRole('combobox', { name: 'Coverage', exact: true })).toHaveValue('discovered')
  await dialog.getByLabel('Find a board').fill('example-arts')
  await expect(dialog.getByText('3 in catalog')).toBeVisible()
  await expect(dialog.getByRole('listitem').getByText('Verified', { exact: true })).toBeVisible()
  expect(await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBeTruthy()
  await button(page, 'Browse Example Arts').click()
  await expect(page.getByRole('heading', { name: 'Board jobs' })).toBeVisible()
  const results = page.getByRole('region', { name: 'Jobs' })
  await expect(results.getByText('Process Engineer Exhibit', { exact: true })).toHaveCount(2)
  await expect(results.getByText(/Web lead|Inferred title/)).toHaveCount(0)
  await expect(results.getByText('Greenhouse · Posted 12 Nov 2025', { exact: true })).toHaveCount(1)
  await expect(results.getByText(/Greenhouse · Last seen/)).toHaveCount(2)
  await expect(results.getByText('Posted 180+ days ago')).toHaveCount(1)
  await expect(results.getByText('Check availability')).toHaveCount(1)
  await expect(results.getByRole('button', { name: /Prague, CZ/ })).toContainText('Check availability')
  if ((page.viewportSize()?.width ?? 0) <= 390) {
    await page.setViewportSize({ width: 320, height: 680 })
    const filter = page.getByLabel('Filter results')
    await filter.focus()
    const heading = await page.getByRole('heading', { name: 'Board jobs' }).boundingBox()
    const field = await filter.boundingBox()
    if (!heading || !field) throw Error('Board heading or filter is missing')
    expect(field.y).toBeGreaterThanOrEqual(heading.y + heading.height)
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320)
  }
  await button(page, 'All boards').click()
  await expect(page.getByRole('heading', { name: 'All jobs' })).toBeVisible()
})

test('Swiss tech can show local roles or the whole employer portfolio', async ({ page, isMobile }) => {
  await page.goto('/')
  if (isMobile) await page.setViewportSize({ width: 320, height: 680 })
  await button(page, 'Portfolios').click()
  const dialog = page.getByRole('dialog', { name: 'Portfolios' })
  await button(page, 'Swiss tech').click()
  await expect(dialog.getByRole('combobox', { name: 'Portfolio', exact: true })).toHaveValue('swiss')
  await expect(dialog.getByRole('link', { name: 'company directory' })).toHaveCount(0)
  await expect(dialog.getByText(/Totals include all locations/)).toBeVisible()
  expect(await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBeTruthy()
  await button(page, 'Browse Swiss jobs').click()
  await expect(page.getByLabel('Filter results')).toHaveValue('place:Switzerland')
  const jobs = page.getByRole('region', { name: 'Jobs' })
  await expect(jobs.getByText('Process Engineer Exhibit', { exact: true })).toHaveCount(1)
  await expect(jobs.getByText('Process Engineering Exhibit', { exact: true })).toHaveCount(1)
  await expect(jobs.getByText('Other Arts', { exact: true })).toHaveCount(0)
  await page.getByLabel('Filter results').fill('place:Switzerland title:"Process Engineer"')
  await expect(jobs.getByText('Process Engineering Exhibit', { exact: true })).toHaveCount(0)
  await expect(jobs.getByText('Process Engineer Exhibit', { exact: true })).toHaveCount(1)
  await button(page, 'Portfolios').click()
  await button(page, 'All locations').click()
  await expect(page).toHaveURL(/#source=portfolio%3Aswiss$/)
  await expect(page.getByLabel('Filter results')).toHaveValue('')
  await expect(jobs.getByText('Process Engineer Exhibit', { exact: true })).toHaveCount(2)
})

test('portfolio memberships only filter jobs from verified boards', async ({ page, isMobile }) => {
  const external: string[] = []
  await page.goto('/')
  const origin = new URL(page.url()).origin
  page.on('request', (r) => {
    if (new URL(r.url()).origin !== origin) external.push(r.url())
  })
  await button(page, 'Portfolios').click()
  const dialog = page.getByRole('dialog', { name: 'Portfolios' })
  const portfolios = dialog.getByRole('combobox', { name: 'Portfolio', exact: true })
  await expect(portfolios).toHaveValue('all')
  await portfolios.selectOption('tech')
  await expect(portfolios).toHaveValue('tech')
  await expect(button(page, 'Browse Example Arts on Greenhouse')).toContainText('3 jobs')
  await button(page, 'Frontier AI labs').click()
  await expect(portfolios).toHaveValue('frontier')
  await expect(dialog.getByText(/Model research labs in this catalog/)).toBeVisible()
  await expect(dialog.getByRole('link', { name: 'company directory' })).toHaveCount(0)
  await expect(dialog.getByRole('group', { name: 'Portfolio totals' }).locator('strong')).toHaveText([
    '1',
    '1',
    '3',
  ])
  await button(page, 'All portfolios').click()
  await expect(portfolios).toHaveValue('all')
  await expect(dialog.getByRole('group', { name: 'Portfolio totals' }).locator('strong')).toHaveText([
    '5',
    '4',
    '5',
  ])
  await dialog.getByLabel('Find a company').fill('example arts')
  await dialog.getByText('6 portfolios', { exact: true }).click()
  await expect(button(page, 'Show Example Arts in Frontier AI labs')).toBeVisible()
  await expect(button(page, 'Show Example Arts in Y Combinator')).toBeVisible()
  await button(page, 'Show Example Arts in Accel').click()
  await expect(portfolios).toHaveValue('accel')
  await expect(dialog.getByLabel('Find a company')).toHaveValue('example.org')
  await expect(button(page, 'Browse Example Arts on Greenhouse')).toBeEnabled()
  await button(page, 'Y Combinator').click()
  await expect(portfolios).toHaveValue('yc')
  await expect(dialog.getByText('Website check queued')).toBeVisible()
  await expect(dialog.getByRole('link', { name: 'company directory' })).toHaveAttribute(
    'href',
    'https://www.ycombinator.com/companies',
  )
  const totals = dialog.getByRole('group', { name: 'Portfolio totals' })
  await expect(totals.locator('strong')).toHaveText(['2', '1', '3'])
  await dialog.getByLabel('Company coverage').selectOption('hiring')
  await expect(button(page, 'Browse Example Arts on Greenhouse')).toContainText('3 jobs')
  await expect(dialog.getByText('Independent Studio')).toHaveCount(0)
  await dialog.getByLabel('Company coverage').selectOption('unconnected')
  await expect(dialog.getByText('Independent Studio')).toBeVisible()
  await dialog.getByText('Website check queued').click()
  const visit = dialog.getByRole('link', { name: 'Visit unlinked.example.org' })
  await expect(visit).toHaveAttribute('href', 'https://unlinked.example.org/')
  await expect(visit).toHaveAttribute('rel', 'noreferrer noopener')
  await expect(dialog.getByText(/adds supported boards automatically/)).toBeVisible()
  expect(await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBeTruthy()
  await dialog.getByText('Website check queued').click()
  await expect(visit).toHaveCount(0)
  await expect(dialog.getByText('Example Arts')).toHaveCount(0)
  await expect(totals.locator('strong')).toHaveText(['2', '1', '3'])
  await portfolios.selectOption('a16z')
  await dialog.getByLabel('Find a company').fill('Example Arts')
  await expect(button(page, 'Browse Example Arts on Greenhouse')).toBeEnabled()
  await expect(dialog.getByText('Independent Studio')).toHaveCount(0)
  if (isMobile) await page.setViewportSize({ width: 320, height: 680 })
  expect(await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBeTruthy()
  await button(page, 'Browse portfolio jobs').click()
  await expect(page.getByRole('heading', { name: 'Portfolio jobs' })).toBeVisible()
  await expect(page).toHaveURL(/#source=portfolio%3Aa16z$/)
  await expect(button(page, 'Portfolios')).toHaveAttribute('aria-pressed', 'true')
  const jobs = page.getByRole('region', { name: 'Jobs' })
  await expect(jobs.getByText('Process Engineer Exhibit', { exact: true })).toHaveCount(2)
  await expect(jobs.getByText(/Proposal Engineer Gent|Independent Studio|Web lead/)).toHaveCount(0)
  await page.getByLabel('Filter results').fill('title:"process engineer" AND location:Visp')
  await expect(jobs.getByText('Process Engineer Exhibit', { exact: true })).toHaveCount(1)
  await page.reload()
  await expect(button(page, 'Portfolios')).toHaveAttribute('aria-pressed', 'true')
  await button(page, 'Portfolios').click()
  await expect(portfolios).toHaveValue('a16z')
  await portfolios.selectOption('accel')
  await button(page, 'Browse Example Arts on Greenhouse').click()
  await expect(page).toHaveURL(/#source=greenhouse%3Aexample-arts$/)
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Board jobs' })).toBeVisible()
  await button(page, 'All boards').click()
  await expect(page.getByRole('heading', { name: 'All jobs' })).toBeVisible()
  expect(external).toEqual([])
})

test('browsing a shared board keeps the selected employer across reloads', async ({ page, isMobile }) => {
  await page.goto('/')
  if (isMobile) await page.setViewportSize({ width: 320, height: 680 })
  await button(page, 'Portfolios').click()
  const dialog = page.getByRole('dialog', { name: 'Portfolios' })
  await expect(dialog.getByText('Other Arts · shared board')).toBeVisible()
  await expect(button(page, 'Browse Other Arts on Greenhouse')).toContainText('1 job')
  await button(page, 'Browse Other Arts on Greenhouse').click()
  await expect(page).toHaveURL(/#source=division%3Aother\.example\.org$/)
  const jobs = page.getByRole('region', { name: 'Jobs' })
  for (let n = 0; n < 2; n++) {
    if (n) await page.reload()
    await expect(jobs.getByText('Prague, CZ')).toBeVisible()
    await expect(jobs.getByText(/Visp, CH|Suisse/)).toHaveCount(0)
    await expect(jobs.getByText('Process Engineer Exhibit', { exact: true })).toHaveCount(1)
  }
  await button(page, 'All boards').click()
  await expect(page.getByRole('heading', { name: 'All jobs' })).toBeVisible()
  // Other test runs can have put newer postings on the first page.
  await page.getByLabel('Filter results').fill('title:"Process Engineer Exhibit"')
  await expect(jobs.getByText('Visp, CH', { exact: false })).toBeVisible()
  await expect(jobs.getByText('Prague, CZ')).toBeVisible()
  await expect(jobs.getByText('Process Engineer Exhibit', { exact: true })).toHaveCount(2)
})

test('a shared research team keeps its scope in a copied link', async ({ page, isMobile }) => {
  await page.goto('/')
  if (isMobile) await page.setViewportSize({ width: 320, height: 680 })
  await button(page, 'Portfolios').click()
  const dialog = page.getByRole('dialog', { name: 'Portfolios' })
  await dialog.getByRole('combobox', { name: 'Portfolio', exact: true }).selectOption('index')
  await expect(dialog.getByText('Only jobs that name this team')).toBeVisible()
  await button(page, 'Browse Other Arts Research on Greenhouse').click()
  const jobs = page.getByRole('region', { name: 'Jobs' })
  await expect(jobs.getByText('Prague, CZ')).toBeVisible()
  const shared = page.url()
  expect(new URL(shared).hash).toBe('#source=division%3A%40team%3Aother-arts')
  await page.goto('about:blank')
  await page.goto(shared)
  await expect(jobs.getByText('Prague, CZ')).toBeVisible()
  await expect(jobs.getByText(/Visp, CH|Suisse/)).toHaveCount(0)
  await expect(jobs.getByText('Process Engineer Exhibit', { exact: true })).toHaveCount(1)
  await button(page, 'All boards').click()
  await expect(page.getByRole('heading', { name: 'All jobs' })).toBeVisible()
  expect(new URL(page.url()).hash).toBe('')
})

test('portfolio memberships can be saved as a dynamic search', async ({ page }) => {
  await page.goto('/')
  await button(page, 'Portfolios').click()
  const dialog = page.getByRole('dialog', { name: 'Portfolios' })
  await dialog.getByRole('combobox', { name: 'Portfolio', exact: true }).selectOption('accel')
  await button(page, 'Use in search').click()
  await expect(button(page, 'Accel')).toBeVisible()
  await page.getByLabel('Role or keywords').fill('title:"process engineer"')
  await button(page, 'Search').click()
  await expect(page.getByRole('heading', { name: 'Search results' })).toBeVisible()
  const jobs = page.getByRole('region', { name: 'Jobs' })
  await expect(jobs.getByText('Process Engineer Exhibit', { exact: true })).toHaveCount(2)
  await page.reload()
  await button(page, 'Accel').click()
  await expect(page.getByLabel('Portfolio for this search')).toHaveValue('accel')
  await button(page, 'Reset sources').click()
  await expect(page.getByLabel('Portfolio for this search')).toHaveValue('')
})

test('compare a YC role with a company posting and retain the board filter', async ({ page, isMobile }) => {
  await page.goto('/#source=yc%3Acrosslisted-tools')
  if (isMobile) await page.setViewportSize({ width: 320, height: 680 })
  const jobs = page.getByRole('region', { name: 'Jobs' })
  await jobs.getByText('Purchasing Specialist', { exact: true }).click()
  const related = page.getByRole('region', { name: 'Other job boards' })
  await expect(related.getByText('Same title and location on another board')).toBeVisible()
  await expect(page.getByText('Original posting from yc for a purchasing team.')).toBeVisible()
  const original = page.url()
  await related.getByRole('button', { name: 'Ashby · Crosslisted Tools' }).click()
  await expect(page.getByText('Original posting from ashby for a purchasing team.')).toBeVisible()
  await expect(page).not.toHaveURL(original)
  await expect(page).toHaveURL(/#source=yc%3Acrosslisted-tools&opening=[a-f0-9]{64}$/)
  await page.reload()
  await related.getByRole('button', { name: 'Y Combinator · Crosslisted Tools' }).click()
  await expect(page).toHaveURL(original)
  expect(page.context().pages()).toHaveLength(1)
})

test('live progress uses worker counts and terminal messages lead to search controls', async ({
  page,
}, info) => {
  const id = randomUUID()
  const initial = await page.request.post('/api/v1/workspace', {
    headers: { Origin: 'http://127.0.0.1:' + (process.env['JOBS_TEST_PORT'] ?? '8773') },
    data: { profile: '', view: 'discover', search: '', term: '', offset: 0 },
  })
  const base: unknown = await initial.json()
  if (!conforms('Workspace', base)) throw Error('Workspace fixture')
  const board: Schema['Board'] = { provider: 'ashby', slug: 'example', name: 'Example' }
  const criteria: Schema['Filter'] = {
    role: 'Research engineer',
    location: '',
    work: 'any',
    contract: 'any',
    prefer: '',
    require: '',
    exclude: '',
    salary: 0,
    currency: 'EUR',
    assist: true,
    cadence: 'manual',
    boards: [board],
  }
  const search: Schema['SearchSummary'] = {
    id,
    rev: 1,
    criteria,
    pinned: true,
    started: new Date().toISOString(),
    status: 'queued',
    found: 0,
    report: '',
  }
  const receipt: Schema['BoardReport'] = {
    board,
    name: 'Example',
    url: 'https://jobs.ashbyhq.com/example',
    checked: '',
    current: false,
    complete: false,
    observed: 0,
    added: 0,
    report: '',
  }
  const progress: Schema['SearchProgress'] = {
    run: randomUUID(),
    stage: 'queued',
    elapsed: 0,
    scanned: 0,
    candidates: 0,
    evaluated: 0,
    matched: 0,
    comparing: 0,
  }
  const response: Schema['Workspace'] = {
    ...base,
    searches: [search],
    boards: [receipt],
    jobs: [],
    total: 0,
    progress,
  }
  let pages = 0
  let polls = 0
  await page.route('**/api/v1/workspace', (route) => {
    pages++
    return route.fulfill({ json: response })
  })
  await page.route('**/api/v1/search-progress', (route) => {
    expect(route.request().postDataJSON()).toEqual({ run: progress.run })
    polls++
    const update: Schema['SearchUpdate'] = { boards: response.boards }
    if (response.progress) update.progress = response.progress
    return route.fulfill({ json: update })
  })
  await page.goto('/#search=' + id)
  const panel = page.getByRole('region', { name: 'Search progress' })
  const phase = panel.locator('[aria-current="step"]')
  await expect(phase).toContainText('Start')
  await expect(panel.getByRole('progressbar')).toHaveCount(0)
  await expect(page.locator('.resultBar b')).toHaveCount(0)
  await expect(page.getByText('No results this time')).toHaveCount(0)
  search.status = 'running'
  progress.stage = 'boards'
  await expect(phase).toContainText('Boards')
  await expect(panel.getByRole('progressbar')).toHaveAttribute('max', '1')
  receipt.current = receipt.complete = true
  receipt.observed = 145
  progress.stage = 'catalog'
  progress.elapsed = 15
  progress.scanned = 700
  progress.candidates = 400
  await expect(panel.getByText(/700 postings checked/)).toBeVisible()
  await expect(panel.getByRole('progressbar')).toHaveCount(0)
  progress.stage = 'ranking'
  progress.elapsed = 32
  progress.evaluated = 256
  progress.matched = 78
  await expect(phase).toContainText('Rank')
  const meter = panel.getByRole('progressbar', { name: 'Postings reviewed' })
  await expect(meter).toHaveAttribute('max', '400')
  await expect(meter).toHaveAttribute('value', '256')
  await expect(panel.getByText(/78 results so far/)).toBeVisible()
  await expect(panel.getByText('32s')).toBeVisible()
  expect(await panel.evaluate((n) => n.scrollWidth <= n.clientWidth)).toBe(true)
  await panel.screenshot({ path: info.outputPath('progress.png'), animations: 'disabled' })
  progress.evaluated = 400
  progress.matched = 96
  progress.comparing = 5
  progress.stage = 'comparing'
  await expect(panel.getByText('Reviewing 5 titles through Bifrost.')).toBeVisible()
  progress.stage = 'publishing'
  response.jobs = base.jobs.slice(0, 1)
  response.total = response.jobs.length
  await expect(phase).toContainText('Results')
  await expect(panel.getByText(/Preparing 96 results/)).toBeVisible()
  expect(pages).toBe(1)
  expect(polls).toBeGreaterThanOrEqual(5)
  await expect(panel.getByText(/Showing the previous results/)).toHaveCount(0)
  // Reopening a search loads the previous results once even when a run is active.
  await button(page, 'Reload results').click()
  await expect(panel.getByText(/Showing the previous results/)).toBeVisible()
  search.status = 'failed'
  search.report = 'Search interrupted. Refresh to try again.'
  delete response.progress
  await expect(panel).toHaveCount(0)
  expect(pages).toBe(3)
  await page.getByRole('button', { name: /Search interrupted/ }).click()
  await expect(page.getByRole('dialog', { name: 'Search details' })).toBeVisible()
  await expect(button(page, 'Retry search')).toBeEnabled()
  await button(page, 'Edit filters').click()
  await expect(page.getByRole('dialog', { name: 'Search options' })).toBeVisible()
})

test('filter source warnings and retry only a failed check', async ({ page }, info) => {
  const checked = '2026-03-01T10:01:02.321456Z'
  const note = 'Provider rejected the request method (HTTP 405). Previous listings kept.'
  const target: Schema['BoardRetry'] = { source: 'feishu:minimax', checked }
  const board: Schema['CatalogBoard'] = {
    board: { provider: 'feishu', slug: 'minimax', name: 'MiniMax' },
    name: 'MiniMax',
    url: 'https://vrfi1sk8a0.jobs.feishu.cn/index/position',
    origin: 'directory',
    checked,
    report: note,
    due: '2026-03-02T10:01:02Z',
    observed: 0,
    verified: '',
    complete: false,
    continuing: false,
    cached: 0,
    added: 0,
    platsbanken: '',
    discovered: '',
    retry: target,
  }
  const fixture: Schema['Catalog'] = {
    boards: [
      board,
      {
        ...board,
        board: { ...board.board, slug: 'minimax-campus' },
        url: 'https://vrfi1sk8a0.jobs.feishu.cn/379481/position',
        retry: { ...target, source: 'feishu:minimax-campus' },
        report: 'Campus check failed.',
      },
    ],
    total: 2,
    enabled: true,
    discoveryEnabled: false,
    platsbankenEnabled: false,
    providers: [{ provider: 'feishu', failing: 2, pending: 0, total: 2, discovered: 0, verified: 0 }],
    lastDiscovery: checked,
    lastAdded: 0,
    lastHits: 0,
    lastReport: '',
    platsbankenChecked: '',
    platsbankenFailed: false,
  }
  let calls = 0
  await page.route('**/api/v1/catalog', async (route) => {
    await route.fulfill({ json: fixture })
  })
  await page.route('**/api/v1/retry-board', async (route) => {
    calls++
    const body: unknown = JSON.parse(route.request().postData() ?? 'null')
    if (!conforms('BoardRetry', body)) throw Error('Missing retry version')
    expect(body).toEqual(target)
    if (calls === 1)
      await route.fulfill({ status: 409, json: { detail: 'Reload status to see its next check.' } })
    else await route.fulfill({ json: { due: new Date(Date.now() + 3600000).toISOString() } })
  })
  await page.goto('/')
  const dialog = page.getByRole('dialog', { name: 'Board catalog' })
  await button(page, 'Board catalog').click()
  const failed = dialog.getByRole('button', { name: /2 Last check failed/ })
  await failed.click()
  await expect(failed).toHaveAttribute('aria-pressed', 'true')
  await expect(dialog.getByRole('combobox', { name: 'Coverage', exact: true })).toHaveValue('failing')
  await dialog.getByText(note, { exact: true }).click()
  await expect(dialog.getByRole('link', { name: 'MiniMax · Campus' })).toHaveAttribute(
    'href',
    'https://vrfi1sk8a0.jobs.feishu.cn/379481/position',
  )
  await expect(button(page, 'Browse MiniMax · Campus')).toBeDisabled()
  await dialog.getByText('Campus check failed.', { exact: true }).click()
  await expect(button(page, 'Retry MiniMax · Campus')).toBeVisible()
  const retry = button(page, 'Retry MiniMax')
  await expect(retry).toBeVisible()
  expect(await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBeTruthy()
  await retry.click()
  await expect(dialog.getByRole('alert')).toHaveText('Reload status to see its next check.')
  await dialog.getByRole('button', { name: 'Refresh', exact: true }).click()
  await expect(dialog.getByRole('alert')).toHaveCount(0)
  await dialog.getByText(note, { exact: true }).click()
  await retry.click()
  await expect(dialog.getByText(/Retry queued for/)).toBeVisible()
  await expect(retry).toHaveCount(0)
  expect(calls).toBe(2)
  await page.screenshot({ path: info.outputPath('board-retry.png') })
  await failed.click()
  await expect(dialog.getByRole('combobox', { name: 'Coverage', exact: true })).toHaveValue('all')
})

test('prioritize a summary without overriding a pause and read the completed description', async ({
  page,
  isMobile,
}, info) => {
  if (isMobile) await page.setViewportSize({ width: 320, height: 680 })
  const id = 'a'.repeat(64)
  const target: Schema['DescriptionRequest'] = { id, rev: 4 }
  const job: Schema['Listing'] = {
    title: 'Process Engineer',
    company: 'Planta',
    location: 'Parets del Vallès, ES',
    work: 'unknown',
    contract: 'unknown',
    description: '',
    published: '2026-12-10',
    pay: { low: 0, high: 0, currency: '', period: 'unknown' },
    url: 'https://careers.example.org/job/Parets-Process-Engineer/456/',
  }
  const fixture: Schema['Details'] = {
    job,
    closed: false,
    unlisted: false,
    rev: target.rev,
    history: [],
    source: 'successfactors:careers.example.org',
    sources: [],
    stale: false,
  }
  let requested = false,
    completed = false
  const body = 'Design and maintain the manufacturing process. GMP required.'
  await page.route('**/api/v1/details', async (route) => {
    const v: unknown = JSON.parse(route.request().postData() ?? 'null')
    expect(v).toMatchObject({ id })
    const result: Schema['Details'] = completed
      ? { ...fixture, rev: 5, job: { ...job, description: body } }
      : {
          ...fixture,
          descriptionCheck: { queued: true, requested, failed: true, earliest: '2099-01-03T11:00:00Z' },
        }
    await route.fulfill({ json: result })
  })
  await page.route('**/api/v1/request-description', async (route) => {
    const v: unknown = JSON.parse(route.request().postData() ?? 'null')
    expect(v).toEqual(target)
    expect(requested).toBe(false)
    requested = true
    await route.fulfill({ json: { ...target, run: '' } })
  })
  await page.goto('/#opening=' + id)
  const panel = page.getByRole('region', { name: 'Description status' })
  await expect(panel.getByText(/couldn’t verify the description/)).toBeVisible()
  expect(requested).toBe(false)
  await button(page, 'Prioritize description').click()
  await expect(panel.getByText(/in the priority queue/)).toBeVisible()
  await expect(button(page, 'Prioritize description')).toHaveCount(0)
  await expect(panel.getByText(/check again after.*2099/)).toBeVisible()
  expect(await panel.evaluate((el) => el.scrollWidth <= el.clientWidth + 1)).toBeTruthy()
  await panel.screenshot({ path: info.outputPath('description-queue.png'), animations: 'disabled' })
  completed = true
  await button(page, 'Reload details').click()
  await expect(panel).toHaveCount(0)
  await expect(page.getByText(body)).toBeVisible()
  await expect(page).toHaveURL(new RegExp('#opening=' + id + '$'))
  expect(page.context().pages()).toHaveLength(1)
})

test('prioritize one pending board without adding a source or bypassing a pause', async ({ page }, info) => {
  const request: Schema['FirstCheck'] = { source: 'greenhouse:research' }
  const pending: Schema['CatalogBoard'] = {
    board: { provider: 'greenhouse', slug: 'research', name: 'Research Labs' },
    name: 'Research Labs',
    url: 'https://job-boards.greenhouse.io/research',
    origin: 'directory',
    checked: '',
    verified: '',
    complete: false,
    continuing: false,
    report: '',
    due: '2026-03-02T10:01:02Z',
    observed: 0,
    cached: 0,
    added: 0,
    platsbanken: '',
    discovered: '',
  }
  let calls = 0
  const pause = new Date(Date.now() + 3600000).toISOString()
  await page.route('**/api/v1/catalog', async (route) => {
    const data: Schema['Catalog'] = {
      boards: [
        { ...pending, ...(calls ? { retryQueued: true } : { firstCheck: request }) },
        {
          ...pending,
          board: { ...pending.board, slug: 'paused', name: 'Paused Labs' },
          name: 'Paused Labs',
          url: 'https://job-boards.greenhouse.io/paused',
          report: 'Provider temporarily paused.',
          retryAfter: pause,
        },
      ],
      total: 2,
      enabled: true,
      discoveryEnabled: false,
      platsbankenEnabled: false,
      providers: [{ provider: 'greenhouse', failing: 0, pending: 2, total: 2, verified: 0, discovered: 0 }],
      lastDiscovery: '',
      lastAdded: 0,
      lastHits: 0,
      lastReport: '',
      platsbankenChecked: '',
      platsbankenFailed: false,
    }
    await route.fulfill({ json: data })
  })
  await page.route('**/api/v1/prioritize-board', async (route) => {
    calls++
    const body: unknown = JSON.parse(route.request().postData() ?? 'null')
    if (!conforms('FirstCheck', body)) throw Error('Missing first check identity')
    expect(body).toEqual(request)
    await route.fulfill({ json: { due: pending.due } })
  })
  await page.goto('/')
  const dialog = page.getByRole('dialog', { name: 'Board catalog' })
  await button(page, 'Board catalog').click()
  await dialog.getByRole('button', { name: /2 Awaiting a check/ }).click()
  await dialog.getByText('First check scheduled', { exact: true }).click()
  await dialog.getByText('Provider temporarily paused.', { exact: true }).click()
  await expect(dialog.getByText(/Provider pause until/)).toBeVisible()
  await expect(dialog.getByRole('button', { name: /Prioritize first check/ })).toHaveCount(1)
  await button(page, 'Prioritize first check for Research Labs').click()
  await expect(dialog.getByText(/First check prioritized/)).toBeVisible()
  await expect(dialog.getByRole('button', { name: /Prioritize first check/ })).toHaveCount(0)
  await dialog.getByRole('button', { name: 'Refresh', exact: true }).click()
  await dialog.getByText('First check scheduled', { exact: true }).click()
  await expect(dialog.getByText(/First check prioritized/)).toBeVisible()
  expect(await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBeTruthy()
  expect(calls).toBe(1)
  await page.screenshot({ path: info.outputPath('board-first.png') })
})
