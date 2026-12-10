import assert from 'node:assert/strict'
import process from 'node:process'
import { chromium } from 'playwright'
import { eachInOrder } from './admin-access.mjs'
import { admin, assertFit, collectionButton, openObjectActions, openSection, selectInterfaceLanguage } from './admin-browser-helpers.mjs'

const translations = [
  { code: 'en', language: 'Language', field: /^Title/u, title: 'Family archive workshop', save: 'Save draft', actions: 'Actions', discard: 'Delete draft', cancel: 'Cancel' },
  { code: 'pl', language: 'Język', field: /^Tytuł/u, title: 'Warsztaty archiwum rodzinnego', save: 'Zapisz szkic', actions: 'Działania', discard: 'Usuń szkic', cancel: 'Anuluj' },
  { code: 'ru', language: 'Язык', field: /^Заголовок/u, title: 'Мастерская семейного архива', save: 'Сохранить черновик', actions: 'Действия', discard: 'Удалить черновик', cancel: 'Отмена' },
  { code: 'kk', language: 'Тіл', field: /^Тақырып/u, title: 'Отбасылық мұрағат шеберханасы', save: 'Нобайды сақтау', actions: 'Әрекеттер', discard: 'Нобайды жою', cancel: 'Бас тарту' },
]

async function verifyEditorCommands(page) {
  await eachInOrder([...translations.entries()], async ([index, locale]) => {
    await page.setViewportSize({ width: index % 2 ? 1440 : 390, height: 844 })
    if (locale.code !== 'en') await selectInterfaceLanguage(page, locale.code)
    const form = page.locator('#draft-material-form')
    await form.getByLabel(locale.language, { exact: true }).selectOption(locale.code)
    const input = form.getByLabel(locale.field)
    await input.fill(locale.title)
    const save = page.getByRole('button', { name: locale.save, exact: true })
    const updated = page.waitForResponse(response => response.request().method() === 'PATCH' && new URL(response.url()).pathname.includes('/admin/content/event/'))
    await save.press('Enter')
    const response = await updated
    assert.equal(response.status(), 200)
    assert.equal((await response.json()).locales[locale.code].values.title, locale.title)
    await page.getByRole('heading', { name: locale.title, exact: true }).waitFor()
    const saveBox = await save.boundingBox()
    const fieldBox = await input.boundingBox()
    assert.ok(saveBox && fieldBox && saveBox.y < fieldBox.y, locale.code)
    await openObjectActions(page, locale.actions)
    const discard = page.getByRole('button', { name: locale.discard, exact: true })
    await discard.press('Enter')
    const dialog = page.getByRole('dialog')
    await dialog.getByText(locale.title, { exact: true }).waitFor()
    await dialog.getByRole('button', { name: locale.cancel, exact: true }).press('Escape')
    assert.ok(await discard.evaluate(element => element === document.activeElement))
    await discard.press('Escape')
    const actions = page.getByRole('button', { name: locale.actions, exact: true })
    assert.ok(await actions.evaluate(element => element === document.activeElement))
    assert.equal(await actions.getAttribute('aria-expanded'), 'false')
    await assertFit(page)
  })
}

const browser = await chromium.launch()
try {
  const context = await browser.newContext({ ignoreHTTPSErrors: true, viewport: { width: 390, height: 844 }, locale: 'en-US' })
  const page = await context.newPage()
  await page.goto(admin)
  await page.getByLabel('Login', { exact: true }).fill(process.env.QA_ADMIN_LOGIN)
  await page.getByLabel('Password', { exact: true }).fill(process.env.QA_ADMIN_PASSWORD)
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await page.locator('.admin-nav-mobile-tools button').click()
  await openSection(page, 'Content')
  await collectionButton(page, 'content', 'Event').click()
  const create = page.getByRole('button', { name: 'Create draft', exact: true })
  const editor = page.getByRole('region', { name: 'Draft editor', exact: true })
  const back = editor.getByRole('button', { name: 'Back to drafts', exact: true })
  const discard = editor.getByRole('button', { name: 'Delete draft', exact: true })
  const dialog = page.getByRole('dialog', { name: 'Delete this draft?', exact: true })
  const cancel = dialog.getByRole('button', { name: 'Cancel', exact: true })
  const draftReference = dialog.getByText(/^Draft reference [A-F0-9]{12}$/u)

  await create.click()
  await openObjectActions(editor)
  await discard.click()
  const retained = await draftReference.innerText()
  await cancel.click()
  await back.click()
  await create.click()
  await openObjectActions(editor)
  await discard.click()
  const removed = await draftReference.innerText()
  assert.notEqual(removed, retained)
  await cancel.click()
  await back.click()
  const list = page.locator('.draft-list')
  const row = reference => list.getByRole('button', { name: new RegExp(reference, 'u') })
  await row(retained).waitFor()
  await row(removed).click()

  const title = editor.getByLabel(/^Title(?: \(|$)/u)
  const original = 'Old workshop draft'
  await title.fill(original)
  await editor.getByRole('button', { name: 'Save draft', exact: true }).click()
  await editor.getByText('Draft saved.', { exact: true }).waitFor()
  const unsaved = 'Workshop draft with unsaved edits'
  await title.fill(unsaved)
  await openObjectActions(editor)
  await discard.click()
  await dialog.getByText(original, { exact: true }).waitFor()
  assert.equal(await draftReference.innerText(), removed)
  await cancel.press('Escape')
  await dialog.waitFor({ state: 'hidden' })
  assert.equal(await title.inputValue(), unsaved)
  assert.ok(await discard.evaluate(element => element === document.activeElement))

  await openObjectActions(editor)
  await discard.click()
  const discarded = page.waitForResponse(response => new URL(response.url()).pathname.endsWith('/discard'))
  await dialog.getByRole('button', { name: 'Delete draft', exact: true }).click()
  assert.equal((await discarded).status(), 204)
  await page.getByRole('button', { name: 'Create draft', exact: true }).waitFor()
  assert.equal(await page.getByRole('button', { name: new RegExp(original, 'u') }).count(), 0)
  await page.reload()
  await row(retained).waitFor()
  assert.equal(await row(removed).count(), 0)
  assert.equal(await page.getByRole('button', { name: new RegExp(original, 'u') }).count(), 0)
  await assertFit(page)
  await row(retained).click()
  await verifyEditorCommands(page)
} finally {
  await browser.close()
}
