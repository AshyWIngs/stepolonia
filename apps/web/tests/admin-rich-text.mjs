import assert from 'node:assert/strict'
import { Buffer } from 'node:buffer'
import { origin } from './admin-browser-helpers.mjs'
import { addArticleTable, assertArticleTable } from './admin-rich-table.mjs'

const imagePath = '/community/workshop.svg'
const imageDescription = 'Workshop poster [East Hall]'
const linkText = 'Workshop programme'
const linkAddress = new URL('/en/articles', origin).href
const programmeAddress = 'https://example.org/agenda'
const headline = 'Meet the makers'
const uploadedDescriptions = ['Workshop entrance', 'Studio plan', 'Registration desk']
const reusedPhoto = 'Entrance from the courtyard'

function serveWorkshopImage(context) {
  return context.route(new URL(imagePath, origin).href, route => route.fulfill({
    contentType: 'image/svg+xml',
    body: '<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect width="80" height="40" fill="green"/></svg>',
  }))
}

async function selectTypedLine(field) {
  const mac = await field.evaluate(element => element.ownerDocument.defaultView.navigator.platform.startsWith('Mac'))
  await field.press(mac ? 'Meta+Shift+ArrowLeft' : 'Shift+Home')
}

async function workshopPhoto(page) {
  const encoded = await page.evaluate(() => {
    const canvas = document.createElement('canvas')
    canvas.width = 24
    canvas.height = 12
    const brush = canvas.getContext('2d')
    brush.fillStyle = '#26684e'
    brush.fillRect(0, 0, canvas.width, canvas.height)
    return canvas.toDataURL('image/png').split(',')[1]
  })
  return Buffer.from(encoded, 'base64')
}

async function selectPhoto(page, dialog, label, buffer) {
  const chosen = page.waitForEvent('filechooser')
  await dialog.getByRole('button', { name: label, exact: true }).click()
  await (await chosen).setFiles({ name: 'workshop.png', mimeType: 'image/png', buffer })
}

async function transferPhoto(field, method, buffer) {
  await field.scrollIntoViewIfNeeded()
  await field.evaluate((element, { method, data }) => {
    const transfer = new DataTransfer()
    transfer.items.add(new File([new Uint8Array(data)], 'community.png', { type: 'image/png' }))
    if (method === 'paste') {
      element.dispatchEvent(new ClipboardEvent('paste', { clipboardData: transfer, bubbles: true, cancelable: true }))
      return
    }
    const rect = element.getBoundingClientRect()
    const point = { clientX: rect.left + rect.width / 2, clientY: rect.top + rect.height / 2 }
    if (!element.contains(document.elementFromPoint(point.clientX, point.clientY))) throw new Error('Drop position is outside the visible target paragraph')
    element.dispatchEvent(new DragEvent('drop', { dataTransfer: transfer, ...point, bubbles: true, cancelable: true }))
  }, { method, data: [...buffer] })
}

async function insertLocalPhoto(dialog, field, description) {
  await dialog.getByLabel('Alternative text', { exact: true }).fill(description)
  await dialog.getByRole('button', { name: 'Insert image', exact: true }).click()
  const image = field.getByRole('img', { name: description, exact: true })
  await image.evaluate(element => element.decode())
}

async function reuseWorkshopPhoto(dialog, field, toolbar) {
  const original = await field.getByRole('img', { name: uploadedDescriptions[0], exact: true }).getAttribute('src')
  await field.press('Enter')
  await toolbar.getByRole('button', { name: 'Image', exact: true }).click()
  await dialog.getByLabel('Image address', { exact: true }).fill(new URL(original, origin).href)
  await dialog.getByLabel('Alternative text', { exact: true }).fill(reusedPhoto)
  await dialog.getByRole('button', { name: 'Apply', exact: true }).click()
  assert.equal(await field.getByRole('img', { name: reusedPhoto, exact: true }).getAttribute('src'), original)
}

async function addWorkshopPhotos(page, field, toolbar) {
  const buffer = await workshopPhoto(page)
  const dialog = page.getByRole('dialog', { name: 'Image', exact: true })
  await field.press('Enter')
  await toolbar.getByRole('button', { name: 'Image', exact: true }).click()
  await selectPhoto(page, dialog, 'Choose image file', Buffer.from('not a PNG'))
  await dialog.getByLabel('Alternative text', { exact: true }).fill(uploadedDescriptions[0])
  await dialog.getByRole('button', { name: 'Insert image', exact: true }).click()
  await dialog.getByRole('alert').waitFor()
  assert.equal(await dialog.getByLabel('Alternative text', { exact: true }).inputValue(), uploadedDescriptions[0])
  await selectPhoto(page, dialog, 'Choose another file', buffer)
  await insertLocalPhoto(dialog, field, uploadedDescriptions[0])
  await field.press('Enter')
  await page.keyboard.insertText('Studio:')
  await transferPhoto(field, 'paste', buffer)
  await insertLocalPhoto(dialog, field, uploadedDescriptions[1])
  await field.press('Enter')
  await page.keyboard.insertText('Arrival:')
  await field.press('Enter')
  await page.keyboard.insertText('Opening hours')
  await transferPhoto(field.getByText('Arrival:', { exact: true }), 'drop', buffer)
  await insertLocalPhoto(dialog, field, uploadedDescriptions[2])
  await reuseWorkshopPhoto(dialog, field, toolbar)
}

export async function formatArticle(page, field) {
  await serveWorkshopImage(page.context())
  const toolbar = page.getByRole('toolbar', { name: 'Text formatting', exact: true })
  await field.pressSequentially(headline)
  await field.press('ControlOrMeta+a')
  await toolbar.getByRole('button', { name: 'Bold', exact: true }).click()
  await field.press('ArrowRight')
  await field.press('Enter')
  await page.keyboard.insertText(linkText)
  await selectTypedLine(field)
  await toolbar.getByRole('button', { name: 'Link', exact: true }).click()
  const link = page.getByRole('dialog', { name: 'Link', exact: true })
  assert.equal(await link.getByLabel('Link text', { exact: true }).inputValue(), linkText)
  await link.getByLabel('Link address', { exact: true }).fill(linkAddress)
  await link.getByRole('button', { name: 'Apply', exact: true }).click()
  await field.press('ArrowRight')
  await field.press('Enter')
  const openImage = toolbar.getByRole('button', { name: 'Image', exact: true })
  await openImage.click()
  const image = page.getByRole('dialog', { name: 'Image', exact: true })
  const address = image.getByLabel('Image address', { exact: true })
  const alt = image.getByLabel('Alternative text', { exact: true })
  await alt.fill(imageDescription)
  await address.fill('ftp://example.test/poster.png')
  const apply = image.getByRole('button', { name: 'Apply', exact: true })
  if (await apply.isEnabled()) {
    await apply.click()
    await image.getByRole('alert').waitFor()
  }
  assert.equal(await alt.inputValue(), imageDescription)
  await page.keyboard.press('Escape')
  assert.equal(await field.getByRole('img').count(), 0)
  await openImage.click()
  await address.fill(imagePath)
  await alt.fill(imageDescription)
  await apply.click()
  await addWorkshopPhotos(page, field, toolbar)
  await addArticleTable(page, field)
  await assertArticleContent(field)
  const language = page.getByRole('region', { name: 'Draft editor', exact: true }).getByLabel('Language', { exact: true })
  await language.selectOption('pl')
  assert.equal(await field.getByRole('img').count(), 0)
  await language.selectOption('en')
  await assertArticleContent(field)
}

export async function assertArticleContent(container) {
  await assertArticleTable(container)
  await container.locator('strong').filter({ hasText: headline }).first().waitFor()
  assert.equal(await container.getByRole('link', { name: linkText, exact: true }).getAttribute('href'), linkAddress)
  const poster = container.getByRole('img', { name: imageDescription, exact: true })
  await poster.scrollIntoViewIfNeeded()
  await poster.evaluate(image => image.decode())
  assert.equal(await poster.evaluate(image => new URL(image.src).pathname), imagePath)
  const firstPhoto = await container.getByRole('img', { name: uploadedDescriptions[0], exact: true }).getAttribute('src')
  assert.equal(await container.getByRole('img', { name: reusedPhoto, exact: true }).getAttribute('src'), firstPhoto)
  await Promise.all(uploadedDescriptions.map(async (name, index) => {
    const image = container.getByRole('img', { name, exact: true })
    await image.scrollIntoViewIfNeeded()
    const { width, precedingText } = await image.evaluate(async element => {
      await element.decode()
      const before = document.createRange()
      before.selectNodeContents(element.closest('p'))
      before.setEndBefore(element)
      return { width: element.naturalWidth, precedingText: before.toString() }
    })
    assert.equal(width, 24)
    if (index > 0) assert.equal(precedingText, index === 1 ? 'Studio:' : 'Arrival:')
  }))
}

export async function privateImagePaths(field) {
  return Promise.all(uploadedDescriptions.map(name => field.getByRole('img', { name, exact: true }).getAttribute('src')))
}

export async function assertImagesUnavailable(context, paths) {
  if (!paths.length) return
  const reader = await context.browser().newContext({ ignoreHTTPSErrors: true })
  try {
    await Promise.all(paths.map(async path => {
      assert.ok(path.startsWith('/api/v1/content-images/'))
      assert.equal((await reader.request.get(new URL(path, origin).href)).status(), 404)
    }))
  } finally {
    await reader.close()
  }
}

export async function verifyRichPublication(context, publicPath, customField) {
  const reader = await context.browser().newContext({ javaScriptEnabled: false, ignoreHTTPSErrors: true })
  try {
    await serveWorkshopImage(reader)
    const page = await reader.newPage()
    const response = await page.goto(new URL(publicPath, origin).href)
    assert.equal(response.status(), 200)
    const article = page.getByRole('article')
    if (customField) {
      await article.locator('em').filter({ hasText: /^Bring a notebook\.$/u }).waitFor()
      assert.equal(await article.getByRole('link', { name: programmeAddress, exact: true }).getAttribute('href'), programmeAddress)
    }
    else await assertArticleContent(article)
  } finally {
    await reader.close()
  }
}

export async function formatCustomField(editor) {
  const field = editor.getByRole('textbox', { name: 'Workshop notes', exact: true })
  await field.pressSequentially('Bring a notebook.')
  await field.press('ControlOrMeta+a')
  await field.press('ControlOrMeta+i')
  await field.press('ArrowRight')
  await field.press('Enter')
  await field.press('ControlOrMeta+k')
  const link = editor.getByRole('dialog', { name: 'Link', exact: true })
  await link.getByLabel('Link address', { exact: true }).fill(programmeAddress)
  await link.getByLabel('Link text', { exact: true }).fill(programmeAddress)
  await link.getByRole('button', { name: 'Apply', exact: true }).click()
}
