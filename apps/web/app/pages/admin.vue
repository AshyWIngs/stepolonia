<script setup lang="ts">
import { useAsyncData, useHeadSafe, useI18n, useResponseHeader, useRouter } from '#imports'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { AdminAuthError, isAdminPreauthConflict, restoreAdminSession, submitAdminAuth } from '~/utils/admin-auth'
import type { AdminSessionKind } from '~/utils/admin-auth'
import { portalSettingsPages } from '~/utils/admin-site-settings'
import { useAdminUI, type AdminEntryCatalog, type AdminWorkspaceCatalog } from '~/composables/useAdminUI'
import { themeModes, type ThemeMode } from '~/composables/usePublicTheme'
import { usePortalAcceptLanguage, usePortalLanguagePreference } from '~/composables/usePortalLanguagePreference'
import { preferredLanguage } from '~/utils/language'
import { publicError } from '~/utils/public-content'
import { AdminCatalogs } from '~/features/admin-workspace/AdminCatalogs'
import { AdminWorkspaceNavigation, isPortalTool } from '~/features/admin-workspace/AdminWorkspaceNavigation'
import AdminWorkspaceSidebar from '~/features/admin-workspace/AdminWorkspaceSidebar.vue'
import { collectionChoiceNames, collectionDisplayName, type CollectionIdentity } from '~/utils/collection-label'
import { compileUiMessage } from '~/utils/ui-message'

defineOptions({ name: 'AdminSignInPage' })

const savedLanguage = usePortalLanguagePreference()
const acceptedLanguage = usePortalAcceptLanguage()
const adminUI = useAdminUI()
const router = useRouter()

const { data: initialCatalog, error } = await useAsyncData('admin-ui-entry', async () => {
  const saved = savedLanguage.value
  const catalog = await adminUI.readEntry(saved)
  if (saved && catalog.language.code === saved) return catalog
  const chosen = preferredLanguage(catalog.languages.map(item => item.code), catalog.language.code, saved, acceptedLanguage.value)
  return chosen === catalog.language.code ? catalog : adminUI.readEntry(chosen)
})
if (error.value || !initialCatalog.value) throw publicError(503)
// vue-i18n expands dotted keys in place. Keep the API catalog flat for settings search.
const { t, locale, setLocaleMessage } = useI18n({
  useScope: 'local', inheritLocale: false, locale: initialCatalog.value.language.code, fallbackLocale: false,
  flatJson: true, messageCompiler: compileUiMessage,
  messages: { [initialCatalog.value.language.code]: { ...initialCatalog.value.messages } },
})

function applyCatalogLocale(next: AdminEntryCatalog) {
  if (locale.value !== next.language.code) setLocaleMessage(locale.value, {})
  setLocaleMessage(next.language.code, { ...next.messages })
  locale.value = next.language.code
}

function resetWorkspace() {
  catalogs.clearWorkspace()
  navigation.resetWorkspace()
}

async function refreshChangedAccount(language: string) {
  resetWorkspace()
  csrf.value = ''
  phase.value = null
  await refresh(true, language)
}

function enterWorkspace(language = locale.value) {
  return catalogs.openWorkspace(language, activateWorkspace)
}

async function activateWorkspace(next: AdminWorkspaceCatalog) {
  if (catalogs.changedWorkspaceAccount(next)) {
    resetWorkspace()
    phase.value = null
    await nextTick()
    if (!active) return
  }
  catalogs.activateWorkspace(next)
  phase.value = 'full'
}

const theme = ref<ThemeMode>('system')
const phase = ref<AdminSessionKind | null>(null)
const pending = ref(true)
const notice = ref('')
const confirmingIdentity = ref(false)
const identityDialog = ref<HTMLDialogElement>()
const identityFailure = ref('')
const identityPending = ref(false)
const identityLimited = ref(false)
const failure = ref('')
const limited = ref(false)
const signInPassword = ref<HTMLInputElement>()
const csrf = ref('')
const signInLogin = ref('')
let retryTimer: ReturnType<typeof setTimeout> | undefined
let identityRetryTimer: ReturnType<typeof setTimeout> | undefined
let active = true
let stopObservingHistory: (() => void) | undefined

const navigation: AdminWorkspaceNavigation = new AdminWorkspaceNavigation(
  router, () => active, () => navigationLocked.value, focusHeading,
  () => {
    failure.value = ''
    notice.value = ''
  },
  () => { notice.value = 'registry_disabled_notice' },
  () => refresh(true),
)
const {
  activeTool, editingState, leaveDialog, accessSection, portalPage, permissionTexts,
  collectionNavigationLoading, collectionNavigationError, selectedContent, registry, registrySelection, registryCreating, registryForm,
  contentDraft,
} = navigation
const workingArea = ref<HTMLElement>()
const contentEditorOpen = ref(false)
const collectionOverview = ref<HTMLElement>()
const showNavigationLabels = ref(false)
const workspaceOpen = computed(() => phase.value === 'full')
const catalogs: AdminCatalogs = new AdminCatalogs(initialCatalog.value, adminUI, {
  isActive: () => active,
  workspaceOpen: () => workspaceOpen.value,
  sessionPending: () => pending.value,
  changeLocale: applyCatalogLocale,
  rememberLanguage: language => { savedLanguage.value = language },
  refreshChangedAccount,
  sessionChanged: () => refresh(true),
})
const { workspaceCatalog, catalog, changingLanguage, catalogFailure } = catalogs
let workspaceFocus: HTMLElement | undefined
let identityReturnFocus: HTMLElement | undefined

function warnBeforeLeaving(event: BeforeUnloadEvent) {
  event.preventDefault()
}

watch(() => editingState.value.dirty, dirty => {
  if (dirty) window.addEventListener('beforeunload', warnBeforeLeaving)
  else window.removeEventListener('beforeunload', warnBeforeLeaving)
})

watch(phase, (kind, previous) => {
  if (kind !== 'full') {
    if (confirmingIdentity.value) void closeIdentityDialog()
    navigation.resetSession()
  }
  else if (previous !== 'full') navigation.restoreWorkspace()
})

const titleKey = computed(() => {
  if (phase.value === 'preauth') return 'admin.sign_in'
  if (phase.value === 'full') return workspaceTitleKey.value
  return pending.value ? 'admin.checking' : 'admin.name'
})
const workspaceTitleKey = computed(() => {
  if (isPortalTool(activeTool.value)) return portalSettingsPages[portalPage.value].label
  if (activeTool.value === 'access') return accessSection.value === 'security' ? 'admin.session_policy_heading' : `admin.${accessSection.value}`
  if (activeTool.value === 'registry') return registryCreating.value ? 'admin.registry_create' : 'admin.content_collections'
  return `admin.${activeTool.value}`
})
const blocked = computed(() => pending.value || limited.value)
const navigationLocked = computed(() => blocked.value || editingState.value.busy || confirmingIdentity.value || navigation.returningToDraftList.value)
const editorOwnsHeading = computed(() => workspaceOpen.value && activeTool.value === 'content' && selectedContent.value && contentEditorOpen.value)
const localizedTitle = computed(() => {
  if (workspaceOpen.value && activeTool.value === 'content' && selectedContent.value) return collectionLabel(selectedContent.value)
  if (phase.value === 'full' && activeTool.value === 'registry' && !registryCreating.value && registrySelection.value) {
    const entry = registry.value?.collections.find(entry => entry.type_key === registrySelection.value)
    if (entry) return collectionLabel(entry)
  }
  return t(titleKey.value)
})
useHeadSafe(() => ({
  title: `${localizedTitle.value} · ${catalog.value.title}`,
  htmlAttrs: { lang: locale.value, dir: catalog.value.language.direction, 'data-admin-theme': theme.value },
}))
useResponseHeader('Cache-Control').value = 'no-store'

function savePreference(key: string, value: string) {
  try { localStorage.setItem(key, value) }
  catch { /* The preference still applies for this visit. */ }
}

function loadPreferences() {
  try {
    const savedTheme = localStorage.getItem('admin-theme')
    theme.value = themeModes.find(value => value === savedTheme) ?? 'system'
  }
  catch { /* Preferences are optional when browser storage is unavailable. */ }
}

async function focusHeading() {
  await nextTick()
  workingArea.value?.querySelector<HTMLElement>('h1')?.focus()
}

function returnToCollections(key: string) {
  navigation.selectRegistry('', false, async () => {
    await nextTick()
    const overview = collectionOverview.value
    const row = overview?.querySelector<HTMLButtonElement>(`[data-collection-key="${CSS.escape(key)}"]`)
    const target = row ?? overview?.querySelector<HTMLButtonElement>('button')
    if (target) target.focus()
    else await focusHeading()
  })
}

function handleFailure(error: unknown) {
  if (error instanceof AdminAuthError && error.status === 429) {
    failure.value = 'limited'
    limited.value = true
    retryTimer = setTimeout(() => { limited.value = false }, Math.min(error.retryAfter ?? 900, 86400) * 1000)
    return
  }
  if (error instanceof AdminAuthError && error.code === 'invalid_credentials') {
    failure.value = 'invalid_credentials'
    return
  }
  // A failed response may follow a successful cookie or token rotation.
  csrf.value = ''
  resetWorkspace()
  phase.value = null
  failure.value = error instanceof AdminAuthError && (error.status === 401 || error.status === 403)
    ? 'changed' : 'unavailable'
}

async function applyRestoredSession(restored: Awaited<ReturnType<typeof restoreAdminSession>>, requestedLanguage?: string) {
  csrf.value = restored.csrf
  if (restored.kind === 'full') {
    await enterWorkspace(requestedLanguage)
    return
  }
  const language = requestedLanguage ?? (workspaceCatalog.value ? locale.value : undefined)
  resetWorkspace()
  phase.value = restored.kind
  if (language) await catalogs.update(language, false)
}

async function refresh(moveFocus = false, requestedLanguage?: string) {
  pending.value = true
  failure.value = ''
  try {
    const restored = await restoreAdminSession()
    if (!active) return
    await applyRestoredSession(restored, requestedLanguage)
  }
  catch (error: unknown) {
    if (active) handleFailure(error)
  }
  finally {
    pending.value = false
  }
  if (moveFocus) await focusHeading()
}

function takeAuthFields(form: HTMLFormElement, ...names: Array<'login' | 'password'>): Record<string, string> {
  const data = new FormData(form)
  return Object.fromEntries(names.map((name) => {
    const field = form.elements.namedItem(name)
    if (name !== 'login' && field instanceof HTMLInputElement) field.value = ''
    const value = data.get(name)
    return [name, typeof value === 'string' ? value : '']
  }))
}

async function prepareSignIn(login: string) {
  signInLogin.value = login
  const restored = await restoreAdminSession()
  if (!active) return false
  await applyRestoredSession(restored)
  if (restored.kind === 'preauth') return true
  await focusHeading()
  return false
}

async function signIn(event: SubmitEvent) {
  const form = event.currentTarget
  if (blocked.value || !(form instanceof HTMLFormElement)) return
  pending.value = true
  notice.value = ''
  failure.value = ''
  const fields = takeAuthFields(form, 'login', 'password')
  try {
    if (!await prepareSignIn(fields.login ?? '')) return
    csrf.value = await submitAdminAuth('login', csrf.value, fields)
    if (!active) return
    await enterWorkspace()
    await focusHeading()
  }
  catch (error: unknown) {
    if (!active) return
    if (isAdminPreauthConflict(error)) {
      await refresh(true)
      if (phase.value === 'preauth') failure.value = 'sign_in_retry'
    }
    else handleFailure(error)
    if (phase.value === 'preauth') {
      await nextTick()
      signInPassword.value?.focus()
    }
  }
  finally {
    pending.value = false
  }
}

async function endCurrentSession() {
  const accountID = workspaceCatalog.value?.account_id
  const restored = await restoreAdminSession()
  if (!active || restored.kind !== 'full') return
  if (restored.csrf !== csrf.value) {
    const current = await adminUI.readWorkspace(locale.value)
    if (!active) return
    if (current.account_id !== accountID) throw new AdminAuthError(403, 'account_changed')
  }
  await submitAdminAuth('logout', restored.csrf, {})
}

async function signOut() {
  if (blocked.value) return
  pending.value = true
  notice.value = ''
  failure.value = ''
  try {
    await endCurrentSession()
    if (!active) return
    const language = locale.value
    notice.value = 'signed_out'
    resetWorkspace()
    phase.value = null
    await navigation.clearWorkspaceLocation()
    await refresh(true, language)
  }
  catch (error: unknown) {
    if (active) handleFailure(error)
  }
  finally {
    pending.value = false
  }
}

function collectionLabel(entry: CollectionIdentity) {
  return collectionDisplayName(entry, locale.value, key => Object.hasOwn(catalog.value.messages, key) ? t(key) : key)
}

const registryNames = computed(() => collectionChoiceNames(registry.value?.collections ?? [], collectionLabel))
const contentNames = computed(() => collectionChoiceNames(navigation.contentCollections.value, collectionLabel))
function collectionChoiceLabel(entry: CollectionIdentity) {
  const names = activeTool.value === 'registry' ? registryNames.value : contentNames.value
  return names.get(entry.type_key) ?? collectionLabel(entry)
}

const canExtendSelectedFields = computed(() => registry.value?.collections
  .some(entry => entry.type_key === registrySelection.value && entry.can_extend_field_access) ?? false)

const inventorySearch = ref('')
const inventoryPageSize = 20
const inventoryLimit = ref(inventoryPageSize)
watch(inventorySearch, () => { inventoryLimit.value = inventoryPageSize })
const inventory = computed(() => {
  const language = locale.value
  const term = inventorySearch.value.trim().toLocaleLowerCase(language)
  return (registry.value?.collections ?? [])
    .filter(entry => collectionChoiceLabel(entry).toLocaleLowerCase(language).includes(term))
    .sort((a, b) => collectionChoiceLabel(a).localeCompare(collectionChoiceLabel(b), language))
})

function rememberWorkspaceFocus(event: FocusEvent | MouseEvent | KeyboardEvent) {
  if (!(event.target instanceof Element)) return
  const control = event.target.closest<HTMLElement>('button, input, select, textarea, a, summary, [tabindex]')
  if (!control) return
  workspaceFocus = control
  if (event.type === 'click' && notice.value === 'identity_confirmed') notice.value = ''
}

async function confirmActionIdentity() {
  if (confirmingIdentity.value || phase.value !== 'full') return
  identityReturnFocus = workspaceFocus
  confirmingIdentity.value = true
  identityFailure.value = identityLimited.value ? 'limited' : ''
  notice.value = ''
  await nextTick()
  if (active && confirmingIdentity.value) identityDialog.value?.showModal()
}

async function closeIdentityDialog() {
  const target = identityReturnFocus
  identityReturnFocus = undefined
  confirmingIdentity.value = false
  identityFailure.value = ''
  identityDialog.value?.close()
  await nextTick()
  if (phase.value === 'full') {
    target?.focus()
    if (document.activeElement !== target) await focusHeading()
  }
}

function cancelIdentityConfirmation() {
  if (!identityPending.value) void closeIdentityDialog()
}

async function handleIdentityFailure(error: unknown) {
  identityFailure.value = 'unavailable'
  if (!(error instanceof AdminAuthError)) return
  if (error.code === 'invalid_credentials') {
    identityFailure.value = 'invalid_credentials'
  }
  else if (error.status === 429) {
    identityFailure.value = 'limited'
    identityLimited.value = true
    identityRetryTimer = setTimeout(() => { identityLimited.value = false }, Math.min(error.retryAfter ?? 900, 86400) * 1000)
  }
  else if (error.status === 401 || error.code === 'csrf_failed') {
    identityFailure.value = 'changed'
    await refresh(true)
  }
}

async function submitIdentityConfirmation(event: SubmitEvent) {
  if (identityPending.value || identityLimited.value) return
  const form = event.currentTarget
  if (!(form instanceof HTMLFormElement)) return
  identityPending.value = true
  identityFailure.value = ''
  const fields = takeAuthFields(form, 'password')
  try {
    const token = await submitAdminAuth('step-up', csrf.value, fields)
    if (!active) return
    csrf.value = token
    notice.value = 'identity_confirmed'
    await closeIdentityDialog()
  }
  catch (error: unknown) {
    if (active) await handleIdentityFailure(error)
  }
  finally {
    identityPending.value = false
  }
}

async function refreshPublishedCatalog() {
  await catalogs.refreshPublished(locale.value)
}

function revalidateWorkspaceOnFocus() {
  if (workspaceOpen.value && !pending.value && !changingLanguage.value) void catalogs.update(locale.value, false)
}

onMounted(() => {
  stopObservingHistory = navigation.observeHistory(() => workspaceOpen.value)
  loadPreferences()
  window.addEventListener('focus', revalidateWorkspaceOnFocus)
  void refresh()
})
onBeforeUnmount(() => {
  active = false
  stopObservingHistory?.()
  csrf.value = ''
  window.removeEventListener('focus', revalidateWorkspaceOnFocus)
  window.removeEventListener('beforeunload', warnBeforeLeaving)
  if (retryTimer) clearTimeout(retryTimer)
  if (identityRetryTimer) clearTimeout(identityRetryTimer)
})
</script>

<template>
  <div class="admin-shell">
    <header class="admin-header" :class="{ 'admin-header--signed-in': workspaceOpen }">
      <div class="admin-brand">
        <span class="admin-name">{{ catalog.title }}</span>
        <small>{{ t('admin.name') }}</small>
      </div>
      <div class="admin-preferences">
        <LanguageSwitcher
          :label="t('common.language')" :current="catalog.language" :choices="catalog.languages"
          :flags="catalog.language_flags"
          :busy="pending || changingLanguage" @select="catalogs.selectLanguage"
        />
        <ThemeSwitcher v-model="theme" :translate="t" @update:model-value="savePreference('admin-theme', $event)" />
        <template v-if="workspaceOpen">
          <button
            type="button" class="admin-header-action"
            :aria-label="t('admin.account')" :title="t('admin.account')"
            :aria-current="activeTool === 'account' ? 'page' : undefined" :disabled="blocked || editingState.busy"
            @click="navigation.selectTool('account')"
          ><PreferenceIcon name="account" /></button>
          <button
            type="button" class="admin-header-action"
            :aria-label="t('admin.sign_out')" :title="t('admin.sign_out')" :disabled="blocked || editingState.busy"
            @click="navigation.navigate(() => { void signOut() })"
          ><PreferenceIcon name="sign-out" /></button>
        </template>
      </div>
    </header>

    <dialog v-if="workspaceOpen" ref="leaveDialog" class="admin-dialog admin-leave" aria-labelledby="admin-leave-title" @close="navigation.clearLeaveAction">
      <h2 id="admin-leave-title">{{ t('admin.leave_unsaved') }}</h2>
      <form method="dialog" class="admin-actions">
        <button type="submit" autofocus>{{ t('admin.stay_editing') }}</button>
        <button type="button" @click="navigation.completeNavigation">{{ t('admin.discard_changes') }}</button>
      </form>
    </dialog>
    <dialog
      v-if="workspaceOpen" ref="identityDialog" class="admin-dialog admin-step-up" aria-labelledby="admin-step-up-title"
      aria-describedby="admin-step-up-help" @cancel.prevent="cancelIdentityConfirmation"
    >
      <h2 id="admin-step-up-title">{{ t('admin.fresh_auth') }}</h2>
      <p id="admin-step-up-help">{{ t('admin.step_up_required') }}</p>
      <p v-if="identityFailure" id="admin-step-up-error" class="admin-error" role="alert">{{ t(`admin.${identityFailure}`) }}</p>
      <output v-if="identityPending" class="admin-status">{{ t('admin.working') }}</output>
      <form v-if="confirmingIdentity" :aria-busy="identityPending" @submit.prevent="submitIdentityConfirmation">
        <label for="admin-step-up-password">{{ t('admin.password') }}</label>
        <input
          id="admin-step-up-password" name="password" type="password" autocomplete="current-password" required autofocus
          :readonly="identityPending" :aria-describedby="identityFailure ? 'admin-step-up-error' : undefined"
        >
        <div class="admin-actions">
          <button type="submit" :disabled="identityPending || identityLimited">{{ t('admin.unlock') }}</button>
          <button type="button" class="admin-secondary" :disabled="identityPending" @click="cancelIdentityConfirmation">{{ t('admin.cancel') }}</button>
        </div>
      </form>
    </dialog>
    <div :class="{ 'admin-workspace': workspaceOpen }">
      <AdminWorkspaceSidebar
        v-if="workspaceOpen" v-model:show-labels="showNavigationLabels"
        :navigation="navigation" :locked="navigationLocked" :translate="t" :collection-label="collectionChoiceLabel"
      />
      <main
        ref="workingArea" class="admin-card" :class="{ 'admin-card--workspace': workspaceOpen }" :aria-labelledby="editorOwnsHeading ? 'draft-editor-heading' : 'admin-heading'"
        @focusin="rememberWorkspaceFocus" @click.capture="rememberWorkspaceFocus" @keydown.capture="rememberWorkspaceFocus"
      >
        <h1 v-if="!editorOwnsHeading" id="admin-heading" tabindex="-1" dir="auto">{{ localizedTitle }}</h1>
        <output v-if="notice" class="admin-status">{{ t(`admin.${notice}`) }}</output>
        <p v-if="failure" id="admin-auth-error" class="admin-error" role="alert">{{ t(`admin.${failure}`) }}</p>
        <p v-if="catalogFailure" class="admin-error" role="alert">{{ t('admin.unavailable') }}</p>
        <output v-if="pending && phase !== null" class="admin-status">{{ t('admin.working') }}</output>

        <form v-if="phase === 'preauth'" class="admin-login-form" :aria-busy="pending" @submit.prevent="signIn">
          <label for="admin-login">{{ t('admin.login') }}</label>
          <input id="admin-login" name="login" type="text" :defaultValue="signInLogin" :readonly="pending" required autocomplete="username" spellcheck="false">
          <label for="admin-password">{{ t('admin.password') }}</label>
          <input
            id="admin-password" ref="signInPassword" name="password" type="password" required autocomplete="current-password" :readonly="pending"
            :aria-invalid="failure === 'invalid_credentials' || undefined" :aria-describedby="failure ? 'admin-auth-error' : undefined"
          >
          <button type="submit" :disabled="blocked">{{ t('admin.sign_in_action') }}</button>
        </form>

        <template v-else-if="phase === 'full' && workspaceCatalog">
          <PortalSettings
            v-if="isPortalTool(activeTool)"
            :page="portalPage" :permission-texts="permissionTexts" :csrf="csrf" :ui-language="locale" :ui-messages="catalog.messages" :translate="t"
            @update:permission-texts="navigation.updatePermissionTexts"
            @show-page="navigation.openPortalPage" @published="refreshPublishedCatalog"
            @step-up="confirmActionIdentity" @session-changed="refresh(true)" @editing-state="editingState = $event"
          />
          <template v-if="activeTool === 'content' || activeTool === 'registry'">
            <p v-if="collectionNavigationLoading"><output>{{ t('admin.working') }}</output></p>
            <template v-if="collectionNavigationError">
              <p role="alert">{{ t(collectionNavigationError) }}</p>
              <button type="button" @click="navigation.loadCollectionNavigation(activeTool)">{{ t('admin.retry') }}</button>
            </template>
            <AdminContentWorkspace
              v-else-if="activeTool === 'content' && selectedContent" :key="selectedContent.type_id"
              :collection="selectedContent" :collection-label="collectionLabel(selectedContent)" :item-id="contentDraft"
              :csrf="csrf" :ui-language="locale" :translate="t"
              :default-language="workspaceCatalog.default_language" :slug-rules="workspaceCatalog.slug_rules"
              @select-draft="navigation.selectDraft" @editor-open="contentEditorOpen = $event"
              @step-up="confirmActionIdentity" @session-changed="refresh(true)" @editing-state="editingState = $event"
            />
            <p v-else-if="activeTool === 'content' && !collectionNavigationLoading">{{ t('admin.content_no_collections') }}</p>
            <template v-else-if="activeTool === 'registry' && registry">
              <AdminTypeBuilder
                v-if="registryCreating || registrySelection" :key="registryForm"
                :collection-key="registrySelection" :renderers="registry.items" :csrf="csrf" :ui-language="locale" :translate="t"
                :languages="catalog.languages" :slug-rules="workspaceCatalog.slug_rules" :collection-label="collectionLabel"
                :collections="registry.collections" :can-initialize-collection="registry.can_initialize_access" :can-initialize-fields="canExtendSelectedFields"
                @refreshed="navigation.refreshCollectionSummary" @saved="navigation.collectionSaved" @close="returnToCollections" @step-up="confirmActionIdentity" @session-changed="refresh(true)" @editing-state="editingState = $event"
              />
              <div v-else ref="collectionOverview" class="admin-collection-overview">
                <button type="button" class="admin-collection-action" @click="navigation.selectRegistry('', true)">
                  <AdminIcon name="add" />
                  {{ t('admin.registry_create') }}
                </button>
                <label v-if="registry.collections.length" class="builder-control">
                  {{ t('admin.registry_search_collections') }}
                  <input v-model="inventorySearch" type="search">
                </label>
                <ul v-if="inventory.length" :aria-label="t('admin.content_collections')">
                  <li v-for="entry in inventory.slice(0, inventoryLimit)" :key="entry.type_id">
                    <button type="button" class="admin-record admin-collection-action" :data-collection-key="entry.type_key" @click="navigation.selectRegistry(entry.type_key)">
                      <AdminIcon name="collection" :icon-svg="entry.icon_svg" />
                      <span class="admin-record-name" dir="auto">{{ collectionChoiceLabel(entry) }}</span>
                      <small class="admin-state">{{ t(entry.enabled ? 'admin.registry_enabled_notice' : 'admin.registry_disabled_notice') }}</small>
                    </button>
                  </li>
                </ul>
                <p v-else>{{ t(inventorySearch ? 'admin.registry_no_matches' : 'admin.content_no_collections') }}</p>
                <button v-if="inventoryLimit < inventory.length" type="button" class="admin-secondary" @click="inventoryLimit += inventoryPageSize">
                  {{ t('admin.content_more_collections') }}
                </button>
              </div>
            </template>
          </template>
          <AdminAccount
            v-if="activeTool === 'account'" :csrf="csrf" :ui-language="locale" :translate="t"
            @step-up="confirmActionIdentity" @session-changed="refresh(true)" @editing-state="editingState = $event"
          />
          <p v-if="activeTool === 'account' && navigation.noCollectionsOnEntry.value">{{ t('admin.content_no_collections') }}</p>
          <template v-if="activeTool === 'access'">
            <AdminUsers v-if="accessSection === 'users'" :csrf="csrf" :ui-language="locale" :translate="t" @step-up="confirmActionIdentity" @session-changed="refresh(true)" @editing-state="editingState = $event" />
            <AdminRoles v-else-if="accessSection === 'roles'" :csrf="csrf" :ui-language="locale" :translate="t" @permission-texts="navigation.openPermissionTexts" @step-up="confirmActionIdentity" @session-changed="refresh(true)" @editing-state="editingState = $event" />
            <AdminAudit v-else-if="accessSection === 'audit'" :ui-language="locale" :translate="t" @session-changed="refresh(true)" />
            <AdminSessionPolicy
              v-else-if="accessSection === 'security'" :csrf="csrf" :translate="t"
              @step-up="confirmActionIdentity" @session-changed="refresh(true)" @editing-state="editingState = $event"
            />
            <AdminRatePolicy
              v-else :csrf="csrf" :translate="t"
              @step-up="confirmActionIdentity" @session-changed="refresh(true)" @editing-state="editingState = $event"
            />
          </template>
        </template>
        <button v-else-if="!phase && !pending" type="button" :disabled="limited" @click="refresh(true)">{{ t('admin.retry') }}</button>
      </main>
    </div>
  </div>
</template>

<style src="../assets/admin-records.css"></style>
<style src="../assets/admin-controls.css"></style>
<style src="../assets/admin-dropdowns.css"></style>

<style scoped>
@import '../assets/admin-sign-in.css';

.admin-collection-overview {
  display: grid;
  justify-items: start;
  gap: 1rem;
}

.admin-collection-action {
  display: inline-flex;
  align-items: center;
  gap: .5rem;
}

.admin-collection-overview ul {
  inline-size: min(100%, 54rem);
  list-style: none;
  margin: 0;
  padding: 0;
  border-block-start: 1px solid var(--admin-divider);
}

.admin-collection-overview li .admin-collection-action {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  inline-size: 100%;
  min-block-size: 44px;
  border: 0;
  border-block-end: 1px solid var(--admin-divider);
  border-radius: 0;
  text-align: start;
  overflow-wrap: anywhere;
}

.admin-collection-overview small { color: var(--admin-muted); }

@media (max-width: 36rem) {
  .admin-collection-overview li .admin-collection-action { grid-template-columns: auto minmax(0, 1fr); }
  .admin-collection-overview small { grid-column: 2; }
}
</style>
