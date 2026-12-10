import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'
import { openObjectActions } from './admin-browser-helpers.mjs'
import { chooseTheme } from './header-preferences.mjs'

const passphrase = randomBytes(24).toString('base64url')
const button = (page, name) => page.getByRole('button', { name, exact: true })
const heading = (page, name) => page.getByRole('heading', { name, exact: true })

async function pageResponse(page, path, status, perform) {
  const response = page.waitForResponse(candidate => new URL(candidate.url()).pathname === path && candidate.status() === status)
  await perform()
  return response
}

export function waitForContentMutation(page, path, method, status) {
  return page.waitForResponse(response => response.request().method() === method &&
    new URL(response.url()).pathname === path && response.status() === status)
}

export async function assertSavedAddress(page, type, id, save, locale, slug) {
  const saving = waitForContentMutation(page, `/api/v1/admin/content/${type}/${id}`, 'PATCH', 200)
  await save.click()
  const draft = await (await saving).json()
  assert.equal(draft.item_id, id)
  assert.equal(draft.locales[locale].values.slug, slug)
}

export function eachInOrder(values, action) {
  return values.reduce((previous, value) => previous.then(() => action(value)), Promise.resolve())
}

const roleActions = {
  'content.items.create': 'Create items',
  'content.items.read': 'Read items',
  'content.items.update': 'Edit items',
  'content.items.ready': 'Mark items ready',
  'content.items.publish': 'Publish items',
  'content.items.unpublish': 'Unpublish items',
}
const roleScopes = { type: 'Collection', assigned: 'Assigned items', any: 'All items' }
const roleCollections = { article: 'Article', event: 'Event' }
const roleFields = { title: 'Title', body: 'Body', slug: 'URL slug' }

async function stageRole(page, name, grants) {
  await button(page, 'Create role').click()
  await page.getByLabel('Role name', { exact: true }).fill(name)
  await page.getByLabel('Permission area', { exact: true }).selectOption({ label: 'Content' })
  assert.equal(await page.locator('.role-rules').getByText('content.items.read', { exact: true }).count(), 0)
  await eachInOrder(grants, async ([operation, type, scope, fields]) => {
    await page.getByRole('checkbox', { name: `${roleActions[operation]} · ${roleCollections[type]} · ${roleScopes[scope]}`, exact: true }).check()
    await eachInOrder(fields, field => page.getByRole('checkbox', { name: roleFields[field] ?? field, exact: true }).check())
  })
  await button(page, 'Save role').click()
  await heading(page, name).waitFor()
  const [operation, type, scope, fields] = grants[0]
  const policy = page.getByRole('region', { name, exact: true })
  const grantTitle = page.getByText(`${roleActions[operation]} · ${roleCollections[type]} · ${roleScopes[scope]}`, { exact: true })
  const rule = policy.getByRole('listitem').filter({ has: grantTitle })
  await rule.waitFor()
  await eachInOrder(fields, async (field) => {
    assert.ok(await rule.getByText(roleFields[field] ?? field, { exact: true }).isVisible())
  })
  await button(page, 'Enable').click()
  await button(page.getByRole('dialog', { name: 'Enable', exact: true }), 'Enable').click()
  await page.getByRole('status').getByText('Changes saved.', { exact: true }).waitFor()
  await button(page, 'Back to roles').click()
  await button(page, name).and(page.locator(':focus')).waitFor()
}

async function proveIndependentDelegationControls(page) {
  const viewport = page.viewportSize()
  await page.setViewportSize({ width: 390, height: 844 })
  await button(page, 'Create role').click()
  await page.getByLabel('Role name', { exact: true }).fill('Delegation review')
  const save = button(page, 'Save role')
  const saveBox = await save.boundingBox()
  assert.ok(saveBox && saveBox.y >= 0 && saveBox.y + saveBox.height <= 844)
  await page.getByLabel('Permission area', { exact: true }).selectOption({ label: 'All' })
  await page.getByRole('checkbox', { name: 'Delegate content permissions · Entire portal', exact: true }).check()
  assert.equal(await button(page, 'Save role').isDisabled(), true)
  await page.getByRole('checkbox', { name: 'Read items', exact: true }).check()
  const onward = page.getByRole('checkbox', { name: 'Allow this grant to be delegated', exact: true })
  assert.equal(await onward.isChecked(), false)
  await page.getByRole('checkbox', { name: 'Allow issuing delegable content grants', exact: true }).check()
  assert.equal(await onward.isChecked(), false)
  const collection = page.getByLabel('Collection or installation', { exact: true })
  await collection.selectOption({ label: 'Article' })
  assert.equal(await onward.count(), 0)
  await collection.selectOption({ label: 'Entire portal' })
  assert.equal(await page.getByRole('checkbox', { name: 'Read items', exact: true }).isChecked(), true)
  const accountDomain = page.getByRole('group', { name: 'Accounts', exact: true })
  const accountRead = accountDomain.getByRole('checkbox', { name: 'View accounts · Entire portal', exact: true })
  await accountRead.focus()
  await accountRead.press('Space')
  assert.equal(await accountRead.isChecked(), true)
  await accountRead.press('Space')
  assert.equal(await accountRead.isChecked(), false)
  const response = await pageResponse(page, '/api/v1/admin/roles', 200, () => button(page, 'Save role').click())
  const { grants, state, id } = await response.json()
  assert.equal(state, 'disabled')
  assert.equal(grants.length, 1)
  assert.equal(grants[0].can_delegate, false)
  assert.equal(grants[0].may_delegate_content, true)
  assert.equal(grants[0].object_ceiling, 'assigned')
  await verifyRoleChangePayload(page, id)
  await verifyRoleNames(page, id)
  await page.setViewportSize(viewport)
}

async function verifyRoleNames(page, id) {
  const actions = button(page, 'Actions')
  const edit = button(page, 'Edit role policy')
  const commandsSize = async () => Promise.all([edit, actions].map(control => control.evaluate(element => {
    const { width, height } = element.getBoundingClientRect()
    return { width, height }
  })))
  const collapsed = await commandsSize()
  await actions.click()
  const roleNames = button(page, 'Role names by language')
  await roleNames.waitFor()
  assert.equal(await actions.getAttribute('aria-expanded'), 'true')
  assert.deepEqual(await commandsSize(), collapsed)
  await roleNames.click()
  const language = page.getByRole('combobox', { name: 'Language', exact: true })
  const pickerSupported = await page.evaluate(() => CSS.supports('appearance: base-select') && CSS.supports('selector(::picker(select))'))
  if (pickerSupported) {
    await page.locator('#role-name-language:enabled').waitFor()
    const previousLanguage = await language.inputValue()
    await language.press('Space')
    await page.locator('#role-name-language:open').waitFor()
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('Escape')
    assert.equal(await language.inputValue(), previousLanguage)
    assert.ok(await language.evaluate(element => !element.matches(':open') && element === document.activeElement))
  }
  const field = page.locator('#role-name-translation')
  await field.waitFor()
  const translation = 'Delegation policy reviewer'
  await field.fill(translation)
  const result = await pageResponse(page, `/api/v1/admin/roles/${id}/display-name`, 200,
    () => button(page, 'Save role name translation').click())
  assert.equal((await result.json()).display_names.en, translation)
  await heading(page, translation).waitFor()
  await button(page, 'Cancel').click()
  await page.reload()
  await button(page, translation).waitFor()
}

async function verifyRoleChangePayload(page, id) {
  await button(page, 'Edit role policy').click()
  const save = button(page, 'Save role')
  assert.equal(await save.isDisabled(), true)
  const name = page.getByLabel('Role name', { exact: true })
  await name.fill('Delegation reviewer')
  await button(page, 'Reload').click()
  await page.getByRole('status').getByText('Role list refreshed. Your changes are still in the editor.', { exact: true }).waitFor()
  assert.equal(await name.inputValue(), 'Delegation reviewer')
  const path = `/api/v1/admin/roles/${id}/changes`
  const renamed = await pageResponse(page, path, 200, () => save.click())
  assert.equal(renamed.request().method(), 'POST')
  assert.deepEqual(renamed.request().postDataJSON(), { expected_version: 1, name: 'Delegation reviewer' })
  await heading(page, 'Delegation reviewer').waitFor()
  await button(page, 'Edit role policy').click()
  await page.getByLabel('Permission area', { exact: true }).selectOption({ label: 'All' })
  const usersRead = page.getByRole('checkbox', { name: 'View accounts · Entire portal', exact: true })
  await usersRead.check()
  await page.route(url => url.pathname === path, async (route) => {
    const otherEdit = await route.fetch({ postData: { expected_version: 2, name: 'Delegation policy editor' } })
    assert.equal(otherEdit.status(), 200)
    await route.continue()
  }, { times: 1 })
  await pageResponse(page, path, 409, () => save.click())
  const review = button(page, 'Review latest role')
  await review.waitFor()
  assert.ok(await save.isDisabled())
  assert.ok(await usersRead.isChecked())
  await review.click()
  const comparison = page.getByRole('region', { name: 'Review latest role', exact: true })
  await comparison.getByText('Not granted', { exact: true }).waitFor()
  await comparison.getByText('Granted', { exact: true }).waitFor()
  await button(comparison, 'Keep my changes in the draft').click()
  assert.equal(await name.inputValue(), 'Delegation policy editor')
  assert.ok(await usersRead.isChecked())
  const changed = await pageResponse(page, path, 200, () => save.click())
  assert.deepEqual(changed.request().postDataJSON(), {
    expected_version: 3,
    upsert: [{ operation: 'users.read', scope: 'installation', can_delegate: false }],
  })
  const saved = await changed.json()
  assert.equal(saved.name, 'Delegation policy editor')
  assert.equal(saved.grants.length, 2)
  await page.getByRole('status').getByText('Changes saved.', { exact: true }).waitFor()
}

function grantsForRole(type, stage) {
  const common = type === 'article' ? ['title', 'slug', 'body'] : ['title', 'slug']
  const write = type === 'article' ? common : [...common, 'subtitle']
  const operation = (action, scope, fields) => [`content.items.${action}`, type, scope, fields]
  if (stage === 'author') return [
    operation('create', 'type', []),
    operation('read', 'assigned', write),
    operation('update', 'assigned', write),
    operation('ready', 'assigned', write),
  ]
  return [
    operation('read', 'any', common),
    operation('publish', 'any', write),
    operation('unpublish', 'any', []),
  ]
}

function waitForMembershipSave(page) {
  return page.waitForResponse(response => response.request().method() === 'PUT' &&
    /\/api\/v1\/admin\/users\/[^/]+\/roles$/u.test(new URL(response.url()).pathname) && response.ok())
}

async function saveUserRole(page, login, role) {
  const reading = page.waitForResponse(response => response.request().method() === 'GET' &&
    /\/api\/v1\/admin\/users\/[^/]+\/roles$/u.test(new URL(response.url()).pathname) && response.ok())
  await button(page, 'Manage roles').click()
  const { options } = await (await reading).json()
  const roleID = options.find(option => option.name === role)?.id
  assert.match(roleID, /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/u)
  const group = page.getByRole('group', { name: `Account roles · ${login}`, exact: true })
  const table = group.getByRole('table', { name: 'Content', exact: true })
  const roleBox = table.getByRole('checkbox', { name: role, exact: true })
  assert.equal(await roleBox.isChecked(), false)
  assert.ok(!(await table.innerText()).includes(roleID))
  await roleBox.check()
  assert.ok(await button(page, 'Reload').isDisabled(), 'Other account controls should not discard an in-progress role edit')
  if (login === 'workflow-author') await verifyMembershipConflict(page, group, roleBox)
  const committed = waitForMembershipSave(page)
  await button(group, 'Save role assignments').click()
  assert.deepEqual((await committed).request().postDataJSON().role_ids, [roleID])
  await page.getByRole('status').getByText('Changes saved.', { exact: true }).waitFor()
  assert.equal(await roleBox.isChecked(), true)
}

async function verifyRoleRemoval(page, theme, fits) {
  const viewport = page.viewportSize()
  const login = 'workflow-author'
  await button(page, 'Access').click()
  await button(page, 'Accounts').click()
  await button(page, login).click()
  await button(page, 'Manage roles').click()
  const group = page.getByRole('group', { name: `Account roles · ${login}`, exact: true })
  const checkbox = group.getByRole('checkbox', { name: 'Workflow author', exact: true })
  assert.ok(await checkbox.isChecked())
  await eachInOrder([[1440, 900], [768, 1024], [390, 844], [320, 844]], async ([width, height]) => {
    await page.setViewportSize({ width, height })
    await eachInOrder(['light', 'dark'], async mode => {
      await chooseTheme(page, mode)
      await theme(page, mode, mode)
      await fits(page)
      assert.ok(await checkbox.isVisible())
    })
  })
  await checkbox.press('Space')
  assert.equal(await checkbox.isChecked(), false)
  await verifyMembershipReadAfterSave(page, group)
  await page.setViewportSize(viewport)
  await button(page, 'Roles').click()
  await button(page, 'Accounts').click()
  await button(page, login).click()
  await button(page, 'Manage roles').click()
  assert.equal(await checkbox.isChecked(), false)
}

async function verifyMembershipReadAfterSave(page, form) {
  const path = /\/api\/v1\/admin\/users\/[^/]+\/roles$/u
  await page.route(path, route => route.request().method() === 'GET'
    ? route.fulfill({ status: 503 })
    : route.continue(), { times: 2 })
  const committed = waitForMembershipSave(page)
  await button(form, 'Save role assignments').click()
  assert.deepEqual((await committed).request().postDataJSON().role_ids, [])
  await page.getByRole('status').getByText('Changes saved.', { exact: true }).waitFor()
  const assignments = page.getByRole('region', { name: 'Account roles', exact: true })
  await assignments.getByRole('alert').waitFor()
  assert.equal(await assignments.getByText('Workflow author', { exact: true }).count(), 0)
  await button(assignments, 'Retry').click()
  await assignments.getByText('No roles assigned.', { exact: true }).waitFor()
}

async function verifyMembershipConflict(page, form, roleBox) {
  await page.route(/\/api\/v1\/admin\/users\/[^/]+\/roles$/u,
    route => route.fulfill({ status: 409, json: { code: 'version_conflict' } }), { times: 1 })
  const save = button(form, 'Save role assignments')
  await save.click()
  await page.getByRole('alert').getByText('This record changed. Reload it and review your changes before retrying.').waitFor()
  assert.ok(await save.isDisabled())
  assert.ok(await roleBox.isChecked())
  await button(form, 'Reload').click()
  await page.waitForFunction(() => document.activeElement instanceof HTMLLegendElement)
  assert.ok(await roleBox.isChecked())
}

async function checkCreateAccountErrors(page, login, loginField, password) {
  await button(page, 'Back to accounts').click()
  await button(page, login).and(page.locator(':focus')).waitFor()
  await button(page, 'Create account').click()
  assert.equal(await password.inputValue(), '')
  await loginField.fill(login)
  await password.fill('Too short')
  const create = button(page, 'Create account')
  await create.click()
  await page.getByRole('alert').getByText('Use 15 to 128 characters.', { exact: true }).waitFor()
  assert.equal(await password.getAttribute('aria-invalid'), 'true')
  await page.waitForFunction(() => document.activeElement?.id === 'access-new-password')

  await password.fill(passphrase)
  const duplicate = waitForContentMutation(page, '/api/v1/admin/users', 'POST', 409)
  await create.click()
  await duplicate
  await page.getByRole('alert').getByText('This login is already in use.', { exact: true }).waitFor()
  assert.equal(await loginField.inputValue(), login)
  assert.equal(await password.inputValue(), '')
  await page.waitForFunction(() => document.activeElement?.id === 'access-new-login')
  await button(page.getByRole('form', { name: 'Create account', exact: true }), 'Cancel').click()
  await button(page, login).click()
}

async function provision(page, userPage, login, role) {
  const loginField = page.getByLabel('Login', { exact: true })
  const password = page.getByLabel('Initial password', { exact: true })
  await button(page, 'Create account').click()
  await loginField.fill(login)
  await password.fill(passphrase)
  const created = waitForContentMutation(page, '/api/v1/admin/users', 'POST', 200)
  await button(page, 'Create account').click()
  const account = await (await created).json()
  assert.equal(account.login, login)
  assert.equal(account.state, 'active')
  assert.ok(!Object.hasOwn(account, 'password'))
  await heading(page, login).waitFor()
  assert.equal(await password.count(), 0)
  await page.waitForFunction(() => document.activeElement?.id === 'access-target-account')
  const checkUnassignedAccount = login === 'workflow-author'
  if (checkUnassignedAccount) await checkCreateAccountErrors(page, login, loginField, password)
  else await saveUserRole(page, login, role)

  await heading(userPage, 'Sign in').waitFor()
  await userPage.getByLabel('Login', { exact: true }).fill(login)
  await userPage.getByLabel('Password', { exact: true }).fill(passphrase)
  await button(userPage, 'Sign in').click()
  if (checkUnassignedAccount) {
    await heading(userPage, 'My account').waitFor()
    await userPage.getByText('No collections are available.', { exact: true }).waitFor()
    await saveUserRole(page, login, role)
    await userPage.goto('/admin')
  }
  await userPage.locator('nav').getByRole('button', { name: 'Article', exact: true }).waitFor()
}

async function openCollection(page, type) {
  const materials = button(page, 'Content')
  if (await materials.getAttribute('aria-expanded') !== 'true') await materials.click()
  const label = type === 'article' ? 'Article' : 'Event'
  await page.locator('#admin-nav-content').getByRole('button', { name: label, exact: true }).click()
}

async function backToDrafts(page) {
  await button(page, 'Back to drafts').click()
  await page.getByRole('region', { name: 'Draft editor', exact: true }).waitFor({ state: 'hidden' })
}

async function writeAsAuthor(page, type, title, slugBase) {
  await openCollection(page, type)
  const creating = waitForContentMutation(page, `/api/v1/admin/content/${type}`, 'POST', 201)
  await button(page, 'Create draft').click()
  const { item_id: id } = await (await creating).json()
  const workspace = page.getByRole('region', { name: 'Draft editor', exact: true })
  await workspace.getByLabel('Language', { exact: true }).selectOption('en')
  await workspace.getByLabel(/^Title(?: \(|$)/).fill(title)
  assert.equal(await workspace.getByLabel(/^URL slug(?: \(|$)/).count(), 0)
  const metadata = await page.evaluate(async path => {
    const response = await fetch(path, { referrerPolicy: 'same-origin' })
    const data = await response.json()
    return { status: response.status, schema_no: data.schema_no, fields: data.fields?.map(field => ({ id: field.field_id, key: field.key, editable: field.editable, scope: field.scope })) }
  }, `/api/v1/admin/content/${type}/${id}/schema`)
  const expectedField = type === 'article' ? 'body' : 'subtitle'
  const extra = metadata.fields?.find(field => field.key === expectedField && field.editable)
  assert.ok(extra, JSON.stringify(metadata))
  const control = workspace.locator(`[id="material-field-${extra.id}"]`)
  assert.ok(await control.isVisible(), JSON.stringify({ field: extra, labels: await workspace.locator('label').allTextContents() }))
  await control.fill('The author saved this text.')
  await assertSavedAddress(page, type, id, button(page, 'Save draft'), 'en', slugBase)
  await page.getByText('Draft saved.', { exact: true }).waitFor()
  assert.equal(await button(page, 'Publish translations').count(), 0)
  await button(page, 'Check translation').click()
  await page.getByText('This translation is ready.', { exact: true }).waitFor()
  await page.getByText('This translation is ready for someone with publishing access.', { exact: true }).waitFor()
  await backToDrafts(page)
  return id
}

async function reopenDraft(page, type, id, refresh = false) {
  await openCollection(page, type)
  if (refresh) await button(page, 'Reload').click()
  await page.locator(`[data-item-id="${id}"]`).getByRole('button').click()
  const workspace = page.getByRole('region', { name: 'Draft editor', exact: true })
  await workspace.getByLabel(/^Title(?: \(|$)/).waitFor()
  return workspace
}

async function renameDraft(page, type, id, title, slug) {
  const workspace = await reopenDraft(page, type, id)
  await workspace.getByLabel('Language', { exact: true }).selectOption('en')
  await workspace.getByLabel(/^Title(?: \(|$)/).fill(title)
  await assertSavedAddress(page, type, id, button(page, 'Save draft'), 'en', slug)
  await page.getByText('Draft saved.', { exact: true }).waitFor()
  await button(page, 'Check translation').click()
  await page.getByText('This translation is ready.', { exact: true }).waitFor()
  await backToDrafts(page)
}

async function manageArticleAssignments(page, id) {
  await reopenDraft(page, 'article', id)
  await openObjectActions(page)
  await button(page, 'Assignees').click()
  const author = page.getByRole('checkbox', { name: 'workflow-author · Active', exact: true })
  const editor = page.getByRole('checkbox', { name: 'workflow-editor · Active', exact: true })
  assert.equal(await author.isChecked(), true)
  assert.equal(await editor.isChecked(), false)
  await editor.check()
  const review = button(page, 'Review assignments')
  const dialog = page.getByRole('dialog', { name: 'Save the complete assignment set?', exact: true })
  const save = button(dialog, 'Save assignments')
  await review.click()
  await button(dialog, 'Cancel').waitFor()
  assert.ok(await button(dialog, 'Cancel').evaluate(element => document.activeElement === element))
  await page.keyboard.press('Escape')
  await dialog.waitFor({ state: 'hidden' })
  assert.ok(await review.evaluate(element => document.activeElement === element))
  assert.equal(await editor.isChecked(), true)
  await review.click()
  const path = `**/api/v1/admin/content/article/${id}/assignees`
  await page.route(path, route => route.fulfill({ status: 503, json: { code: 'security_unavailable' } }), { times: 1 })
  await save.click()
  await dialog.getByRole('alert').waitFor()
  await dialog.getByText('workflow-editor', { exact: true }).waitFor()
  await page.route(path, route => route.fulfill({ status: 403, json: { code: 'step_up_required' } }), { times: 1 })
  await save.click()
  const password = page.getByRole('dialog', { name: 'Confirm your password', exact: true })
  await button(password, 'Cancel').click()
  assert.ok(await save.evaluate(element => document.activeElement === element))
  await assertEditorMutationBlocksNavigation(page, path, 'PUT', () => save.click(), ['Portal settings', 'Back to drafts'])
  await page.waitForFunction(() => document.activeElement?.matches('button.draft-assignees'))
  await openObjectActions(page)
  await button(page, 'Assignees').click()
  assert.equal(await author.isChecked(), true)
  assert.equal(await editor.isChecked(), true)
  await button(page, 'Draft editor').click()
  await backToDrafts(page)
}

export async function assertEditorMutationBlocksNavigation(page, path, method, send, labels) {
  const held = Promise.withResolvers()
  const pending = Promise.withResolvers()
  const dispatched = Promise.withResolvers()
  let observed = false
  const holdMutation = async route => {
    if (route.request().method() !== method) return route.continue()
    observed = true
    pending.resolve()
    await held.promise
    try { await route.continue() }
    finally { dispatched.resolve() }
  }
  await page.route(path, holdMutation)
  try {
    await send()
    await pending.promise
    await eachInOrder(labels, async label => { assert.ok(await button(page, label).isDisabled(), label) })
  } finally {
    held.resolve()
    if (observed) await dispatched.promise
    await page.unroute(path, holdMutation)
  }
}

function publicLink(type, slug) {
  return `/en/${type === 'article' ? 'articles' : 'events'}/${slug}`
}

async function publishAsEditor(page, visitor, type, id, slug, title) {
  const workspace = await reopenDraft(page, type, id, true)
  assert.equal(await workspace.getByLabel('subtitle', { exact: true }).count(), 0)
  if (type === 'article') {
    await workspace.getByText('The author saved this text.', { exact: true }).waitFor()
    assert.equal(await workspace.getByRole('toolbar', { name: 'Text formatting', exact: true }).count(), 0)
  }
  await button(page, 'Publish translations').click()
  await workspace.getByText('Translations published.', { exact: true }).waitFor()
  const row = page.locator(`[data-item-id="${id}"]`).getByRole('button')
  await row.filter({ hasText: /Published:\s*English/u }).waitFor()
  const path = publicLink(type, slug)
  const link = workspace.getByRole('link', { name: 'English', exact: true })
  await link.waitFor()
  assert.equal(await link.getAttribute('href'), path)
  const result = await visitor.get(`/api/v1/content/${type}/${slug}?language=en`)
  assert.equal(result.status(), 200)
  const published = await result.json()
  assert.equal(published.localized.title.value, title)
  assert.ok(!Object.hasOwn(published.localized, 'subtitle'))
  const ssr = await visitor.get(path)
  assert.equal(ssr.status(), 200)
  assert.ok((await ssr.text()).includes(title))
  await backToDrafts(page)
}

async function unpublishAsEditor(page, visitor, type, id, paths) {
  await reopenDraft(page, type, id)
  await openObjectActions(page)
  await button(page, 'Unpublish').click()
  await page.getByRole('dialog', { name: 'Remove this publication and clear readiness?', exact: true }).getByRole('button', { name: 'Unpublish', exact: true }).click()
  await page.getByText('Publication removed.', { exact: true }).waitFor()
  const row = page.locator(`[data-item-id="${id}"]`).getByRole('button')
  await row.getByText('Unpublished', { exact: true }).waitFor()
  await eachInOrder(paths, async path => assert.equal((await visitor.get(path)).status(), 404))
  await backToDrafts(page)
}

async function assertAccessLayout(page, theme, fits) {
  const viewport = page.viewportSize()
  await eachInOrder([[1440, 900], [768, 1024], [390, 844], [320, 844]], async ([width, height]) => {
    await page.setViewportSize({ width, height })
    await eachInOrder(['light', 'dark'], async mode => {
      await chooseTheme(page, mode)
      await theme(page, mode, mode)
      await fits(page)
      assert.ok(await button(page, 'Create account').isVisible())
      console.log(`Access administration visible at ${width}×${height} in ${mode} mode`)
    })
  })
  await page.setViewportSize(viewport)
}

async function verifyTargetSessionsRetry(page) {
  const account = page.getByRole('region', { name: 'workflow-editor', exact: true })
  const sessions = account.getByRole('region', { name: 'Active sessions', exact: true })
  const path = /\/api\/v1\/admin\/users\/[^/]+\/sessions\?/u
  const requireConfirmation = route => route.fulfill({ status: 403, json: { code: 'step_up_required' } })
  const dialog = page.getByRole('dialog', { name: 'Confirm your password', exact: true })
  const reload = button(sessions, 'Reload')
  await page.route(path, requireConfirmation, { times: 2 })
  await button(account, 'Active sessions').click()
  await button(dialog, 'Cancel').click()
  assert.equal(await sessions.getByText('No active sessions.', { exact: true }).count(), 0)
  await reload.click()
  await button(dialog, 'Cancel').click()
  assert.ok(await reload.evaluate(element => element === document.activeElement))
  await reload.click()
  await button(sessions, 'Revoke session').first().waitFor()
}

async function verifyAccountAudit(page) {
  await button(page, 'Audit log').click()
  const entry = page.locator('details').filter({ has: page.getByText('Create account', { exact: true }) })
    .filter({ has: page.getByText('workflow-editor', { exact: true }) }).first()
  await entry.getByText('workflow-editor', { exact: true }).waitFor()
  const code = entry.getByText('users.created', { exact: true })
  assert.equal(await code.isVisible(), false)
  await entry.locator('summary').click()
  await code.waitFor()
}

async function verifyAccountHandoff(author, editor) {
  await button(author, 'My account').click()
  await heading(author, 'workflow-author').waitFor()
  await chooseAdminLanguage(author, 'pl')
  const context = author.context()
  const original = await context.cookies()
  await context.clearCookies()
  await context.addCookies(await editor.context().cookies())
  await author.evaluate(() => window.dispatchEvent(new Event('focus')))
  await heading(author, 'workflow-editor').waitFor()
  assert.equal(await heading(author, 'workflow-author').count(), 0)
  assert.equal(await author.locator('html').getAttribute('lang'), 'pl')
  await context.clearCookies()
  await context.addCookies(original)
  await author.reload()
  await editor.reload()
  await heading(author, 'workflow-author').waitFor()
  await chooseAdminLanguage(author, 'en')
}

async function chooseAdminLanguage(page, language) {
  const menu = page.getByTestId('language-switcher')
  await menu.locator('summary').click()
  await menu.locator(`button[data-language="${language}"]`).click()
  await menu.locator(`summary[data-current-language="${language}"]`).waitFor()
}

async function verifySessionRevocationDialog(page) {
  const viewport = page.viewportSize()
  await page.setViewportSize({ width: 390, height: 720 })
  await openObjectActions(page)
  const revokeAll = button(page, 'Revoke all sessions')
  await revokeAll.click()
  const sessionDialog = page.getByRole('dialog', { name: 'Revoke all sessions', exact: true })
  const cancel = button(sessionDialog, 'Cancel')
  await cancel.and(page.locator(':focus')).waitFor()
  const confirmation = await cancel.boundingBox()
  assert.ok(confirmation && confirmation.y >= 0 && confirmation.y + confirmation.height <= 720)
  await cancel.press('Escape')
  await revokeAll.and(page.locator(':focus')).waitFor()
  await page.setViewportSize(viewport)
  assert.equal(await button(page, 'Close').count(), 0)
  assert.equal(await button(page, 'Sign out').count(), 1)
}

export async function verifyAccessAdministration(browser, page, origin, assertTheme, assertFit) {
  const context = await browser.newContext({ baseURL: origin, ignoreHTTPSErrors: true })
  const editors = await browser.newContext({ baseURL: origin, ignoreHTTPSErrors: true })
  const visitor = await browser.newContext({ baseURL: origin, ignoreHTTPSErrors: true })
  try {
    await page.route('**/api/v1/admin/sessions?*', route => route.fulfill({ status: 503 }), { times: 1 })
    await button(page, 'My account').click()
    await heading(page, 'Active sessions').waitFor()
    await button(page, 'Retry').click()
    await page.getByText('Current session', { exact: true }).waitFor()
    await verifySessionRevocationDialog(page)
    await button(page, 'Access').click()
    await button(page, 'Roles').click()
    await proveIndependentDelegationControls(page)
    await stageRole(page, 'Workflow author', ['article', 'event'].flatMap(type => grantsForRole(type, 'author')))
    await stageRole(page, 'Workflow editor', ['article', 'event'].flatMap(type => grantsForRole(type, 'editor')))
    await button(page, 'Accounts').click()
    await assertAccessLayout(page, assertTheme, assertFit)
    const author = await context.newPage()
    const editor = await editors.newPage()
    author.setDefaultTimeout(10000)
    editor.setDefaultTimeout(10000)
    await author.goto('/admin')
    await editor.goto('/admin')
    await provision(page, author, 'workflow-author', 'Workflow author')
    await button(page, 'Back to accounts').click()
    await provision(page, editor, 'workflow-editor', 'Workflow editor')
    await verifyTargetSessionsRetry(page)
    await verifyAccountAudit(page)
    assert.equal(await button(page, 'Close').count(), 0)

    await eachInOrder([['article', 'author-feature', 'Author feature'], ['event', 'editor-workshop', 'Editor workshop']], async ([type, slugBase, title]) => {
      const id = await writeAsAuthor(author, type, title, slugBase)
      if (type === 'article') await manageArticleAssignments(page, id)
      await publishAsEditor(editor, visitor.request, type, id, slugBase, title)
      const canonical = `${slugBase}-revised`
      const renamedTitle = `${title} revised`
      await renameDraft(author, type, id, renamedTitle, canonical)
      await publishAsEditor(editor, visitor.request, type, id, canonical, renamedTitle)
      const paths = [publicLink(type, slugBase), publicLink(type, canonical)]
      const redirect = await visitor.request.get(paths[0], { maxRedirects: 0 })
      assert.equal(redirect.status(), 301)
      assert.equal(redirect.headers().location, paths[1])
      const apiRedirect = await visitor.request.get(`/api/v1/content/${type}/${slugBase}?language=en`, { maxRedirects: 0 })
      assert.equal(apiRedirect.status(), 301)
      assert.equal(apiRedirect.headers().location, `/api/v1/content/${type}/${canonical}?language=en`)
      await unpublishAsEditor(editor, visitor.request, type, id, paths)
    })
    await verifyRoleRemoval(page, assertTheme, assertFit)
    await verifyAccountHandoff(author, editor)
    await button(author, 'Sign out').click()
    await heading(author, 'Sign in').waitFor()
    await button(editor, 'Sign out').click()
    await heading(editor, 'Sign in').waitFor()
  } finally {
    await Promise.all([context.close(), editors.close(), visitor.close()])
  }
}
