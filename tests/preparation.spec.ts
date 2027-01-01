import { test, expect } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { accessible, button, candidate, post } from './prep-helpers'
import { conforms } from '../src/contract'
import { emptyJob, type Schema } from '../src/model'
import { execute } from '../src/training/runtime'
import { containsContact, parseSource } from '../src/career/extract'
import { linkedinText, unverifiedNumbers } from '../src/career/content'

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: 'wait' })
})

// A minimal text-layer PDF, with real object offsets. Both engines test the
// bundled parser and worker without an external file, browser PDF plugin or OCR.
function samplePDF(lines: (string | [number, number, string])[]) {
  const stream =
    'BT /F1 12 Tf 40 720 Td 18 TL ' +
    lines
      .map((line) =>
        typeof line === 'string'
          ? '(' + line + ') Tj T*'
          : '1 0 0 1 ' + line[0] + ' ' + line[1] + ' Tm (' + line[2] + ') Tj',
      )
      .join(' ') +
    ' ET'
  const parts = [
    '<< /Type /Catalog /Pages 2 0 R >>',
    '<< /Type /Pages /Kids [3 0 R] /Count 1 >>',
    '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>',
    '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>',
    '<< /Length ' + stream.length + ' >>\nstream\n' + stream + '\nendstream',
  ]
  let src = '%PDF-1.4\n',
    xref = 'xref\n0 6\n0000000000 65535 f \n'
  parts.forEach((value, i) => {
    xref += String(src.length).padStart(10, '0') + ' 00000 n \n'
    src += i + 1 + ' 0 obj\n' + value + '\nendobj\n'
  })
  return Buffer.from(
    src + xref + 'trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n' + src.length + '\n%%EOF\n',
  )
}

test('build, verify, print and restore a CV and LinkedIn edition without AI', async ({
  page,
  browserName,
}) => {
  const profile = await candidate(page)
  const other = await candidate(page)
  const errors: string[] = []
  page.on('pageerror', (err) => errors.push(err.message))
  let external = 0
  page.on('request', (req) => {
    if (req.url().includes('/assist-career')) external++
  })
  const source = samplePDF([
    'Avery Wells',
    'Software engineer',
    'Summary',
    'Builds search tools for libraries.',
    'Experience',
    'Developer | Atlas',
    '2021 - Present | Rome',
    '- Improved 14 catalogs.',
    'Education',
    'Computer Science | Example University',
    '2018 - 2021',
    'Skills',
    'Go, SQL',
  ])
  await post(page, 'upload', { profile, name: 'Source.pdf', content: source.toString('base64') })
  await page.goto('/#profile=' + profile + '&view=career')
  const dialog = page.getByRole('dialog')
  await button(page, 'Import PDF or text').click()
  await dialog
    .getByLabel('Read PDF')
    .setInputFiles({ name: 'empty.pdf', mimeType: 'application/pdf', buffer: samplePDF([]) })
  await expect(dialog.getByRole('alert')).toContainText('No selectable text')
  await dialog.getByText('Choose a saved PDF').click()
  await button(page, 'Source.pdf').click()
  await expect(dialog.getByLabel('Source text')).toHaveValue(/Improved 14 catalogs/)
  await button(page, 'Extract locally').click()
  await expect(dialog.getByRole('checkbox', { name: 'Full name' })).not.toBeChecked()
  await expect(dialog.getByRole('checkbox', { name: 'Summary' })).toBeChecked()
  await dialog.getByRole('button', { name: /Apply .* changes?/ }).click()
  await expect(page.getByLabel('Professional headline')).toHaveValue('Designer')
  await expect(page.getByLabel('Job title')).toHaveValue('Developer')
  await expect(page.getByLabel('Organization')).toHaveValue('Atlas')
  await expect(page.locator('.cvPage')).toContainText('Improved 14 catalogs.')
  await page.getByText('Set a target role or rename this edition').click()
  await page.getByLabel('Target role or job description').fill('Hidden target')
  await button(page, 'LinkedIn').click()
  await button(page, 'Use CV sections').click()
  await dialog.getByRole('button', { name: /Apply .* changes?/ }).click()
  await expect(page.getByLabel('About')).toHaveValue('Builds search tools for libraries.')
  await expect(page.getByRole('textbox', { name: /Education/ })).toHaveValue(/Example University/)
  await page.getByLabel('Additional information').fill('Professional certification')
  await page.getByLabel('About').fill('My public profile')
  await button(page, 'Save edition').click()
  await expect(button(page, 'Saved · v1')).toBeVisible()
  await page.reload()
  await button(page, 'LinkedIn').click()
  await expect(page.getByLabel('About')).toHaveValue('My public profile')
  await button(page, 'CV').click()
  await button(page, 'Use LinkedIn sections').click()
  await expect(dialog.getByRole('checkbox', { name: 'Summary' })).not.toBeChecked()
  await dialog.getByRole('button', { name: /Apply .* changes?/ }).click()
  await expect(page.getByLabel('Additional information')).toHaveValue('Professional certification')
  await expect(page.getByLabel('Professional summary')).toHaveValue('Builds search tools for libraries.')
  await page.getByLabel('Professional summary').fill('Second edition')
  await button(page, 'Save edition').click()
  await expect(button(page, 'Saved · v2')).toBeVisible()
  await button(page, 'History').click()
  await dialog.getByRole('button', { name: /My CV · v1/ }).click()
  await expect(page.getByLabel('Professional summary')).toHaveValue('Builds search tools for libraries.')
  await button(page, 'Save edition').click()
  await expect(button(page, 'Saved · v3')).toBeVisible()
  await accessible(page)
  await button(page, 'Update verified profile').click()
  const confirm = button(page, 'Update profile')
  await dialog.getByRole('checkbox', { name: 'Improved 14 catalogs.' }).check({ force: true })
  await expect(confirm).toBeDisabled()
  await dialog.getByRole('checkbox', { name: /I verified/ }).check({ force: true })
  await confirm.click()
  await expect(dialog).toHaveCount(0)
  const workspace = await post(page, 'workspace', {
    profile,
    view: 'career',
    offset: 0,
    search: '',
    term: '',
  })
  if (!conforms('Workspace', workspace)) throw Error('Missing workspace')
  expect(workspace.profile?.candidate.facts).toBe(
    'Built a public archive.\nUnselected fact.\nImproved 14 catalogs.',
  )
  expect(workspace.profile?.candidate.preferences).toBe('Private wish list')
  expect(workspace.profile?.candidate.headline).toBe('Designer')
  if (browserName === 'chromium') {
    const pdf = await page.pdf({ preferCSSPageSize: true, printBackground: true })
    await button(page, 'Import PDF or text').click()
    await dialog
      .getByLabel('Read PDF')
      .setInputFiles({ name: 'Printed.pdf', mimeType: 'application/pdf', buffer: pdf })
    await expect(dialog.getByLabel('Source text')).toHaveValue(/Improved 14 catalogs/)
    const text = await dialog.getByLabel('Source text').inputValue()
    expect(text).not.toMatch(
      /Hidden target|My public profile|Save edition|Update verified profile|Private wish list|Draft/,
    )
    await button(page, 'Cancel').click()
  }
  await page.goto('/#profile=' + other + '&view=career')
  await expect(page.getByLabel('Professional summary')).toHaveValue('')
  await expect(page.locator('.cvPage')).not.toContainText('Atlas')
  expect(external).toBe(0)
  expect(errors).toEqual([])
})

test('learn, test locally, resume a draft, rate recall and revisit a guided attempt', async ({ page }) => {
  const profile = await candidate(page)
  const other = await candidate(page)
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  let coach = 0
  page.on('request', (req) => {
    if (req.url().includes('/coach')) coach++
  })
  await page.goto('/#profile=' + profile + '&view=training')
  await button(page, 'Advanced').click()
  await expect(page.getByRole('region', { name: 'Advanced lessons' }).getByRole('button')).toHaveCount(10)
  await page.getByLabel('Find a lesson').fill('trie')
  await expect(page.getByRole('button', { name: /Count search suggestions/ })).toBeVisible()
  await page.getByLabel('Find a lesson').fill('')
  await button(page, 'All').click()
  await accessible(page)
  await button(page, 'Start lesson').click()
  await expect(page.getByRole('button', { name: /^Again/i })).toBeDisabled()
  await button(page, 'Start timer').click()
  await page.getByRole('button', { name: /^Pause · 11:/ }).click()
  await button(page, 'Reset timer').click()
  await button(page, 'Next step').click()
  await expect(page.getByText('Step 2 of 4')).toBeVisible()
  const trace = page.getByRole('table', { name: 'Worked example values' })
  await expect(trace.getByRole('row')).toHaveCount(3)
  await expect(trace.getByRole('row').last().getByRole('cell')).toHaveText(['+4', '4', '0'])
  await button(page, 'Next step').click()
  await expect(trace.getByRole('row').last().getByRole('cell')).toHaveText(['−7', '−3', '−3'])
  await button(page, 'Back a step').click()
  await expect(trace.getByRole('row')).toHaveCount(3)
  await page.getByRole('button', { name: /Twice as many/ }).click()
  await expect(page.getByText(/Correct\./)).toBeVisible()
  await button(page, 'Practice this pattern').click()
  await expect(page.getByRole('link', { name: 'Practice on LeetCode' })).toHaveAttribute(
    'href',
    'https://leetcode.com/problems/find-the-highest-altitude/',
  )
  const code = page.getByRole('textbox', { name: 'Solution code' })
  await code.fill('def solve(changes):\n    return 0')
  await button(page, 'Run tests').click()
  await expect(page.getByRole('region', { name: 'Test results' })).toContainText('Expected -3')
  await expect(page.getByRole('button', { name: /^Good/i })).toBeDisabled()
  const solution =
    'def solve(changes):\n    low = total = 0\n    for x in changes:\n        total += x\n        low = min(low, total)\n    return low'
  await code.fill(solution)
  await button(page, 'Run tests').click()
  await expect(page.getByText('5 of 5 tests passed', { exact: true })).toBeVisible()
  await page.getByLabel('Reflection notes').fill('Include the starting balance.')
  await button(page, 'Save draft').click()
  await expect(button(page, 'Draft saved')).toBeVisible()
  await page.reload()
  await expect(code).toContainText('return low')
  await expect(page.getByLabel('Reflection notes')).toHaveValue('Include the starting balance.')
  await accessible(page)
  await page.getByRole('button', { name: /^Good/i }).click()
  await expect(page.getByText(/Attempt saved/)).toBeVisible()
  await page.getByRole('button', { name: /Track a running balance/ }).click()
  await expect(
    page.getByText('Starting at zero, what is the lowest balance after changes [3, -5, 1]?'),
  ).toBeVisible()
  await expect(code).toContainText('pass')
  await expect(code).not.toContainText('return low')
  await button(page, 'History').click()
  await expect(page.getByText('Include the starting balance.')).toBeVisible()
  await button(page, 'Problem').click()
  await page.getByRole('button', { name: /B.*-5$/ }).click()
  await expect(page.getByText(/Try again\./)).toBeVisible()
  await page.getByRole('button', { name: /A.*-2$/ }).click()
  await expect(page.getByText(/Checkpoint missed/)).toBeVisible()
  await expect(page.getByText('0 of 3 used')).toBeVisible()
  await button(page, 'Show first hint').click()
  await expect(page.getByText('1 of 3 used')).toBeVisible()
  await page.getByLabel('Language').selectOption('javascript')
  await code.fill('function solve() { while (true) {} }')
  await button(page, 'Run tests').click()
  await expect(page.getByRole('region', { name: 'Test results' })).toContainText('Time limit')
  await code.fill(
    'function solve(changes) { let t = 0, m = 0; for (const x of changes) m = Math.min(m, t += x); return m; }',
  )
  await button(page, 'Custom input').click()
  await page.getByLabel('Arguments as a JSON array').fill('[[-2,1,-7]]')
  await button(page, 'Run input').click()
  await expect(page.getByRole('region', { name: 'Test results' })).toContainText('Returned -8')
  await button(page, 'Use lesson tests').click()
  await button(page, 'Run tests').click()
  await expect(page.getByText('5 of 5 tests passed', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: /^Good/i })).toBeDisabled()
  await page.getByRole('button', { name: /^Hard/i }).click()
  await expect(page.getByText(/Attempt saved/)).toBeVisible()
  await expect(page.getByText(/2 attempts · 0 clean/)).toBeVisible()
  await page.getByRole('combobox', { name: 'Show', exact: true }).selectOption('weak')
  await expect(page.getByRole('region', { name: 'Beginner lessons' }).getByRole('button')).toHaveCount(1)
  await page.getByRole('combobox', { name: 'Show', exact: true }).selectOption('new')
  await button(page, 'Start lesson').click()
  await expect(page.getByLabel('Language')).toHaveValue('javascript')
  await button(page, 'Study plan').click()
  await expect(page.getByRole('combobox', { name: 'Show', exact: true })).toHaveValue('new')
  await page.goto('/#profile=' + other + '&view=training')
  await expect(page.getByText('0 / 30')).toBeVisible()
  expect(coach).toBe(0)
  expect(errors).toEqual([])
})

test('all course examples satisfy the same local tests in both interpreters', async ({ page }) => {
  const profile = await candidate(page)
  const plan = await post(page, 'training', { profile })
  if (!conforms('TrainingPlan', plan)) throw Error('Missing plan')
  for (const unit of plan.units) {
    const lesson = await post(page, 'lesson', { profile, lesson: unit.id })
    if (!conforms('LessonState', lesson)) throw Error('Missing lesson ' + unit.id)
    const cases = lesson.lesson.tests.slice()
    let rev = lesson.rev
    for (let i = 1; i <= 2; i++) {
      const request: Schema['TrainingInput'] = {
        profile,
        lesson: unit.id,
        rev,
        rating: 'again',
        work: {
          code: '',
          notes: 'Revisit with a fresh example.',
          language: 'python',
          answer: -1,
          passed: -1,
          hints: 0,
          solution: false,
          coached: false,
          missed: false,
        },
      }
      await post(page, 'save-training', request)
      const repeat = await post(page, 'lesson', { profile, lesson: unit.id })
      if (!conforms('LessonState', repeat)) throw Error('Missing repeat ' + unit.id)
      expect(repeat.attempts).toBe(i)
      expect(repeat.lesson.tests.length).toBe(lesson.lesson.tests.length)
      const variant = repeat.lesson.tests.find((test) => !cases.some((c) => c.arguments === test.arguments))
      if (!variant) throw Error('Missing new case ' + unit.id)
      cases.push(variant)
      rev = repeat.rev
    }
    for (const language of ['python', 'javascript'] as const) {
      const results = await execute({ language, code: lesson.lesson[language], cases })
      expect(
        results.filter((result) => !result.pass),
        unit.id + ' ' + language,
      ).toEqual([])
      expect(results).toHaveLength(cases.length)
    }
  }
  const cases = [{ arguments: '[]', expected: 'true', focus: 'Isolation' }]
  const [js] = await execute({
    language: 'javascript',
    cases,
    code: 'function solve(){return typeof document==="undefined" && typeof fetch==="undefined" && typeof process==="undefined";}',
  })
  expect(js?.pass).toBe(true)
  const [py] = await execute({ language: 'python', cases, code: 'import js\ndef solve():\n    return True' })
  expect(py?.error).toBeTruthy()
})

test('AI extraction, editing, document review and code coaching are explicit proposals', async ({ page }) => {
  const profile = await candidate(page)
  const feedback: Schema['Feedback'] = {
    summary: 'A useful first pass',
    points: [{ topic: 'Edge cases', finding: 'Check the first line.', action: 'Give a concrete example.' }],
    next: 'Check the dates.',
  }
  const calls: string[] = []
  await page.route('**/api/v1/workspace', async (route) => {
    const response = await route.fetch()
    const data: unknown = await response.json()
    if (!conforms('Workspace', data)) throw Error('Missing fixture')
    data.features.ai = true
    await route.fulfill({ response, json: data })
  })
  const linkedin = {
    headline: 'Museum engineer',
    about: 'I design archive tools.',
    skills: 'Archiving',
    experience: 'Designer at Studio',
    featured: 'Public archive with 200 visitors',
    education: 'Example University',
    additional: 'English',
  }
  await page.route('**/api/v1/assist-career', async (route) => {
    const body = route.request().postData() ?? ''
    calls.push(body)
    if (body.includes('review-linkedin')) await route.fulfill({ json: { review: feedback } })
    else if (body.includes('extract-cv'))
      await route.fulfill({
        json: {
          cv: {
            headline: 'Engineer',
            summary: 'Imported text',
            experience: [],
            education: [],
            projects: [],
            additional: '',
            skills: 'SQL',
          },
        },
      })
    else if (body.includes('write-cv'))
      await route.fulfill({ status: 503, json: { detail: 'Gateway unavailable' } })
    else if (body.includes('Shorten my opening'))
      await route.fulfill({ json: { linkedin: { ...linkedin, about: 'I build archives.' } } })
    else await route.fulfill({ json: { linkedin } })
  })
  await page.route('**/api/v1/coach', async (route) => {
    calls.push(route.request().postData() ?? '')
    await route.fulfill({ json: feedback })
  })
  await page.goto('/#profile=' + profile + '&view=career')
  const dialog = page.getByRole('dialog')
  await button(page, 'Import PDF or text').click()
  await dialog.getByLabel('Source text').fill('Sample CV')
  expect(calls).toHaveLength(0)
  await button(page, 'Extract with AI').click()
  await dialog.getByRole('button', { name: /Apply .* changes?/ }).click()
  await expect(page.getByLabel('Professional summary')).toHaveValue('Imported text')
  await button(page, 'Draft with AI').click()
  await button(page, 'Generate draft').click()
  await expect(dialog.getByRole('alert')).toHaveText('Gateway unavailable')
  await button(page, 'Cancel').click()
  await expect(page.getByLabel('Professional summary')).toHaveValue('Imported text')
  await button(page, 'LinkedIn').click()
  await button(page, 'Draft with AI').click()
  await dialog.getByRole('checkbox', { name: 'Use current CV sections' }).uncheck({ force: true })
  await dialog.getByRole('checkbox', { name: 'Built a public archive.' }).check({ force: true })
  await button(page, 'Generate draft').click()
  await expect(dialog.getByText('Museum engineer')).toBeVisible()
  await expect(dialog.getByRole('alert')).toContainText('200')
  await expect(dialog.getByRole('checkbox', { name: 'Featured' })).not.toBeChecked()
  await dialog.getByRole('checkbox', { name: 'Headline' }).check({ force: true })
  await dialog.getByRole('button', { name: /Apply .* changes?/ }).click()
  await expect(page.getByLabel('About')).toHaveValue(linkedin.about)
  await expect(page.getByLabel('Featured')).toHaveValue('')
  await page.getByRole('group', { name: 'Career tools' }).getByRole('button', { name: 'Review' }).click()
  await button(page, 'Review LinkedIn with AI').click()
  await expect(page.getByText(feedback.summary)).toBeVisible()
  await button(page, 'Revise from feedback').click()
  await expect(dialog.getByLabel('Editing guidance')).toHaveValue(
    /Give a concrete example.*\nCheck the dates/,
  )
  await expect(dialog.getByRole('checkbox', { name: 'Use current CV sections' })).not.toBeChecked()
  await dialog.getByLabel('Editing guidance').fill('Shorten my opening.')
  expect(calls).toHaveLength(4)
  await button(page, 'Generate draft').click()
  await expect(dialog.getByText('I build archives.')).toBeVisible()
  await expect(dialog.getByRole('checkbox', { name: 'About', exact: true })).not.toBeChecked()
  await dialog.getByRole('checkbox', { name: 'About', exact: true }).check({ force: true })
  await button(page, 'Apply 1 change').click()
  await expect(page.getByLabel('About')).toHaveValue('I build archives.')
  await page.getByText('Last AI review of this LinkedIn profile').click()
  await expect(page.getByText(/feedback is for an earlier draft/)).toBeVisible()
  await expect(page.getByText(feedback.summary)).toBeVisible()
  await button(page, 'Save edition').click()
  await expect(button(page, 'Saved · v1')).toBeVisible()
  await button(page, 'Interview training').click()
  await button(page, 'Start lesson').click()
  await page.getByLabel('Reflection notes').fill('Notes stay private')
  await page.getByText('AI help & review').click()
  await page.getByLabel('Question for the coach').fill('Why start at zero?')
  await button(page, 'Ask for a hint').click()
  await expect(page.getByText(feedback.summary)).toBeVisible()
  await button(page, 'Problem').click()
  await expect(page.getByText('0 of 3 used')).toBeVisible()
  await expect(page.getByText('Guided practice · AI help')).toBeVisible()
  await button(page, 'Review my code').click()
  await expect.poll(() => calls.length).toBe(7)
  await button(page, 'Add next step to notes').click()
  await expect(page.getByLabel('Reflection notes')).toHaveValue('Notes stay private\nCheck the dates.')
  expect(calls[0]).toContain('Sample CV')
  expect(calls[2]).toContain('Built a public archive.')
  expect(calls[2]).not.toContain('Imported text')
  expect(calls[3]).not.toContain('Imported text')
  expect(calls[4]).toContain('Shorten my opening.')
  expect(calls[4]).not.toMatch(/Imported text|Check the dates|Give a concrete example/)
  expect(calls[5]).toContain('Why start at zero?')
  for (const body of calls)
    expect(body).not.toMatch(/contact@example.org|Private wish list|Unselected fact|Notes stay private/)
})

test('local imports keep different roles, dates, locations and contact fields separate', () => {
  const italian = parseSource(
    [
      'CURRICULUM VITAE',
      'Giulia D’Amico',
      'Sviluppatrice software',
      'Torino, Italia · giulia@example.org · +39 333 123 4567 · https://example.org',
      'Profilo professionale: Creo software per musei.',
      'Esperienze lavorative',
      'Ingegnere presso Alfa',
      'gen 2024 – Presente | Milano',
      '• Migrazione di 12 collezioni nel 2024.',
      'Analista',
      'Beta',
      '2018 - 2023',
      'Roma, Italia',
      '- Inventario di 7 archivi.',
      'Istruzione e formazione',
      'Informatica | Università di Roma',
      '2014 - 2018',
      'Competenze tecniche: Go, SQL',
      'Lingue: Italiano e inglese',
      'Pagina 1 di 1',
    ].join('\n'),
  )
  expect(italian.contact).toEqual({
    name: 'Giulia D’Amico',
    email: 'giulia@example.org',
    phone: '+39 333 123 4567',
    location: 'Torino, Italia',
    links: 'https://example.org',
  })
  expect(italian.cv).toMatchObject({
    headline: 'Sviluppatrice software',
    summary: 'Creo software per musei.',
    skills: 'Go, SQL',
    additional: 'Lingue\nItaliano e inglese',
    experience: [
      {
        title: 'Ingegnere',
        organization: 'Alfa',
        dates: 'gen 2024 – Presente',
        location: 'Milano',
        details: '• Migrazione di 12 collezioni nel 2024.',
      },
      {
        title: 'Analista',
        organization: 'Beta',
        dates: '2018 - 2023',
        location: 'Roma, Italia',
        details: '- Inventario di 7 archivi.',
      },
    ],
    education: [{ title: 'Informatica', organization: 'Università di Roma', dates: '2014 - 2018' }],
  })
  const exported = parseSource(
    'Contact\nivy@example.org\nwww.linkedin.com/in/example (LinkedIn)\nTop Skills\nPython\nCatalogs\nIvy Stone\nSoftware engineer\nLondon, UK\nSummary\nI work on archives.\nExperience\nArchive Labs\nEngineer\nJanuary 2021 – Present (5 years)\nLondon, UK\nShipped new catalogs.\nEducation\nCentral University\nComputing\n2015 - 2018',
  )
  expect(exported.contact.name).toBe('Ivy Stone')
  expect(exported.linkedin.skills).toBe('Python, Catalogs')
  expect(exported.cv.experience).toEqual([
    {
      title: 'Engineer',
      organization: 'Archive Labs',
      dates: 'January 2021 – Present (5 years)',
      location: 'London, UK',
      details: 'Shipped new catalogs.',
    },
  ])
  expect(exported.cv.education[0]?.organization).toBe('Central University')
  const transferred = parseSource(linkedinText(exported.linkedin))
  expect(transferred.linkedin).toEqual(exported.linkedin)
  expect(transferred.cv.experience).toEqual(exported.cv.experience)
  expect(transferred.cv.education).toEqual(exported.cv.education)
  const compact = parseSource(
    'Avery Wells\nDeveloper\nExperience\nSenior engineer at Alpha — 2022 – Present\n• Raised $100k in 2024.\nEngineer | Beta | 2020-2022 | Milan\n• Shipped a product.',
  )
  expect(compact.cv.experience.map((e) => [e.organization, e.dates])).toEqual([
    ['Alpha', '2022 – Present'],
    ['Beta', '2020-2022'],
  ])
  expect(parseSource('Summary\n' + 's'.repeat(2400)).shortened).toEqual({ cv: true, linkedin: false })
  expect(unverifiedNumbers('Built 3 tools in 2022 with 30% savings', '2022 · 3 tools')).toEqual(['30%'])
  expect(containsContact('Degree · 2014 - 2018\nEngineer · 2019 - 2025')).toBe(false)
  expect(containsContact('Degree · 2014 - 2018\nCall me on +39 333 123 4567.')).toBe(true)
  expect(containsContact('Send a message to hello@example.org.')).toBe(true)
})

test('use the full listing for a targeted edition without application notes, including on mobile', async ({
  page,
}) => {
  const profile = await candidate(page)
  const job = {
    ...emptyJob,
    company: 'Museum Works',
    title: 'Developer ' + randomUUID().slice(0, 6),
    url: 'https://example.org/jobs/' + randomUUID(),
    description: 'We build catalogs. '.repeat(21) + 'Use Python and SQL.',
  }
  const listing = await post(page, 'import', { id: '', rev: 0, job })
  if (!conforms('Receipt', listing)) throw Error('Missing opening')
  const change = {
    profile,
    profileRev: 1,
    id: listing.id,
    rev: listing.rev,
    applicationRev: 0,
    stage: 'saved',
    notes: 'Sensitive application notes',
    nextAction: 'Private step',
    followUp: '',
    packet: { answers: [], letter: 'Private cover letter', document: '' },
    approve: false,
  } satisfies Schema['Change']
  await post(page, 'change', change)
  await page.goto('/#profile=' + profile + '&view=career')
  await page.getByText('Set a target role or rename this edition').click()
  await button(page, 'Use a saved job').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Find a job').fill('Museum')
  await dialog.getByRole('button', { name: 'Search', exact: true }).click()
  await dialog.getByRole('button', { name: new RegExp(job.title) }).click()
  const preview = await dialog.getByLabel('Job text').inputValue()
  expect(preview).toContain('Use Python and SQL.')
  expect(preview).not.toMatch(/Private|Sensitive/)
  await button(page, 'Use as target').click()
  await expect(page.getByLabel('Target role or job description')).toHaveValue(preview)
  await page.getByLabel('Skills', { exact: false }).first().fill('SQL')
  await page.getByRole('group', { name: 'Career tools' }).getByRole('button', { name: 'Review' }).click()
  await expect(page.getByText(/Consider adding evidence/).locator('..')).toContainText('Python')
  await expect(page.getByText('In your draft').locator('..')).toContainText('SQL')
  await button(page, 'Edit CV').click()
  await expect(page.locator('.cvPage')).not.toContainText('Museum Works')
  const leave = page.waitForEvent('dialog').then((d) => d.dismiss())
  await button(page, 'Interview training').click()
  await leave
  await expect(page.getByLabel('Target role or job description')).toHaveValue(preview)
  await button(page, 'Save edition').click()
  await expect(button(page, 'Saved · v1')).toBeVisible()
})

test('track a related LeetCode solve separately and review only the selected problem and code', async ({
  page,
}) => {
  const profile = await candidate(page)
  let call = ''
  let visits = 0
  page.on('request', (req) => {
    if (req.url().includes('leetcode.com/')) visits++
  })
  await page.route('**/api/v1/workspace', async (route) => {
    const response = await route.fetch()
    const data: unknown = await response.json()
    if (!conforms('Workspace', data)) throw Error('Missing fixture')
    data.features.ai = true
    await route.fulfill({ response, json: data })
  })
  await page.route('**/api/v1/coach', async (route) => {
    call = route.request().postData() ?? ''
    await route.fulfill({
      json: {
        summary: 'Check the initial value.',
        points: [{ topic: 'Indexing', finding: 'Empty input matters.', action: 'Trace the first step.' }],
        next: 'Use a small example.',
      },
    })
  })
  const state = { profile, lesson: 'running-total' }
  await page.goto('/#profile=' + profile + '&view=training&lesson=running-total')
  await page.getByLabel('Reflection notes').fill('Private lesson note')
  await button(page, 'Save draft').click()
  await expect(button(page, 'Draft saved')).toBeVisible()
  await button(page, 'LeetCode log').click()
  const dialog = page.getByRole('dialog', { name: 'LeetCode log' })
  await expect(dialog.getByRole('link')).toHaveAttribute(
    'href',
    'https://leetcode.com/problems/find-the-highest-altitude/',
  )
  await dialog.getByRole('combobox', { name: 'Solution language' }).selectOption('go')
  await dialog.getByRole('combobox', { name: 'LeetCode status' }).selectOption('revisit')
  await dialog.getByLabel('Your LeetCode solution').fill('func best(a []int) int { return 0 }')
  await dialog.getByLabel('LeetCode notes').fill('Private related note')
  await expect(button(page, 'Review LeetCode solution')).toBeDisabled()
  await dialog.getByLabel('Problem in your own words').fill('Find the greatest running total.')
  await button(page, 'Review LeetCode solution').click()
  await expect(dialog.getByText('Check the initial value.')).toBeVisible()
  expect(call).toContain('leetcode-review')
  expect(call).toContain('greatest running total')
  expect(call).toContain('func best')
  expect(call).not.toMatch(/Private|def solve|example.org/)
  await dialog.getByRole('button', { name: 'Add next step to notes' }).click()
  await button(page, 'Save LeetCode log').click()
  await expect(dialog).toHaveCount(0)
  await page.reload()
  await expect(page.getByLabel('Reflection notes')).toHaveValue('Private lesson note')
  await button(page, 'LeetCode log').click()
  await expect(dialog.getByLabel('LeetCode notes')).toHaveValue('Private related note\nUse a small example.')
  await expect(dialog.getByRole('combobox', { name: 'Solution language' })).toHaveValue('go')
  await dialog.getByRole('combobox', { name: 'LeetCode status' }).selectOption('solved')
  await button(page, 'Save LeetCode log').click()
  await expect(dialog).toHaveCount(0)
  await button(page, 'Study plan').click()
  await expect(page.getByText('0 / 30')).toBeVisible()
  await page.getByRole('button', { name: '1 LeetCode solved' }).click()
  await expect(page.getByRole('region', { name: 'Beginner lessons' }).getByRole('button')).toHaveCount(1)
  const lesson = await post(page, 'lesson', state)
  if (!conforms('LessonState', lesson)) throw Error('Missing state')
  expect(lesson.attempts).toBe(0)
  expect(lesson.due).toBe('')
  expect(lesson.draft?.coached).toBe(false)
  expect(lesson.leetcodeLog?.rev).toBe(2)
  expect(lesson.leetcodeLog?.work.status).toBe('solved')
  expect(visits).toBe(0)
})

test('conflicting career edits preserve the newer edition and let the operator reconcile local changes', async ({
  page,
}) => {
  const profile = await candidate(page)
  await page.goto('/#profile=' + profile + '&view=career')
  await page.getByLabel('Professional summary').fill('Local draft summary')
  await page.getByLabel('Professional headline').fill('')
  await page.getByLabel('Additional information').fill('Local qualification')
  const current = await post(page, 'career', { profile, rev: 0 })
  if (!conforms('CareerState', current)) throw Error('Missing career state')
  current.draft.cv.summary = 'Updated by another device'
  current.draft.linkedin.about = 'Another device wrote this'
  await post(page, 'save-career', {
    profile,
    rev: current.rev,
    profileRev: current.profileRev,
    draft: current.draft,
  })
  await button(page, 'Save edition').click()
  const modal = page.getByRole('dialog', { name: 'A newer edition was saved' })
  await expect(modal.getByRole('checkbox', { name: 'CV · Summary' })).not.toBeChecked()
  await expect(modal.getByRole('checkbox', { name: 'CV · Additional information' })).toBeChecked()
  await expect(modal.getByRole('checkbox', { name: 'CV · Headline' })).toBeChecked()
  await expect(modal.getByText('Local draft summary')).toBeVisible()
  await expect(modal.getByText('Updated by another device')).toBeVisible()
  await modal.getByRole('button', { name: 'Apply 2 changes' }).click()
  await expect(page.getByLabel('Professional summary')).toHaveValue('Updated by another device')
  await expect(page.getByLabel('Additional information')).toHaveValue('Local qualification')
  await expect(page.getByLabel('Professional headline')).toHaveValue('')
  await button(page, 'LinkedIn').click()
  await expect(page.getByLabel('About')).toHaveValue('Another device wrote this')
  await button(page, 'Save edition').click()
  await expect(button(page, 'Saved · v2')).toBeVisible()
  const original = await post(page, 'career', { profile, rev: 1 })
  if (!conforms('CareerState', original)) throw Error('Missing first edition')
  expect(original.draft.cv.additional).toBe('')
  expect(original.draft.cv.headline).toBe('Designer')
})

test('a due review takes priority, and revealing a solution carries through a saved draft', async ({
  page,
}) => {
  const profile = await candidate(page)
  await page.goto('/#profile=' + profile + '&view=training&lesson=old-link')
  await button(page, 'Study plan').click()
  await page.getByRole('button', { name: /0 Due now/ }).click()
  await expect(page.getByText('No reviews due here')).toBeVisible()
  await expect(button(page, 'Start lesson')).toHaveCount(0)
  await button(page, 'Show the full course').click()
  await page.getByRole('button', { name: /Find the first unique label/ }).click()
  await button(page, 'Problem').click()
  await button(page, 'View worked solution').click()
  await button(page, 'Keep trying').click()
  await expect(page.getByRole('heading', { name: 'Worked solution' })).toHaveCount(0)
  await button(page, 'View worked solution').click()
  await button(page, 'Reveal solution').click()
  await expect(page.getByRole('heading', { name: 'Time and space' })).toBeVisible()
  await button(page, 'Save draft').click()
  await expect(button(page, 'Draft saved')).toBeVisible()
  await page.reload()
  const draft = await post(page, 'lesson', { profile, lesson: 'frequency' })
  if (!conforms('LessonState', draft)) throw Error('Missing lesson')
  expect(draft.draft?.solution).toBe(true)
  await expect(page.getByText(/Solution viewed/)).toBeVisible()
  await page.getByRole('button', { name: /^Again/i }).click()
  await expect(page.getByText(/Attempt saved/)).toBeVisible()
  await expect(button(page, 'Start lesson')).toBeVisible()
  // Advance the server-provided plan clock across the ten-minute retry.
  await page.route('**/api/v1/training', async (route) => {
    const response = await route.fetch()
    const plan: unknown = await response.json()
    if (!conforms('TrainingPlan', plan)) throw Error('Missing training plan')
    plan.now = new Date(Date.parse(plan.now) + 11 * 60 * 1000).toISOString()
    await route.fulfill({ response, json: plan })
  })
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Find the first unique label' })).toBeVisible()
  await page.getByRole('button', { name: /1 Due now/ }).click()
  await expect(page.getByRole('region', { name: 'Beginner lessons' }).getByRole('button')).toHaveCount(1)
  await button(page, 'Start review').click()
  await expect(page.getByText('0 of 3 used')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Worked solution' })).toHaveCount(0)
  await expect(page.getByText(/Solution viewed/)).toHaveCount(0)
})

test('mixed scenario practice explains mistakes, retries only missed topics and never changes recall', async ({
  page,
}) => {
  const profile = await candidate(page)
  const plan = await post(page, 'training', { profile })
  if (!conforms('TrainingPlan', plan)) throw Error('Missing course')
  const before = plan.units
  const advanced = before.filter((unit) => unit.level === 'advanced')
  await page.goto('/#profile=' + profile + '&view=training')
  await button(page, 'Advanced').click()
  await button(page, 'Pattern quiz').click()
  const modal = page.getByRole('dialog', { name: 'Pattern quiz' })
  const options = modal.getByRole('group', { name: 'Choose an approach' })
  const next = button(page, 'Next question')
  await expect(next).toBeDisabled()
  await accessible(page)
  const seen = new Set<string>()
  let missed: Schema['UnitProgress'] | undefined
  for (let i = 0; i < 5; i++) {
    await expect(modal.getByRole('heading', { name: 'Question ' + (i + 1) + ' of 5' })).toBeVisible()
    const question = await modal.locator('.quizRound > p').first().innerText()
    const unit = advanced.find((u) => u.pattern.question === question)
    if (!unit) throw Error('Question outside the selected level')
    await expect(modal.getByRole('status')).toHaveCount(0)
    await expect(modal.getByText(unit.topic, { exact: true })).toHaveCount(0)
    expect(seen.has(unit.id)).toBe(false)
    seen.add(unit.id)
    const { correct, why } = unit.pattern
    if (i === 2) missed = unit
    const option = unit.pattern.options[i === 2 ? (correct + 1) % 3 : correct]
    if (!option) throw Error('No matching answer')
    await options.getByRole('button').filter({ hasText: option }).click()
    await expect(modal.getByRole('status')).toContainText(why)
    await expect(options.getByRole('button').first()).toBeDisabled()
    if (i === 2) await expect(modal.getByRole('status')).toContainText('Review this approach')
    await (i === 4 ? button(page, 'See results') : next).click()
  }
  if (!missed) throw Error('Missing retry case')
  await expect(modal.getByText('4 of 5 correct')).toBeVisible()
  await button(page, 'Retry missed').click()
  await expect(modal.getByText('Question 1 of 1')).toBeVisible()
  await expect(modal.getByText(missed.pattern.question)).toBeVisible()
  const correct = missed.pattern.options[missed.pattern.correct]
  if (!correct) throw Error('Missing correct answer')
  await options.getByRole('button').filter({ hasText: correct }).click()
  await button(page, 'See results').click()
  await expect(modal.getByText('1 of 1 correct')).toBeVisible()
  await modal.getByRole('button').filter({ hasText: missed.title }).click()
  await expect(page.getByRole('heading', { name: missed.title })).toBeVisible()
  const after = await post(page, 'training', { profile })
  if (!conforms('TrainingPlan', after)) throw Error('Missing updated course')
  expect(after.units).toEqual(before)
})

test('a PDF with interleaved profile columns keeps contact, skills and roles in their own sections', async ({
  page,
}) => {
  const profile = await candidate(page)
  const pdf = samplePDF([
    [25, 710, 'Contact'],
    [235, 710, 'Marta Bellini'],
    [25, 690, 'work@example.org'],
    [235, 690, 'Data engineer'],
    [25, 670, 'Top Skills'],
    [235, 670, 'Torino, Italy'],
    [25, 640, 'Python'],
    [235, 640, 'Summary'],
    [25, 620, 'SQL'],
    [235, 620, 'I build search tools.'],
    [235, 590, 'Experience'],
    [235, 570, 'Archive Labs'],
    [235, 550, 'Data engineer'],
    [235, 530, '2020 - Present'],
    [235, 510, 'Migrated 21 archives.'],
  ])
  await page.goto('/#profile=' + profile + '&view=career')
  await button(page, 'LinkedIn').click()
  await button(page, 'Import PDF or text').click()
  const modal = page.getByRole('dialog')
  await modal
    .getByLabel('Read PDF')
    .setInputFiles({ name: 'Profile.pdf', mimeType: 'application/pdf', buffer: pdf })
  const source = modal.getByLabel('Source text')
  await expect(source).toHaveValue(/I build search tools/)
  const parsed = parseSource(await source.inputValue())
  expect(parsed.contact).toMatchObject({
    name: 'Marta Bellini',
    email: 'work@example.org',
    location: 'Torino, Italy',
  })
  expect(parsed.cv.experience).toMatchObject([
    { title: 'Data engineer', organization: 'Archive Labs', details: 'Migrated 21 archives.' },
  ])
  await button(page, 'Extract locally').click()
  await modal.getByRole('checkbox', { name: 'Skills', exact: true }).check({ force: true })
  await modal.getByRole('checkbox', { name: 'Headline', exact: true }).check({ force: true })
  await modal.getByRole('button', { name: /Apply .* changes?/ }).click()
  await expect(page.getByLabel('About')).toHaveValue('I build search tools.')
  await expect(page.getByRole('textbox', { name: /Skills/ })).toHaveValue('Python, SQL')
  await expect(page.getByRole('textbox', { name: /Experience/ })).toHaveValue(
    'Data engineer · Archive Labs\n2020 - Present\nMigrated 21 archives.',
  )
  await expect(page.getByRole('textbox', { name: /Headline/ })).toHaveValue('Data engineer')
  await expect(page.locator('.linkedinLayout')).not.toContainText('work@example.org')
  await button(page, 'CV').click()
  await button(page, 'Use LinkedIn sections').click()
  await modal.getByRole('button', { name: /Apply .* changes?/ }).click()
  await expect(page.getByLabel('Job title')).toHaveValue('Data engineer')
  await expect(page.getByLabel('Organization')).toHaveValue('Archive Labs')
})
