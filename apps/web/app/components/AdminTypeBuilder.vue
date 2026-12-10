<script setup lang="ts">
import type { components } from '@stepolonia/sdk'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch, watchEffect } from 'vue'
import '~/features/content-registry/registry-editor.css'
import RegistrySaveSummary from '~/features/content-registry/RegistrySaveSummary.vue'
import CollectionPresentation from '~/features/content-registry/CollectionPresentation.vue'
import RegistryCollectionAvailability from '~/features/content-registry/RegistryCollectionAvailability.vue'
import RegistryCollectionNames from '~/features/content-registry/RegistryCollectionNames.vue'
import { changedLocales, collectionNameError } from '~/features/content-registry/registry-localized-text'
import { useRegistryNames } from '~/features/content-registry/useRegistryNames'
import RegistryPublicationFields from '~/features/content-registry/RegistryPublicationFields.vue'
import RegistryFieldEditor from '~/features/content-registry/RegistryFieldEditor.vue'
import RegistryFieldLifecycle from '~/features/content-registry/RegistryFieldLifecycle.vue'
import RegistryIconEditor from '~/features/content-registry/RegistryIconEditor.vue'
import RegistryAccessChoice from '~/features/content-registry/RegistryAccessChoice.vue'
import RegistryAccessReceipt from '~/features/content-registry/RegistryAccessReceipt.vue'
import { useRegistryFieldTranslations } from '~/features/content-registry/useRegistryFieldTranslations'
import { useRegistryFields } from '~/features/content-registry/useRegistryFields'
import { useRegistryIcon } from '~/features/content-registry/useRegistryIcon'
import { createCollection, readManagedCollection, setCollectionAvailability } from '~/utils/admin-content'
import type { ManagedCollection, RegistryCollection, PublicationFieldSettings, RegistryField, RegistryRenderer } from '~/utils/admin-content'
import { AdminContentError } from '~/utils/admin-request'
import { suggestSlug, type SlugRule } from '~/utils/slug-suggestion'

const props = defineProps<{
  csrf: string
  uiLanguage: string
  languages: components['schemas']['Language'][]
  collectionKey: string
  collectionLabel: (entry: { type_key: string, display_name?: string }) => string
  collections: RegistryCollection[]
  canInitializeCollection: boolean
  canInitializeFields: boolean
  renderers: RegistryRenderer[]
  slugRules: SlugRule[]
  translate: (key: string) => string
}>()
const emit = defineEmits<{
  'saved': [collection: ManagedCollection]
  'refreshed': [collection: ManagedCollection]
  'close': [collectionKey: string]
  'step-up': []
  'session-changed': []
  'editing-state': [state: { dirty: boolean, busy: boolean }]
}>()
type Screen = 'presentation' | 'fields' | 'settings' | 'names' | 'appearance' | 'availability'
const screen = ref<Screen>('fields')
const workspace = ref<HTMLElement>()
const names = useRegistryNames()
const { name: baseName, translations: translatedNames, dirty: namesDirty } = names
const namesConflict = names.conflict
const search = ref('')
const showSVG = ref(false)
const systemField = ref<keyof PublicationFieldSettings>()
const systemLabels = { author: 'publication_author', date: 'published_label' } as const
const selected = ref('')
const newName = ref('')
const iconEditor = ref<InstanceType<typeof RegistryIconEditor>>()
const fieldExitDialog = ref<HTMLDialogElement>()
const reloadDialog = ref<HTMLDialogElement>()
let creationSuffix: string | undefined
const collection = ref<ManagedCollection>()
const collectionChooser = ref<HTMLSelectElement>()
const collectionNameInput = ref<HTMLInputElement>()
const newNameError = computed(() => collectionNameError(newName.value))
watchEffect(() => collectionNameInput.value?.setCustomValidity(newNameError.value ? props.translate(newNameError.value) : ''))
const form = ref<HTMLFormElement>()
const addButton = ref<HTMLButtonElement>()
const publicationFields = ref<PublicationFieldSettings>()
function resetPublicationFields(current?: ManagedCollection) {
  if (!current) { publicationFields.value = undefined; return }
  const { author, date } = current.publication_fields
  publicationFields.value = {
    author: { enabled: author.enabled, labels: { ...author.labels } },
    date: { enabled: date.enabled, labels: { ...date.labels } },
  }
}
const publicationDirty = computed(() => JSON.stringify(publicationFields.value) !== JSON.stringify(collection.value?.publication_fields))
const selectedFieldID = ref<number>()
const pending = ref<'read' | 'write'>()
const busy = computed(() => pending.value !== undefined)
const saving = computed(() => pending.value === 'write')
const failure = ref('')
const feedback = ref('')
const fieldStatus = ref<HTMLOutputElement>()
const conflict = ref(false)
const limited = ref(false)
let retryTimer: ReturnType<typeof setTimeout> | undefined
let active = true

const fields = useRegistryFields()
const { rows, initialize, hasNewFields, visibleRows, dirty: fieldsDirty } = fields
const accessChoice = ref<InstanceType<typeof RegistryAccessChoice>>()
const selectedField = computed(() => visibleRows.value.find(row => row.id === selectedFieldID.value))
const icon = useRegistryIcon(collection)
const {
  draft: iconSvg, invalid: iconInvalid, conflict: iconConflict, failure: iconFailure, saved: iconSaved,
  changed: changedIcon, preview: previewIcon, previewUnavailable,
} = icon

const available = computed(() => props.renderers.filter(item => item.available))
const renderer = computed(() => available.value.find(item => item.type_key === selected.value))
const isCustom = computed(() => !props.collectionKey && !renderer.value?.type_key)
const invalidNewName = computed(() => isCustom.value && (!newName.value.trim() || Boolean(newNameError.value)))
const canEdit = computed(() => rows.value.length > 0 && (collection.value
  ? collection.value.enabled
  : !props.collectionKey && Boolean(renderer.value)))
const layoutState = ref({ dirty: false, busy: false })
const pendingDomains = computed(() => [
  ...(layoutState.value.dirty ? ['admin.layout_title'] : []),
  ...((fieldsDirty.value || newName.value.trim() || publicationDirty.value) ? ['admin.registry_fields'] : []),
  ...(changedIcon.value ? ['admin.registry_appearance'] : []),
  ...(namesDirty.value ? ['admin.registry_names'] : []),
])
const dirty = computed(() => pendingDomains.value.length > 0)
watch([dirty, () => saving.value || layoutState.value.busy], ([edited, writing]) => {
  emit('editing-state', { dirty: edited, busy: writing })
})
const {
  translationLocale, translationLanguages, translationLanguage, loadContentLanguages,
  fieldLabel, fallbackLanguage, fieldEditorText, updateLabel, translationDefault,
} = useRegistryFieldTranslations({
  uiLanguage: () => props.uiLanguage,
  languages: () => props.languages,
  fields: () => collection.value?.fields ?? renderer.value?.fields ?? [],
  storedLocales: () => [
    ...Object.keys(translatedNames.value),
    ...Object.keys(publicationFields.value?.author.labels ?? {}),
    ...Object.keys(publicationFields.value?.date.labels ?? {}),
  ],
  translate: key => props.translate(key),
  sessionChanged: () => emit('session-changed'),
})

function markInvalidIcon() {
  iconInvalid.value = true
  screen.value = 'appearance'
  showSVG.value = true
  void nextTick(() => iconEditor.value?.focusInput())
}

type Domain = 'fields' | 'icon' | 'names'
function showError(error: unknown, domain: Domain) {
  const message = domain === 'icon' ? iconFailure : failure
  const unavailable = pending.value === 'read' && dirty.value ? 'admin.registry_reload_failed' : 'admin.unavailable'
  if (!(error instanceof AdminContentError)) {
    message.value = unavailable
    return
  }
  if (error.code === 'invalid_collection_icon') {
    markInvalidIcon()
  }
  else if (error.status === 429) {
    message.value = 'admin.limited'
    if (error.retryAfter) {
      limited.value = true
      clearTimeout(retryTimer)
      retryTimer = setTimeout(() => { limited.value = false }, Math.min(error.retryAfter, 2147483) * 1000)
    }
  }
  else if (error.code === 'step_up_required') emit('step-up')
  else if (error.status === 401 || error.code === 'csrf_failed') {
    message.value = 'admin.changed'
    emit('session-changed')
  }
  else if (error.status === 403) message.value = 'admin.access_denied'
  else if (error.status === 409) message.value = updateRegistryConflict(domain, error.code)
  else if (error.status === 400) message.value = invalidRequestMessage(domain)
  else message.value = unavailable
}

function updateRegistryConflict(domain: Domain, code?: string) {
  if (code === 'field_key_retired') return 'admin.registry_retired_key'
  const state = { icon: iconConflict, names: namesConflict, fields: conflict }[domain]
  state.value = code === 'version_conflict' || code === 'collection_exists'
  return state.value ? 'admin.registry_conflict' : invalidRequestMessage(domain)
}

function invalidRequestMessage(domain: Domain) {
  return domain === 'names' ? 'admin.registry_names_invalid' : 'admin.registry_invalid'
}
async function run(work: () => Promise<void>, { write = false, domain = 'fields' }: { write?: boolean, domain?: Domain } = {}) {
  if (busy.value) return
  pending.value = write ? 'write' : 'read'
  if (domain === 'icon') icon.clearFeedback()
  else {
    failure.value = ''
    feedback.value = ''
  }
  try { await work() }
  catch (error: unknown) { if (active) showError(error, domain) }
  finally { pending.value = undefined }
}
function setFields(list: RegistryField[], keepDetails = false) {
  fields.replace(list, keepDetails)
  if (!keepDetails) selectedFieldID.value = undefined
  fields.rememberField(selectedField.value?.field)
  conflict.value = false
}
function acceptFieldLifecycle(result: ManagedCollection) {
  if (result.schema_no !== collection.value?.schema_no) {
    setFields(result.fields, true)
    feedback.value = 'admin.registry_field_retired_notice'
    void nextTick(() => fieldStatus.value?.focus())
  }
  collection.value = icon.acceptFieldResult(result, collection.value)
  emit('saved', result)
}
async function openRenderer() {
  const key = props.collectionKey
  const loaded = key ? await readManagedCollection(key) : undefined
  if (!active || key !== props.collectionKey) return
  if (loaded && loaded.type_key !== key) throw new Error('Collection response does not match the selected type')
  const sameRecord = Boolean(collection.value && loaded?.type_id === collection.value.type_id)
  collection.value = loaded
  if (loaded) emit('refreshed', loaded)
  names.reset(loaded)
  newName.value = ''
  resetPublicationFields(loaded)
  icon.reset(loaded?.icon_svg ?? '')
  setFields(loaded?.fields ?? renderer.value?.fields ?? [], sameRecord)
}

function requestReload() {
  if (dirty.value) reloadDialog.value?.showModal()
  else void load()
}
async function load() {
  reloadDialog.value?.close()
  await run(openRenderer)
}

const localeLabel = (code: string) => translationLanguages.value.find(item => item.code === code)?.native_name ?? code
const localeList = (codes: string[]) => codes.map(localeLabel).join(', ')
const publicationChanges = computed(() => {
  const saved = collection.value?.publication_fields
  const draft = publicationFields.value
  if (!saved || !draft) return []
  return (['author', 'date'] as const).flatMap(key => {
    const scopes = changedLocales(draft[key].labels, saved[key].labels).map(localeLabel)
    if (draft[key].enabled !== saved[key].enabled) {
      scopes.unshift(props.translate(draft[key].enabled ? 'admin.registry_portal_visible' : 'admin.registry_portal_hidden'), props.translate('admin.registry_all_languages'))
    }
    return scopes.length ? [[props.translate(systemLabels[key]), ...scopes].join(' · ')] : []
  })
})
const fieldChanges = computed(() => {
  const changes = fields.changes.value.map(row => [
    rowLabel(row.field), row.added ? props.translate('admin.registry_new_field') : '',
    row.rules ? props.translate('admin.registry_field_rules') : '', localeList(row.locales),
  ].filter(Boolean).join(' · '))
  if (initialize.value) changes.push(props.translate(collection.value ? 'admin.registry_new_field_access' : 'admin.registry_initial_access'))
  if (!collection.value && newName.value.trim()) changes.unshift(newName.value.trim())
  if (!collection.value && changedIcon.value) changes.push(props.translate('admin.registry_icon'))
  return changes.concat(publicationChanges.value)
})

const fieldLabels = computed(() => {
  const counts = new Map<string, number>()
  for (const row of visibleRows.value) {
    const label = fieldLabel(row.field)
    counts.set(label, (counts.get(label) ?? 0) + 1)
  }
  return counts
})
function rowLabel(field: RegistryField) {
  const label = fieldLabel(field) || props.translate('admin.registry_new_field')
  return (fieldLabels.value.get(label) ?? 0) > 1 ? `${label} · ${field.key}` : label
}
function fieldText(row: NonNullable<typeof selectedField.value>) {
  const text = fieldEditorText(row)
  if ((fieldLabels.value.get(text.heading) ?? 0) > 1) text.heading = `${text.heading} · ${row.field.key}`
  return text
}
const visibleFields = computed(() => visibleRows.value.filter(row =>
  matchesSearch(fieldLabel(row.field), row.field.key),
))
function matchesSearch(...values: string[]) {
  const query = search.value.trim().toLocaleLowerCase(props.uiLanguage)
  return values.some(value => value.toLocaleLowerCase(props.uiLanguage).includes(query))
}
const systemRows = computed(() => (['author', 'date'] as const).filter(key =>
  matchesSearch(props.translate(systemLabels[key]), publicationFields.value?.[key].labels[props.uiLanguage] ?? ''),
))

function systemRowLabel(key: keyof PublicationFieldSettings) {
  return publicationFields.value?.[key].labels[props.uiLanguage] || props.translate(systemLabels[key])
}

async function goScreen(value: Screen, focusID = `registry-${value}-heading`) {
  if (screen.value === 'appearance') showSVG.value = false
  screen.value = value
  feedback.value = ''
  if (!conflict.value && !namesConflict.value) failure.value = ''
  await nextTick(() => workspace.value?.querySelector<HTMLElement>(`#${focusID}`)?.focus())
}
async function openSystemField(key: keyof PublicationFieldSettings) {
  systemField.value = key
  await nextTick(() => workspace.value?.querySelector<HTMLElement>('#registry-publication-heading')?.focus())
}
async function closeSystemField() {
  if (form.value && !form.value.reportValidity()) return
  const key = systemField.value
  systemField.value = undefined
  await nextTick(() => workspace.value?.querySelector<HTMLElement>(`#registry-publication-${key}`)?.focus())
}
async function saveNames() {
  const current = collection.value
  if (!current || !namesDirty.value || namesConflict.value || limited.value) return
  await run(async () => {
    const result = await names.save(current, props.csrf)
    if (!active) return
    // A name change does not refresh the optimistic versions for field edits already in progress.
    collection.value = { ...current, display_name: result.display_name, display_names: result.display_names, version: result.version }
    feedback.value = 'admin.registry_names_saved'
    emit('saved', collection.value)
  }, { write: true, domain: 'names' })
  if (active && feedback.value) await nextTick(() => fieldStatus.value?.focus())
}
const fallbackName = computed(() => baseName.value.trim() ||
  translationDefault(`admin.registry_${collection.value?.type_key}`) || collection.value?.type_key || '')
async function discardChanges() {
  const choice = renderer.value
  if ((!collection.value && !choice) || busy.value) return
  newName.value = ''
  if (!collection.value) icon.discard()
  resetPublicationFields(collection.value)
  setFields(collection.value?.fields ?? choice?.fields ?? [])
  feedback.value = ''
  failure.value = ''
  systemField.value = undefined
  await nextTick()
  const focusTarget = collectionChooser.value ?? collectionNameInput.value ?? addButton.value
  focusTarget?.focus()
}

async function addField() {
  search.value = ''
  selectedFieldID.value = fields.add()
  fields.rememberField()
  await nextTick(() => form.value?.querySelector<HTMLInputElement>(`#registry-label-${selectedFieldID.value}`)?.focus())
}

async function openField(id: number) {
  selectedFieldID.value = id
  fields.rememberField(selectedField.value?.field)
  await nextTick(() => form.value?.querySelector<HTMLElement>('#registry-selected-field-heading')?.focus())
}

async function returnToFields() {
  const id = selectedFieldID.value
  selectedFieldID.value = undefined
  fields.rememberField()
  await nextTick(() => (form.value?.querySelector<HTMLButtonElement>(`#registry-field-${id}`) ?? addButton.value)?.focus())
}
function backToFields() {
  if (selectedField.value && fields.fieldChanged(selectedField.value.field)) fieldExitDialog.value?.showModal()
  else void returnToFields()
}
function keepFieldDraft() {
  fieldExitDialog.value?.close()
  const invalid = form.value?.querySelector<HTMLInputElement>('.builder-field-editor :is(input, select, textarea):invalid')
  if (invalid && !invalid.reportValidity()) return
  void returnToFields()
}

function discardFieldEdits() {
  const row = selectedField.value
  if (!row) return
  fieldExitDialog.value?.close()
  fields.discardField(row, Boolean(collection.value))
  void returnToFields()
}

function removeField(id: number) {
  fields.remove(id, Boolean(collection.value))
  void returnToFields()
}
function requestSave() {
  if (accessChoice.value && !initialize.value) accessChoice.value.confirm()
  else void save()
}
async function save(waitingForAccess = false) {
  const wasPresent = collection.value
  if (!canEdit.value || conflict.value || limited.value || (wasPresent ? !fieldsDirty.value && !publicationDirty.value : iconInvalid.value)) return
  if (!wasPresent && invalidNewName.value) {
    await returnToFields()
    await nextTick(() => collectionNameInput.value?.reportValidity())
    return
  }
  if (!wasPresent && changedIcon.value && !icon.hasValidViewBox()) {
    failure.value = ''
    feedback.value = ''
    markInvalidIcon()
    return
  }
  await run(async () => {
    const updatedPublication = publicationDirty.value ? publicationFields.value : undefined
    const saved = wasPresent ? await fields.saveChanges(wasPresent, props.csrf, updatedPublication)
      : await saveNewCollection(rows.value.map(row => row.field))
    if (!active || !saved) return
    collection.value = icon.acceptFieldResult(saved, wasPresent)
    names.accept(saved)
    resetPublicationFields(saved)
    newName.value = ''
    setFields(saved.fields, true)
    feedback.value = waitingForAccess ? 'admin.registry_saved_without_access' : wasPresent ? 'admin.registry_revised' : 'admin.registry_created'
    emit('saved', saved)
  }, { write: true })
  if (active && feedback.value) await nextTick(() => fieldStatus.value?.focus())
}

async function saveIcon() {
  const current = collection.value
  if (!current || !changedIcon.value || busy.value || limited.value || iconConflict.value || iconInvalid.value) return
  if (!icon.hasValidViewBox()) {
    markInvalidIcon()
    return
  }
  await run(async () => {
    const saved = await icon.save(current, props.csrf)
    if (!active) return
    collection.value = saved
    icon.acceptSaved(saved)
    emit('saved', saved)
  }, { write: true, domain: 'icon' })
  if (active && iconSaved.value) await nextTick(() => iconEditor.value?.focusStatus())
}

async function reloadIcon() {
  const current = collection.value
  if (!current || busy.value) return
  await run(async () => {
    const reloaded = await icon.reload(current)
    if (!active) return
    collection.value = reloaded
    iconConflict.value = false
    emit('saved', reloaded)
  }, { domain: 'icon' })
  if (active && !iconConflict.value) await nextTick(() => iconEditor.value?.focusInput())
}

function saveNewCollection(fields: RegistryField[]) {
  const choice = renderer.value
  if (!choice) return
  if (choice.type_key) return createCollection(choice, fields, initialize.value, props.csrf, { icon_svg: iconSvg.value })
  const name = newName.value.trim()
  if (!name) return
  creationSuffix ??= crypto.randomUUID().replaceAll('-', '').slice(0, 12)
  const base = suggestSlug(name, props.uiLanguage, props.slugRules, 51 - creationSuffix.length - 1)
  const slug = `${base}-${creationSuffix}`
  const key = `c_${slug.replaceAll('-', '_')}`
  return createCollection({ ...choice, route_namespace: `collection-${key.replaceAll('_', '-')}` }, fields, initialize.value, props.csrf,
    { type_key: key, display_name: name, icon_svg: iconSvg.value })
}

async function changeAvailability() {
  const current = collection.value
  if (!current || busy.value || dirty.value || conflict.value) return
  await run(async () => {
    const saved = await setCollectionAvailability(current, !current.enabled, props.csrf)
    if (!active) return
    collection.value = saved
    feedback.value = saved.enabled ? 'admin.registry_enabled_notice' : 'admin.registry_disabled_notice'
    emit('saved', saved)
  }, { write: true })
}

onMounted(() => {
  void load()
  void loadContentLanguages()
})
onBeforeUnmount(() => {
  active = false
  clearTimeout(retryTimer)
})
</script>

<template>
  <section ref="workspace" class="builder registry-builder" :aria-busy="busy" aria-labelledby="admin-heading">
    <button type="button" class="admin-back" :disabled="saving" @click="emit('close', collectionKey)">{{ translate('admin.registry_back_to_collections') }}</button>
    <AdminDomainHeader
      v-if="screen === 'fields' && (collection || canEdit)" :more-label="translate('admin.object_actions')" save-form="registry-fields"
      :save-label="canEdit && (!collection || fieldsDirty || publicationDirty) ? translate(collection ? 'admin.registry_save' : 'admin.registry_create') : undefined"
      :disabled="busy || conflict || limited"
    >
      <template v-if="!selectedField && !systemField" #heading>
        <h2 id="registry-fields-heading" tabindex="-1">{{ translate('admin.registry_fields') }}</h2>
      </template>
      <template v-if="!selectedField && !systemField" #actions>
        <button v-if="canEdit" ref="addButton" type="button" :disabled="busy || rows.length >= 64" @click="addField">
          <AdminIcon name="add" /> {{ translate('admin.registry_add_field') }}
        </button>
        <button v-if="collection" id="registry-presentation-link" type="button" class="admin-secondary" :disabled="busy" @click="goScreen('presentation')">{{ translate('admin.layout_title') }}</button>
        <button id="registry-settings-link" type="button" class="admin-secondary" :disabled="busy" @click="goScreen('settings')">
          {{ translate('admin.registry_collection_settings') }}
        </button>
      </template>
      <template #status>
        <div v-if="collection" class="registry-collection-metadata">
          <span class="admin-state">{{ translate(collection.enabled ? 'admin.registry_enabled_notice' : 'admin.registry_disabled_notice') }}</span>
          <span>{{ translate('admin.registry_schema') }} {{ collection.schema_no }}</span>
        </div>
        <p v-if="dirty" class="builder-hint">{{ translate('admin.draft_unsaved') }} · {{ pendingDomains.map(translate).join(', ') }}</p>
      </template>
      <template v-if="canEdit && fieldChanges.length && !conflict && !selectedField && !systemField" #other-actions>
        <button type="button" class="admin-secondary" :disabled="busy" @click="discardChanges">{{ translate('admin.discard_changes') }}</button>
      </template>
    </AdminDomainHeader>
    <p v-if="screen !== 'fields' && dirty" class="builder-hint">{{ translate('admin.draft_unsaved') }} · {{ pendingDomains.map(translate).join(', ') }}</p>
    <p v-if="busy"><output>{{ translate('admin.working') }}</output></p>
    <p v-if="failure" role="alert">{{ translate(failure) }}</p>
    <output v-if="feedback" ref="fieldStatus" tabindex="-1">{{ translate(feedback) }}</output>
    <RegistryAccessReceipt
      v-if="feedback && screen === 'fields' && collection?.applied_access"
      :collection="collection" :access="collection.applied_access" :field-label="fieldLabel" :translate="translate"
    />
    <button v-if="conflict || namesConflict || (failure && !collection && !canEdit)" type="button" class="admin-secondary" :disabled="busy" @click="requestReload">
      {{ translate(dirty ? 'admin.reload_settings' : 'admin.registry_reload') }}
    </button>

    <template v-if="screen === 'fields' && (canEdit || collection)">
      <div v-if="!collection && !selectedField" class="builder-selection">
        <div v-if="available.length > 1" class="builder-control">
          <label for="registry-renderer">{{ translate('admin.registry_template') }}</label>
          <select id="registry-renderer" ref="collectionChooser" v-model="selected" :disabled="busy || dirty" @change="run(openRenderer)">
            <option v-for="item in available" :key="item.route_namespace" :value="item.type_key">
              {{ item.type_key ? collectionLabel(item) : translate('admin.registry_blank_template') }}
            </option>
          </select>
        </div>
        <div v-if="isCustom" class="builder-control">
          <label for="registry-collection-name">{{ translate('admin.registry_collection_name') }}</label>
          <input
            id="registry-collection-name" ref="collectionNameInput" v-model.trim="newName" required form="registry-fields" dir="auto" :readonly="busy"
            :aria-invalid="Boolean(newNameError) || undefined" :aria-errormessage="newNameError ? 'registry-create-name-error' : undefined">
          <p v-if="newNameError" id="registry-create-name-error" role="alert">{{ translate(newNameError) }}</p>
        </div>
      </div>
      <p v-if="!collection && !selectedField" class="builder-hint">{{ translate('admin.registry_create_help') }}</p>
      <form id="registry-fields" ref="form" class="registry-fields" @submit.prevent="requestSave">
        <button v-if="selectedField || systemField" type="button" class="admin-back" :disabled="busy" @click="systemField ? closeSystemField() : backToFields()">
          {{ translate('admin.registry_back_to_fields') }}
        </button>
        <RegistryFieldEditor
          v-if="selectedField" :key="selectedField.id" v-model="selectedField.field" v-model:draft="selectedField.draft"
          :row-id="selectedField.id" :locked="selectedField.locked" :existing="Boolean(collection)" :busy="busy"
          :rules-editable="selectedField.rulesEditable"
          :read-only="!canEdit" :targets="collections" :slug-rules="slugRules" :used-keys="rows.filter(row => row.id !== selectedField?.id).map(row => row.field.key)"
          :collection-label="collectionLabel" :language="translationLanguage" :text="fieldText(selectedField)" :translate="translate"
          @translation="(part, value) => selectedField && updateLabel(selectedField.field, part, value)"
          @remove="removeField(selectedField.id)" @translation-locale="translationLocale = $event"
        >
          <div v-if="translationLanguage && canEdit" class="builder-control registry-translation-control">
            <label for="registry-translation-language">{{ translate('admin.registry_translation_language') }}</label>
            <select id="registry-translation-language" v-model="translationLocale" :disabled="busy">
              <option v-for="language in translationLanguages" :key="language.code" :value="language.code" :lang="language.code" :dir="language.direction">
                {{ language.native_name }}
              </option>
            </select>
          </div>
          <template #lifecycle>
            <RegistryFieldLifecycle
              v-if="collection && selectedField.locked" :key="selectedField.id" :collection="collection" :field-key="selectedField.field.key" :title="fieldText(selectedField).heading"
              :csrf="csrf" :disabled="busy || conflict || limited" :allow-retirement="!dirty" :translate="translate" @saved="acceptFieldLifecycle"
              @pending="pending = $event ? 'write' : undefined" @failed="showError($event, 'fields')"
            />
          </template>
        </RegistryFieldEditor>
        <RegistryPublicationFields
          v-else-if="systemField && publicationFields" v-model="publicationFields" v-model:locale="translationLocale"
          :field-key="systemField" :language-label="systemLabels[systemField]" :languages="translationLanguages"
          :fallback="translationDefault(systemLabels[systemField])" :translate="translate" :disabled="busy || !canEdit"
        />
        <template v-else>
          <label class="builder-control registry-field-search">{{ translate('admin.registry_find_field') }}
            <input v-model="search" type="search" autocomplete="off">
          </label>
          <ul v-if="visibleFields.length" class="registry-field-list">
            <li v-for="row in visibleFields" :key="row.id">
              <button
                :id="`registry-field-${row.id}`" type="button" class="admin-record" :disabled="busy"
                :aria-labelledby="`registry-field-label-${row.id}`" :aria-describedby="`registry-field-meta-${row.id}`"
                @click="openField(row.id)"
              >
                <span :id="`registry-field-label-${row.id}`" class="builder-name admin-record-name" dir="auto">
                  {{ rowLabel(row.field) }}
                </span>
                <span :id="`registry-field-meta-${row.id}`" class="builder-metadata">
                  <span v-if="fallbackLanguage(row.field)">{{ fallbackLanguage(row.field) }}</span>
                  <span>{{ translate(`admin.registry_kind_${row.field.kind}`) }}</span>
                  <span>{{ translate(collection?.fields.find(field => field.key === row.field.key)?.public_hidden ? 'admin.registry_portal_hidden' : `admin.registry_${row.field.visibility}`) }}</span>
                  <span v-if="!row.locked">{{ translate('admin.registry_new_field') }}</span>
                </span>
              </button>
            </li>
          </ul>
          <template v-if="publicationFields && systemRows.length">
            <h3>{{ translate('admin.registry_publication_fields') }}</h3>
            <ul class="registry-field-list" :aria-label="translate('admin.registry_publication_fields')">
              <li v-for="key in systemRows" :key="key">
                <button
                  :id="`registry-publication-${key}`" class="admin-record" type="button" :disabled="busy"
                  :aria-labelledby="`registry-system-label-${key}`" :aria-describedby="`registry-system-state-${key}`" @click="openSystemField(key)">
                  <span :id="`registry-system-label-${key}`" class="admin-record-name">{{ systemRowLabel(key) }}</span>
                  <small :id="`registry-system-state-${key}`">
                    <template v-if="systemRowLabel(key) !== translate(systemLabels[key])">{{ translate(systemLabels[key]) }} · </template>
                    {{ translate(publicationFields[key].enabled ? 'admin.registry_portal_visible' : 'admin.registry_portal_hidden') }}</small>
                </button>
              </li>
            </ul>
          </template>
          <p v-if="!visibleFields.length && !(publicationFields && systemRows.length)">{{ translate('admin.registry_no_matching_fields') }}</p>
        </template>
        <template v-if="canEdit">
          <RegistryAccessChoice
            v-if="!collection || hasNewFields" ref="accessChoice" v-model="initialize"
            :existing="Boolean(collection)" :available="collection ? canInitializeFields : canInitializeCollection"
            :busy="busy" :translate="translate" @proceed="save(true)"
          />
          <RegistrySaveSummary
            :field-changes="fieldChanges" :existing="Boolean(collection)" :has-new-fields="hasNewFields" :translate="translate"
            :rules-changed="fields.changes.value.some(change => change.rules)" :labels-changed="fields.changes.value.some(change => !change.added && change.locales.length > 0)"
            :publication-changed="publicationChanges.length > 0" />
        </template>
      </form>
    </template>
    <dialog ref="reloadDialog" class="admin-dialog" aria-labelledby="registry-reload-title">
      <div class="builder">
        <h2 id="registry-reload-title">{{ translate('admin.content_confirm_reload') }}</h2>
        <div class="admin-actions">
          <button type="button" class="admin-secondary" autofocus @click="reloadDialog?.close()">{{ translate('admin.stay_editing') }}</button>
          <button type="button" @click="load">{{ translate('admin.reload_settings') }}</button>
        </div>
      </div>
    </dialog>
    <dialog ref="fieldExitDialog" class="admin-dialog" aria-labelledby="registry-field-exit-title">
      <div class="builder">
        <h2 id="registry-field-exit-title">{{ translate('admin.registry_field_unsaved') }}</h2>
        <div class="admin-actions">
          <button type="button" class="admin-secondary" autofocus @click="fieldExitDialog?.close()">{{ translate('admin.stay_editing') }}</button>
          <button type="button" class="admin-secondary" @click="keepFieldDraft">{{ translate('admin.registry_keep_field_draft') }}</button>
          <button type="button" class="admin-secondary" @click="discardFieldEdits">{{ translate('admin.discard_changes') }}</button>
        </div>
      </div>
    </dialog>

    <KeepAlive><CollectionPresentation
v-if="screen === 'presentation' && collection" :key="collection.type_id" :collection="collection" :collections="collections"
      :languages="translationLanguages" :locale="uiLanguage" :csrf="csrf" :field-label="fieldLabel" :collection-label="collectionLabel" :translate="translate"
      @state="(dirty, busy) => { layoutState = { dirty, busy } }" @session-changed="emit('session-changed')" @back="goScreen('fields', 'registry-presentation-link')" /></KeepAlive>
    <template v-if="screen === 'settings'">
      <button type="button" class="admin-back" @click="goScreen('fields', 'registry-settings-link')">{{ translate('admin.registry_back_to_fields') }}</button>
      <h2 id="registry-settings-heading" tabindex="-1">{{ translate('admin.registry_collection_settings') }}</h2>
      <ul class="registry-field-list">
        <li v-if="collection"><button id="registry-names-link" type="button" class="admin-record" @click="goScreen('names', 'registry-name-heading')">{{ translate('admin.registry_names') }}</button></li>
        <li v-if="canEdit"><button id="registry-appearance-link" type="button" class="admin-record" @click="goScreen('appearance')">{{ translate('admin.registry_appearance') }}</button></li>
        <li v-if="collection"><button id="registry-availability-link" type="button" class="admin-record" @click="goScreen('availability')">{{ translate('admin.registry_availability') }}</button></li>
      </ul>
    </template>
    <template v-if="['names', 'appearance', 'availability'].includes(screen)">
      <button type="button" class="admin-back" :disabled="busy" @click="goScreen('settings', `registry-${screen}-link`)">{{ translate('admin.registry_collection_settings') }}</button>
    </template>
    <RegistryCollectionNames
      v-if="screen === 'names' && collection" v-model:name="baseName" v-model:labels="translatedNames" v-model:locale="translationLocale"
      :base-changed="names.baseChanged.value" :changed-locales="names.languagesChanged.value" :conflict="namesConflict"
      :languages="translationLanguages" :fallback="fallbackName" :disabled="busy" :save-blocked="busy || limited" :translate="translate"
      :required-name="collection.route_namespace.startsWith('collection-')" @save="saveNames" @discard="names.reset(collection)" />
    <template v-if="screen === 'appearance' && canEdit">
      <h2 id="registry-appearance-heading" tabindex="-1">{{ translate('admin.registry_appearance') }}</h2>
      <div class="registry-appearance-menu">
        <AdminIcon name="collection" :icon-svg="previewIcon" />
        <button type="button" class="admin-secondary" :aria-expanded="showSVG" aria-controls="registry-svg-editor" @click="showSVG = !showSVG">
          {{ translate('admin.registry_edit_icon') }}
        </button>
      </div>
      <div v-if="showSVG" id="registry-svg-editor">
        <RegistryIconEditor
          ref="iconEditor" v-model="iconSvg"
          :existing="Boolean(collection)" :changed="changedIcon" :busy="busy" :save-blocked="busy || limited || iconInvalid || iconConflict || !changedIcon"
          :invalid="iconInvalid" :conflict="iconConflict" :failure="iconFailure" :saved="iconSaved"
          :preview-icon="previewIcon" :preview-unavailable="previewUnavailable" :translate="translate"
          @edited="icon.clearDraftFeedback()" @discard="icon.discard()" @save="saveIcon" @reload="reloadIcon" />
      </div>
    </template>
    <RegistryCollectionAvailability
      v-if="screen === 'availability' && collection" :enabled="collection.enabled" :blocked="busy || dirty || conflict || limited"
      :name="collectionLabel(collection)" :translate="translate" @change="changeAvailability"
    />
  </section>
</template>
