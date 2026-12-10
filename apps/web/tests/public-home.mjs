import assert from 'node:assert/strict'
import { mock } from 'node:test'
import { chooseTheme, headerGeometry } from './header-preferences.mjs'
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
  const composed = await apiResponse('/api/v1/home/composition?language=fr')
  assert.equal(composed.status, 200)
  const { configured, sections } = await composed.json()
  assert.equal(configured, true)
  const feeds = sections.flatMap(section => section.blocks).filter(block => block.kind === 'feed')
  assert.deepEqual(feeds.map(block => [block.url, block.label, block.card_style]), [
    ['/fr/articles', 'Articles', 'grid'], ['/fr/events', 'Événements', 'compact'],
  ])
  const home = await documentResponse('/fr', 200)
  const heading = home.html.match(/<h1\b[^>]*>([\s\S]*?)<\/h1>/u)?.[1] ?? ''
  assert.equal(heading.replaceAll(/<!--.*?-->/gu, '').trim(), 'Bienvenue à Stepolonia')
  assert.match(home.html, /<strong>communauté<\/strong>/u)
  assert.ok(!home.html.includes('Unpublished homepage title'))
  const article = home.html.indexOf('href="/fr/articles/stage15-fr-current"')
  const event = home.html.indexOf('href="/fr/events/stage32-event"')
  assert.ok(article >= 0 && event > article, 'the published order places articles before events')
  assert.match(home.html, /<p[^>]*>[^<]*Publié en français\s*, avec un lien sûr/u)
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

export async function checkCollectionNavigation(page, base, currentPath, articleTitle) {
  const navigation = page.getByRole('navigation', { name: 'Fixture ru navigation', exact: true })
  const homeEvents = navigation.getByRole('link', { name: 'Événements', exact: true })
  const events = navigation.getByRole('link', { name: 'Fixture ru events', exact: true })
  const articles = navigation.getByRole('link', { name: 'Fixture ru articles', exact: true })
  await page.goto(`${base}/`)
  await page.waitForURL(`${base}/fr`)
  assert.equal(await navigation.locator('a[href="/fr"]').getAttribute('aria-current'), 'page')
  assert.ok(await page.getByRole('link', { name: 'Stage 3.2 Event', exact: true }).isVisible())
  assert.equal(await navigation.getByRole('link', { name: 'Articles', exact: true }).getAttribute('href'), '/fr/articles')
  await checkPublicTheme(page, homeEvents)
  await homeEvents.focus()
  assert.ok(await homeEvents.evaluate(link => link === document.activeElement && link.offsetHeight >= 44))
  await homeEvents.press('Enter')
  await page.waitForURL(`${base}/fr/events`)
  await page.getByRole('heading', { name: 'Fixture ru events', level: 1, exact: true }).waitFor()
  assert.equal(await events.getAttribute('aria-current'), 'page')
  await page.getByRole('link', { name: 'Stage 3.2 Event', exact: true }).press('Enter')
  await page.waitForURL(`${base}/fr/events/stage32-event`)
  await page.getByRole('heading', { name: 'Stage 3.2 Event', level: 1, exact: true }).and(page.locator(':focus')).waitFor()
  assert.ok(await page.locator('.site-content-language').getByText('Français', { exact: true }).isVisible())
  assert.equal(await events.getAttribute('aria-current'), 'location')
  const interrupted = page.waitForEvent('requestfailed', request => new URL(request.url()).pathname === '/api/v1/content/event')
  await page.route(/\/api\/v1\/content\/event\?/u, route => route.abort(), { times: 1 })
  await articles.click()
  await page.waitForURL(`${base}/fr/articles`)
  await interrupted
  await articles.and(page.locator('[aria-current="page"]')).waitFor()
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
  await page.getByRole('link', { name: articleTitle, exact: true }).click()
  await page.waitForURL(`${base}${currentPath}`)
  await page.getByRole('heading', { name: articleTitle, level: 1, exact: true }).waitFor()
  assert.equal(await articles.getAttribute('aria-current'), 'location')
  assert.equal(await events.getAttribute('href'), '/fr/events')
  assert.equal(await page.locator('html').getAttribute('data-public-theme'), 'dark')
  await navigation.locator('a[href="/fr"]').click()
  await page.waitForURL(`${base}/fr`)
}

async function checkPublicTheme(page, events) {
  await page.waitForFunction(() => document.querySelector('#__nuxt')?.__vue_app__?.$nuxt?.isHydrating === false)
  const background = () => page.evaluate(() => getComputedStyle(document.documentElement).backgroundColor)
  await page.emulateMedia({ colorScheme: 'light' })
  const light = await background()
  await page.emulateMedia({ colorScheme: 'dark' })
  const dark = await background()
  assert.notEqual(light, dark)
  const viewports = [[1440, 900], [768, 1024], [390, 844], [320, 844]]
  const checkLayout = () => viewports.reduce(async (previous, [width, height]) => {
    await previous
    await page.setViewportSize({ width, height })
    await headerGeometry(page)
    assert.ok(await events.isVisible())
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
  }, Promise.resolve())
  await chooseTheme(page, 'light')
  await page.waitForFunction(() => document.documentElement.dataset.publicTheme === 'light')
  assert.equal(await background(), light)
  await checkLayout()
  await chooseTheme(page, 'dark')
  await page.waitForFunction(() => document.documentElement.dataset.publicTheme === 'dark')
  await page.emulateMedia({ colorScheme: 'light' })
  await page.reload()
  assert.equal(await page.getByTestId('theme-switcher').locator('summary').getAttribute('data-current-theme'), 'dark')
  assert.equal(await background(), dark)
  await checkLayout()
}
