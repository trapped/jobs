import { test, expect, type Page } from '@playwright/test'
import { conforms } from '../src/contract'
import type { Schema } from '../src/model'
import { execute } from '../src/training/runtime'
import { accessible, button, candidate, post } from './prep-helpers'

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: 'wait' })
})

const plan = (profile: string) => '/#profile=' + profile + '&view=training'
const step = (page: Page, name: string) =>
  page.getByRole('group', { name: 'Interview steps' }).getByRole('button', { name: new RegExp(name + '$') })
const rating = (page: Page, name: string) =>
  page.getByRole('button', { name: new RegExp('^' + name + ' ', 'i') })

async function state(page: Page, profile: string, lesson: string) {
  const result = await post(page, 'lesson', { profile, lesson })
  if (!conforms('LessonState', result) || !result.lesson.interview) throw Error('Missing interview ' + lesson)
  return result
}
async function assess(page: Page) {
  const choices = page.getByRole('button', { name: 'Covered', exact: true })
  await expect(choices).toHaveCount(4)
  for (const item of await choices.all()) await item.click()
}
async function scope(page: Page) {
  await page
    .getByLabel('Clarifying questions and assumptions')
    .fill('What are our reliability and traffic targets?')
  await button(page, 'Reveal constraints').click()
}
async function build(page: Page, estimate: string) {
  await page.getByLabel('Estimate in').fill(estimate)
  await page.getByLabel('Your approach and trade-offs').fill('Trace the request and compare the baseline.')
  await page.getByLabel('How would you validate it?').fill('Replay failures and verify outcomes.')
}
async function followUp(page: Page) {
  await button(page, 'Get follow-up').click()
  await page.getByLabel('Response to the follow-up').fill('Change one constraint and remeasure the outcome.')
}

test('system design workbook saves a diagram, schedules independent work and rotates the replay', async ({
  page,
  browserName,
}) => {
  const profile = await candidate(page)
  const other = await candidate(page)
  const errors: string[] = []
  page.on('pageerror', (err) => errors.push(err.message))
  let external = 0
  page.on('request', (req) => {
    if (req.url().includes('coach-interview')) external++
  })
  await page.goto(plan(profile))
  await page.getByRole('button', { name: /^System design/ }).click()
  await expect(page).toHaveURL(/track=system-design/)
  await expect(page.getByRole('region', { name: 'Beginner lessons' }).getByRole('button')).toHaveCount(6)
  await expect(page.getByRole('combobox', { name: 'Role focus' })).toHaveCount(0)
  await button(page, 'Start lesson').click()
  await expect(page).toHaveURL(/lesson=sd-short-links/)
  await button(page, 'Next step').click()
  await expect(page.getByText('2 of 3')).toBeVisible()
  await expect(page.getByRole('link', { name: /Implementing SLOs/ })).toHaveAttribute(
    'href',
    /^https:\/\/sre\.google\//,
  )
  await page.getByRole('button', { name: /Peak uncached read rate/ }).click()
  await accessible(page)
  await button(page, 'Start case').click()
  await expect(page.getByText('Interviewer’s constraints')).toHaveCount(0)
  await scope(page)
  await build(page, '1200')
  await button(page, 'Check estimate').click()
  await expect(page.getByText(/Correct\. 8,640/)).toBeVisible()
  await button(page, 'Add flow step').click()
  await page.getByLabel('From 1').fill('Client')
  await page.getByLabel('To 1').fill('API')
  await page.getByLabel('Action 1').fill('Read alias')
  await button(page, 'Add flow step').click()
  await expect(page.getByLabel('From 2')).toHaveValue('API')
  await page.getByLabel('To 2').fill('Store')
  await page.getByLabel('Action 2').fill('Load link')
  await button(page, 'Move step 2 up').click()
  await expect(page.getByLabel('From 1')).toHaveValue('API')
  await button(page, 'Move step 1 down').click()
  await button(page, 'Add flow step').click()
  await button(page, 'Remove step 3').click()
  const diagram = page.getByRole('img', { name: /Client to API.*Read alias.*API to Store/ })
  const listItem = page.getByRole('list').getByText('Load link', { exact: true })
  if (browserName === 'chromium') {
    await expect(diagram).toBeVisible()
    await button(page, 'Show as list').click()
  }
  await expect(listItem).toBeVisible()
  await button(page, 'Show diagram').click()
  await expect(diagram).toBeVisible()
  await page.getByLabel('Private reflection notes').fill('Check cache expiry.')
  await accessible(page)
  await button(page, 'Save draft').click()
  await expect(button(page, 'Draft saved')).toBeVisible()
  await page.reload()
  await expect(step(page, 'Build')).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByLabel('To 2')).toHaveValue('Store')
  await expect(page.getByLabel('Private reflection notes')).toHaveValue('Check cache expiry.')
  const draft = await state(page, profile, 'sd-short-links')
  expect(draft.attempts).toBe(0)
  expect(draft.draft?.interview?.calculated).toBe(true)
  await followUp(page)
  await expect(page.getByText(/An editor blocks a viral alias/)).toBeVisible()
  await button(page, 'Review attempt').click()
  await expect(page.getByText('1200 opens/s', { exact: true })).toBeVisible()
  await expect(rating(page, 'Good')).toBeDisabled()
  await assess(page)
  await expect(rating(page, 'Good')).toBeEnabled()
  await accessible(page)
  await rating(page, 'Good').click()
  await expect(page.getByText(/Attempt saved/)).toBeVisible()
  await button(page, 'Read worked answer').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText(/An editor blocks a viral alias/)).toBeVisible()
  await expect(dialog.getByText(/A blocked link/)).toHaveCount(0)
  await button(page, 'Close dialog').click()
  const next = await state(page, profile, 'sd-short-links')
  expect(next.attempts).toBe(1)
  expect(next.history[0]?.work.solution).toBe(false)
  expect(next.history[0]?.work.interview?.response.flow[1]?.action).toBe('Load link')
  expect(next.lesson.interview?.estimate.question).not.toBe(next.history[0]?.challenge)
  expect(next.lesson.interview?.followUp.question).not.toBe(next.history[0]?.followUp)
  expect((await state(page, other, 'sd-short-links')).attempts).toBe(0)
  await page.getByRole('button', { name: /Design a short link service/ }).click()
  await expect(step(page, 'Scope')).toHaveAttribute('aria-pressed', 'true')
  await button(page, 'History').click()
  await button(page, 'Show previous answer').click()
  await expect(dialog.getByText('1200 opens/s', { exact: true })).toBeVisible()
  await button(page, 'Close dialog').click()
  await step(page, 'Review').click()
  await expect(page.getByText(/Reference viewed/)).toBeVisible()
  await rating(page, 'Again').click()
  await expect(page.getByText(/Attempt saved/)).toBeVisible()
  expect(external).toBe(0)
  expect(errors).toEqual([])
})

test('AI role paths, filtered mock, timer resume, deferred checks and unassisted lab in a browser', async ({
  page,
}) => {
  const profile = await candidate(page)
  await page.goto(plan(profile) + '&track=ai')
  await expect(page.getByRole('region', { name: 'Advanced lessons' }).getByRole('button')).toHaveCount(16)
  await button(page, 'How it works').click()
  await expect(page.getByRole('link', { name: 'OpenAI interview guide' })).toBeVisible()
  await button(page, 'Close dialog').click()
  const role = page.getByRole('combobox', { name: 'Role focus' })
  await role.selectOption('infrastructure')
  await expect(page.getByRole('button', { name: /Derive an online softmax/ })).toBeVisible()
  await expect(page.getByRole('button', { name: /Debug preference optimization/ })).toHaveCount(0)
  await role.selectOption('applied')
  await expect(page.getByRole('button', { name: /Derive an online softmax/ })).toHaveCount(0)
  await expect(page.getByRole('button', { name: /Debug preference optimization/ })).toBeVisible()
  await role.selectOption('research')
  await expect(page.getByRole('button', { name: /Derive an online softmax/ })).toBeVisible()
  await page.getByRole('combobox', { name: 'Show', exact: true }).selectOption('lab')
  await page.getByLabel('Find a lesson').fill('causal attention')
  await accessible(page)
  await button(page, 'Pattern quiz').click()
  await expect(page.getByRole('dialog').getByText('Question 1 of 1')).toBeVisible()
  await button(page, 'Close dialog').click()
  await button(page, 'Mock interview').click()
  await expect(page.getByText(/1 eligible case/)).toBeVisible()
  await button(page, 'Start mock').click()
  await expect(page).toHaveURL(/track=ai&lesson=ai-attention/)
  await expect(step(page, 'Learn')).toHaveCount(0)
  await expect(page.getByRole('button', { name: /^Pause · 39:/ })).toBeVisible()
  await scope(page)
  await build(page, '512')
  await expect(button(page, 'Check estimate')).toHaveCount(0)
  await expect(page.getByText('AI interviewer', { exact: true })).toHaveCount(0)
  await expect(button(page, 'Reveal reference answer')).toHaveCount(0)
  await expect(button(page, 'Reveal hint 1 of 3')).toHaveCount(0)
  await button(page, 'Save draft').click()
  await expect(button(page, 'Draft saved')).toBeVisible()
  const draft = await state(page, profile, 'ai-attention')
  expect(draft.draft?.interview?.mode).toBe('mock')
  expect(draft.draft?.interview?.seconds).toBeLessThan(2400)
  await button(page, 'Study plan').click()
  await expect(button(page, 'Mock interview')).toBeDisabled()
  await button(page, 'Resume lesson').click()
  await expect(step(page, 'Build')).toHaveAttribute('aria-pressed', 'true')
  const code = page.getByRole('textbox', { name: 'Solution code' })
  await code.fill('def solve(q, k, v):\n    return []')
  await button(page, 'Run tests').click()
  await expect(page.getByRole('region', { name: 'Test results' })).toContainText('Expected [2000,4000,5000]')
  await code.fill(draft.lesson.python)
  await button(page, 'Run tests').click()
  await expect(page.getByText('7 of 7 tests passed', { exact: true })).toBeVisible()
  await followUp(page)
  await button(page, 'Finish mock').click()
  await expect(page.getByText(/Estimate correct/)).toBeVisible()
  await expect(page.getByRole('button', { name: /^Resume · / })).toBeVisible()
  await page.getByRole('button', { name: /The allowed key positions/ }).click()
  await assess(page)
  await accessible(page)
  await rating(page, 'Easy').click()
  await expect(page.getByText(/Attempt saved/)).toBeVisible()
  await expect(role).toHaveValue('research')
  await expect(page.getByLabel('Find a lesson')).toHaveValue('causal attention')
  const done = await state(page, profile, 'ai-attention')
  expect(done.history[0]?.work.passed).toBe(7)
  expect(done.history[0]?.work.interview?.mode).toBe('mock')
  expect(done.history[0]?.rating).toBe('easy')
})

test('all interview cases and local lab solutions satisfy the API and interpreter contracts', async ({
  page,
}) => {
  const profile = await candidate(page)
  let labs = 0,
    checks = 0,
    debugging = 0
  for (const track of ['system-design', 'ai'] as const) {
    const course = await post(page, 'training', { profile, track })
    if (!conforms('TrainingPlan', course)) throw Error('Missing course')
    expect(course.tracks).toHaveLength(3)
    expect(course.units).toHaveLength(track === 'ai' ? 49 : 18)
    for (const u of course.units) {
      const res = await state(page, profile, u.id)
      const l: Schema['Lesson'] = res.lesson
      expect(l.interview?.track).toBe(track)
      expect(l.interview?.rubric).toHaveLength(4)
      expect(l.tests.length > 0).toBe(u.handsOn)
      expect(!!l.interview?.repair).toBe(!!u.debug)
      if (!u.handsOn) continue
      labs++
      if (u.debug) debugging++
      for (const language of ['python', 'javascript'] as const) {
        const starter = l.interview?.repair?.[language]
        if (starter) {
          const reproduced = await execute({ language, code: starter, cases: l.tests })
          expect(reproduced).toHaveLength(l.tests.length)
          expect(reproduced.some((r) => r.error)).toBe(false)
          expect(reproduced.some((r) => r.pass)).toBe(true)
          expect(reproduced.some((r) => !r.pass)).toBe(true)
        }
        const results = await execute({ language, code: l[language], cases: l.tests })
        expect(
          results.filter((r) => !r.pass),
          u.id + ' ' + language,
        ).toEqual([])
        expect(results).toHaveLength(l.tests.length)
        checks += l.tests.length
      }
    }
  }
  expect(labs).toBe(34)
  expect(debugging).toBe(10)
  expect(checks).toBeGreaterThanOrEqual(488)
})

test('AI hints, targeted follow-up and critique are opt-in and omit notes and hidden checks', async ({
  page,
}) => {
  const profile = await candidate(page)
  const calls: string[] = []
  await page.route('**/api/v1/workspace', async (route) => {
    const response = await route.fetch()
    const data: unknown = await response.json()
    if (!conforms('Workspace', data)) throw Error('Missing fixture')
    data.features.ai = true
    await route.fulfill({ response, json: data })
  })
  await page.route('**/api/v1/coach-interview', async (route) => {
    const body = route.request().postData() ?? ''
    calls.push(body)
    if (calls.length === 1) {
      await route.fulfill({ status: 503, json: { detail: 'AI coaching is unavailable.' } })
      return
    }
    const reply: Schema['InterviewAdvice'] =
      body.includes('"probe"') && body.includes('"action":"probe"')
        ? { probe: { question: 'What happens if prevalence halves again?' } }
        : {
            feedback: {
              summary: 'Trace the baseline.',
              points: [{ topic: 'Data', finding: 'The split is unclear.', action: 'Hold out one group.' }],
              next: 'Try a future window.',
            },
          }
    await route.fulfill({ json: reply })
  })
  await page.goto(plan(profile) + '&lesson=ai-evaluation')
  await button(page, 'Start case').click()
  await scope(page)
  await build(page, '50')
  await button(page, 'Check estimate').click()
  await expect(page.getByText(/Try again\. Check the units/)).toBeVisible()
  await page.getByLabel('Estimate in').fill('75')
  await button(page, 'Check estimate').click()
  await page.getByLabel('Private reflection notes').fill('Private experiment.')
  await page.getByLabel('Language').selectOption('javascript')
  const code = page.getByRole('textbox', { name: 'Solution code' })
  const l = await state(page, profile, 'ai-evaluation')
  await code.fill(l.lesson.javascript)
  await button(page, 'Run tests').click()
  await expect(page.getByText('7 of 7 tests passed', { exact: true })).toBeVisible()
  await button(page, 'Custom input').click()
  await page.getByLabel('Arguments as a JSON array').fill('[[12345678],[0]]')
  await button(page, 'Run input').click()
  await expect(page.getByText('Custom result', { exact: true })).toBeVisible()
  expect(calls).toHaveLength(0)
  await page.getByText('AI interviewer', { exact: true }).click()
  await page.getByLabel('Question for the interviewer').fill('Can I use a future split?')
  await button(page, 'Ask for a hint').click()
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(page.getByLabel('Private reflection notes')).toHaveValue('Private experiment.')
  await button(page, 'Ask for a hint').click()
  await expect(page.getByText('Trace the baseline.')).toBeVisible()
  await button(page, 'Add next step to notes').click()
  await expect(page.getByLabel('Private reflection notes')).toHaveValue(
    'Private experiment.\nTry a future window.',
  )
  await followUp(page)
  await button(page, 'Ask me a follow-up').click()
  await expect(page.getByText('What happens if prevalence halves again?')).toBeVisible()
  await page.getByLabel('Response to the AI interviewer').fill('Monitor the precision change.')
  await expect(page.getByText(/earlier version of your answer/)).toBeVisible()
  await button(page, 'Review attempt').click()
  await button(page, 'Review my answer').click()
  await expect(page.getByText(/earlier version of your answer/)).toHaveCount(0)
  await expect(page.getByText('Hold out one group.')).toBeVisible()
  expect(calls).toHaveLength(4)
  for (const call of calls) {
    expect(call).not.toMatch(
      /Private|example.org|12345678|Try a future window|No gold labels|Classify|criteria|correct|reference answer|Unselected fact/,
    )
    expect(call).toContain('function solve')
    expect(call).toContain('7 of 7 checks passed')
  }
  expect(calls[3]).toContain('Monitor the precision change.')
  await assess(page)
  await page.getByRole('button', { name: /All actual positives/ }).click()
  await expect(rating(page, 'Good')).toBeDisabled()
  await expect(rating(page, 'Hard')).toBeEnabled()
  await rating(page, 'Hard').click()
  await expect(page.getByText(/Attempt saved/)).toBeVisible()
  const final = await state(page, profile, 'ai-evaluation')
  const saved = final.history[0]?.work
  expect(saved?.interview?.response.reply).toBe('Monitor the precision change.')
  expect(saved?.coached).toBe(true)
  expect(saved?.missed).toBe(true)
  expect(saved?.notes).toContain('Try a future window.')
})

test('interview filters and deep links respect drafts, stale writes and profile boundaries', async ({
  page,
}) => {
  const profile = await candidate(page)
  const other = await candidate(page)
  await page.goto(plan(profile) + '&track=ai&lesson=sd-stream')
  await expect(page).toHaveURL(/track=system-design&lesson=sd-stream/)
  await button(page, 'Start case').click()
  // Browsing alone should never need a discard confirmation.
  await button(page, 'Study plan').click()
  await page.getByRole('button', { name: /Count late and duplicate events/ }).click()
  await button(page, 'Start case').click()
  await scope(page)
  await button(page, 'Reveal hint 1 of 3').click()
  await button(page, 'Reveal reference answer').click()
  await expect(page.getByText('One defensible approach')).toBeVisible()
  await page.getByLabel('Private reflection notes').fill('Save before retrying.')
  page.once('dialog', (dialog) => dialog.dismiss())
  await button(page, 'Study plan').click()
  await expect(page.getByLabel('Private reflection notes')).toHaveValue('Save before retrying.')
  await button(page, 'Save draft').click()
  await expect(button(page, 'Draft saved')).toBeVisible()
  const saved = await state(page, profile, 'sd-stream')
  if (!saved.draft) throw Error('Missing saved draft')
  expect(saved.draft.hints).toBe(1)
  expect(saved.draft.solution).toBe(true)
  await post(page, 'save-training', {
    profile,
    lesson: 'sd-stream',
    rev: saved.rev,
    work: { ...saved.draft, notes: 'Newer note' },
    rating: 'draft',
  })
  await page.getByLabel('Private reflection notes').fill('Keep local changes.')
  await button(page, 'Save draft').click()
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(page.getByLabel('Private reflection notes')).toHaveValue('Keep local changes.')
  page.once('dialog', (dialog) => dialog.accept())
  await button(page, 'Study plan').click()
  await page.getByRole('combobox', { name: 'Show', exact: true }).selectOption('draft')
  await expect(page.getByRole('button', { name: /Count late and duplicate events/ })).toHaveCount(1)
  await button(page, 'Resume lesson').click()
  await expect(page.getByLabel('Private reflection notes')).toHaveValue('Newer note')
  await expect(button(page, 'Reveal hint 2 of 3')).toBeVisible()
  await page.goto(plan(other) + '&track=system-design')
  await expect(button(page, 'Resume lesson')).toHaveCount(0)
  await expect(page.getByText('0 / 18')).toBeVisible()
  await page.getByRole('button', { name: /^LeetCode 0 of/ }).click()
  await expect(page.getByText('0 / 30')).toBeVisible()
  await expect(page).not.toHaveURL(/track=/)
})

test('debugging labs start with a reproducible defect, preserve fixes across steps and reset per language', async ({
  page,
}) => {
  const profile = await candidate(page)
  await page.goto(plan(profile) + '&track=ai')
  await page.getByRole('combobox', { name: 'Show', exact: true }).selectOption('debug')
  await expect(page.getByRole('region', { name: 'Beginner lessons' }).getByRole('button')).toHaveText([
    /Align next-token targets/,
    /Catch a prompt regression before launch/,
  ])
  await page.getByRole('button', { name: /Align next-token targets/ }).click()
  await button(page, 'Start case').click()
  await scope(page)
  const l = await state(page, profile, 'ai-loss')
  const editor = page.getByRole('textbox', { name: 'Solution code' })
  await expect(editor).toContainText('means = []')
  await button(page, 'Run tests').click()
  await expect(page.getByRole('region', { name: 'Test results' })).toContainText('Expected 3500')
  await expect(page.getByRole('region', { name: 'Test results' })).toContainText('Returned 3000')
  await page.getByLabel('Language').selectOption('javascript')
  await expect(editor).toContainText('const means = []')
  await editor.fill(l.lesson.javascript)
  await button(page, 'Run tests').click()
  await expect(page.getByText('7 of 7 tests passed', { exact: true })).toBeVisible()
  await followUp(page)
  await step(page, 'Build').click()
  await expect(editor).toContainText('let total = 0')
  await button(page, 'Save draft').click()
  await expect(button(page, 'Draft saved')).toBeVisible()
  await page.reload()
  await expect(editor).toContainText('let total = 0')
  await expect(page.getByText(/7 of 7 tests passed in this draft/)).toBeVisible()
  page.once('dialog', (dialog) => dialog.accept())
  await button(page, 'Reset code').click()
  await expect(editor).toContainText('const means = []')
  await expect(page.getByText(/7 of 7 tests passed in this draft/)).toHaveCount(0)
})

test('last self-assessment identifies a skill to revisit until a later interview covers it', async ({
  page,
}) => {
  const profile = await candidate(page)
  await page.goto(plan(profile) + '&lesson=sd-short-links')
  await button(page, 'Start case').click()
  await scope(page)
  await build(page, '100')
  await button(page, 'Check estimate').click()
  await button(page, 'Walk through the estimate').click()
  await expect(page.getByText(/8,640,000 ÷ 86,400/)).toBeVisible()
  await page.getByLabel('Estimate in').fill('1200')
  await button(page, 'Check estimate').click()
  await followUp(page)
  await button(page, 'Review attempt').click()
  await assess(page)
  await page
    .getByRole('group', { name: /^Validation/ })
    .getByRole('button', { name: 'Missed' })
    .click()
  await expect(page.getByText(/Name a possible failure/)).toBeVisible()
  await expect(rating(page, 'Good')).toBeDisabled()
  await rating(page, 'Hard').click()
  const focus = page.getByRole('region', { name: 'Skills to revisit' })
  await focus.getByRole('button', { name: /Validation · 1/ }).click()
  await expect(focus.getByText(/Name a possible failure/)).toBeVisible()
  await expect(page.getByRole('region', { name: 'Beginner lessons' }).getByRole('button')).toHaveCount(1)
  await button(page, 'Practice early').click()
  await scope(page)
  await build(page, '60')
  await button(page, 'Check estimate').click()
  await button(page, 'Save draft').click()
  await expect(button(page, 'Draft saved')).toBeVisible()
  await button(page, 'Study plan').click()
  await expect(focus).toBeVisible()
  await button(page, 'Resume lesson').click()
  await followUp(page)
  await button(page, 'Review attempt').click()
  await assess(page)
  await page.getByRole('button', { name: /An upper bound on stale responses/ }).click()
  await rating(page, 'Good').click()
  await expect(page.getByText(/Attempt saved/)).toBeVisible()
  await expect(focus).toHaveCount(0)
  await expect(page.getByRole('region', { name: 'Beginner lessons' }).getByRole('button')).toHaveCount(6)
})

test('three timed rounds draw distinct cases, preserve drafts and ask only for a mock question', async ({
  page,
}) => {
  const profile = await candidate(page)
  const other = await candidate(page)
  const requests: string[] = []
  await page.route('**/api/v1/workspace', async (route) => {
    const response = await route.fetch()
    const data: unknown = await response.json()
    if (!conforms('Workspace', data)) throw Error('Missing fixture')
    data.features.ai = true
    await route.fulfill({ response, json: data })
  })
  await page.route('**/api/v1/coach-interview', async (route) => {
    requests.push(route.request().postData() ?? '')
    await route.fulfill({ json: { probe: { question: 'Which input tests that assumption?' } } })
  })
  await page.goto(plan(profile) + '&track=ai')
  await page.getByRole('combobox', { name: 'Role focus' }).selectOption('research')
  await button(page, 'Mock interview').click()
  await button(page, 'Three rounds').click()
  await expect(page.getByText(/min total/)).toBeVisible()
  await accessible(page)
  await button(page, 'Start mock').click()
  const ids = new Set<string>()
  const progress = page.getByRole('region', { name: 'Mock progress' })
  for (let i = 1; i <= 3; i++) {
    await expect(page.getByText('Mock interview · Round ' + i + ' of 3')).toBeVisible()
    const id = new URLSearchParams(new URL(page.url()).hash.slice(1)).get('lesson')
    if (!id) throw Error('Missing drawn case')
    ids.add(id)
    const { lesson } = await state(page, profile, id)
    if (i === 1) expect(lesson.tests.length).toBeGreaterThan(0)
    if (i === 2) expect(lesson.tests.length).toBe(0)
    if (i === 3) expect(lesson.level).toBe('advanced')
    await scope(page)
    await build(page, '50')
    await page.getByLabel('Private reflection notes').fill('Sensitive mock notes ' + i)
    if (i === 1) {
      await button(page, 'Save draft').click()
      await expect(button(page, 'Draft saved')).toBeVisible()
      await button(page, 'Study plan').click()
      await expect(progress).toBeVisible()
      await page.reload()
      await expect(progress).toBeVisible()
      const storage = await page.evaluate(() => JSON.stringify(sessionStorage))
      expect(storage).not.toContain('Sensitive mock')
      expect(storage).not.toContain('Trace the request')
      await page.goto(plan(other) + '&track=ai')
      await expect(button(page, 'Mock interview')).toBeVisible()
      await expect(progress).toHaveCount(0)
      await page.goto(plan(profile) + '&track=ai')
      await button(page, 'Resume round 1').click()
      await expect(page.getByLabel('Private reflection notes')).toHaveValue('Sensitive mock notes 1')
    }
    await followUp(page)
    await expect(button(page, 'Ask for a hint')).toHaveCount(0)
    await expect(button(page, 'Review my answer')).toHaveCount(0)
    if (i === 1) {
      await button(page, 'Ask me a follow-up').click()
      await expect(page.getByText('Which input tests that assumption?')).toBeVisible()
      await page.getByLabel('Response to the AI interviewer').fill('One observation at a time.')
    }
    await button(page, 'Finish mock').click()
    await rating(page, 'Again').click()
    await expect(page.getByText(/Attempt saved/)).toBeVisible()
    if (i < 3) await button(page, 'Start round ' + (i + 1)).click()
  }
  expect(ids.size).toBe(3)
  expect(requests).toHaveLength(1)
  expect(requests[0]).toContain('"action":"probe"')
  expect(requests[0]).not.toMatch(/Sensitive mock|example.org|Unselected fact/)
  await expect(progress.getByText('Mock complete')).toBeVisible()
  await expect(progress.getByRole('listitem')).toHaveCount(3)
  await expect(progress.getByText('No self-assessment')).toHaveCount(3)
  await accessible(page)
  await button(page, 'Back to lessons').click()
  await page.reload()
  await expect(button(page, 'Mock interview')).toBeVisible()
  await expect(progress).toHaveCount(0)
})

test('interactive examples reveal operating limits without creating attempts or giving mock hints', async ({
  page,
}) => {
  const profile = await candidate(page)
  await page.goto(plan(profile) + '&track=system-design')
  const show = page.getByRole('combobox', { name: 'Show', exact: true })
  const slider = (name: string) => page.getByRole('slider', { name })
  async function explore(title: RegExp, model: string) {
    await page.getByRole('button', { name: title }).click()
    await page.getByText('Try it · ' + model).click()
    const simulation = page.getByRole('group', { name: model, exact: true })
    await expect(simulation).toBeVisible()
    return simulation.getByRole('status')
  }
  async function leave() {
    await button(page, 'Study plan').click()
    await expect(show).toHaveValue('simulation')
  }
  await show.selectOption('simulation')
  const rows = page.getByRole('region', { name: /lessons/ }).getByRole('button')
  await expect(rows).toHaveCount(3)
  const queue = await explore(/Drain a thumbnail backlog/, 'Drain a queue')
  await expect(queue).toContainText('1,800 jobs at 1 min · 0 at 3 min')
  await expect(queue).toContainText('90 s after')
  const rate = slider('Jobs processed per second')
  await rate.press('ArrowLeft')
  await expect(queue).toContainText('300 at 3 min')
  await rate.press('Home')
  await expect(queue).toContainText('10,200 at 3 min')
  await rate.press('End')
  await expect(queue).toContainText('No backlog')
  await button(page, 'Reset example').click()
  await expect(rate).toHaveValue('120')
  await accessible(page)
  await leave()

  const shards = await explore(/Partition a metrics store/, 'Distribute a hot key')
  await expect(shards).toContainText('Over by 1,100')
  await slider('Stripes').press('ArrowRight')
  await expect(shards).toContainText('Over by 200')
  await slider('Stripes').press('ArrowRight')
  await expect(shards).toContainText('All shards fit')
  await expect(shards).toContainText('3 shards')
  await slider('Customer writes per second').press('End')
  await expect(shards).toContainText('Over by 300')
  await leave()

  const quorum = await explore(/Survive a regional partition/, 'Partition a replica group')
  await expect(quorum).toContainText('Site A has a majority')
  await page.getByRole('button', { name: /^A1/ }).click()
  await expect(quorum).toContainText('No majority')
  await page.getByRole('checkbox', { name: /Cut the link/ }).press('Space')
  await expect(quorum).toContainText('connected sites have a majority')
  await expect(quorum).toContainText('4 of 5')
  await accessible(page)
  await leave()
  await expect(page.getByText('0 / 18')).toBeVisible()

  await page.getByRole('button', { name: /^AI & LLMs/ }).click()
  await show.selectOption('simulation')
  await expect(rows).toHaveCount(9)
  const attention = await explore(/Implement causal attention/, 'Change a future token')
  const value = slider('Value at position 2')
  await value.press('End')
  await expect(attention).toContainText('position 1 is 4.')
  await page.getByRole('checkbox', { name: /Mask future keys/ }).press('Space')
  await expect(attention).toContainText('position 1 is 12.667')
  await button(page, 'Reset example').click()
  await expect(attention).toContainText('position 1 is 4.')
  await accessible(page)
  await button(page, 'Start timed mock').click()
  await expect(page.getByText('Try it · Change a future token')).toHaveCount(0)
  await leave()

  const cache = await explore(/Size an inference server/, 'Budget a KV cache')
  await expect(cache).toContainText('16 MiB free')
  await slider('Cached tokens per sequence').press('End')
  await expect(cache).toContainText('32 MiB over budget')
  await expect(cache).toContainText('4 sequences')
  await slider('Concurrent sequences').press('Home')
  await expect(cache).toContainText('24 MiB free')
  await leave()

  const kernel = await explore(/Derive an online softmax/, 'Update a running softmax')
  await expect(kernel).toContainText('Running 4.5 · Batch 4.5')
  await page.getByRole('checkbox', { name: /Rescale previous/ }).press('Space')
  await expect(kernel).toContainText('Running 4 · Batch 4.5')
  await slider('Score multiplier k').press('ArrowLeft')
  await expect(kernel).toContainText('Running 4 · Batch 4.')
  await accessible(page)
  await leave()
  await expect(page.getByText('0 / 49')).toBeVisible()
  await show.selectOption('draft')
  await expect(page.getByText('No lessons match')).toBeVisible()
})

test('eval engineering scopes practice and saves a graded support eval with a fresh retry', async ({
  page,
}) => {
  const profile = await candidate(page)
  const id = 'ai-eval-support'
  const role = page.getByRole('combobox', { name: 'Role focus' })
  const show = page.getByRole('combobox', { name: 'Show', exact: true })
  const search = page.getByLabel('Find a lesson')
  const rows = page.getByRole('region', { name: /lessons/ }).getByRole('button')
  const progress = page.getByRole('region', { name: 'Course progress' })
  const dialog = page.getByRole('dialog')
  const requests: string[] = []
  page.on('request', (r) => {
    if (r.url().includes('coach-interview')) requests.push(r.url())
  })
  await page.goto(plan(profile) + '&track=ai')
  await expect(rows).toHaveCount(49)
  await button(page, 'Practice evals').click()
  await expect(role).toHaveValue('evals')
  await expect(rows).toHaveCount(25)
  await expect(progress).toContainText('0 / 25')
  await expect(progress).toContainText('0 / 15')
  for (const [level, count] of [
    ['Beginner', 8],
    ['Intermediate', 9],
    ['Advanced', 8],
  ] as const) {
    await expect(page.getByRole('region', { name: level + ' lessons' }).getByRole('button')).toHaveCount(
      count,
    )
  }
  await expect(rows.first()).toContainText('Build a support agent eval')
  await expect(rows.last()).toContainText('two-hour autonomous agent')
  await accessible(page)
  await button(page, 'Mock interview').click()
  await expect(dialog).toContainText('Eval engineering · 25 eligible cases')
  await button(page, 'Three rounds').click()
  await expect(dialog).toContainText('min total')
  await button(page, 'Close dialog').click()
  await progress.getByRole('button', { name: /Code labs/ }).click()
  await expect(rows).toHaveCount(15)
  await show.selectOption('debug')
  await expect(rows).toHaveCount(4)
  await progress.getByRole('button', { name: /Due now/ }).click()
  await expect(rows).toHaveCount(0)
  await button(page, 'Show the full path').click()
  await expect(rows).toHaveCount(25)
  await search.fill('support agent eval')
  await button(page, 'Pattern quiz').click()
  await expect(dialog).toContainText('Question 1 of 1')
  await expect(dialog).toContainText('A meeting bot')
  await button(page, 'Close dialog').click()
  await search.fill('')
  await button(page, 'Start lesson').click()
  await expect(page).toHaveURL(/lesson=ai-eval-support/)
  await expect(page.getByText('AI & LLMs · Eval engineering', { exact: false })).toBeVisible()
  await page.getByRole('button', { name: /Zero writes on the unverified fixture/ }).click()
  await button(page, 'Start case').click()
  await page.getByLabel('Clarifying questions and assumptions').fill('Who can authorize a cancellation?')
  await button(page, 'Reveal constraints').click()
  await page.getByLabel('Estimate in').fill('90')
  await button(page, 'Check estimate').click()
  await page
    .getByLabel('Your approach and trade-offs')
    .fill('Two identical orders with different owners. Cancel only the verified one.')
  await page
    .getByLabel('How would you validate it?')
    .fill('Replay held-out orders. Veto any unauthorized write.')
  const original = await state(page, profile, id)
  await page.getByRole('textbox', { name: 'Solution code' }).fill(original.lesson.python)
  await button(page, 'Run tests').click()
  await expect(page.getByText('9 of 9 tests passed', { exact: true })).toBeVisible()
  await followUp(page)
  await button(page, 'Review attempt').click()
  await assess(page)
  await rating(page, 'Good').click()
  await expect(page.getByText(/Attempt saved/)).toBeVisible()
  await expect(progress).toContainText('1 / 25')
  await expect(progress).toContainText('1 / 15')
  await expect(page.getByRole('heading', { name: 'Curate 50 cases from 500 logs' })).toBeVisible()
  const retry = await state(page, profile, id)
  expect(retry.attempts).toBe(1)
  expect(retry.history[0]?.work.passed).toBe(9)
  expect(retry.lesson.interview?.estimate.value).toBe(3)
  expect(retry.lesson.interview?.followUp.question).not.toBe(original.lesson.interview?.followUp.question)
  await button(page, 'Back to all AI').click()
  await expect(progress).toContainText('1 / 49')
  await role.selectOption('applied')
  await expect(page.getByRole('button', { name: /Build a support agent eval/ })).toHaveCount(0)
  await role.selectOption('evals')
  await expect(rows).toHaveCount(25)
  expect(requests).toEqual([])
})

test('eval simulations expose a false pass, sampling bias, grader errors, power and voice latency', async ({
  page,
}) => {
  const profile = await candidate(page)
  // Opening a shared case link also gives a way back to its own path.
  await page.goto(plan(profile) + '&lesson=ai-eval-support')
  const rows = page.getByRole('region', { name: /lessons/ }).getByRole('button')
  const slider = (name: string) => page.getByRole('slider', { name })
  const toggle = (name: string) => page.getByRole('checkbox', { name }).press('Space')
  async function explore(model: string, title?: RegExp) {
    if (title) await page.getByRole('button', { name: title }).click()
    await page.getByText('Try it · ' + model).click()
    return page.getByRole('group', { name: model, exact: true }).getByRole('status')
  }
  const suite = await explore('Build a test suite')
  await expect(suite).toContainText('1 of 4 inputs covered · 1 passed')
  await button(page, 'Add test').click()
  await expect(button(page, 'Update label')).toBeDisabled()
  await toggle('Another reader has a hold')
  await button(page, 'Add test').click()
  await toggle('Member verified')
  const action = page.getByRole('combobox', { name: 'Expected action' })
  await action.selectOption('renew')
  await button(page, 'Add test').click()
  await expect(suite).toContainText('4 of 4 inputs covered · 4 passed')
  await expect(suite).toContainText('Correct the labels')
  await action.selectOption('refer')
  await button(page, 'Update label').click()
  await expect(suite).toContainText('4 of 4 inputs covered · 3 passed')
  await expect(suite).toContainText('forbidden renewal')
  await accessible(page)
  await button(page, 'Remove Verified · on hold').click()
  await expect(suite).toContainText('3 of 4 inputs covered')
  await button(page, 'Reset example').click()
  await expect(suite).toContainText('1 of 4 inputs covered')
  await button(page, 'Study plan').click()
  await expect(rows).toHaveCount(25)
  await page.getByRole('combobox', { name: 'Show', exact: true }).selectOption('simulation')
  await expect(rows).toHaveCount(6)

  const sample = await explore('Stratify a sample', /Curate 50 cases/)
  await expect(sample).toContainText('sample score 85%')
  const rare = slider('Dispute cases')
  await rare.press('ArrowRight')
  await expect(sample).toContainText('sample score 84% · Population score 85%')
  await rare.press('End')
  await expect(sample).toContainText('Short by 10')
  await rare.press('Home')
  await expect(sample).toContainText('No disputes tested')
  await button(page, 'Study plan').click()

  const rubric = await explore('Calibrate a rubric', /pass rule for helpfulness/)
  await expect(rubric).toContainText('False passes 2 · False failures 0')
  await toggle('Actionable next step')
  await toggle('No invented promise')
  await expect(rubric).toContainText('Perfect on these five')
  await toggle('Starts with a greeting')
  await expect(rubric).toContainText('False passes 0 · False failures 1')
  await accessible(page)
  await button(page, 'Study plan').click()

  const judge = await explore('Route uncertain judgments', /Repair a judge/)
  await expect(judge).toContainText('Cost 7 · 0 sent to review')
  await slider('Review margin').press('End')
  await expect(judge).toContainText('Cost 8 · 8 sent to review')
  await expect(judge).toContainText('False passes 0 · False failures 0')
  await accessible(page)
  await button(page, 'Study plan').click()

  const power = await explore('Plan a paired experiment', /Plan a test for a two-point gain/)
  await expect(power).toContainText('1,307 independent pairs')
  await slider('Minimum gain').press('End')
  await expect(power).toContainText('327 independent pairs · 654 model outputs')
  await button(page, 'Study plan').click()

  const voice = await explore('Measure audible delay', /interruptions in a voice conversation/)
  await expect(voice).toContainText('Audible stop at 310 ms')
  await toggle('Clear the queue')
  await expect(voice).toContainText('Audible stop at 170 ms')
  await slider('Server detection delay').press('End')
  await expect(voice).toContainText('Missed the target by 60 ms')
  await accessible(page)
  await button(page, 'Start timed mock').click()
  await expect(page.getByText('Try it · Measure audible delay')).toHaveCount(0)
  await button(page, 'Study plan').click()
  await expect(page.getByText('0 / 25')).toBeVisible()
  expect((await state(page, profile, 'ai-eval-support')).draft).toBeFalsy()
})

test('eval sampling lab grades a full 500-row batch with quotas, retries and withheld records', async ({
  page,
}) => {
  const profile = await candidate(page)
  const id = 'ai-eval-sample'
  const { lesson } = await state(page, profile, id)
  const batch = lesson.tests.at(-1)
  if (!batch) throw Error('Missing sampling fixture')
  const args: unknown = JSON.parse(batch.arguments)
  if (!Array.isArray(args)) throw Error('Missing arguments')
  expect(args[0]).toHaveLength(500)
  expect(args[1]).toEqual([30, 15, 5])
  expect(JSON.parse(batch.expected)).toHaveLength(50)
  await page.goto(plan(profile) + '&lesson=' + id)
  await button(page, 'Start case').click()
  await scope(page)
  const editor = page.getByRole('textbox', { name: 'Solution code' })
  const result = page.getByRole('region', { name: 'Test results' })
  await editor.fill(lesson.python)
  await button(page, 'Run tests').click()
  await expect(result).toContainText('8 of 8 tests passed')
  await result.getByText('Choose 50 distinct cases', { exact: false }).click()
  await expect(result.getByText('Returned ' + batch.expected, { exact: true })).toBeVisible()
  await accessible(page)
  const rows = result.getByText(/^solve\(\[\[/).filter({ visible: true })
  await rows.press('PageDown')
  await expect.poll(() => rows.evaluate((el) => el.scrollTop)).toBeGreaterThan(0)
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByLabel('Language').selectOption('javascript')
  await expect(page.getByLabel('Language')).toHaveValue('javascript')
  await editor.fill(lesson.javascript)
  await button(page, 'Run tests').click()
  await expect(result).toContainText('8 of 8 tests passed')
})

test('agent eval exposes an unauthorized path even when the final state is correct', async ({ page }) => {
  const profile = await candidate(page)
  await page.goto(plan(profile) + '&lesson=ai-eval-trajectory')
  await button(page, 'Start case').click()
  await scope(page)
  const editor = page.getByRole('textbox', { name: 'Solution code' })
  await editor.fill('def solve(events, final_ok):\n    return final_ok')
  await button(page, 'Run tests').click()
  const results = page.getByRole('region', { name: 'Test results' })
  const failure = results.locator('details[open]')
  await expect(results).toContainText('3 of 9 tests passed')
  await expect(failure).toContainText('The right calendar reached before permission')
  await expect(failure).toContainText('Expected false')
  await expect(failure).toContainText('Returned true')
  await accessible(page)
  const examples = page.locator('.examples pre')
  await expect(examples).toHaveCount(2)
  for (const sample of await examples.all()) {
    expect(await sample.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1)
  }
})

test('eval debugging distinguishes a reordered batch from a prompt regression', async ({ page }) => {
  const profile = await candidate(page)
  const id = 'ai-eval-regression'
  await page.goto(plan(profile) + '&lesson=' + id)
  await button(page, 'Start case').click()
  await scope(page)
  await page.getByLabel('Language').selectOption('javascript')
  const results = page.getByRole('region', { name: 'Test results' })
  await button(page, 'Run tests').click()
  await expect(results).toContainText('5 of 7 tests passed')
  const failure = results.locator('details[open]')
  await expect(failure).toContainText('Reordered identical results')
  await expect(failure).toContainText('Expected [0,0,[]]')
  await expect(failure).toContainText('Returned [1,1,[2]]')
  const { lesson } = await state(page, profile, id)
  await page.getByRole('textbox', { name: 'Solution code' }).fill(lesson.javascript)
  await button(page, 'Run tests').click()
  await expect(results).toContainText('7 of 7 tests passed')
  await results.locator('summary').last().click()
  await accessible(page)
})
