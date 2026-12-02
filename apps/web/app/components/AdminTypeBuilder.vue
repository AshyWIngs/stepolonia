<script setup lang="ts">
import type { components } from '@stepolonia/sdk'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import '~/features/content-registry/registry-editor.css'
import RegistryPublicationFields from '~/features/content-registry/RegistryPublicationFields.vue'
import RegistryFieldEditor from '~/features/content-registry/RegistryFieldEditor.vue'
import RegistryIconEditor from '~/features/content-registry/RegistryIconEditor.vue'
import { useRegistryFieldTranslations } from '~/features/content-registry/useRegistryFieldTranslations'
import { useRegistryFields } from '~/features/content-registry/useRegistryFields'
import { useRegistryIcon } from '~/features/content-registry/useRegistryIcon'
import { createCollection, listCollections, readManagedCollection, setCollectionAvailability } from '~/utils/admin-content'
import type { CollectionChoice, ManagedCollection, PublicationFieldSettings, RegistryField, RegistryRenderer } from '~/utils/admin-content'
import { AdminContentError } from '~/utils/admin-request'
import { operationName } from '~/utils/admin-role-rules'
import { suggestSlug, type SlugRule } from '~/utils/slug-suggestion'

const props = defineProps<{
  csrf: string
  uiLanguage: string
  languages: components['schemas']['Language'][]
  collectionKey: string
  collectionLabel: (entry: { type_key: string, display_name?: string }) => string
  renderers: RegistryRenderer[]
  slugRules: SlugRule[]
  translate: (key: string) => string
}>()
const emit = defineEmits<{
  'saved': [collection: ManagedCollection]
  'close': [collectionKey: string]
  'step-up': []
  'session-changed': []
  'editing-state': [state: { dirty: boolean, busy: boolean }]
}>()
const targets = ref<CollectionChoice[]>([])
const targetOffset = ref<number | null>(null)
const selected = ref('')
const newName = ref('')
const iconEditor = ref<InstanceType<typeof RegistryIconEditor>>()
const collectionSettings = ref<HTMLDetailsElement>()
const availabilityDialog = ref<HTMLDialogElement>()
const fieldExitDialog = ref<HTMLDialogElement>()
let creationSuffix: string | undefined
const collection = ref<ManagedCollection>()
const collectionChooser = ref<HTMLSelectElement>()
const collectionNameInput = ref<HTMLInputElement>()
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
const selectedField = computed(() => visibleRows.value.find(row => row.id === selectedFieldID.value))
const icon = useRegistryIcon(collection)
const {
  draft: iconSvg, invalid: iconInvalid, conflict: iconConflict, failure: iconFailure, saved: iconSaved,
  changed: changedIcon, preview: previewIcon, previewUnavailable,
} = icon
watch(iconConflict, (conflicted) => {
  if (conflicted && collectionSettings.value) collectionSettings.value.open = true
})

const available = computed(() => props.renderers.filter(item => item.available))
const renderer = computed(() => available.value.find(item => item.type_key === selected.value))
const isCustom = computed(() => !props.collectionKey && !renderer.value?.type_key)
const canEdit = computed(() => rows.value.length > 0 && (collection.value
  ? collection.value.enabled
  : !props.collectionKey && Boolean(renderer.value)))
const dirty = computed(() => Boolean(newName.value.trim()) || changedIcon.value || fieldsDirty.value || publicationDirty.value)
watch([dirty, saving], ([edited, writing]) => {
  emit('editing-state', { dirty: edited, busy: writing })
})
const {
  translationLocale, translationLanguages, translationLanguage, loadContentLanguages,
  fieldLabel, fieldEditorText, updateLabel,
} = useRegistryFieldTranslations({
  uiLanguage: () => props.uiLanguage,
  languages: () => props.languages,
  fields: () => collection.value?.fields ?? renderer.value?.fields ?? [],
  translate: key => props.translate(key),
  sessionChanged: () => emit('session-changed'),
})

function markInvalidIcon() {
  iconInvalid.value = true
  if (collectionSettings.value) collectionSettings.value.open = true
  void nextTick(() => iconEditor.value?.focusInput())
}

function showError(error: unknown, forIcon = false) {
  const message = forIcon ? iconFailure : failure
  if (!(error instanceof AdminContentError)) {
    message.value = 'admin.unavailable'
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
  else if (error.status === 409) {
    const state = forIcon ? iconConflict : conflict
    state.value = isRegistryConflict(error.code)
    message.value = registryConflictMessage(state.value)
  }
  else if (error.status === 400) message.value = 'admin.registry_invalid'
  else message.value = 'admin.unavailable'
}

function isRegistryConflict(code?: string) {
  return code === 'version_conflict' || code === 'collection_exists'
}

function registryConflictMessage(conflicted: boolean) {
  return conflicted ? 'admin.registry_conflict' : 'admin.registry_invalid'
}

async function run(work: () => Promise<void>, { write = false, forIcon = false } = {}) {
  if (busy.value) return
  pending.value = write ? 'write' : 'read'
  if (forIcon) icon.clearFeedback()
  else {
    failure.value = ''
    feedback.value = ''
  }
  try { await work() }
  catch (error: unknown) { if (active) showError(error, forIcon) }
  finally { pending.value = undefined }
}

function setFields(list: RegistryField[], keepDetails = false) {
  fields.replace(list, keepDetails)
  if (!keepDetails) selectedFieldID.value = undefined
  fields.rememberField(selectedField.value?.field)
  conflict.value = false
}

async function openRenderer() {
  collection.value = undefined
  setFields([])
  const key = props.collectionKey
  const loaded = key ? await readManagedCollection(key) : undefined
  if (!active || key !== props.collectionKey) return
  if (loaded && loaded.type_key !== key) throw new Error('Collection response does not match the selected type')
  collection.value = loaded
  resetPublicationFields(loaded)
  icon.reset(loaded?.icon_svg ?? '')
  setFields(loaded?.fields ?? renderer.value?.fields ?? [])
}

async function load() {
  await run(async () => {
    await openRenderer()
    if (active) await loadTargets(0)
  })
}

async function loadTargets(offset: number) {
  const page = await listCollections(offset)
  if (!active) return
  targets.value = offset ? [...targets.value, ...page.items] : page.items
  targetOffset.value = page.next_offset
}

function loadMoreTargets() {
  const offset = targetOffset.value
  if (offset !== null) return run(() => loadTargets(offset))
}

async function discardChanges() {
  const choice = renderer.value
  if ((!collection.value && !choice) || busy.value) return
  newName.value = ''
  icon.discard()
  resetPublicationFields(collection.value)
  setFields(collection.value?.fields ?? choice?.fields ?? [])
  feedback.value = ''
  failure.value = ''
  await nextTick()
  const focusTarget = collectionChooser.value ?? collectionNameInput.value ?? addButton.value
  focusTarget?.focus()
}

async function addField() {
  selectedFieldID.value = fields.add()
  fields.rememberField()
  await nextTick(() => form.value?.querySelector<HTMLInputElement>(`#registry-key-${selectedFieldID.value}`)?.focus())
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

async function save() {
  const wasPresent = collection.value
  if (!canEdit.value || conflict.value || limited.value || (wasPresent ? !fieldsDirty.value && !publicationDirty.value : iconInvalid.value)) return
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
    resetPublicationFields(saved)
    newName.value = ''
    setFields(saved.fields, true)
    feedback.value = wasPresent ? 'admin.registry_revised' : 'admin.registry_created'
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
  }, { write: true, forIcon: true })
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
  }, { forIcon: true })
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
  availabilityDialog.value?.close()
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
  <section class="builder registry-builder" :aria-busy="busy" aria-labelledby="admin-heading">
    <header class="registry-collection-header">
      <button type="button" class="admin-back" :disabled="saving" @click="emit('close', collectionKey)">
        {{ translate('admin.registry_back_to_collections') }}
      </button>
      <div v-if="collection" class="registry-collection-metadata">
        <span class="admin-state">{{ translate(collection.enabled ? 'admin.registry_enabled_notice' : 'admin.registry_disabled_notice') }}</span>
        <span>{{ translate('admin.registry_schema') }} {{ collection.schema_no }}</span>
      </div>
      <p v-if="dirty" class="builder-hint">{{ translate('admin.draft_unsaved') }}</p>
    </header>
    <p v-if="busy"><output>{{ translate('admin.working') }}</output></p>
    <p v-if="failure" role="alert">{{ translate(failure) }}</p>
    <output v-if="feedback" ref="fieldStatus" tabindex="-1">{{ translate(feedback) }}</output>
    <button v-if="conflict || (failure && !canEdit)" type="button" class="admin-secondary" :disabled="busy" @click="load">
      {{ translate(dirty ? 'admin.reload_settings' : 'admin.registry_reload') }}
    </button>
    <div v-if="canEdit && !collection" class="builder-selection">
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
        <input id="registry-collection-name" ref="collectionNameInput" v-model="newName" form="registry-fields" required maxlength="120" dir="auto" :readonly="busy">
      </div>
    </div>
    <form v-if="canEdit || collection" id="registry-fields" ref="form" class="registry-fields" @submit.prevent="save">
      <button v-if="selectedField" type="button" class="admin-back" :disabled="busy" @click="backToFields">
        {{ translate('admin.registry_back_to_fields') }}
      </button>
      <RegistryFieldEditor
        v-if="selectedField" :key="selectedField.id" v-model="selectedField.field"
        :row-id="selectedField.id" :locked="selectedField.locked" :existing="Boolean(collection)" :busy="busy"
        :read-only="!canEdit" :targets="targets" :more-targets="targetOffset !== null"
        :collection-label="collectionLabel" :language="translationLanguage" :text="fieldEditorText(selectedField)" :translate="translate"
        @translation="(part, value) => selectedField && updateLabel(selectedField.field, part, value)"
        @remove="removeField(selectedField.id)" @load-targets="loadMoreTargets"
      >
        <div v-if="translationLanguage && canEdit" class="builder-control registry-translation-control">
          <label for="registry-translation-language">{{ translate('admin.registry_translation_language') }}</label>
          <select id="registry-translation-language" v-model="translationLocale" :disabled="busy">
            <option v-for="language in translationLanguages" :key="language.code" :value="language.code" :lang="language.code" :dir="language.direction">
              {{ language.native_name }}
            </option>
          </select>
        </div>
      </RegistryFieldEditor>
      <template v-else>
        <div class="registry-fields-heading">
          <h2>{{ translate('admin.registry_fields') }}</h2>
          <button v-if="canEdit" ref="addButton" type="button" class="admin-secondary" :disabled="busy || rows.length >= 64" @click="addField">
            <AdminIcon name="add" /> {{ translate('admin.registry_add_field') }}
          </button>
        </div>
        <ul class="registry-field-list">
          <li v-for="row in visibleRows" :key="row.id">
            <button
              :id="`registry-field-${row.id}`" type="button" class="admin-record" :disabled="busy"
              :aria-labelledby="`registry-field-label-${row.id}`" :aria-describedby="`registry-field-meta-${row.id}`"
              @click="openField(row.id)"
            >
              <span :id="`registry-field-label-${row.id}`" class="builder-name admin-record-name" dir="auto">{{ fieldEditorText(row).summary }}</span>
              <span :id="`registry-field-meta-${row.id}`" class="builder-metadata">
                <span>{{ translate(`admin.registry_kind_${row.field.kind}`) }}</span>
                <span v-if="!row.locked">{{ translate('admin.registry_new_field') }}</span>
              </span>
            </button>
          </li>
        </ul>
        <RegistryPublicationFields
          v-if="publicationFields" v-model="publicationFields" v-model:locale="translationLocale" :languages="translationLanguages"
          :translate="translate" :disabled="busy || !canEdit"
        />
        <p v-if="canEdit && collection" class="builder-hint">{{ translate('admin.registry_schema_help') }}</p>
      </template>
      <template v-if="canEdit">
        <label v-if="!collection || hasNewFields" class="builder-check">
          <input v-model="initialize" type="checkbox" :disabled="busy">
          {{ translate(collection ? 'admin.registry_new_field_access' : 'admin.registry_initial_access') }}
        </label>
        <div class="admin-actions">
          <button v-if="!collection || fieldsDirty || publicationDirty" type="submit" :disabled="busy || conflict || limited || (!collection && iconInvalid)">
            {{ translate(collection ? 'admin.registry_save' : 'admin.registry_create') }}
          </button>
          <button v-if="dirty && !conflict && !selectedField" type="button" class="admin-secondary" :disabled="busy" @click="discardChanges">
            {{ translate('admin.discard_changes') }}
          </button>
        </div>
      </template>
    </form>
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
    <details v-if="canEdit || collection" ref="collectionSettings" class="registry-collection-settings">
      <summary>{{ translate('admin.registry_collection_settings') }}</summary>
      <RegistryIconEditor
        v-if="canEdit" ref="iconEditor" v-model="iconSvg"
        :existing="Boolean(collection)" :busy="busy" :save-blocked="busy || limited || iconInvalid || iconConflict || !changedIcon"
        :invalid="iconInvalid" :conflict="iconConflict" :failure="iconFailure" :saved="iconSaved"
        :preview-icon="previewIcon" :preview-unavailable="previewUnavailable" :translate="translate"
        @edited="icon.clearDraftFeedback()" @save="saveIcon" @reload="reloadIcon"
      />
      <details v-if="collection?.applied_access">
        <summary>{{ translate('admin.registry_access_applied') }}</summary>
        <ul>
          <li v-for="grant in collection.applied_access.grants" :key="`${grant.operation}:${grant.object_scope}`">
            {{ operationName(grant.operation, translate) }}
            <template v-if="grant.object_scope"> · {{ translate(`admin.role_rule_scope_${grant.object_scope}`) }}</template>
            <template v-if="grant.field_ids?.length">
              · {{ collection.fields.filter(field => grant.field_ids?.includes(field.field_id)).map(fieldLabel).join(', ') }}
            </template>
          </li>
        </ul>
      </details>
      <div v-if="collection" class="registry-availability">
        <button
          type="button" :class="{ 'admin-danger': collection.enabled }" :disabled="busy || dirty || conflict"
          @click="availabilityDialog?.showModal()"
        >{{ translate(collection.enabled ? 'admin.registry_disable' : 'admin.registry_enable') }}</button>
      </div>
    </details>
    <dialog v-if="collection" ref="availabilityDialog" class="admin-dialog" aria-labelledby="registry-availability-heading">
      <div class="builder">
        <h2 id="registry-availability-heading">{{ translate(collection.enabled ? 'admin.registry_disable' : 'admin.registry_enable') }}</h2>
        <p>{{ translate(collection.enabled ? 'admin.registry_disable_effect' : 'admin.registry_enable_effect') }}</p>
        <div class="admin-actions">
          <button type="button" class="admin-secondary" autofocus @click="availabilityDialog?.close()">{{ translate('admin.cancel') }}</button>
          <button type="button" :class="collection.enabled ? 'admin-danger-confirm' : 'admin-primary'" @click="changeAvailability">
            {{ translate(collection.enabled ? 'admin.registry_disable' : 'admin.registry_enable') }}
          </button>
        </div>
      </div>
    </dialog>
  </section>
</template>
