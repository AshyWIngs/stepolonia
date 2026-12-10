import assert from 'node:assert/strict'
import process from 'node:process'
import { chromium } from 'playwright'
import { admin, assertFit, collectionButton, openObjectActions, openSection, origin } from './admin-browser-helpers.mjs'

const browser = await chromium.launch()
try {
  const context = await browser.newContext({ ignoreHTTPSErrors: true, viewport: { width: 390, height: 844 }, locale: 'en-US' })
  const page = await context.newPage()
  const stepUpRequests = []
  page.on('request', request => {
    if (new URL(request.url()).pathname.endsWith('/auth/step-up')) stepUpRequests.push(request.method())
  })
  await page.goto(admin)
  await page.getByLabel('Login', { exact: true }).fill(process.env.QA_ADMIN_LOGIN)
  await page.getByLabel('Password', { exact: true }).fill(process.env.QA_ADMIN_PASSWORD)
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await page.locator('.admin-nav-mobile-tools button').click()
  await openSection(page, 'Content')
  await collectionButton(page, 'content', 'Homepage').click()
  await page.getByRole('button', { name: new RegExp(process.env.QA_RESTORE_DRAFT_TITLE, 'u') }).click()
  const draft = page.getByRole('heading', { name: process.env.QA_RESTORE_DRAFT_TITLE, exact: true })
  await draft.waitFor()
  await openObjectActions(page)
  await page.getByRole('button', { name: 'Unpublish', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Unpublish', exact: true }).click()
  const restore = page.getByRole('button', { name: 'Restore last publication', exact: true })
  await restore.waitFor()
  const readHome = async () => {
    const response = await context.request.get(`${origin}/api/v1/home?language=pl`)
    assert.equal(response.status(), 200)
    return response.json()
  }
  assert.equal((await readHome()).intro, null)
  await restore.click()
  const confirmation = page.getByRole('dialog', { name: 'Restore the last published version?', exact: true })
  await confirmation.getByText('Polski', { exact: true }).waitFor()
  await confirmation.getByRole('button', { name: 'Restore last publication', exact: true }).click()
  const restored = page.getByText('The last published version is visible again.', { exact: true })
  await restored.waitFor()
  assert.equal((await readHome()).intro.title, process.env.QA_RESTORE_PUBLIC_TITLE)
  await draft.waitFor()
  assert.equal((await page.getByLabel('Password', { exact: true }).count()), 0)
  assert.deepEqual(stepUpRequests, [])
  await assertFit(page)
} finally {
  await browser.close()
}
