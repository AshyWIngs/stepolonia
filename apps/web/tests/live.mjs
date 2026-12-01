import assert from 'node:assert/strict'
import { get } from 'node:http'
import process from 'node:process'
import { chromium } from 'playwright'
import { assertStablePreferences, chooseTheme, headerGeometry } from './header-preferences.mjs'

const mode = process.argv[2] ?? '--published'
const endpoint = new URL(process.env.STAGE14_API_URL)
assert.equal(endpoint.protocol, 'http:')
assert.equal(endpoint.hostname, '127.0.0.1')
const port = Number(endpoint.port)
assert.ok(Number.isInteger(port) && port > 0 && port <= 65535)
const base = `http://127.0.0.1:${port}`
const currentPath = '/fr/articles/stage15-fr-current'
const oldPath = '/fr/articles/stage15-fr-first'
const articleTitle = 'Bonjour de Stepolonia'
const seoOrigin = process.env.STAGE23_ORIGIN ?? ''

// The standalone SDK scenario supports Go HTTP tests without Nuxt.
if (['--published', '--unavailable', '--restored'].includes(mode)) await import('../../../packages/sdk/tests/live.mjs')

async function documentResponse(path, status, headers) {
  // Connect to the harness loopback port without following Location.
  // Request the SSR document explicitly because Nitro also serves JSON errors.
  const incoming = await new Promise((resolve, reject) => {
    // Allow the five-second API timeout and subsequent error page rendering.
    get({ hostname: '127.0.0.1', port, path, headers: { Accept: 'text/html', ...headers }, signal: AbortSignal.timeout(15000) }, resolve).on('error', reject)
  })
  const chunks = []
  for await (const chunk of incoming) chunks.push(chunk)
  const response = new Response(Buffer.concat(chunks), { status: incoming.statusCode, headers: incoming.headers })
  const html = await response.text()
  assert.equal(response.status, status, `SSR ${path}: ${response.status}, expected ${status}`)
  assert.match(response.headers.get('x-robots-tag') ?? '', /noindex/u)
  for (const privateDetail of ['api:8080', 'postgres://', 'db_owner_password', 'stage12_owner', 'stage21-private-token']) {
    assert.ok(!html.includes(privateDetail), `Private SSR detail leaked: ${privateDetail}`)
  }
  if (status !== 200) assertSeoHTML(html, [], status >= 400)
  return { response, html }
}

function publishedHTML(html) {
  const article = html.match(/<article\b[^>]*>([\s\S]*?)<\/article>/u)?.[1]
  assert.ok(article, 'Published article must be present in server HTML')
  assert.ok(article.includes(articleTitle))
  assert.match(article, /<strong>en français<\/strong>/u)
  assert.ok(!/<(?:script|img|iframe)\b/iu.test(article))
  assert.match(html, /<html\b[^>]*\blang="ru"/u)
  assert.match(html, /<article\b[^>]*\blang="fr"[^>]*\bdir="ltr"/u)
  assertSeoHTML(html, seoOrigin ? articleSeo(seoOrigin) : [])
}

async function checkSSR() {
  const home = await documentResponse('/fr', 200)
  assert.ok(home.html.includes('/fr/events/stage32-event') && home.html.includes(currentPath))
  assert.match(home.html, /<time\b[^>]*\bdatetime="2027-05-03T15:00:00Z"/u)
  assert.ok(!home.html.includes('private-event-secret'))
  const event = await documentResponse('/fr/events/stage32-event', 200)
  assert.ok(event.html.includes('Stage 3.2 Event'))
  assert.match(event.html, /aria-hidden="true"[^>]+data-current-language="fr"/u)
  assert.ok(!event.html.includes('data-testid="language-switcher"'))
  assert.ok(event.html.includes('>À la une</dt>'))
  const eventFields = event.html.replaceAll('<!--[-->', '').replaceAll('<!--]-->', '')
  assert.match(eventFields, /data-field="featured"[^>]*>Fixture ru common\.yes</u)
  assert.doesNotMatch(eventFields, /\badmin\.[a-z_]+/u)
  assert.ok(event.html.includes('>Prix</dt>'))
  assert.match(eventFields, /data-field="price"[^>]*>123[\u00a0\u202f]456[\u00a0\u202f]789[\u00a0\u202f]012,123456</u)
  assert.ok(!event.html.includes('private-event-secret'))
  assert.ok(!event.html.includes('Private event label marker'))
  assert.ok(!event.html.includes('Event price help marker'))
  const eventList = await documentResponse('/fr/events', 200)
  assert.ok(eventList.html.includes('/fr/events/stage32-event'))
  await documentResponse('/fr/arbitrary/stage32-event', 404)
  await documentResponse('/fr/articles?page=502', 400)
  const listed = await documentResponse('/fr/articles', 200)
  assert.ok(listed.html.includes(articleTitle))
  assert.match(listed.html, /<a\b[^>]*href="\/fr\/events"[^>]*>Fixture ru events<\/a>/u)
  const { html, response } = await documentResponse(currentPath, 200, {
    Host: 'untrusted.invalid', 'X-Forwarded-Host': 'untrusted.invalid',
    Cookie: 'stage21_private=stage21-private-token', Authorization: 'Bearer stage21-private-token',
  })
  publishedHTML(html)
  assert.match(response.headers.get('cache-control') ?? '', /no-store/u)
  const redirect = await documentResponse(oldPath, 301)
  assert.equal(redirect.response.headers.get('location'), currentPath)
  const target = await documentResponse(redirect.response.headers.get('location'), 200)
  publishedHTML(target.html)
  const missingPages = await Promise.all(['/pl/articles', '/de/articles', '/zz/articles', '/en/articles/stage15-fr-current',
    '/kk/articles/http-private', '/kk/articles/http-first', '/kk/articles/http-final'].map(path => documentResponse(path, 404)))
  for (const missing of missingPages) assert.ok(!missing.html.includes('Title http-private'))
  await documentResponse('/fr/articles/invalid_slug', 400)
  const empty = await documentResponse('/en/articles', 200)
  assert.ok(empty.html.includes('Fixture en empty'))
  const links = html.match(/data-language="[^"]+"/gu) ?? []
  assert.deepEqual(links, ['data-language="ru"'])
  assert.ok(html.includes('/ru/articles/stage22-ru-current'))
  for (const hiddenSlug of ['stage22-ru-first', 'stage22-ru-draft', 'stage22-kk-private', 'stage22-pl-hidden']) {
    assert.ok(!html.includes(hiddenSlug), `Hidden or obsolete translation link: ${hiddenSlug}`)
  }
}

async function checkBrowser() {
  const browser = await chromium.launch({ headless: true })
  try {
    const context = await browser.newContext({ locale: 'fr-FR', viewport: { width: 1280, height: 900 } })
    await context.addCookies([{ name: 'stage21_private', value: 'browser-private', url: base }])
    const page = await context.newPage()
    const errors = []
    const apiHeaders = []
    page.on('pageerror', error => errors.push(error.message))
    page.on('dialog', dialog => {
      errors.push('Unexpected script dialog')
      dialog.dismiss().catch(error => errors.push(error.message))
    })
    page.on('request', request => {
      if (new URL(request.url()).pathname.startsWith('/api/v1/')) apiHeaders.push(request.allHeaders())
    })
    await page.goto(`${base}/fr/articles`)
    await page.waitForLoadState('networkidle')
    await page.evaluate(() => { window.__stage21Navigation = 'client-document' })
    await page.locator(`a[href="${currentPath}"]`).first().click()
    await page.waitForURL(`${base}${currentPath}`)
    await page.getByRole('heading', { name: articleTitle, level: 1, exact: true }).waitFor()
    assert.equal(await page.evaluate(() => window.__stage21Navigation), 'client-document')
    await safeBrowserArticle(page)
    const redirectResponse = page.waitForResponse(response =>
      new URL(response.url()).pathname === oldPath && response.request().isNavigationRequest())
    // Use Vue Router to navigate to the historical URL even though the current
    // list no longer links to it.
    await page.evaluate(path => document.querySelector('#__nuxt').__vue_app__.config.globalProperties.$router.push(path), oldPath)
      .catch(error => { if (!error.message.includes('Execution context was destroyed')) throw error })
    const redirected = await redirectResponse
    assert.equal(redirected.status(), 301)
    assert.equal(redirected.headers().location, currentPath)
    await page.waitForURL(`${base}${currentPath}`)
    await page.waitForLoadState('networkidle')
    await page.getByRole('heading', { name: articleTitle, level: 1, exact: true }).waitFor()
    await safeBrowserArticle(page)
    assert.ok(apiHeaders.length > 0)
    for (const headers of await Promise.all(apiHeaders)) {
      assert.equal(headers.cookie, undefined)
      assert.equal(headers.authorization, undefined)
    }
    assert.deepEqual(errors, [])
    await page.setViewportSize({ width: 390, height: 844 })
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
    await page.screenshot({ path: 'reports/ssr-preview.png', fullPage: true })
    const discoveryPage = await context.newPage()
    discoveryPage.on('pageerror', error => errors.push(error.message))
    await checkCollectionNavigation(discoveryPage)
    assert.deepEqual(errors, [])
  }
  finally {
    await browser.close()
  }
}

async function checkCollectionNavigation(page) {
  const navigation = page.getByRole('navigation', { name: 'Fixture ru navigation', exact: true })
  const events = navigation.getByRole('link', { name: 'Fixture ru events', exact: true })
  const articles = navigation.getByRole('link', { name: 'Fixture ru articles', exact: true })
  await page.goto(`${base}/`)
  await page.waitForURL(`${base}/fr`)
  assert.equal(await navigation.locator('a[href="/fr"]').getAttribute('aria-current'), 'page')
  assert.ok(await page.getByRole('link', { name: 'Stage 3.2 Event', exact: true }).isVisible())
  await checkPublicTheme(page, events)
  await events.focus()
  assert.ok(await events.evaluate(link => link === document.activeElement && link.offsetHeight >= 44))
  await events.press('Enter')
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

async function safeBrowserArticle(page) {
  await browserSeo(page, seoOrigin ? articleSeo(seoOrigin) : [])
  assert.equal(await page.evaluate(() => window.__stepoloniaXss), undefined)
  assert.equal(await page.locator('article script, article img, article iframe, article [onclick], article [onerror]').count(), 0)
  const links = await page.locator('article a').evaluateAll(elements => elements.map(element => element.getAttribute('href')))
  assert.ok(links.every(href => !/^(?:javascript|data|vbscript|file):/iu.test(href ?? '')))
  assert.equal(await page.locator('html').getAttribute('lang'), 'ru')
  assert.equal(await page.locator('article').getAttribute('lang'), 'fr')
}

async function entryRedirect(origin, headers, language, signal = AbortSignal.timeout(5000)) {
  const target = new URL(origin)
  const entryPort = Number(target.port)
  assert.equal(target.protocol, 'http:')
  assert.equal(target.hostname, '127.0.0.1')
  assert.ok(Number.isInteger(entryPort) && entryPort > 0 && entryPort <= 65535)
  const response = await new Promise((resolve, reject) => {
    get({ hostname: '127.0.0.1', port: entryPort, path: '/', headers, signal }, resolve).on('error', reject)
  })
  response.resume()
  assert.ok([302, 307].includes(response.statusCode), `Entry redirect: ${response.statusCode}`)
  assert.equal(new URL(response.headers.location, origin).pathname, `/${language}`)
  assert.match(response.headers['cache-control'] ?? '', /no-store/u)
}

async function checkLanguageSelection() {
  await Promise.all([
    entryRedirect(base, { 'Accept-Language': 'fr-CA,fr;q=0.9,en;q=0.8' }, 'fr'),
    entryRedirect(base, { 'Accept-Language': 'ru;q=0.1,en;q=0.9' }, 'en'),
    entryRedirect(base, { 'Accept-Language': 'fr;q=0.8,en;q=0.8' }, 'fr'),
    entryRedirect(base, { 'Accept-Language': 'en;q=0,*;q=0.9' }, 'ru'),
    entryRedirect(base, { 'Accept-Language': 'zz' }, 'ru'),
    entryRedirect(base, { 'Accept-Language': 'en;q=2,fr;q=0.8' }, 'fr'),
    entryRedirect(base, { 'Accept-Language': 'en-US;q=1,*;q=0' }, 'en'),
    entryRedirect(base, { 'Accept-Language': 'ru;q=0.1,*;q=0.8' }, 'en'),
    entryRedirect(base, { Cookie: 'sp_content_language=pl', 'Accept-Language': 'en' }, 'en'),
    entryRedirect(base, { Cookie: 'sp_content_language=fr', 'Accept-Language': 'en' }, 'fr'),
    // A size-limited header must not trigger repeated full scans of preferences.
    entryRedirect(base, { 'Accept-Language': `en;q=0,fr;q=0,kk;q=0,ru;q=0${',*'.repeat(7500)}` }, 'ru', AbortSignal.timeout(2000)),
  ])
  const direct = await documentResponse(currentPath, 200, {
    'Accept-Language': 'en', Cookie: 'sp_content_language=en',
  })
  publishedHTML(direct.html)
}

async function selectContentLanguage(page, language) {
  // SSR markup is clickable before Nuxt installs the cookie click handler.
  await page.waitForFunction(() => document.querySelector('#__nuxt')?.__vue_app__?.$nuxt?.isHydrating === false)
  const switcher = page.getByTestId('language-switcher')
  await switcher.locator('summary').press('Enter')
  await switcher.locator(`a[data-language="${language}"]`).click()
  await page.waitForFunction(language => document.cookie.split(';').some(cookie => cookie.trim() === `sp_content_language=${language}`), language)
}

async function holdRequest(page, pattern) {
  const releaseRequest = Promise.withResolvers()
  let first = true
  await page.route(pattern, async route => {
    if (first) {
      first = false
      await releaseRequest.promise
    }
    await route.continue()
  })
  return {
    pending: page.waitForRequest(pattern, { timeout: 10000 }),
    release: releaseRequest.resolve,
  }
}

async function checkPendingLanguageChange(page) {
  await page.goto(`${base}/fr/articles`)
  const heading = page.getByRole('heading', { level: 1 })
  const previousHeading = await heading.textContent()
  const languages = await holdRequest(page, '**/api/v1/languages')
  const change = selectContentLanguage(page, 'en')
  try {
    await Promise.all([languages.pending, change])
    assert.equal(await heading.textContent(), previousHeading)
    assert.equal(await page.locator('html').getAttribute('lang'), 'ru')
    assert.equal(await page.getByTestId('language-switcher').locator('summary').getAttribute('data-current-language'), 'fr')

    const catalog = await holdRequest(page, '**/api/v1/site?lang=ru')
    try {
      await Promise.all([catalog.pending, selectContentLanguage(page, 'ru')])
      languages.release()
      await page.getByRole('heading', { name: 'Fixture en articles', level: 1, exact: true }).waitFor({ timeout: 10000 })
      await page.waitForFunction(() => document.documentElement.lang === 'en')
      assert.equal(await page.getByRole('heading', { name: '503', level: 1, exact: true }).count(), 0)
    }
    finally {
      catalog.release()
    }
  }
  finally {
    languages.release()
    await page.unrouteAll({ behavior: 'wait' })
  }
  await page.waitForURL(`${base}/ru/articles`)
  await page.waitForFunction(() => document.documentElement.lang === 'ru' &&
    document.querySelector('summary[data-current-language="ru"]'))
  assert.equal(await heading.textContent(), previousHeading)
  await selectContentLanguage(page, 'en')
  await page.waitForURL(`${base}/en/articles`)
  await page.waitForFunction(() => document.documentElement.lang === 'en' &&
    document.querySelector('summary[data-current-language="en"]'))
}

async function checkTranslatedDetail(page) {
  await page.goto(`${base}/fr/articles`)
  await page.waitForLoadState('networkidle')
  await page.evaluate(() => { window.__stage22Navigation = 'same-document' })
  await page.locator(`a[href="${currentPath}"]`).first().click()
  await page.waitForURL(`${base}${currentPath}`)
  await page.getByRole('heading', { name: articleTitle, level: 1, exact: true }).waitFor()
  const switcher = page.getByTestId('language-switcher')
  const summary = switcher.locator('summary')
  assert.equal(await summary.getAttribute('data-current-language'), 'fr')
  const detailGeometry = await headerGeometry(page)
  await summary.press('Enter')
  const russian = switcher.getByRole('link', { name: 'Русский', exact: true })
  assert.equal(await russian.getAttribute('href'), '/ru/articles/stage22-ru-current')
  assert.equal(await russian.getAttribute('hreflang'), 'ru')
  await russian.press('Escape')
  assert.equal(await switcher.getAttribute('open'), null)
  assert.ok(await summary.evaluate(element => element === document.activeElement))
  await summary.press('Enter')
  await russian.press('Enter')
  await page.waitForURL(`${base}/ru/articles/stage22-ru-current`)
  await page.getByRole('heading', { name: 'Title stage22-ru-current', exact: true }).waitFor()
  await page.waitForFunction(() => document.activeElement?.matches('[data-current-theme]:focus-visible'))
  assert.ok(await page.evaluate(() => document.cookie.split(';').some(cookie => cookie.trim() === 'sp_content_language=ru')))
  assertStablePreferences(detailGeometry, await headerGeometry(page))
  assert.equal(await page.evaluate(() => window.__stage22Navigation), 'same-document')
  assert.equal(await page.locator('html').getAttribute('lang'), 'ru')
  assert.equal(await page.locator('article').getAttribute('lang'), 'ru')
}

async function checkLanguageFocusAfterHistoryNavigation(page) {
  const source = `${base}/fr/articles`
  const target = `${base}/en/articles`
  await page.goto(source)
  await page.waitForFunction(() => document.querySelector('#__nuxt')?.__vue_app__?.$nuxt?.isHydrating === false)
  const language = page.getByTestId('language-switcher')
  const summary = language.locator('summary')
  const english = language.locator('a[data-language="en"]')
  await summary.press('Enter')
  await english.waitFor()
  const listing = await holdRequest(page, '**/api/v1/languages')
  try {
    await Promise.all([listing.pending, page.waitForURL(target), english.press('Enter')])
    assert.equal(await summary.getAttribute('data-current-language'), 'fr')

    const returning = await holdRequest(page, '**/api/v1/site?lang=fr')
    try {
      await Promise.all([page.goBack(), page.waitForURL(source), returning.pending])
      await Promise.all([page.goForward(), page.waitForURL(target)])
    } finally {
      returning.release()
    }
  } finally {
    listing.release()
    await page.unrouteAll({ behavior: 'wait' })
  }
  await page.waitForFunction(() => document.documentElement.lang === 'en' &&
    document.querySelector('summary[data-current-language="en"]'))
  assert.ok(await page.evaluate(() => !document.activeElement?.closest('.site-preferences')))
}

async function checkLanguageBrowser() {
  const browser = await chromium.launch({ headless: true })
  try {
    const context = await browser.newContext({ locale: 'en-US' })
    const page = await context.newPage()
    const errors = []
    page.on('pageerror', error => errors.push(error.message))
    page.on('console', message => {
      if (/hydration/i.test(message.text())) errors.push(message.text())
    })
    await checkTranslatedDetail(page)
    await checkLanguageFocusAfterHistoryNavigation(page)
    await checkPendingLanguageChange(page)
    await selectContentLanguage(page, 'en')
    await page.reload()
    assert.equal(await page.locator('html').getAttribute('lang'), 'en')
    const saved = (await context.cookies()).find(cookie => cookie.name === 'sp_content_language')
    assert.ok(saved)
    assert.equal(saved.value, 'en')
    assert.equal(saved.domain, '127.0.0.1')
    assert.equal(saved.path, '/')
    assert.equal(saved.sameSite, 'Lax')
    assert.equal(saved.secure, false)
    assert.ok(saved.expires > Date.now() / 1000 + 86400)
    // Transfer only persistent user cookies to the new browser context.
    const resumed = await browser.newContext({ locale: 'ru-RU', storageState: await context.storageState() })
    const resumedPage = await resumed.newPage()
    await resumedPage.goto(`${base}/`)
    await resumedPage.waitForURL(`${base}/en`)
    await resumedPage.goto(`${base}${currentPath}`)
    await resumedPage.getByRole('heading', { name: articleTitle, exact: true }).waitFor()
    assert.equal(await resumedPage.locator('html').getAttribute('lang'), 'ru')
    assert.deepEqual(errors, [])
  }
  finally {
    await browser.close()
  }
}

async function checkOtherInstallation() {
  const second = new URL(process.env.STAGE22_SECOND_URL)
  assert.equal(second.protocol, 'http:')
  assert.equal(second.hostname, '127.0.0.1')
  assert.ok(Number(second.port) > 0 && Number(second.port) <= 65535)
  const origin = second.origin
  await Promise.all([
    entryRedirect(origin, { 'Accept-Language': 'pl-PL,pl;q=0.9,en;q=0.8' }, 'pl'),
    entryRedirect(origin, { 'Accept-Language': 'zz' }, 'pl'),
    entryRedirect(origin, { 'Accept-Language': 'pl;q=0,en;q=0.8' }, 'en'),
    entryRedirect(origin, { 'Accept-Language': 'pl;q=0,*;q=0.9' }, 'en'),
    entryRedirect(origin, { 'Accept-Language': '*' }, 'pl'),
  ])
  const absent = await fetch(`${origin}${currentPath}`)
  assert.equal(absent.status, 404)
  assert.ok(!(await absent.text()).includes(articleTitle))
  const fallback = await fetch(`${origin}/fr/articles`)
  assert.equal(fallback.status, 200)
  assert.match(await fallback.text(), /<html\b[^>]*\blang="en"/u)
  const browser = await chromium.launch({ headless: true })
  try {
    const context = await browser.newContext({ locale: 'ja-JP' })
    await context.addCookies([{ name: 'sp_content_language', value: 'en', url: base }])
    const page = await context.newPage()
    const otherHost = new URL(origin)
    otherHost.hostname = 'localhost'
    await page.goto(otherHost.href)
    await page.waitForURL(`${otherHost.origin}/pl`)
    assert.equal(await page.locator('html').getAttribute('lang'), 'pl')
    assert.ok(!(await page.content()).includes(articleTitle))
    const navigation = page.getByRole('navigation', { name: 'Fixture pl navigation', exact: true })
    assert.equal(await navigation.getByRole('link', { name: 'Fixture pl articles', exact: true }).count(), 1)
    assert.equal(await navigation.locator('a[href="/pl/events"]').count(), 0)
    assert.equal(await page.getByTestId('language-switcher').locator('a[data-language="fr"]').count(), 0)
    await selectContentLanguage(page, 'pl')
    const saved = await context.cookies()
    assert.equal(saved.find(cookie => cookie.domain === 'localhost')?.value, 'pl')
    assert.equal(saved.find(cookie => cookie.domain === '127.0.0.1')?.value, 'en')
    await page.goto(`${base}/`)
    await page.waitForURL(`${base}/en`)
  }
  finally {
    await browser.close()
  }
}


function articleSeo(origin) {
  return [
    ['canonical', '', `${origin}${currentPath}`],
    ['alternate', 'fr', `${origin}${currentPath}`],
    ['alternate', 'ru', `${origin}/ru/articles/stage22-ru-current`],
  ]
}

function listSeo(origin, language, languages, page = 1) {
  const path = `${origin}/${language}/articles`
  const canonical = page > 1 ? `${path}?page=${page}` : path
  return [
    ['canonical', '', canonical],
    ...(page === 1 ? languages.map(code => ['alternate', code, `${origin}/${code}/articles`]) : []),
  ]
}

function sortedSeoLinks(links) {
  return links.toSorted((left, right) => JSON.stringify(left).localeCompare(JSON.stringify(right)))
}

function linkAttribute(tag, name) {
  const marker = ` ${name}="`
  const start = tag.indexOf(marker)
  if (start === -1) return ''
  const valueStart = start + marker.length
  const end = tag.indexOf('"', valueStart)
  return end === -1 ? '' : tag.slice(valueStart, end)
}

function assertSeoHTML(html, expected, robots = true) {
  const links = [...html.matchAll(/<link\b[^>]*>/gu)].map(([tag]) => {
    return ['rel', 'hreflang', 'href'].map(name => linkAttribute(tag, name))
  }).filter(([rel]) => ['canonical', 'alternate'].includes(rel))
  assert.deepEqual(sortedSeoLinks(links), sortedSeoLinks(expected))
  if (robots) assert.match(html, /<meta\b[^>]*name="robots"[^>]*content="noindex, nofollow"/u)
}

async function browserSeo(page, expected) {
  await page.waitForLoadState('networkidle')
  // The router can finish navigation before Nuxt Suspense resolves and head updates.
  try {
    await page.waitForFunction(expected => {
      const links = [...document.querySelectorAll('head link[rel="canonical"], head link[rel="alternate"]')]
        .map(element => [element.rel, element.hreflang ?? '', element.href])
      const compare = (left, right) => JSON.stringify(left).localeCompare(JSON.stringify(right))
      return JSON.stringify(links.toSorted(compare)) === JSON.stringify(expected.toSorted(compare))
    }, expected, { timeout: 10000 })
  }
  catch (error) {
    console.error('SEO navigation state:', await page.evaluate(() => ({
      path: location.pathname + location.search,
      language: document.querySelector('article')?.getAttribute('lang'),
      title: document.querySelector('h1')?.textContent,
      links: [...document.querySelectorAll('head link[rel="canonical"], head link[rel="alternate"]')]
        .map(element => [element.rel, element.hreflang, element.href]),
    })))
    throw error
  }
  const links = await page.locator('head link[rel="canonical"], head link[rel="alternate"]').evaluateAll(elements =>
    elements.map(element => [element.rel, element.hreflang ?? '', element.href]))
  assert.deepEqual(sortedSeoLinks(links), sortedSeoLinks(expected))
}

async function routeTo(page, path) {
  await page.evaluate(path => document.querySelector('#__nuxt').__vue_app__.config.globalProperties.$router.push(path), path)
  await page.waitForURL(`${new URL(page.url()).origin}${path}`)
  await page.waitForLoadState('networkidle')
}

async function checkSeo() {
  const languages = ['en', 'fr', 'kk', 'ru']
  await Promise.all([
    [`${currentPath}?page=2&utm=ignored`, articleSeo(seoOrigin)],
    ['/ru/articles/stage22-ru-current', articleSeo(seoOrigin).map(link => link[0] === 'canonical' ? ['canonical', '', `${seoOrigin}/ru/articles/stage22-ru-current`] : link)],
    ['/fr/articles?page=1&utm=ignored', listSeo(seoOrigin, 'fr', languages)],
    ['/fr/articles?page=2', listSeo(seoOrigin, 'fr', languages, 2)],
    ['/fr/articles?page=3', listSeo(seoOrigin, 'fr', languages, 3)],
    ['/en/articles', listSeo(seoOrigin, 'en', languages)],
  ].map(async ([path, expected]) => assertSeoHTML((await documentResponse(path, 200, {
    Host: 'attacker.invalid', Forwarded: 'host=attacker.invalid;proto=http',
    'X-Forwarded-Host': 'attacker.invalid', 'X-Forwarded-Proto': 'http',
  })).html, expected)))
  await Promise.all(['page=0', 'page=-1', 'page=1.5', 'page=01', 'page=1&page=2', 'page'].map(query => documentResponse(`/fr/articles?${query}`, 400)))
  await checkSSR()
  const other = await fetch(`${process.env.STAGE22_SECOND_URL}/fr/articles`)
  assert.equal(other.status, 200)
  const otherHTML = await other.text()
  assertSeoHTML(otherHTML, listSeo(process.env.STAGE23_SECOND_ORIGIN, 'fr', ['en', 'fr', 'pl']))
  assert.ok(!otherHTML.includes('stage15-fr-current'))
  const browser = await chromium.launch({ headless: true })
  try {
    const page = await browser.newPage()
    const errors = []
    page.on('console', message => { if (/hydration/iu.test(message.text())) errors.push(message.text()) })
    page.on('pageerror', error => errors.push(error.message))
    await page.goto(`${base}${currentPath}`)
    await browserSeo(page, articleSeo(seoOrigin))
    await routeTo(page, '/ru/articles/stage22-ru-current')
    await browserSeo(page, articleSeo(seoOrigin).map(link => link[0] === 'canonical' ? ['canonical', '', `${seoOrigin}/ru/articles/stage22-ru-current`] : link))
    await routeTo(page, '/fr/articles')
    await browserSeo(page, listSeo(seoOrigin, 'fr', languages))
    await routeTo(page, '/fr/articles?page=2')
    await browserSeo(page, listSeo(seoOrigin, 'fr', languages, 2))
    await page.goBack()
    await browserSeo(page, listSeo(seoOrigin, 'fr', languages))
    await page.goForward()
    await browserSeo(page, listSeo(seoOrigin, 'fr', languages, 2))
    await routeTo(page, currentPath)
    await browserSeo(page, articleSeo(seoOrigin))
    await routeTo(page, '/fr/articles/missing-seo')
    await page.getByRole('heading', { level: 1 }).waitFor()
    await browserSeo(page, [])
    await page.goto(`${base}${oldPath}`)
    await browserSeo(page, articleSeo(seoOrigin))
    await routeTo(page, '/fr/articles?page=0')
    await browserSeo(page, [])
    await page.goto(`${base}${currentPath}`)
    await browserSeo(page, articleSeo(seoOrigin))
    // Abort the browser API request to check head cleanup on a client-side 503.
    // The harness tests actual API and database shutdown in separate recovery scenarios.
    await page.route('**/api/v1/content/**', route => route.abort('connectionrefused'))
    await routeTo(page, '/ru/articles/stage22-ru-current')
    await browserSeo(page, [])
    await page.unroute('**/api/v1/content/**')
    await page.goto(`${base}${currentPath}`)
    await browserSeo(page, articleSeo(seoOrigin))
    assert.deepEqual(errors, [])
  }
  finally { await browser.close() }
  await checkBrowser()
}

async function checkSeoFixtures() {
  if (mode === '--seo-rejected-origin') {
    assertSeoHTML((await documentResponse('/fr/articles', 200)).html, [])
    assertSeoHTML((await documentResponse('/fr/articles/seo-fixture-21', 200)).html, [])
    return
  }
  if (mode === '--seo-unsupported') {
    assertSeoHTML((await documentResponse('/fr/articles', 200)).html, [['canonical', '', `${seoOrigin}/fr/articles`]])
    await Promise.all(['fr', 'qaa'].map(async (code) => {
      assertSeoHTML((await documentResponse(`/${code}/articles/seo-fixture-21`, 200)).html,
        [['canonical', '', `${seoOrigin}/${code}/articles/seo-fixture-21`]])
    }))
    return
  }
  assertSeoHTML((await documentResponse('/fr/articles', 200)).html,
    listSeo(seoOrigin, 'fr', ['en', 'en-us', 'fr', 'pl', 'zh-hans-cn']))
  await Promise.all(['en-us', 'zh-hans-cn'].map(async (code) => {
    assertSeoHTML((await documentResponse(`/${code}/articles`, 200)).html,
      listSeo(seoOrigin, code, ['en', 'en-us', 'fr', 'pl', 'zh-hans-cn']))
  }))
  const secondPage = await documentResponse('/fr/articles?page=2&utm=x', 200)
  assert.ok(secondPage.html.includes('SEO fixture'))
  assertSeoHTML(secondPage.html, listSeo(seoOrigin, 'fr', [], 2))
  const empty = await documentResponse('/fr/articles?page=3', 200)
  assert.ok(!empty.html.includes('<article'))
  assertSeoHTML(empty.html, listSeo(seoOrigin, 'fr', [], 3))
  const article = await documentResponse('/fr/articles/seo-fixture-21', 200)
  assertSeoHTML(article.html, [['canonical', '', `${seoOrigin}/fr/articles/seo-fixture-21`],
    ['alternate', 'fr', `${seoOrigin}/fr/articles/seo-fixture-21`]])
}

if (mode === '--seo') {
  await checkSeo()
  console.log('PASS: SSR SEO, reciprocal translations, two origins, pagination, navigation and errors')
}
else if (mode.startsWith('--seo-')) {
  await checkSeoFixtures()
  console.log(`PASS: ${mode}`)
}
else if (mode === '--localization') {
  await checkLanguageSelection()
  await checkLanguageBrowser()
  await checkOtherInstallation()
  console.log('PASS: language negotiation, published translations, persistent choice, SSR/hydration and installation isolation')
}
else if (['--site-republished', '--site-draft'].includes(mode)) {
  const { html } = await documentResponse('/en/articles', 200)
  assert.ok(html.includes('Fixture updated'))
  assert.ok(html.includes('Fixture updated en articles'))
  assert.ok(html.includes('Fixture updated en empty @ | &lt;b&gt;literal&lt;/b&gt;'))
  const browser = await chromium.launch({ headless: true })
  try {
    const page = await browser.newPage()
    await page.goto(`${base}/en/articles`)
    await page.getByText('Fixture updated en empty @ | <b>literal</b>', { exact: true }).waitFor()
    assert.equal(await page.locator('section p b').count(), 0)
  }
  finally { await browser.close() }
  assert.ok(!html.includes('Private draft'))
  const dynamic = await documentResponse('/fr/articles', 200)
  assert.match(dynamic.html, /<html\b[^>]*\blang="fr"/u)
  assert.ok(dynamic.html.includes('Fixture updated fr articles'))
  await entryRedirect(base, { 'Accept-Language': 'zz' }, 'en')
  console.log('PASS: published settings and messages update without frontend restart; drafts stay private')
}
else if (mode === '--site-default') {
  await entryRedirect(base, { 'Accept-Language': 'zz' }, process.env.STAGE22_DEFAULT)
  console.log('PASS: runtime installation default')
}
else if (mode === '--config-unavailable') {
  const { html } = await documentResponse('/', 503)
  assert.ok(html.includes('>503<'))
  assert.ok(!html.includes('<header'))
  console.log('PASS: invalid language configuration is a safe 503')
}
else if (mode === '--unavailable' || mode === '--api-unavailable') {
  await Promise.all([currentPath, '/fr/articles', '/fr'].map(path => documentResponse(path, 503)))
  console.log('PASS: SSR returns safe 503 when the API or database is unavailable')
}
else if (mode === '--restored') {
  publishedHTML((await documentResponse(currentPath, 200)).html)
  console.log('PASS: published SSR content recovers')
}
else {
  await checkSSR()
  await checkBrowser()
  console.log('PASS: SSR HTML/status/redirect, client navigation, Markdown XSS and private-data isolation')
}
