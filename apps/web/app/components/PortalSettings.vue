<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { getPortalSettings } from '~/utils/admin-site-settings'
import type { LanguageDirectoryEntry, EditablePortal, PortalSettingsPage, ScopedSettingsSection } from '~/utils/admin-site-settings'
import { invalidSlugRuleIndex, type SlugRule } from '~/utils/slug-suggestion'
import { PortalCatalogDrafts, incompleteCatalog } from '~/features/portal-settings/PortalCatalogDrafts'
import { PortalRevisionPublication } from '~/features/portal-settings/PortalRevisionPublication'
import { PortalSiteDrafts, isPortalAccent } from '~/features/portal-settings/PortalSiteDrafts'
import { PortalSlugRuleDraft } from '~/features/portal-settings/PortalSlugRuleDraft'
import { ScopedPortalPublication } from '~/features/portal-settings/ScopedPortalPublication'

const props = defineProps<{
  page: PortalSettingsPage
  permissionTexts: boolean
  csrf: string
  uiLanguage: string
  uiMessages: Record<string, string>
  translate: (key: string) => string
}>()
const emit = defineEmits<{
  published: []
  'show-page': [page: PortalSettingsPage]
  'update:permission-texts': [enabled: boolean]
  'editing-state': [state: { dirty: boolean, busy: boolean }]
  'step-up': []
  'session-changed': []
}>()

const editableSettings = ref<EditablePortal | null>(null)
const savedValueDifferences = ref(new Map<string, string[]>())
const translate = (key: string) => props.translate(key)
const removedValueLabel = () => translate('admin.settings_removed_value')
const recordSavedValues = (scope: string, values: string[]) => savedValueDifferences.value.set(scope, values)
const catalogDrafts = new PortalCatalogDrafts(editableSettings, localeLabel, translate, recordSavedValues)
const siteDrafts = new PortalSiteDrafts(editableSettings, removedValueLabel, recordSavedValues)
const slugRuleDraft = new PortalSlugRuleDraft(editableSettings, localeLabel, removedValueLabel, recordSavedValues)
const {
  selectedLanguage, catalogTarget, registryRepairRequired, registryKeysReloaded, editedCatalogCodes, dirty,
  messages, reference, catalogLanguages, disabledCatalogCodes,
} = catalogDrafts
const { detailsDraft, detailsDirty, localeDefaultsDraft, localeDefaultsDirty, flagUpdates, flagLanguage, accentDraft, pickerColor } = siteDrafts
const { rules: slugRulesDraft, dirty: slugRulesDirty } = slugRuleDraft
const translations = ref<{ showMissing: () => Promise<void>, focusActive: () => Promise<void>, focusRemoval: () => Promise<void> }>()
const slugRules = ref<{ showInvalid: (index: number) => Promise<void>, focusActive: () => Promise<void> }>()
const languageDirectory = ref<{ openLanguage: (code: string) => Promise<void> }>()
const flagDetails = ref<HTMLDetailsElement>()
const flagEditor = ref<{ focusInvalid: () => void }>()
const settingsPanel = ref<HTMLDivElement>()
const accentInput = ref<HTMLInputElement>()
const titleInput = ref<HTMLInputElement>()
const defaultLanguageInput = ref<HTMLSelectElement>()
const publicationStatus = ref<HTMLOutputElement | null>(null)
const languageEditing = ref({ dirty: false, busy: false })
let active = true

const publication = new ScopedPortalPublication({
  settings: editableSettings, catalogs: catalogDrafts, site: siteDrafts, slugRules: slugRuleDraft, savedValueDifferences,
  section: pageScope(props.page),
  csrf: () => props.csrf,
  isActive: () => active,
  otherSaveInProgress: () => busy.value || languageEditing.value.busy,
  translate,
  started: () => { notice.value = '' },
  published: () => emit('published'),
  sessionChanged: () => emit('session-changed'),
})
const {
  busy: scopedBusy, notice: scopedNotice, failure: scopedFailure, pendingDraftConflict,
  hasReportedConflict: scopedConflict,
} = publication
const revision: PortalRevisionPublication = new PortalRevisionPublication({
  settings: editableSettings, catalogs: catalogDrafts, scoped: publication,
  csrf: () => props.csrf,
  uiLanguage: () => props.uiLanguage,
  isActive: () => active,
  syncDrafts: loadScopeEditors,
  validate: validateSettings,
  invalidFlag: () => { void focusInvalidFlag() },
  stepUp: () => emit('step-up'),
  sessionChanged: () => emit('session-changed'),
  published: () => emit('published'),
})
const { busy, notice, conflict, failure } = revision

watch(messages, () => {
  const editable = editableSettings.value
  if (scopedFailure.value === 'admin.settings_complete_catalog' && editable &&
      catalogDrafts.catalogCompleteness(editable, selectedLanguage.value) === 'complete') {
    scopedFailure.value = ''
  }
  if (failure.value === 'admin.settings_complete_catalog' && editable &&
      !incompleteCatalog(Object.fromEntries(catalogDrafts.catalogsByLanguage.value), editable.message_keys)) {
    failure.value = ''
  }
})

const scopeEdited = computed(() => {
  switch (props.page) {
    case 'identity': return detailsDirty.value
    case 'appearance': return !!editableSettings.value && accentDraft.value !== editableSettings.value.settings.accent
    case 'language-preferences': return localeDefaultsDirty.value
    case 'languages': return Object.hasOwn(flagUpdates.value, flagLanguage.value)
    case 'address-rules': return slugRulesDirty.value
    default: return catalogDrafts.hasCatalogEdit(selectedLanguage.value)
  }
})
watch(scopeEdited, edited => { if (edited) scopedNotice.value = '' })

const hasEdits = computed(() => languageEditing.value.dirty || dirty.value || siteDrafts.dirty.value || slugRulesDirty.value)
watch([hasEdits, () => busy.value || scopedBusy.value || languageEditing.value.busy], ([edited, saving]) => {
  emit('editing-state', { dirty: edited, busy: saving })
})

function errorMessage(key: string) {
  failure.value = key
}

function pageScope(page: PortalSettingsPage): ScopedSettingsSection {
  const scopes: Record<PortalSettingsPage, ScopedSettingsSection> = {
    identity: 'details', appearance: 'appearance', languages: 'language-flags', translations: 'catalogs',
    'language-preferences': 'locale-defaults', 'address-rules': 'slug-rules',
  }
  return scopes[page]
}

function loadScopeEditors(editable: EditablePortal) {
  siteDrafts.sync(editable)
  slugRuleDraft.sync(editable)
}

async function refreshLanguageSettings(entry: LanguageDirectoryEntry) {
  scopedBusy.value = true
  try {
    const fresh = await getPortalSettings()
    if (!active) return
    if (editableSettings.value && dirty.value) fresh.version = editableSettings.value.version
    catalogDrafts.preserveCatalogVersions(fresh)
    loadScopeEditors(fresh)
    editableSettings.value = fresh
    if (!entry.enabled) {
      if (selectedLanguage.value === entry.language.code) selectedLanguage.value = fresh.settings.fallback_language
    }
    emit('published')
  } catch (error: unknown) {
    if (active) revision.handleFailure(error)
  } finally {
    scopedBusy.value = false
  }
}

async function showLanguageTranslations(code: string) {
  selectedLanguage.value = code
  await showPage('translations')
  await translations.value?.focusActive()
}

async function showPage(target: PortalSettingsPage) {
  if (props.page === target) return
  emit('show-page', target)
  await nextTick()
}

async function focusInvalidFlag() {
  await showPage('languages')
  const code = Object.keys(flagUpdates.value)[0]
  if (code) await languageDirectory.value?.openLanguage(code)
  await focusScopeControl('language-flags')
}

function updateSlugRules(rules: SlugRule[]) {
  slugRulesDraft.value = rules
  if (scopedFailure.value === 'admin.slug_rules_invalid') scopedFailure.value = ''
  if (failure.value === 'admin.slug_rules_invalid') failure.value = ''
}

function updateLanguageFlags(flags: Record<string, string>) {
  flagUpdates.value = flags
  if (scopedFailure.value === 'admin.language_flag_invalid') scopedFailure.value = ''
}

watch(() => props.page, () => { notice.value = '' })

watch([() => props.page, flagLanguage, selectedLanguage], () => publication.selectScope(pageScope(props.page)))

async function saveScoped(scope: ScopedSettingsSection) {
  const saved = await publication.save(scope, (editable, code) => validateScopedDraft(editable, scope, code))
  if (saved) await focusScopedResult(scope)
}

function startCatalogRemoval(code: string) {
  publication.selectScope('catalogs')
  catalogDrafts.selectRemovalTarget(code)
  if (catalogDrafts.hasSavedCatalog(code) && (registryRepairRequired.value || editableSettings.value?.has_draft)) void focusCatalogRemoval()
}
async function confirmCatalogRemoval() {
  const code = catalogTarget.value
  if (!code || busy.value || scopedBusy.value || pendingDraftConflict.value) return
  if (!catalogDrafts.hasSavedCatalog(code)) {
    catalogDrafts.discardNewCatalog(code)
    await translations.value?.focusActive()
    return
  }
  if (!registryRepairRequired.value) await publication.save('catalogs', async () => true, true)
  await focusCatalogRemoval()
}

async function focusCatalogRemoval() {
  if (!active) return
  if (pendingDraftConflict.value || editableSettings.value?.has_draft || registryRepairRequired.value) {
    catalogTarget.value = ''
    await nextTick()
    settingsPanel.value?.querySelector<HTMLButtonElement>('button[data-catalog-recovery]:enabled')?.focus()
  } else if (catalogTarget.value) await translations.value?.focusRemoval()
  else await focusScopedResult('catalogs')
}

async function focusScopedResult(scope: ScopedSettingsSection) {
  if (!active || pendingDraftConflict.value || scopedFailure.value === 'admin.changed') return
  if (publication.hasConflict(scope)) {
    await nextTick()
    settingsPanel.value?.querySelector<HTMLButtonElement>(`[data-reload-scope="${scope}"]`)?.focus()
  } else if (scopedFailure.value) {
    await focusScopeControl(scope)
  } else if (scopedNotice.value) {
    await nextTick()
    settingsPanel.value?.querySelector<HTMLOutputElement>(`[data-saved-scope="${scope}"]`)?.focus()
  }
}

async function validateScopedDraft(editable: EditablePortal, scope: ScopedSettingsSection, code: string) {
  if (scope === 'slug-rules') return validateSlugRulesDraft()
  if (scope === 'catalogs') return canSaveCatalog(editable, code)
  return true
}

async function canSaveCatalog(editable: EditablePortal, code: string) {
  const completeness = catalogDrafts.catalogCompleteness(editable, code)
  if (completeness !== 'incomplete') return completeness === 'complete'
  scopedNotice.value = ''
  scopedFailure.value = 'admin.settings_complete_catalog'
  await translations.value?.showMissing()
  return false
}

async function validateSlugRulesDraft() {
  const index = invalidSlugRuleIndex(slugRulesDraft.value)
  if (index < 0) return true
  scopedNotice.value = ''
  scopedFailure.value = 'admin.slug_rules_invalid'
  await slugRules.value?.showInvalid(index)
  return false
}

async function refreshScoped(scope: ScopedSettingsSection) {
  const removing = scope === 'catalogs' && catalogTarget.value
  const refreshed = await publication.refresh(scope)
  if (removing) {
    if (refreshed && !scopedConflict.value && !scopedFailure.value && !catalogDrafts.hasSavedCatalog(removing)) {
      catalogTarget.value = ''
      scopedNotice.value = 'admin.settings_catalog_already_unpublished'
    }
    await focusCatalogRemoval()
  } else if (refreshed) await refocusScopedInput(scope)
}

function localeLabel(code: string) {
  return editableSettings.value?.languages.find(language => language.code === code)?.native_name ?? code
}

async function refocusScopedInput(scope: ScopedSettingsSection) {
  if (!active || scopedConflict.value || scopedFailure.value) return
  await focusScopeControl(scope)
}

async function focusScopeControl(scope: ScopedSettingsSection) {
  await nextTick()
  switch (scope) {
    case 'details':
      titleInput.value?.focus()
      break
    case 'appearance':
      accentInput.value?.focus()
      break
    case 'locale-defaults':
      defaultLanguageInput.value?.focus()
      break
    case 'slug-rules':
      await slugRules.value?.focusActive()
      break
    case 'catalogs':
      await translations.value?.focusActive()
      break
    default:
      if (flagDetails.value) flagDetails.value.open = true
      flagEditor.value?.focusInvalid()
  }
}

async function reviewPendingDraft() {
  if (pendingDraftConflict.value && !dirty.value) await revision.load()
  if (pendingDraftConflict.value) {
    conflict.value = true
    errorMessage('admin.settings_conflict')
  }
  await showPage('identity')
}

function invalidSettingsSection(editable: EditablePortal): PortalSettingsPage | undefined {
  const settings = editable.settings
  if (!settings.title.trim()) return 'identity'
  if (!isPortalAccent(settings.accent)) return 'appearance'
  if (!editable.languages.some(language => language.code === settings.default_language) ||
      !catalogLanguages.value.some(language => language.code === settings.fallback_language)) return 'language-preferences'
  return undefined
}

async function validateSettings(editable: EditablePortal, catalogs: EditablePortal['catalogs']) {
  const invalidSection = invalidSettingsSection(editable)
  if (invalidSection) {
    errorMessage('admin.settings_invalid')
    await showPage(invalidSection)
    return false
  }
  const invalidRule = invalidSlugRuleIndex(editable.slug_rules)
  if (invalidRule >= 0) {
    notice.value = ''
    errorMessage('admin.slug_rules_invalid')
    await showPage('address-rules')
    await slugRules.value?.showInvalid(invalidRule)
    return false
  }
  const incomplete = incompleteCatalog(catalogs, editable.message_keys)
  if (incomplete) {
    selectedLanguage.value = incomplete
    notice.value = ''
    errorMessage('admin.settings_complete_catalog')
    await showPage('translations')
    await translations.value?.showMissing()
    return false
  }
  return true
}

async function save() {
  if (await revision.publish()) {
    await nextTick()
    publicationStatus.value?.focus()
  }
}

onMounted(() => revision.load())
onBeforeUnmount(() => {
  active = false
  publication.dispose()
})
</script>

<template>
  <div ref="settingsPanel" class="portal-settings" :aria-busy="busy || scopedBusy">
    <output v-if="notice" ref="publicationStatus" tabindex="-1">{{ translate(notice) }}</output>
    <output v-if="busy">{{ translate('admin.working') }}</output>
    <p v-if="failure" id="portal-settings-error" role="alert">{{ translate(failure) }}</p>
    <button v-if="conflict" type="button" :disabled="busy || scopedBusy" @click="revision.load()">{{ translate('admin.reload_settings') }}</button>
    <button v-else-if="!editableSettings && failure" type="button" :disabled="busy || scopedBusy" @click="revision.load()">{{ translate('admin.retry') }}</button>

    <template v-if="page !== 'identity' && (editableSettings?.has_draft || pendingDraftConflict)">
      <p><output>{{ translate('admin.settings_scoped_pending') }}</output></p>
      <div><button type="button" data-catalog-recovery :disabled="busy || scopedBusy" @click="reviewPendingDraft">{{ translate('admin.settings_identity') }}</button></div>
    </template>

    <form
      v-if="editableSettings && page === 'appearance'" class="admin-domain settings-focused-form"
      aria-labelledby="admin-heading" @submit.prevent="saveScoped('appearance')"
    >
      <fieldset class="settings-fields" :disabled="busy || scopedBusy || editableSettings.has_draft || pendingDraftConflict">
        <dl class="settings-color-comparison">
          <div>
            <dt>{{ translate('admin.settings_current_color') }}</dt>
            <dd><span class="settings-swatch" :style="{ backgroundColor: editableSettings.settings.accent }" aria-hidden="true" /><code>{{ editableSettings.settings.accent }}</code></dd>
          </div>
          <div v-if="pickerColor && pickerColor !== editableSettings.settings.accent">
            <dt>{{ translate('admin.settings_selected_color') }}</dt>
            <dd><span class="settings-swatch" :style="{ backgroundColor: pickerColor }" aria-hidden="true" /><code>{{ pickerColor }}</code></dd>
          </div>
        </dl>
        <label for="portal-accent">{{ translate('admin.accent') }}</label>
        <div class="settings-accent">
          <input id="portal-accent" ref="accentInput" v-model="accentDraft" aria-describedby="portal-accent-help" pattern="#[0-9a-fA-F]{6}" required>
          <input
            type="color" :aria-label="translate('admin.settings_choose_accent')" :value="pickerColor"
            @input="accentDraft = ($event.target as HTMLInputElement).value"
          >
        </div>
        <p id="portal-accent-help">{{ translate('admin.settings_accent_help') }} <code>#536f89</code></p>
      </fieldset>
      <AdminDomainHeader
        :save-label="translate('admin.settings_save_appearance')" show-save-label
        :disabled="publication.saveBlocked('appearance') || accentDraft === editableSettings.settings.accent"
      >
        <template v-if="scopeEdited" #actions><small>{{ translate('admin.draft_unsaved') }}</small></template>
      </AdminDomainHeader>
      <PortalScopeFeedback v-bind="publication.feedback('appearance')" @reload="refreshScoped('appearance')" />
    </form>

    <PortalLanguageDirectory
      v-if="editableSettings" v-show="page === 'languages'" ref="languageDirectory"
      :visible="page === 'languages'" :disabled="busy || scopedBusy || editableSettings.has_draft || pendingDraftConflict"
      :csrf="csrf" :translate="translate" :catalog-codes="editableSettings.has_draft ? null : Object.keys(editableSettings.catalogs)"
      :pending-codes="[...editedCatalogCodes, ...Object.keys(flagUpdates)]"
      @changed="refreshLanguageSettings" @selected="flagLanguage = $event" @translations="showLanguageTranslations"
      @editing-state="languageEditing = $event" @step-up="emit('step-up')" @session-changed="emit('session-changed')"
    >
      <template #flag="{ code, disabled }">
        <details ref="flagDetails" :key="code" class="settings-language-flag">
          <summary>
            {{ translate('admin.language_flags') }}
            <span v-if="Object.hasOwn(flagUpdates, code)">{{ translate('admin.draft_unsaved') }}</span>
          </summary>
          <form @submit.prevent="saveScoped('language-flags')">
            <fieldset class="settings-fields" :disabled="disabled || busy || scopedBusy || editableSettings.has_draft || pendingDraftConflict">
              <PortalLanguageFlags
                ref="flagEditor" :language="code" :model-value="flagUpdates"
                :flags="editableSettings.language_flags ?? {}" :translate="translate"
                :invalid="scopedFailure === 'admin.language_flag_invalid'" @update:model-value="updateLanguageFlags"
              />
            </fieldset>
            <AdminDomainHeader
              :save-label="translate('admin.language_flag_save')" show-save-label
              :disabled="disabled || publication.saveBlocked('language-flags') || !Object.hasOwn(flagUpdates, code)"
            />
            <PortalScopeFeedback v-bind="publication.feedback('language-flags')" @reload="refreshScoped('language-flags')" />
          </form>
        </details>
      </template>
    </PortalLanguageDirectory>

    <form
      v-if="editableSettings && page === 'identity' && detailsDraft"
      class="admin-domain settings-focused-form" aria-labelledby="admin-heading"
      @submit.prevent="editableSettings.has_draft ? save() : saveScoped('details')">
      <fieldset class="settings-fields settings-field-grid" :disabled="busy || scopedBusy || pendingDraftConflict">
        <div class="settings-field">
          <label for="portal-title">{{ translate('admin.portal_name') }}</label>
          <input v-if="editableSettings.has_draft" id="portal-title" :value="editableSettings.settings.title" readonly>
          <input v-else id="portal-title" ref="titleInput" v-model="detailsDraft.title" maxlength="200" required>
        </div>
        <div class="settings-field">
          <label for="portal-tagline">{{ translate('admin.tagline') }}</label>
          <input v-if="editableSettings.has_draft" id="portal-tagline" :value="editableSettings.settings.tagline" readonly>
          <input v-else id="portal-tagline" v-model="detailsDraft.tagline" maxlength="300">
        </div>
        <div class="settings-field">
          <label for="portal-description">{{ translate('admin.description') }}</label>
          <textarea v-if="editableSettings.has_draft" id="portal-description" :value="editableSettings.settings.description" readonly rows="3" />
          <textarea v-else id="portal-description" v-model="detailsDraft.description" maxlength="2000" rows="3" />
        </div>
        <div class="settings-field">
          <label for="portal-notice">{{ translate('admin.notice') }}</label>
          <textarea v-if="editableSettings.has_draft" id="portal-notice" :value="editableSettings.settings.notice" readonly rows="3" />
          <textarea v-else id="portal-notice" v-model="detailsDraft.notice" maxlength="2000" rows="3" />
        </div>
      </fieldset>
      <AdminDomainHeader
        v-if="!editableSettings.has_draft" :save-label="translate('admin.settings_save_changes')" show-save-label
        :disabled="!detailsDirty || publication.saveBlocked('details') || conflict"
      >
        <template v-if="scopeEdited" #actions><small>{{ translate('admin.draft_unsaved') }}</small></template>
      </AdminDomainHeader>
      <div v-else class="settings-actions">
        <button type="submit" class="settings-primary" :disabled="busy || scopedBusy || conflict || pendingDraftConflict">
          {{ translate('admin.settings_apply_pending') }}
        </button>
      </div>
      <PortalScopeFeedback v-bind="publication.feedback('details')" @reload="refreshScoped('details')" />
      <p v-if="editableSettings.has_draft">{{ translate('admin.settings_pending') }}</p>
    </form>

    <form
      v-if="editableSettings && page === 'language-preferences' && localeDefaultsDraft"
      class="admin-domain settings-focused-form" aria-labelledby="admin-heading" @submit.prevent="saveScoped('locale-defaults')"
    >
      <fieldset class="settings-fields settings-field-grid" :disabled="busy || scopedBusy || editableSettings.has_draft || pendingDraftConflict">
        <div class="settings-field">
          <label for="portal-default-language">{{ translate('admin.default_language') }}</label>
          <select id="portal-default-language" ref="defaultLanguageInput" v-model="localeDefaultsDraft.default_language" required>
            <option v-for="item in editableSettings.languages" :key="item.code" :value="item.code" :lang="item.code" :dir="item.direction">
              {{ item.native_name }}
            </option>
          </select>
        </div>
        <div class="settings-field">
          <label for="portal-fallback-language">{{ translate('admin.fallback_language') }}</label>
          <select id="portal-fallback-language" v-model="localeDefaultsDraft.fallback_language" required>
            <option v-for="item in catalogLanguages" :key="item.code" :value="item.code" :lang="item.code" :dir="item.direction">
              {{ item.native_name }}
            </option>
          </select>
        </div>
      </fieldset>
      <AdminDomainHeader
        :save-label="translate('admin.settings_save_locale_defaults')" show-save-label
        :disabled="!localeDefaultsDirty || publication.saveBlocked('locale-defaults')"
      >
        <template v-if="scopeEdited" #actions><small>{{ translate('admin.draft_unsaved') }}</small></template>
      </AdminDomainHeader>
      <PortalScopeFeedback v-bind="publication.feedback('locale-defaults')" @reload="refreshScoped('locale-defaults')" />
    </form>

    <form
      v-if="editableSettings" v-show="page === 'address-rules'" class="admin-domain settings-rules-form"
      aria-labelledby="admin-heading" @submit.prevent="saveScoped('slug-rules')"
    >
      <fieldset class="settings-fields" :disabled="busy || scopedBusy || editableSettings.has_draft || pendingDraftConflict">
        <PortalSlugRules
          ref="slugRules" :rules="slugRulesDraft" :languages="editableSettings.languages"
          :default-language="editableSettings.settings.default_language" :translate="translate" @update:rules="updateSlugRules"
        >
          <template #publication>
            <AdminDomainHeader
              :save-label="translate('admin.settings_save_slug_rules')" show-save-label
              :disabled="!slugRulesDirty || publication.saveBlocked('slug-rules')"
            />
            <p v-if="slugRuleDraft.changedLanguages.value.length">
              {{ translate('admin.slug_rules_pending_languages') }}
              <bdi>{{ slugRuleDraft.changedLanguages.value.map(localeLabel).join(', ') }}</bdi>
            </p>
            <PortalScopeFeedback v-bind="publication.feedback('slug-rules')" @reload="refreshScoped('slug-rules')" />
          </template>
        </PortalSlugRules>
      </fieldset>
    </form>

    <form v-if="editableSettings" v-show="page === 'translations'" class="admin-domain" aria-labelledby="admin-heading" @submit.prevent="!catalogTarget && saveScoped('catalogs')">
      <div v-if="registryRepairRequired || registryKeysReloaded || editableSettings.has_draft && dirty" class="settings-actions">
        <button v-if="registryRepairRequired && !registryKeysReloaded" type="button" data-catalog-recovery :disabled="scopedBusy" @click="publication.reloadCatalogRegistry(loadScopeEditors)">
          {{ translate('admin.settings_catalog_reload_keys') }}
        </button>
        <button v-if="registryKeysReloaded" type="button" data-catalog-recovery :disabled="busy || scopedBusy || conflict" @click="save">
          {{ translate('admin.settings_catalog_repair') }}
        </button>
        <button v-if="editableSettings.has_draft && dirty" type="button" :disabled="busy || scopedBusy || conflict || pendingDraftConflict" @click="save">
          {{ translate('admin.settings_apply_pending') }}
        </button>
      </div>
      <fieldset class="settings-translations" :disabled="busy || scopedBusy || pendingDraftConflict">
        <PortalTranslationSettings
          ref="translations" v-model:language="selectedLanguage" :languages="editableSettings.languages" :keys="editableSettings.message_keys"
          :messages="messages" :reference="reference" :reference-language="editableSettings.settings.fallback_language"
          :ui-language="uiLanguage" :ui-messages="uiMessages" :disabled-catalogs="disabledCatalogCodes" :translate="translate"
          :has-published-catalog="catalogDrafts.hasSavedCatalog(selectedLanguage)"
          :removal-target="catalogTarget" :removal-is-published="catalogDrafts.hasSavedCatalog(catalogTarget)"
          :removal-busy="busy || scopedBusy"
          :removal-blocked="catalogDrafts.hasSavedCatalog(catalogTarget) && (registryRepairRequired || publication.saveBlocked('catalogs'))"
          :incomplete-error="scopedFailure === 'admin.settings_complete_catalog' ? 'portal-catalogs-error' : failure === 'admin.settings_complete_catalog' ? 'portal-settings-error' : undefined"
          :permission-texts="permissionTexts" @update:permission-texts="emit('update:permission-texts', $event)"
          @add-catalog="catalogDrafts.addCatalog()" @select-removal="startCatalogRemoval"
          @cancel-removal="publication.selectScope('catalogs')" @confirm-removal="confirmCatalogRemoval"
          @update:message="(key, value) => catalogDrafts.changeMessage(key, value)"
        >
          <template #publication="{ editing }">
            <AdminDomainHeader
              v-if="(editing || scopeEdited) && !registryRepairRequired && !editableSettings.has_draft"
              :save-label="translate('admin.settings_save_translations')" show-save-label
              :disabled="Boolean(catalogTarget) || !scopeEdited || publication.saveBlocked('catalogs')"
            >
              <template v-if="scopeEdited" #actions><small>{{ translate('admin.draft_unsaved') }}</small></template>
            </AdminDomainHeader>
          </template>
          <template #feedback>
            <PortalScopeFeedback v-bind="publication.feedback('catalogs')" @reload="refreshScoped('catalogs')" />
          </template>
        </PortalTranslationSettings>
      </fieldset>
    </form>
  </div>
</template>

<style scoped>
.portal-settings {
  display: grid;
  align-items: start;
  gap: .75rem;
  min-inline-size: 0;
}

.settings-focused-form {
  inline-size: min(100%, 48rem);
  box-sizing: border-box;
}

.settings-language-flag { border-block-start: 1px solid var(--admin-divider); }
.settings-language-flag summary {
  min-block-size: 44px;
  align-content: center;
  cursor: pointer;
}

.settings-language-flag summary span { color: var(--admin-muted); margin-inline-start: .5rem; }
.settings-color-comparison { display: flex; flex-wrap: wrap; gap: .65rem 1.5rem; margin: 0 0 .35rem; }
.settings-color-comparison dd { display: flex; align-items: center; gap: .45rem; margin: .25rem 0 0; }
.settings-swatch {
  display: inline-block;
  inline-size: 4.25rem;
  block-size: 2.5rem;
  border: 1px solid var(--admin-border);
  border-radius: .25rem;
}

.settings-actions {
  display: flex;
  flex-wrap: wrap;
  gap: .5rem;
}

.settings-rules-form { max-inline-size: 52rem; }
.portal-settings :deep(.admin-domain-actions) { margin-inline-start: 0; }
.portal-settings :deep(.admin-domain-header) { margin-block-start: .4rem; }
.portal-settings :deep(label) { font-weight: 600; }
.portal-settings :deep(:is(input, select, textarea)) { margin-block: 0; }
.portal-settings :deep(button:not(.admin-record)) { justify-self: start; }
.portal-settings :deep(.settings-primary:enabled) { background: var(--admin-action); color: var(--admin-action-text); }
.portal-settings :deep(.settings-hint), #portal-accent-help { color: var(--admin-muted); font-size: .875rem; }

.portal-settings p {
  margin: 0;
  overflow-wrap: anywhere;
}

.portal-settings form,
.settings-fields {
  display: grid;
  gap: 0.65rem;
  min-inline-size: 0;
}

.settings-field { display: grid; align-self: start; gap: .35rem; min-inline-size: 0; }

@media (min-width: 62rem) {
  .settings-field-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 1rem 1.5rem; }
}

.settings-accent {
  display: flex;
  gap: .5rem;
  max-inline-size: 18rem;
}

.settings-accent input[type='color'] {
  flex: 0 0 3.5rem;
  width: 3.5rem;
  padding: .35rem;
}

.settings-fields {
  margin: 0;
  padding: 0;
  border: 0;
}

.portal-settings :deep(:is(input:not([type='checkbox']), select, textarea)),
.portal-settings :deep(button:not(.admin-record, .admin-domain-save)) {
  box-sizing: border-box;
  max-inline-size: 100%;
  min-block-size: 44px;
  min-inline-size: 0;
  padding: 0.55rem 0.75rem;
  border: 1px solid var(--admin-border);
  border-radius: 0.4rem;
  background: var(--admin-card);
  color: var(--admin-text);
  font: inherit;
}

.portal-settings :focus-visible {
  outline: 3px solid var(--admin-focus);
  outline-offset: 3px;
}

.portal-settings button:not(:disabled) {
  cursor: pointer;
}

.portal-settings textarea {
  resize: vertical;
}

.settings-translations {
  min-inline-size: 0;
  margin: 0;
  padding: 0;
  border: 0;
}

.settings-actions button { overflow-wrap: break-word; }

.portal-settings .settings-primary {
  background: var(--admin-action);
  color: var(--admin-action-text);
}
</style>
