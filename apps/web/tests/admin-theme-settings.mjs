import assert from 'node:assert/strict'
import { waitForContentMutation } from './admin-access.mjs'
import { assertFit, openSection, origin, readPublicSite } from './admin-browser-helpers.mjs'

const settingsPath = '/api/v1/admin/settings'

async function openThemes(page) {
  await openSection(page, 'Portal settings')
  await page.locator('.admin-navigation').getByRole('button', { name: 'Appearance', exact: true }).click()
  const section = page.getByRole('region', { name: 'Themes', exact: true })
  await section.getByRole('combobox', { name: 'Installation theme', exact: true }).waitFor()
  return section
}

async function publishTheme(page, section) {
  const saved = waitForContentMutation(page, settingsPath + '/theme-publication', 'POST', 200)
  await section.getByRole('button', { name: 'Publish theme', exact: true }).click()
  await saved
  await section.getByText('The theme is published.', { exact: true }).and(page.locator(':focus')).waitFor()
}

async function selectBrandImage(section, label, fill = '#0b2545') {
  await section.getByLabel(label, { exact: true }).setInputFiles({
    name: 'brand.svg',
    mimeType: 'image/svg+xml',
    buffer: Buffer.from(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 20"><path d="M0 0H40V20Z" fill="${fill}"/></svg>`),
  })
  await section.getByRole('button', { name: `Remove image · ${label}`, exact: true }).waitFor()
}

async function chooseMode(page, mode) {
  const control = page.getByTestId('theme-switcher')
  await control.locator('summary').click()
  await control.locator(`button[data-theme="${mode}"]`).click()
}

async function assertThemedAdministration(page, mode) {
  await page.locator(`html[data-admin-theme="${mode}"]`).waitFor()
  const shell = page.locator('.admin-shell--themed')
  await shell.waitFor()
  const logo = shell.locator('.admin-brand img')
  await logo.evaluate(img => img.decode())
  assert.equal(await logo.evaluate(img => new URL(img.currentSrc).pathname), `/api/v1/site/brand/${mode}`)
  assert.equal(await shell.evaluate(element => getComputedStyle(element).backgroundColor),
    mode === 'dark' ? 'rgb(16, 31, 46)' : 'rgb(245, 247, 248)')
}

async function verifyPublicRendering(browser, site) {
  const visitor = await browser.newContext({ ignoreHTTPSErrors: true, colorScheme: 'dark', viewport: { width: 390, height: 844 } })
  try {
    const page = await visitor.newPage()
    const url = new URL('/' + site.settings.default_language, origin).href
    const document = await visitor.request.get(url)
    assert.equal(document.status(), 200)
    assert.match(await document.text(), /data-appearance="editorial"/u)
    await page.goto(url)
    assert.deepEqual(await page.locator('.public-site').evaluate(site => ({
      border: getComputedStyle(site).borderTopWidth,
      toolbarTop: site.querySelector('.site-preferences').getBoundingClientRect().top,
    })), { border: '0px', toolbarTop: 0 })
    const logo = page.locator('.site-name img')
    await logo.evaluate(img => img.decode())
    assert.equal(await logo.evaluate(img => new URL(img.currentSrc).pathname), '/api/v1/site/brand/dark')
    assert.equal(await page.locator('.public-site').evaluate(site => getComputedStyle(site).backgroundColor), 'rgb(16, 31, 46)')
    await assertFit(page)
    await page.emulateMedia({ colorScheme: 'light' })
    await page.waitForFunction(() => getComputedStyle(document.querySelector('.public-site')).backgroundColor === 'rgb(245, 247, 248)')
  await page.waitForFunction(() => {
    const source = document.querySelector('.site-name img')?.currentSrc
    return source ? new URL(source).pathname === '/api/v1/site/brand/light' : false
  })
    assert.match(await page.locator('link[rel="icon"]').getAttribute('href'), /^\/api\/v1\/site\/brand\/favicon\?v=[a-f0-9]{64}$/u)
    await page.goto(new URL('/admin', origin).href)
    await page.locator('#admin-login').waitFor()
    await chooseMode(page, 'dark')
    await assertThemedAdministration(page, 'dark')
    await assertFit(page)
    await page.goto(url)
    assert.equal(await page.locator('html').getAttribute('data-public-theme'), 'dark')
  }
  finally {
    await visitor.close()
  }
}

async function verifyLiveLogoReplacement(page, section) {
  const logo = page.locator('.admin-brand img')
  const initial = await logo.getAttribute('src')
  await section.getByRole('button', { name: 'Edit theme', exact: true }).click()
  await selectBrandImage(section, 'Light logo (SVG)', '#a30d2b')
  const saving = waitForContentMutation(page, settingsPath + '/themes', 'POST', 200)
  await section.getByRole('button', { name: 'Save draft', exact: true }).click()
  await saving
  await section.getByText('Theme draft saved.', { exact: true }).waitFor()
  assert.equal(await logo.getAttribute('src'), initial)
  await publishTheme(page, section)
  await page.waitForFunction(old => document.querySelector('.admin-brand img')?.getAttribute('src') !== old, initial)
  const changed = await logo.evaluate(async img => { await img.decode(); return img.currentSrc })
  const response = await page.request.get(changed)
  assert.match(await response.text(), /#a30d2b/u)
}

export async function verifyInstallationThemes(browser, page, context) {
  const startingViewport = page.viewportSize()
  await page.setViewportSize({ width: 1440, height: 900 })
  await chooseMode(page, 'light')
  const baseline = await readPublicSite(context)
  assert.equal(baseline.theme, undefined)
  let section = await openThemes(page)
  const starter = section.getByRole('button', { name: 'Start from editorial layout', exact: true })
  await starter.click()
  await section.getByRole('button', { name: 'Cancel', exact: true }).click()
  await starter.and(page.locator(':focus')).waitFor()
  await starter.click()
  const name = 'Community editorial'
  await section.getByRole('textbox', { name: 'Theme name', exact: true }).fill(name)
  await selectBrandImage(section, 'Light logo (SVG)')
  await selectBrandImage(section, 'Dark logo (SVG)')
  await selectBrandImage(section, 'Tab icon (SVG)')
  await section.getByRole('button', { name: 'Preview theme', exact: true }).click()
  const preview = section.getByRole('region', { name: 'Preview theme', exact: true })
  await preview.locator('[data-appearance="editorial"]').waitFor()
  await preview.getByRole('combobox', { name: 'Theme', exact: true }).selectOption('dark')
  assert.equal(await preview.getByRole('link').first().evaluate(link => getComputedStyle(link).color), 'rgb(255, 140, 162)')
  const saving = waitForContentMutation(page, settingsPath + '/themes', 'POST', 200)
  await section.getByRole('button', { name: 'Save draft', exact: true }).click()
  await saving
  await section.getByText('Theme draft saved.', { exact: true }).and(page.locator(':focus')).waitFor()
  assert.deepEqual(await readPublicSite(context), baseline)
  assert.equal(await page.locator('.admin-shell--themed').count(), 0)

  await page.reload()
  section = await openThemes(page)
  const selection = section.getByRole('combobox', { name: 'Installation theme', exact: true })
  await selection.selectOption({ label: name })
  await page.setViewportSize({ width: 390, height: 844 })
  await assertFit(page)
  await publishTheme(page, section)
  await assertThemedAdministration(page, 'light')
  await verifyPublicRendering(browser, await readPublicSite(context))
  await verifyLiveLogoReplacement(page, section)

  await selection.selectOption({ label: 'Default appearance' })
  await publishTheme(page, section)
  assert.equal((await readPublicSite(context)).theme, undefined)
  await page.locator('.admin-shell:not(.admin-shell--themed)').waitFor()
  await page.setViewportSize(startingViewport)
}
