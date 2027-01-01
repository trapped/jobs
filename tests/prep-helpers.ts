import { expect, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import axe from 'axe-core'
import { conforms } from '../src/contract'
import { emptyProfile } from '../src/model'

export const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
export async function post(page: Page, path: string, data: unknown): Promise<unknown> {
  const response = await page.request.post('/api/v1/' + path, {
    headers: { Origin: new URL(page.url()).origin },
    data,
  })
  if (!response.ok()) throw Error(path + ' returned ' + response.status() + ' ' + (await response.text()))
  return response.json()
}
export async function candidate(page: Page) {
  if (!page.url().startsWith('http')) await page.goto('/')
  const person = {
    ...emptyProfile,
    candidate: {
      ...emptyProfile.candidate,
      name: 'Example ' + randomUUID().slice(0, 8),
      email: 'contact@example.org',
      headline: 'Designer',
      skills: 'Python, SQL, Go',
      facts: 'Built a public archive.\nUnselected fact.',
      preferences: 'Private wish list',
    },
  }
  const result = await post(page, 'profile', person)
  if (!conforms('Receipt', result)) throw Error('Missing profile')
  return result.id
}
export async function accessible(page: Page) {
  await page.evaluate(axe.source)
  const errors = await page.evaluate(async () => {
    const results = await window.axe.run(document)
    return results.violations
      .filter(
        (v) => v.impact === 'critical' || v.impact === 'serious' || v.id === 'label-content-name-mismatch',
      )
      .map((v) => ({ id: v.id, targets: v.nodes.slice(0, 3).map((n) => n.target) }))
  })
  expect(errors).toEqual([])
  expect(await page.locator('.page').evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1)
}
