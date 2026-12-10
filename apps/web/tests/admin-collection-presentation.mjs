import assert from 'node:assert/strict'
import process from 'node:process'
import { chromium } from 'playwright'
import { admin, assertFit, collectionButton, openObjectActions, openSection, origin, selectInterfaceLanguage } from './admin-browser-helpers.mjs'

const samples = [
  ['en', 'Printmaking workshop', 'Meet in the courtyard'],
  ['ru', 'Мастерская печатной графики', 'Встречаемся во дворе'],
  ['pl', 'Warsztat grafiki', 'Spotykamy się na dziedzińcu'],
  ['kk', 'Баспа графикасы шеберханасы', 'Аулада кездесеміз'],
]
const browser = await chromium.launch()
const context = await browser.newContext({ ignoreHTTPSErrors: true, locale: 'en', viewport: { width: 1440, height: 900 } })
const anonymous = await browser.newContext({ ignoreHTTPSErrors: true, javaScriptEnabled: false })
const publicReader = await anonymous.newPage()
const page = await context.newPage()
page.setDefaultTimeout(4000)
async function visitStructure() {
  await openSection(page, 'Structure')
  await collectionButton(page, 'registry', process.env.QA_COLLECTION_LABEL).click()
  await page.getByRole('button', { name: 'Presentation', exact: true }).click()
}
async function moveAndPublish() {
  await page.getByRole('button', { name: 'Add section', exact: true }).click()
  const block = page.locator('.layout-blocks').getByRole('button', { name: /Meeting place/u })
  await block.dragTo(page.getByRole('button', { name: 'Add block', exact: true }).last())
  const row = page.locator('.layout-section').last()
  await row.getByRole('list').getByRole('button', { name: /Meeting place/u }).waitFor()
  await saveLayout()
  await publishLayout()
  await page.getByLabel('Apply layout to').selectOption('pl')
  const actions = row.getByText('Section actions', { exact: true })
  await actions.press('Enter')
  await row.getByRole('button', { name: 'Move up', exact: true }).press('Enter')
  await saveLayout()
  assertTranslation(await readArticle('pl'), samples[2], false)
  await publishLayout()
}
async function saveLayout() {
  const saved = page.waitForResponse(response => new URL(response.url()).pathname.endsWith('/presentations/save'))
  await page.getByRole('button', { name: 'Save draft', exact: true }).click()
  const response = await saved
  assert.equal(response.status(), 200, 'Saving layout returned ' + response.status() + ' ' + (await response.text()).slice(0, 150))
}
async function publishLayout() {
  await page.getByRole('button', { name: 'Publish layout', exact: true }).click()
  await page.getByText('Layout published', { exact: true }).first().waitFor()
}
async function readArticle(code, home = false) {
  const response = await anonymous.request.get(origin + '/' + code + (home ? '' : '/collection-studio-visits/studio-' + code))
  assert.equal(response.status(), 200, 'Anonymous SSR ' + new URL(response.url()).pathname)
  const html = await response.text()
  return html.match(/<article\b[^>]*class="[^"]*material-composition[^"]*"[^>]*>([\s\S]*?)<\/article>/u)?.[1] ?? ''
}
function assertTranslation(text, [code, title, place], placeFirst = code === 'pl') {
  assert.ok(text.includes(title) && text.includes(place), 'Missing translated title or field for ' + code)
  assert.equal(text.indexOf(place) < text.indexOf(title), placeFirst, 'Field placement for ' + code)
  assert.ok(samples.filter(sample => sample[0] !== code).every(sample => !text.includes(sample[2])))
}
async function verifyLocale([code, title, place]) {
  if (code !== 'en') await selectInterfaceLanguage(page, code)
  const response = await context.request.get(origin + '/api/v1/admin/ui/catalog?lang=' + code, { headers: { Origin: origin } })
  assert.equal(response.status(), 200)
  const { messages } = await response.json()
  const button = key => page.getByRole('button', { name: messages[key], exact: true })
  const start = button('admin.layout_preview')
  if (!await start.isVisible()) {
    const mobile = page.locator('.admin-nav-mobile-tools button')
    if (await mobile.isVisible() && await mobile.getAttribute('aria-expanded') !== 'true') await mobile.click()
    await openSection(page, messages['admin.workspace_structure'])
    await collectionButton(page, 'registry', process.env.QA_COLLECTION_LABEL).click()
    await button('admin.layout_title').click()
  }
  await page.getByLabel(messages['admin.layout_scope']).selectOption(code === 'pl' ? 'pl' : '')
  await start.click()
  const preview = page.getByRole('dialog')
  await preview.getByLabel(messages['admin.layout_preview_language']).selectOption(code)
  await preview.getByLabel(messages['admin.layout_sample']).selectOption({ label: title })
  await preview.getByText(place, { exact: true }).waitFor()
  assert.equal(await preview.locator('.material-composition h1').textContent(), title)
  assertTranslation(await preview.locator('.material-composition').innerText(), [code, title, place])
  await preview.getByRole('button', { name: messages['admin.close'], exact: true }).click()
  await publicReader.setViewportSize(page.viewportSize())
  const result = await publicReader.goto(origin + '/' + code + '/collection-studio-visits/studio-' + code)
  assert.equal(result.status(), 200)
  assertTranslation(await publicReader.locator('.material-composition').innerText(), [code, title, place])
  await assertFit(publicReader)
  await assertFit(page)
}
async function confirmCommand(command) {
  await page.getByRole('button', { name: command, exact: true }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: command, exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
}
async function checkAssignments(expected) {
  const articles = await Promise.all(samples.map(([code]) => readArticle(code, true)))
  articles.forEach((article, index) => {
    if (expected) assertTranslation(article, samples[index])
    else assert.equal(article, '')
  })
}
async function verifyHomepage() {
  await selectInterfaceLanguage(page, 'en')
  const mobile = page.locator('.admin-nav-mobile-tools button')
  if (await mobile.isVisible() && await mobile.getAttribute('aria-expanded') !== 'true') await mobile.click()
  await openSection(page, 'Content')
  await collectionButton(page, 'content', process.env.QA_COLLECTION_LABEL).click()
  await page.getByRole('list', { name: process.env.QA_COLLECTION_LABEL, exact: true }).getByRole('button', { name: /Printmaking workshop/u }).click()
  await page.getByRole('region', { name: 'Draft editor', exact: true }).getByRole('heading', { name: samples[0][1], exact: true }).waitFor()
  await confirmCommand('Set as homepage')
  await checkAssignments(true)
  await confirmCommand('Remove homepage assignment')
  assert.equal(await readArticle('pl', true), '')
  assertTranslation(await readArticle('pl'), samples[2])
  await confirmCommand('Set as homepage')
  await openObjectActions(page)
  await confirmCommand('Unpublish')
  await checkAssignments(false)
  await confirmCommand('Restore last publication')
  await checkAssignments(true)
  await assertFit(page)
}

async function verifySavedVariant() {
  const editor = page.getByRole('region', { name: 'Draft editor', exact: true })
  const variant = editor.getByLabel('Layout name')
  await variant.selectOption('Exhibition')
  const saved = page.waitForResponse(response => response.request().method() === 'PATCH' && new URL(response.url()).pathname.includes('/admin/content/'))
  await editor.getByRole('button', { name: 'Save draft', exact: true }).click()
  assert.equal((await saved).status(), 200)
  await editor.getByRole('button', { name: 'Preview', disabled: false, exact: true }).waitFor()
  await editor.getByRole('button', { name: 'Back to drafts', exact: true }).click()
  await page.getByRole('list', { name: process.env.QA_COLLECTION_LABEL, exact: true }).getByRole('button', { name: /Printmaking workshop/u }).click()
  assert.equal(await variant.inputValue(), 'Exhibition', 'A saved layout must remain selected after reopening its material')
  await editor.getByRole('button', { name: 'Preview', exact: true }).click()
  const preview = page.getByRole('dialog')
  await preview.getByLabel('Preview language').selectOption('pl')
  const place = samples[2][2]
  const cover = preview.getByRole('img', { name: place, exact: true })
  await cover.waitFor()
  await cover.evaluate(image => image.decode())
  assert.equal(await preview.getByRole('link', { name: place, exact: true }).getAttribute('href'), '/pl/collection-studio-visits')
}

try {
  await page.goto(admin)
  await page.getByLabel('Login', { exact: true }).fill(process.env.QA_ADMIN_LOGIN)
  await page.getByLabel('Password', { exact: true }).fill(process.env.QA_ADMIN_PASSWORD)
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await visitStructure()
  await moveAndPublish()
  await page.goto(admin)
  await visitStructure()
  await verifyLocale(samples[0])
  await verifyLocale(samples[1])
  await page.setViewportSize({ width: 390, height: 844 })
  await verifyLocale(samples[2])
  await verifyLocale(samples[3])
  await verifyHomepage()
  await verifySavedVariant()
} finally {
  await browser.close()
}
