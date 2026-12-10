import assert from 'node:assert/strict'
import process from 'node:process'
import { chromium } from 'playwright'
import { admin, assertFit, collectionButton, openSection } from './admin-browser-helpers.mjs'

const browser = await chromium.launch()
try {
  const context = await browser.newContext({ ignoreHTTPSErrors: true, viewport: { width: 390, height: 844 }, locale: 'en-US' })
  const page = await context.newPage()
  const title = 'Kronika sąsiedzka'
  await page.goto(admin)
  await page.getByLabel('Login', { exact: true }).fill(process.env.QA_ADMIN_LOGIN)
  await page.getByLabel('Password', { exact: true }).fill(process.env.QA_ADMIN_PASSWORD)
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await page.locator('.admin-nav-mobile-tools button').click()
  await openSection(page, 'Content')
  await collectionButton(page, 'content', 'Community pages').click()
  await page.getByRole('button', { name: new RegExp(title, 'u') }).click()
  const command = page.getByRole('button', { name: 'Set as homepage', exact: true })
  await command.click()
  const confirm = page.getByRole('dialog')
  await confirm.getByText(title, { exact: true }).waitFor()
  await confirm.getByRole('button', { name: 'Cancel', exact: true }).click()
  assert.equal(await command.evaluate(button => document.activeElement === button), true)
  await command.click()
  await confirm.getByRole('button', { name: 'Set as homepage', exact: true }).click()
  const clear = page.getByRole('button', { name: 'Remove homepage assignment', exact: true })
  await clear.waitFor()
  await page.reload()
  await clear.waitFor()
  await assertFit(page)
  await clear.click()
  await page.getByRole('dialog').getByRole('button', { name: 'Remove homepage assignment', exact: true }).click()
  await command.waitFor()
  await context.close()
} finally {
  await browser.close()
}
