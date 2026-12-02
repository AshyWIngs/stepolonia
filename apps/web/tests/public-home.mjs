import assert from 'node:assert/strict'
import { mock } from 'node:test'
import { localDate } from '../app/utils/formatting.ts'

function checkKazakhClock() {
  const date = new Date(2026, 11, 2, 0, 15, 0)
  const format = () => localDate(date.toISOString(), 'kk-KZ', 'medium')
  const nativeParts = Intl.DateTimeFormat.prototype.formatToParts
  const incompleteICU = mock.method(Intl.DateTimeFormat.prototype, 'formatToParts', function (value) {
    const parts = nativeParts.call(this, value)
    return this.resolvedOptions().dateStyle === 'medium'
      ? parts.map(part => part.type === 'month' ? { ...part, value: 'M12' } : part)
      : parts
  })
  try {
    assert.doesNotMatch(format(), /M12|GMT|UTC/u)
    assert.match(format(), /00:15:00/u)
  }
  finally { incompleteICU.mock.restore() }
}

export async function checkPublicHome(apiResponse, documentResponse) {
  const authored = await apiResponse('/api/v1/home-intro?language=fr')
  assert.equal(authored.status, 200)
  assert.deepEqual(await authored.json(), {
    intro: { title: 'Bienvenue à Stepolonia', body: 'Notre **communauté** en France.' },
    section_order: 'articles_first',
  })
  const empty = await apiResponse('/api/v1/home-intro?language=en')
  assert.equal(empty.status, 200)
  assert.deepEqual(await empty.json(), { intro: null, section_order: 'events_first' })
  const unavailable = await Promise.all(['pl', 'de'].map(locale => apiResponse(`/api/v1/home-intro?language=${locale}`)))
  for (const response of unavailable) assert.equal(response.status, 404)
  const home = await documentResponse('/fr', 200)
  assert.match(home.html, /<h1[^>]*>Bienvenue à Stepolonia<\/h1>/u)
  assert.match(home.html, /<strong>communauté<\/strong>/u)
  assert.ok(!home.html.includes('Unpublished homepage title'))
  const article = home.html.indexOf('/fr/articles/stage15-fr-current')
  const event = home.html.indexOf('/fr/events/stage32-event')
  assert.ok(article >= 0 && event > article, 'the published order places articles before events')
  assert.match(home.html, /<time\b[^>]*\bdatetime="2027-05-03T15:00:00Z"/u)
  assert.ok(!home.html.includes('private-event-secret'))
}

export async function checkPublicationFilterFocus(page, base) {
  const path = `${base}/fr/articles`
  const waitForResults = () => page.waitForFunction(() => document.activeElement?.matches('h1[tabindex="-1"]'))
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto(path)
  const start = page.locator('input[type="datetime-local"]').first()
  checkKazakhClock()
  await start.fill('2026-07-01T00:15')
  assert.doesNotMatch(await page.locator('form.publication-filter').innerText(), /Europe\/Warsaw|GMT|UTC/u)
  assert.doesNotMatch(await page.locator('.publication-details time').first().innerText(), /GMT|UTC/u)
  await page.getByRole('button', { name: 'Fixture ru publication_filter', exact: true }).press('Enter')
  await page.waitForURL(url => url.searchParams.get('published_from') === '2026-06-30T22:15:00.000Z')
  await waitForResults()
  await page.waitForFunction(() => document.querySelector('input[type="datetime-local"]')?.value === '2026-07-01T00:15')
  await page.getByRole('button', { name: 'Fixture ru publication_reset', exact: true }).press('Enter')
  await page.waitForURL(path)
  await waitForResults()
  await page.getByRole('combobox', { name: 'Fixture ru publication_sort', exact: true }).selectOption('oldest')
  await page.getByRole('button', { name: 'Fixture ru publication_filter', exact: true }).press('Enter')
  await page.waitForURL(`${path}?publication_order=oldest`)
  await waitForResults()
  await page.getByRole('button', { name: 'Fixture ru publication_reset', exact: true }).press('Enter')
  await page.waitForURL(path)
  await waitForResults()
}
