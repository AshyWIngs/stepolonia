<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { AdminSettingsError, getLanguageDirectory, saveLanguageDirectoryEntry } from '~/utils/admin-site-settings'
import type { LanguageDirectoryEntry, PortalLanguage } from '~/utils/admin-site-settings'

const props = defineProps<{
  visible: boolean
  disabled: boolean
  csrf: string
  catalogCodes: string[] | null
  pendingCodes: string[]
  translate: (key: string) => string
}>()
const emit = defineEmits<{
  changed: [entry: LanguageDirectoryEntry]
  selected: [code: string]
  translations: [code: string]
  'editing-state': [state: { dirty: boolean, busy: boolean }]
  'step-up': []
  'session-changed': []
}>()

const entries = ref<LanguageDirectoryEntry[]>([])
const selected = ref<LanguageDirectoryEntry>()
const editorOpen = ref(false)
let selectionBeforeAdd: string | undefined
const draft = ref<PortalLanguage>()
const loading = ref(false)
const saving = ref(false)
const loaded = ref(false)
const conflict = ref(false)
const failure = ref('')
const saved = ref<PortalLanguage>()
const addButton = ref<HTMLButtonElement>()
const list = ref<HTMLUListElement>()
const codeInput = ref<HTMLInputElement>()
const nameInput = ref<HTMLInputElement>()
const availabilityDialog = ref<HTMLDialogElement>()
const saveStatus = ref<HTMLOutputElement>()
const errorStatus = ref<HTMLParagraphElement>()
const reloadButton = ref<HTMLButtonElement>()
const dirty = computed(() => draft.value !== undefined && JSON.stringify(draft.value) !== JSON.stringify(selected.value?.language))

const disablePending = computed(() => selected.value?.enabled && props.pendingCodes.includes(selected.value.language.code))

watch(dirty, value => { if (value) saved.value = undefined })
watch([dirty, saving], ([dirty, busy]) => emit('editing-state', { dirty, busy }))
watch(selected, entry => emit('selected', entry?.enabled ? entry.language.code : ''))
watch(() => props.visible, (visible) => {
  if (visible && !loaded.value) void load()
}, { immediate: true })

const messages: Record<string, string> = {
  invalid_language_entry: 'admin.language_directory_invalid',
  validation_error: 'admin.language_directory_invalid',
  language_limit: 'admin.language_directory_limit',
  language_used_in_settings: 'admin.language_directory_used_settings',
  language_used_in_content: 'admin.language_directory_used_content',
  site_draft_pending: 'admin.settings_scoped_pending',
  permission_denied: 'admin.access_denied',
  rate_limited: 'admin.limited',
}

function showError(error: unknown) {
  if (!(error instanceof AdminSettingsError)) {
    failure.value = 'admin.unavailable'
    return
  }
  if (error.code === 'step_up_required') {
    emit('step-up')
    failure.value = 'admin.step_up_required'
  } else if (error.status === 401 || error.code === 'csrf_failed') {
    emit('session-changed')
    failure.value = 'admin.changed'
  } else if (error.code === 'site_version_conflict') {
    conflict.value = selected.value !== undefined
    failure.value = selected.value ? 'admin.settings_conflict' : 'admin.language_directory_duplicate'
  } else {
    failure.value = messages[error.code ?? ''] ?? 'admin.unavailable'
  }
}

async function load() {
  if (loading.value) return
  loading.value = true
  const restoreEditor = conflict.value
  try {
    entries.value = await getLanguageDirectory()
    failure.value = ''
    loaded.value = true
    const current = entries.value.find(entry => entry.language.code === selected.value?.language.code)
    if (current) rebase(current)
    else if (!draft.value && entries.value[0]) select(entries.value[0])
  } catch (error: unknown) {
    showError(error)
  } finally {
    loading.value = false
  }
  if (restoreEditor && !failure.value) {
    await nextTick()
    nameInput.value?.focus()
  }
}

function select(entry: LanguageDirectoryEntry) {
  selected.value = entry
  draft.value = { ...entry.language }
  conflict.value = false
  failure.value = ''
  saved.value = undefined
}

async function openEditor(entry: LanguageDirectoryEntry) {
  select(entry)
  editorOpen.value = true
  await nextTick()
  nameInput.value?.focus()
}

function rebase(entry: LanguageDirectoryEntry) {
  const before = selected.value?.language
  const changes = draft.value
  const keepEdits = conflict.value && before && changes
  select(entry)
  if (keepEdits) {
    draft.value = {
      ...entry.language,
      name: changes.name === before.name ? entry.language.name : changes.name,
      native_name: changes.native_name === before.native_name ? entry.language.native_name : changes.native_name,
      direction: changes.direction === before.direction ? entry.language.direction : changes.direction,
    }
  }
}

async function add() {
  selectionBeforeAdd = selected.value?.language.code
  selected.value = undefined
  editorOpen.value = true
  draft.value = { code: '', name: '', native_name: '', direction: 'ltr' }
  conflict.value = false
  failure.value = ''
  saved.value = undefined
  await nextTick()
  codeInput.value?.focus()
}

async function cancel() {
  const wasEditing = selected.value !== undefined
  const entry = selected.value ?? entries.value.find(item => item.language.code === selectionBeforeAdd) ?? entries.value[0]
  if (entry) select(entry)
  else {
    draft.value = undefined
    failure.value = ''
    conflict.value = false
  }
  await nextTick()
  if (wasEditing) nameInput.value?.focus()
  else await backToList()
}

async function backToList() {
  editorOpen.value = false
  await nextTick()
  const row = list.value?.querySelector<HTMLButtonElement>('button[aria-pressed="true"]')
  const target = row ?? addButton.value
  target?.focus()
}

async function openLanguage(code: string) {
  const entry = entries.value.find(item => item.language.code === code)
  if (entry && !dirty.value) await openEditor(entry)
}

defineExpose({ openLanguage })

async function mutate(kind: 'metadata' | 'availability') {
  if (!draft.value || props.disabled || saving.value || conflict.value) return
  const entry = selected.value
  if (kind === 'availability' && (!entry || dirty.value || disablePending.value)) return
  const command = kind === 'availability' && entry
    ? { code: entry.language.code, enabled: !entry.enabled, expected_version: entry.version }
    : { language: draft.value, expected_version: entry?.version }
  saving.value = true
  saved.value = undefined
  failure.value = ''
  try {
    const result = await saveLanguageDirectoryEntry(props.csrf, command)
    entries.value = [...entries.value.filter(item => item.language.code !== result.language.code), result]
      .sort((a, b) => a.language.code.localeCompare(b.language.code))
    select(result)
    saved.value = result.language
    emit('changed', result)
  } catch (error: unknown) {
    showError(error)
  } finally {
    saving.value = false
  }
  await focusMutationResult()
}

async function focusMutationResult() {
  await nextTick()
  if (saved.value) saveStatus.value?.focus()
  else if (conflict.value) reloadButton.value?.focus()
  else if (failure.value === 'admin.language_directory_duplicate') codeInput.value?.focus()
  else errorStatus.value?.focus()
}

function confirmAvailability() {
  availabilityDialog.value?.close()
  return mutate('availability')
}

function statusKey(entry: LanguageDirectoryEntry) {
  if (!entry.enabled) return 'admin.language_directory_disabled'
  return hasCatalog(entry) ? 'admin.language_directory_published' : 'admin.language_directory_no_catalog'
}

function hasCatalog(entry: LanguageDirectoryEntry) {
  return props.catalogCodes?.includes(entry.language.code) ?? entry.catalog_published
}
</script>

<template>
  <section class="admin-domain language-directory" aria-labelledby="admin-heading" :aria-busy="loading || saving">
    <output v-if="loading && !loaded">{{ translate('admin.working') }}</output>
    <p v-if="failure" ref="errorStatus" class="admin-error" role="alert" tabindex="-1">{{ translate(failure) }}</p>
    <button v-if="!loading && (!loaded || conflict && selected)" ref="reloadButton" type="button" :disabled="saving || disabled" @click="load">
      {{ translate(loaded ? 'admin.settings_scoped_reload' : 'admin.retry') }}
    </button>
    <output v-if="saved" ref="saveStatus" tabindex="-1">
      {{ translate('admin.settings_saved') }} <bdi :lang="saved.code" :dir="saved.direction">{{ saved.native_name }}</bdi>
    </output>
    <div v-if="loaded" class="language-directory-grid" :class="{ 'language-directory-grid--editing': editorOpen }">
      <div class="language-directory-list">
        <button ref="addButton" type="button" class="settings-primary" :disabled="disabled || dirty || saving" @click="add">{{ translate('admin.language_directory_add') }}</button>
        <ul ref="list" :aria-label="translate('admin.language_directory')">
          <li v-for="item in entries" :key="item.language.code">
            <button
              type="button" class="admin-record" :aria-pressed="selected?.language.code === item.language.code"
              :disabled="dirty || saving || loading" @click="openEditor(item)"
            >
              <span class="language-directory-record">
                <span><bdi class="admin-record-name" :lang="item.language.code" :dir="item.language.direction">{{ item.language.native_name }}</bdi> <code>{{ item.language.code }}</code></span>
                <small>{{ translate(statusKey(item)) }}</small>
              </span>
            </button>
          </li>
        </ul>
      </div>
      <div v-if="draft" class="language-directory-editor">
        <button v-if="selected" type="button" class="admin-back language-directory-back" :disabled="dirty || saving" @click="backToList">
          {{ translate('admin.language_directory_back') }}
        </button>
        <form class="language-directory-form" @submit.prevent="mutate('metadata')">
          <AdminDomainHeader
            :key="selected?.language.code" :save-label="dirty ? translate('admin.settings_save_changes') : undefined"
            :disabled="disabled || loading || saving || conflict" :more-label="translate('admin.object_actions')"
          >
            <template v-if="selected" #heading><h2><bdi :lang="selected.language.code" :dir="selected.language.direction">{{ selected.language.native_name }}</bdi></h2></template>
            <template #status>
              <small v-if="selected">{{ translate(statusKey(selected)) }}</small>
              <small v-if="dirty">{{ translate('admin.draft_unsaved') }}</small>
            </template>
            <template #actions>
              <button v-if="dirty" type="button" :disabled="disabled || loading || saving" @click="cancel">{{ translate('admin.cancel') }}</button>
              <button v-if="selected?.enabled && !dirty" type="button" :disabled="disabled || loading || saving" @click="emit('translations', selected.language.code)">
                {{ translate('admin.language_directory_edit_catalog') }}
              </button>
            </template>
            <template v-if="selected && !dirty" #other-actions>
              <button type="button" :class="{ 'admin-danger': selected.enabled }" :disabled="disabled || loading || saving || conflict || disablePending" @click="selected.enabled ? availabilityDialog?.showModal() : mutate('availability')">
                {{ translate(selected.enabled ? 'admin.language_directory_disable' : 'admin.language_directory_enable') }}
              </button>
            </template>
          </AdminDomainHeader>
          <dialog v-if="selected?.enabled" ref="availabilityDialog" class="admin-dialog" aria-labelledby="language-disable-title">
            <h2 id="language-disable-title">{{ translate('admin.language_directory_disable') }}</h2>
            <p><bdi :lang="selected.language.code">{{ selected.language.native_name }}</bdi> · {{ translate('admin.language_disable_effect') }}</p>
            <div class="admin-actions">
              <button type="button" autofocus @click="availabilityDialog?.close()">{{ translate('admin.cancel') }}</button>
              <button type="button" class="admin-danger-confirm" @click="confirmAvailability">{{ translate('admin.language_directory_disable') }}</button>
            </div>
          </dialog>
        <fieldset :disabled="disabled || loading || saving">
          <div>
            <label for="language-directory-code">{{ translate('admin.language_directory_code') }}</label>
            <input
              id="language-directory-code" ref="codeInput" v-model="draft.code" :readonly="!!selected"
              :aria-invalid="failure === 'admin.language_directory_duplicate' || undefined" minlength="2" maxlength="63" required dir="ltr" autocomplete="off">
          </div>
          <div>
            <label for="language-directory-name">{{ translate('admin.language_directory_name') }}</label>
            <input id="language-directory-name" ref="nameInput" v-model="draft.name" maxlength="200" required dir="auto" autocomplete="off">
          </div>
          <div>
            <label for="language-directory-native">{{ translate('admin.language_directory_native') }}</label>
            <input id="language-directory-native" v-model="draft.native_name" maxlength="200" required dir="auto" autocomplete="off">
          </div>
          <div>
            <label for="language-directory-direction">{{ translate('admin.language_directory_direction') }}</label>
            <select id="language-directory-direction" v-model="draft.direction">
              <option value="ltr">{{ translate('admin.language_directory_ltr') }}</option>
              <option value="rtl">{{ translate('admin.language_directory_rtl') }}</option>
            </select>
          </div>
          <p v-if="disablePending" class="settings-hint">{{ translate('admin.language_directory_enabled_unused') }}</p>
        </fieldset>
        </form>
        <slot v-if="selected?.enabled" name="flag" :code="selected.language.code" :disabled="dirty || loading || saving" />
      </div>
    </div>
  </section>
</template>

<style scoped>
.language-directory-grid, .language-directory-editor, .language-directory-form fieldset, .language-directory-record {
  display: grid;
  align-content: start;
  gap: .75rem;
  min-inline-size: 0;
}
.language-directory-list ul { padding: 0; list-style: none; margin-block: .7rem 0; }
.language-directory-record { gap: .2rem; overflow-wrap: anywhere; }
.language-directory-record small, .language-directory-record code { color: var(--admin-muted); }
.language-directory-editor h2 { font-size: 1.2rem; margin: 0; }
.language-directory-back { justify-self: start; }
.language-directory-form fieldset { margin: 0; padding: 0; border: 0; }
.language-directory-form fieldset > div { display: grid; align-content: start; gap: .3rem; min-inline-size: 0; }
.language-directory-form fieldset > p { grid-column: 1 / -1; }

@media (min-width: 58rem) {
  .language-directory-grid { grid-template-columns: minmax(12rem, 1fr) minmax(0, 2fr); gap: clamp(1rem, 2vw, 2rem); max-inline-size: 68rem; }
  .language-directory-editor { padding-inline-start: clamp(1rem, 2vw, 2rem); border-inline-start: 1px solid var(--admin-divider); }
  .language-directory-back { display: none; }
}
@media (min-width: 72rem), (min-width: 36rem) and (width < 58rem) {
  .language-directory-form fieldset { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (width < 58rem) {
  .language-directory-grid:not(.language-directory-grid--editing) .language-directory-editor,
  .language-directory-grid--editing .language-directory-list { display: none; }
}
</style>
