<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import type { PortalLanguage } from '~/utils/admin-site-settings'
import { permissionMessagePrefix } from '~/utils/admin-role-rules'

const props = defineProps<{
  languages: PortalLanguage[]
  language: string
  referenceLanguage: string
  keys: string[]
  messages?: Record<string, string>
  reference?: Record<string, string>
  uiLanguage: string
  uiMessages: Record<string, string>
  disabledCatalogs: string[]
  hasPublishedCatalog: boolean
  removalTarget: string
  removalIsPublished: boolean
  removalBusy: boolean
  removalBlocked: boolean
  canSave: boolean
  dirty: boolean
  saveDisabled: boolean
  permissionTexts: boolean
  incompleteError?: string
  translate: (key: string) => string
}>()
const emit = defineEmits<{
  'update:language': [code: string]
  'update:message': [key: string, value: string]
  'add-catalog': []
  'select-removal': [code: string]
  'cancel-removal': []
  'confirm-removal': []
  'update:permission-texts': [enabled: boolean]
}>()

const groupLabels = {
  all: 'admin.settings_all_texts',
  public: 'admin.settings_public_texts',
  content: 'admin.settings_content_texts',
  structure: 'admin.settings_structure_texts',
  access: 'admin.settings_access_texts',
  permissions: 'admin.roles_grants',
  settings: 'admin.settings_settings_texts',
  common: 'admin.settings_admin_texts',
}
const entryPurpose: Record<string, string> = {
  'admin.sign_in': 'admin.settings_page_heading',
  'admin.sign_in_action': 'admin.settings_button_label',
}
const settingsControls = new Set([
  'admin.tagline', 'admin.description', 'admin.notice', 'admin.accent', 'admin.default_language', 'admin.fallback_language',
  'admin.localization', 'admin.interface_texts', 'admin.save_draft', 'admin.draft_saved', 'admin.publish_draft', 'admin.confirm_publish',
  'admin.published', 'admin.reload_settings', 'admin.add_catalog', 'admin.remove_catalog',
])
type CatalogGroup = keyof typeof groupLabels
const query = ref('')
const group = ref<CatalogGroup>(props.permissionTexts ? 'permissions' : 'all')
const missingOnly = ref(false)
const optionsOpen = ref(props.permissionTexts)
const selected = ref('')
const input = ref<HTMLTextAreaElement>()
const search = ref<HTMLInputElement>()
const results = ref<HTMLElement>()
const languageInput = ref<HTMLSelectElement>()
const removalFeedback = ref<HTMLElement>()
let removalOpener: HTMLButtonElement | undefined
const pageSize = 16
const offset = ref(0)
const messages = computed(() => new Map(Object.entries(props.messages ?? {})))
const reference = computed(() => new Map(Object.entries(props.reference ?? {})))
const activeLanguage = computed(() => props.languages.find(language => language.code === props.language))
const referenceLanguage = computed(() => props.languages.find(language => language.code === props.referenceLanguage))
const removalLanguage = computed(() => props.languages.find(language => language.code === props.removalTarget))
const term = computed(() => query.value.trim().toLowerCase())
const filtered = computed(() => props.keys.filter((key) => {
  const value = messages.value.get(key) ?? ''
  return (group.value === 'all' || domain(key) === group.value) &&
    (!missingOnly.value || !value.trim()) &&
    (!term.value || [key, value, reference.value.get(key), props.uiMessages[key]]
      .some(text => text?.toLowerCase().includes(term.value)))
}))
const visible = computed(() => filtered.value.slice(offset.value, offset.value + pageSize))
const duplicateContexts = computed(() => {
  const byName = Map.groupBy(filtered.value, messageName)
  const contexts = new Map<string, string>()
  for (const keys of byName.values()) {
    if (keys.length < 2) continue
    for (const [label, matchingKeys] of Map.groupBy(keys, messageContext)) {
      for (const key of matchingKeys) contexts.set(key, matchingKeys.length === 1 ? label : key)
    }
  }
  return contexts
})
const selectedReference = computed(() => props.language === props.referenceLanguage ? '' : reference.value.get(selected.value))
const filteredOptions = computed(() => [group.value !== 'all' && props.translate(groupLabels[group.value]),
  missingOnly.value && props.translate('admin.settings_missing_only')].filter(Boolean).join(' · '))
watch([query, group, missingOnly, () => props.language], () => { offset.value = 0 })
watch(group, value => emit('update:permission-texts', value === 'permissions'))
watch(() => props.permissionTexts, (enabled) => {
  if (enabled === (group.value === 'permissions')) return
  query.value = ''
  missingOnly.value = false
  selected.value = ''
  group.value = enabled ? 'permissions' : 'all'
  if (enabled) optionsOpen.value = true
})
watch(() => props.language, () => {
  selected.value = ''
})
watch(() => props.messages, value => {
  if (!value) selected.value = ''
})
watch(filtered, (keys) => {
  if (keys.length <= offset.value) offset.value = Math.max(0, Math.ceil(keys.length / pageSize - 1) * pageSize)
})

function domain(key: string): CatalogGroup {
  if (!key.startsWith('admin.')) return 'public'
  if (key.startsWith(permissionMessagePrefix)) return 'permissions'
  if (settingsControls.has(key) || /^admin\.(settings|portal|catalog|language_directory|slug_rules)(?:_|$)/u.test(key)) return 'settings'
  if (/^admin\.(content|draft|field)(?:_|$)/u.test(key)) return 'content'
  if (key === 'admin.workspace_structure' || /^admin\.registry(?:_|$)/u.test(key)) return 'structure'
  if (/^admin\.(access|users|roles|role_rule|audit|assignees|security|session_policy)(?:[_.]|$)/u.test(key)) return 'access'
  return 'common'
}

function messageName(key: string) {
  return props.uiMessages[key] || reference.value.get(key) || messages.value.get(key) || key
}

function messageContext(key: string) {
  if (entryPurpose[key]) return props.translate(entryPurpose[key])
  if (/^admin\.users(?:_|$)/u.test(key)) return props.translate('admin.users')
  if (/^admin\.(roles|role_rule)(?:_|$)/u.test(key)) return props.translate('admin.roles')
  return props.translate(groupLabels[domain(key)])
}

function messageLanguage(key: string) {
  if (props.uiMessages[key]) return props.uiLanguage
  if (reference.value.get(key)) return props.referenceLanguage
  return props.language
}

function translationPreview(key: string) {
  const translation = messages.value.get(key)
  return translation && translation !== messageName(key) ? translation : ''
}

async function edit(key: string) {
  selected.value = key
  await nextTick()
  input.value?.focus()
}

async function closeEditor() {
  const opener = results.value?.querySelector<HTMLElement>('button[aria-pressed="true"]')
  selected.value = ''
  await nextTick()
  const destination = opener?.isConnected ? opener : search.value
  destination?.focus()
}

async function showMissing() {
  const missing = (key: string) => !messages.value.get(key)?.trim()
  const key = props.keys.includes(selected.value) && missing(selected.value) ? selected.value : props.keys.find(missing)
  if (key) await edit(key)
}

function openRemoval(code: string, event: MouseEvent) {
  removalOpener = event.currentTarget instanceof HTMLButtonElement ? event.currentTarget : undefined
  emit('select-removal', code)
}

async function closeRemoval() {
  emit('cancel-removal')
  await nextTick()
  const target = removalOpener?.isConnected ? removalOpener : languageInput.value
  target?.focus()
}

async function focusActive() {
  await nextTick()
  const target = input.value ?? languageInput.value
  target?.focus()
}

async function focusRemoval() {
  await nextTick()
  const feedback = removalFeedback.value
  const target = feedback?.querySelector<HTMLElement>('button:enabled, summary') ?? feedback
  target?.focus()
}

defineExpose({ showMissing, focusActive, focusRemoval })
</script>

<template>
  <div class="catalog-workspace" :class="{ 'catalog-workspace--editing': selected }">
    <AdminDomainHeader
      :save-label="canSave && (selected || dirty) ? translate('admin.settings_save_translations') : undefined"
      :disabled="saveDisabled" :more-label="translate('admin.object_actions')"
    >
      <template v-if="dirty" #status><small>{{ translate('admin.draft_unsaved') }}</small></template>
      <template v-if="(activeLanguage && props.messages && language !== props.referenceLanguage) || disabledCatalogs.length" #other-actions>
        <button
          v-if="activeLanguage && props.messages && language !== props.referenceLanguage" type="button" class="admin-danger"
          :disabled="Boolean(removalTarget)" @click="openRemoval(language, $event)"
        >
          {{ translate(hasPublishedCatalog ? 'admin.settings_remove_catalog' : 'admin.remove_catalog') }}
        </button>
        <button v-for="code in disabledCatalogs" :key="code" type="button" class="admin-danger" :disabled="Boolean(removalTarget)" @click="openRemoval(code, $event)">
          {{ translate('admin.settings_remove_catalog') }} ({{ code }})
        </button>
      </template>
    </AdminDomainHeader>
    <div class="catalog-toolbar">
      <div v-if="props.messages" class="catalog-control catalog-search">
        <label for="portal-message-search">{{ translate('admin.settings_search_messages') }}</label>
        <input
          id="portal-message-search" ref="search" v-model="query" type="search"
          @input="selected = ''" @keydown.enter.prevent
        >
      </div>
      <div class="catalog-control">
        <label for="portal-catalog-language">{{ translate('admin.settings_translation_language') }}</label>
        <select
          id="portal-catalog-language" ref="languageInput" :value="language"
          @change="emit('update:language', ($event.target as HTMLSelectElement).value)"
        >
          <option v-for="item in languages" :key="item.code" :value="item.code" :lang="item.code" :dir="item.direction">
            {{ item.native_name }}
          </option>
        </select>
      </div>
      <button
        v-if="props.messages" type="button" class="catalog-options-toggle"
        :aria-expanded="optionsOpen" aria-controls="portal-message-options" @click="optionsOpen = !optionsOpen"
      >
        <AdminIcon name="settings" />
        <span>{{ translate('admin.settings_catalog_options') }}</span>
      </button>
      <button v-if="activeLanguage && !props.messages" type="button" @click="emit('add-catalog')">
        {{ translate('admin.add_catalog') }}
      </button>
      <small v-if="!optionsOpen && filteredOptions && props.messages" class="catalog-applied">{{ filteredOptions }}</small>
    </div>
    <div v-show="optionsOpen && props.messages" id="portal-message-options" class="catalog-options">
      <div v-if="props.messages" class="catalog-control">
        <label for="portal-message-group">{{ translate('admin.settings_message_group') }}</label>
        <select id="portal-message-group" v-model="group" @change="selected = ''">
          <option v-for="(label, choice) in groupLabels" :key="choice" :value="choice">{{ translate(label) }}</option>
        </select>
      </div>
      <div class="admin-actions">
        <label v-if="props.messages" class="catalog-filter">
          <input v-model="missingOnly" type="checkbox" @change="selected = ''">
          {{ translate('admin.settings_missing_only') }}
        </label>
      </div>
    </div>
    <Teleport v-if="removalTarget" to=".admin-shell">
      <AdminConfirmationDialog
        :title="removalLanguage?.native_name ?? removalTarget" :cancel-label="translate('admin.cancel')"
        :confirm-label="translate(removalIsPublished ? 'admin.settings_remove_catalog' : 'admin.remove_catalog')"
        :busy="removalBusy" :confirm-disabled="removalBlocked"
        @cancel="closeRemoval" @confirm="emit('confirm-removal')"
      >
        <p>{{ translate(removalIsPublished ? 'admin.settings_confirm_remove_catalog' : 'admin.remove_catalog') }}</p>
        <div ref="removalFeedback" class="catalog-removal-feedback" tabindex="-1">
          <slot name="feedback" />
        </div>
      </AdminConfirmationDialog>
    </Teleport>
    <div v-if="props.messages" class="catalog-browser" :class="{ 'catalog-browser--editing': selected }">
      <div ref="results" class="catalog-list-pane">
        <div class="catalog-list-heading">
          <span>{{ translate('admin.settings_select_message') }}</span>
          <span v-if="visible.length" dir="ltr">{{ offset + 1 }}–{{ offset + visible.length }} / {{ filtered.length }}</span>
        </div>
        <output v-if="!visible.length">{{ translate('admin.settings_no_messages') }}</output>
        <ul v-else class="catalog-results" :aria-label="translate('admin.settings_select_message')">
          <li v-for="key in visible" :key="key">
            <button
              type="button" class="admin-record" :aria-pressed="selected === key"
              :aria-labelledby="duplicateContexts.has(key) ? `catalog-name-${key} catalog-context-${key}` : `catalog-name-${key}`"
              :aria-describedby="translationPreview(key) ? `catalog-value-${key}` : !duplicateContexts.has(key) ? `catalog-context-${key}` : undefined" @click="edit(key)"
            >
              <span class="catalog-row-content">
                <strong :id="`catalog-name-${key}`" class="admin-record-name" :lang="messageLanguage(key)" dir="auto">{{ messageName(key) }}</strong>
                <small :id="`catalog-context-${key}`">{{ duplicateContexts.get(key) ?? messageContext(key) }}</small>
                <span v-if="translationPreview(key)" :id="`catalog-value-${key}`" :lang="language" dir="auto">{{ translationPreview(key) }}</span>
              </span>
            </button>
          </li>
        </ul>
        <div v-if="offset || filtered.length > pageSize" class="admin-actions">
          <button type="button" :disabled="!offset" @click="offset -= pageSize">{{ translate('previous') }}</button>
          <button type="button" :disabled="offset + pageSize >= filtered.length" @click="offset += pageSize">{{ translate('next') }}</button>
        </div>
      </div>
      <div v-if="selected" class="catalog-editor">
        <div class="admin-actions catalog-editor-actions">
          <button type="button" class="admin-back" @click="closeEditor">{{ translate('admin.settings_back_to_texts') }}</button>
        </div>
        <h3 :lang="messageLanguage(selected)" dir="auto">{{ messageName(selected) }}</h3>
        <small>{{ duplicateContexts.get(selected) ?? messageContext(selected) }}</small>
        <div class="catalog-values" :class="{ 'catalog-values--with-reference': selectedReference }">
          <div v-if="selectedReference" class="catalog-control">
            <p class="catalog-editor-label">
              <strong>{{ translate('admin.settings_reference_text') }}</strong>
              <span :lang="referenceLanguage?.code" :dir="referenceLanguage?.direction">{{ referenceLanguage?.native_name }}</span>
            </p>
            <p class="catalog-reference" :lang="referenceLanguage?.code" dir="auto">{{ selectedReference }}</p>
          </div>
          <div class="catalog-control">
            <div class="catalog-editor-label">
              <label for="portal-message-value">{{ translate('admin.settings_message_value') }}</label>
              <span :lang="activeLanguage?.code" :dir="activeLanguage?.direction">{{ activeLanguage?.native_name }}</span>
            </div>
            <textarea
              id="portal-message-value" ref="input" :value="messages.get(selected) ?? ''"
              :aria-invalid="incompleteError && !messages.get(selected)?.trim() || undefined"
              :aria-describedby="incompleteError"
              :lang="activeLanguage?.code" :dir="activeLanguage?.direction" rows="4" maxlength="4000"
              @input="emit('update:message', selected, ($event.target as HTMLTextAreaElement).value)"
            />
          </div>
        </div>
        <slot v-if="!removalTarget" name="feedback" />
      </div>
      <p v-else class="catalog-empty-editor"><AdminIcon name="translations" />{{ translate('admin.settings_select_translation') }}</p>
    </div>
    <template v-if="!selected">
      <slot v-if="!removalTarget" name="feedback" />
    </template>
  </div>
</template>

<style scoped>
.catalog-removal-feedback:not(:empty) { display: grid; gap: .65rem; }
.catalog-removal-feedback :deep(button) { justify-self: start; }

.catalog-workspace, .catalog-control, .catalog-editor, .catalog-browser, .catalog-list-pane, .catalog-values {
  display: grid;
  align-content: start;
  gap: .8rem;
  min-inline-size: 0;
}

.catalog-control { gap: .35rem; }
.catalog-toolbar, .catalog-options {
  display: flex;
  align-items: end;
  flex-wrap: wrap;
  gap: .5rem .9rem;
}
.catalog-toolbar .catalog-control { flex: 1 1 10rem; }
.catalog-toolbar .catalog-search { flex: 3 1 17rem; }
.catalog-options-toggle { display: inline-flex; align-items: center; gap: .4rem; }
.catalog-applied { flex-basis: 100%; }
.catalog-options {
  padding-block: .65rem;
  border-block: 1px solid var(--admin-divider);
}
.catalog-options .catalog-control { flex: 0 1 16rem; }
.catalog-filter { display: flex; align-items: center; min-block-size: var(--admin-control-size); gap: .5rem; }
.catalog-filter input { inline-size: auto; margin: 0; }
.catalog-list-pane { gap: .4rem; }
.catalog-list-heading { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: baseline; gap: .35rem; color: var(--admin-muted); font-size: .875rem; }
.catalog-list-heading span:first-child { font-weight: 650; }
.catalog-results { list-style: none; padding: 0; margin: 0; }
.catalog-results li { min-inline-size: 0; }
.catalog-row-content { display: grid; gap: .15rem; min-inline-size: 0; }
.catalog-row-content :is(strong, span, small) {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  line-clamp: 2;
  overflow: hidden;
  overflow-wrap: anywhere;
}
.catalog-row-content small, .catalog-editor small, .catalog-editor-label span, .catalog-applied { color: var(--admin-muted); }
.catalog-editor { gap: .45rem; }
.catalog-editor-actions { justify-content: space-between; }
.catalog-editor :is(h3, p) { margin: 0; overflow-wrap: anywhere; }
.catalog-editor h3 { font-size: 1.25rem; }
.catalog-editor textarea { resize: vertical; min-block-size: 7rem; }
.catalog-editor-label { display: flex; flex-wrap: wrap; align-items: baseline; gap: .25rem .5rem; }
.catalog-reference { padding: .55rem .75rem; border-inline-start: 2px solid var(--admin-border); white-space: pre-wrap; }
.catalog-empty-editor { display: none; }
.catalog-workspace :is(input:not([type='checkbox']), select, textarea) { inline-size: 100%; }

@media (min-width: 64rem) {
  .catalog-browser { grid-template-columns: minmax(14rem, 1fr) minmax(0, 1.8fr); align-items: start; gap: clamp(1rem, 2vw, 2rem); }
  .catalog-results { max-block-size: min(54vh, 35rem); overflow: auto; overscroll-behavior-block: contain; }
  .catalog-editor, .catalog-empty-editor { border-inline-start: 1px solid var(--admin-divider); padding-inline-start: clamp(1rem, 2vw, 2rem); }
  .catalog-empty-editor { display: flex; align-items: center; gap: .6rem; min-height: 5rem; color: var(--admin-muted); }
}

@media (min-width: 86rem) {
  .catalog-values--with-reference { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 1rem; align-items: start; }
}

@media (width < 64rem) {
  .catalog-workspace--editing .catalog-toolbar, .catalog-workspace--editing .catalog-options,
  .catalog-browser--editing .catalog-list-pane { display: none; }
}
@media (max-width: 35rem) {
  .catalog-toolbar { display: grid; grid-template-columns: minmax(0, 1fr) auto; }
  .catalog-search { grid-column: 1 / -1; grid-row: 1; }
  .catalog-options-toggle { align-self: end; max-inline-size: 10.75rem; text-align: start; }
  .catalog-applied { grid-column: 1 / -1; }
}
</style>
