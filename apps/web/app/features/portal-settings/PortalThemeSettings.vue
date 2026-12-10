<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { AdminContentError, administrationRequest } from '~/utils/admin-request'
import { draftBrandImage, hexColor, paletteTokens, type BrandField, type EditableTheme } from '~/utils/theme-appearance'
import PortalThemePreview from './PortalThemePreview.vue'

const props = defineProps<{
  visible: boolean
  csrf: string
  language: string
  translate: (key: string) => string
}>()
const emit = defineEmits<{
  published: []
  'editing-state': [value: { dirty: boolean, busy: boolean }]
  'session-changed': []
}>()

interface SavedTheme {
  id: string
  version: string
  name: string
  configuration: EditableTheme
}
interface ThemeLibrary {
  themes: SavedTheme[]
  version: string
  published?: SavedTheme
}
interface ThemeDraft {
  name: string
  configuration: EditableTheme
}

const themesPath = '/api/v1/admin/settings/themes'
const library = ref<ThemeLibrary>()
const selectedID = ref('')
const draft = ref<ThemeDraft>()
const editedSource = ref<SavedTheme>()
const nameField = useTemplateRef('theme-name')
const feedbackOutput = useTemplateRef('theme-feedback')
const failureOutput = useTemplateRef('theme-error')
const preview = ref(false)
const busy = ref(false)
const feedback = ref('')
const failure = ref('')
let editorTrigger: HTMLElement | null = null
const selected = computed(() => library.value?.themes.find(theme => theme.id === selectedID.value))
const dirty = computed(() => !!draft.value && (!editedSource.value ||
  JSON.stringify(draft.value) !== JSON.stringify({ name: editedSource.value.name, configuration: editedSource.value.configuration })))
const staleEdit = computed(() => !!editedSource.value && selected.value?.version !== editedSource.value.version)
const hasPublicationChange = computed(() => selected.value?.id !== library.value?.published?.id ||
  selected.value?.version !== library.value?.published?.version)
const previewConfiguration = computed(() => draft.value?.configuration ?? selected.value?.configuration)
const previewName = computed(() => draft.value
  ? draft.value.name || props.translate('admin.theme_new')
  : selected.value?.name ?? props.translate('admin.theme_default'))
const colorModes = ['light', 'dark'] as const
const brandFields = ['light_logo', 'dark_logo', 'favicon'] as const

function defaultConfiguration(editorial: boolean): EditableTheme {
  return {
    layout: editorial ? 'editorial' : 'classic',
    light: editorial
      ? { background: '#f5f7f8', surface: '#ffffff', text: '#0b2545', muted: '#475569', border: '#7f92a7', link: '#a30d2b' }
      : { background: '#f7f5f0', surface: '#eae8e1', text: '#242923', muted: '#4d574b', border: '#929a8e', link: '#274680' },
    dark: editorial
      ? { background: '#101f2e', surface: '#182b3b', text: '#f5f7f8', muted: '#b8c7d6', border: '#7790a4', link: '#ff8ca2' }
      : { background: '#181d19', surface: '#273129', text: '#edf2e9', muted: '#bbc7ba', border: '#798a7b', link: '#a8c7ff' },
    light_logo: '',
    dark_logo: '',
    favicon: '',
  }
}

function recordFailure(error: unknown) {
  if (error instanceof AdminContentError) {
    if (error.status === 401) emit('session-changed')
    if (error.code === 'site_theme_name_in_use') return 'admin.theme_name_taken'
    if (error.status === 409) return error.code === 'site_draft_pending' ? 'admin.settings_scoped_pending' : 'admin.settings_conflict'
    if (error.code === 'invalid_site_theme') return 'admin.theme_invalid'
  }
  return 'admin.theme_failed'
}

async function refresh() {
  busy.value = true
  failure.value = ''
  try {
    const result = await administrationRequest<ThemeLibrary>(themesPath)
    if (!library.value) selectedID.value = result.published?.id ?? ''
    library.value = result
  }
  catch (error) {
    failure.value = recordFailure(error)
  }
  finally {
    busy.value = false
  }
}

async function edit(event: MouseEvent, theme?: SavedTheme, editorial = false) {
  editorTrigger = event.currentTarget instanceof HTMLElement ? event.currentTarget : null
  editedSource.value = theme
  draft.value = {
    name: theme?.name ?? (editorial ? props.translate('admin.theme_editorial') : ''),
    configuration: theme ? JSON.parse(JSON.stringify(theme.configuration)) as EditableTheme : defaultConfiguration(editorial),
  }
  feedback.value = ''
  failure.value = ''
  await nextTick()
  nameField.value?.focus()
}

function closeEditor() {
  draft.value = undefined
  editedSource.value = undefined
  failure.value = ''
  editorTrigger = null
}

async function cancelEdit() {
  const trigger = editorTrigger
  closeEditor()
  await nextTick()
  trigger?.focus()
}

async function loadBrand(event: Event, field: BrandField) {
  if (!(event.currentTarget instanceof HTMLInputElement) || !draft.value) return
  const input = event.currentTarget
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  const editing = draft.value
  if (file.size === 0 || file.size > 192 * 1024) {
    failure.value = 'admin.theme_invalid'
    return
  }
  busy.value = true
  failure.value = ''
  try {
    const source = await file.text()
    if (draft.value !== editing) return
    editing.configuration[`${field}_svg`] = source
    editing.configuration[field] = ''
  }
  catch { failure.value = 'admin.theme_failed' }
  finally { busy.value = false }
}

function removeBrand(configuration: EditableTheme, field: BrandField) {
  configuration[`${field}_svg`] = undefined
  configuration[field] = ''
}

async function save() {
  if (!draft.value || !library.value || busy.value || staleEdit.value) return
  busy.value = true
  failure.value = ''
  feedback.value = ''
  try {
    const current = editedSource.value
    const configuration = { ...draft.value.configuration, light_logo: '', dark_logo: '', favicon: '' }
    const saved = await administrationRequest<SavedTheme>(themesPath, props.csrf, 'POST', {
      name: draft.value.name, configuration,
      ...(current ? { id: current.id, expected_version: current.version } : {}),
    })
    library.value = { ...library.value, themes: [...library.value.themes.filter(theme => theme.id !== saved.id), saved] }
    selectedID.value = saved.id
    closeEditor()
    feedback.value = 'admin.theme_saved'
  }
  catch (error) {
    failure.value = recordFailure(error)
  }
  finally {
    busy.value = false
  }
}

async function publish() {
  if (!library.value || busy.value || draft.value) return
  const current = selected.value
  busy.value = true
  failure.value = ''
  feedback.value = ''
  try {
    const result = await administrationRequest<{ scope_version: string }>('/api/v1/admin/settings/theme-publication', props.csrf, 'POST', {
      expected_version: library.value.version,
      ...(current ? { theme_id: current.id, theme_version: current.version } : {}),
    })
    library.value = { ...library.value, version: result.scope_version, published: current }
    feedback.value = 'admin.theme_published'
    emit('published')
  }
  catch (error) {
    failure.value = recordFailure(error)
  }
  finally {
    busy.value = false
  }
}

watch(() => props.visible, (visible) => {
  if (import.meta.client && visible && !library.value && !busy.value) void refresh()
}, { immediate: true })
watch([dirty, busy], ([hasEdits, isBusy]) => emit('editing-state', { dirty: hasEdits, busy: isBusy }))
watch(feedback, (message) => { if (message) feedbackOutput.value?.focus() }, { flush: 'post' })
watch(failure, (message) => { if (message) failureOutput.value?.focus() }, { flush: 'post' })
</script>

<template>
  <section class="admin-domain theme-settings" :aria-label="translate('admin.theme_library')">
    <AdminDomainHeader
      save-form="portal-theme-editor" :save-label="draft ? translate('admin.save_draft') : undefined"
      :disabled="busy || !dirty || staleEdit"
    >
      <template #heading><h2 id="portal-themes">{{ draft?.name || translate('admin.theme_library') }}</h2></template>
      <template v-if="library" #actions>
        <button type="button" :aria-expanded="preview" @click="preview = !preview">{{ translate('admin.theme_preview') }}</button>
        <button v-if="!draft && hasPublicationChange" type="button" class="admin-primary" :disabled="busy" @click="publish">{{ translate('admin.theme_publish') }}</button>
        <button v-if="draft && staleEdit" type="button" :disabled="busy" @click="editedSource = undefined">{{ translate('admin.theme_save_copy') }}</button>
        <button v-if="draft" type="button" :disabled="busy" @click="cancelEdit">{{ translate('admin.cancel') }}</button>
      </template>
      <template v-if="library" #status>
        <p>{{ translate('admin.theme_active') }} <strong>{{ library.published?.name ?? translate('admin.theme_default') }}</strong></p>
      </template>
    </AdminDomainHeader>
    <p v-if="busy && !library"><output>{{ translate('admin.working') }}</output></p>
    <template v-if="library">
      <div class="theme-actions">
        <label for="portal-theme-select">{{ translate('admin.theme_select') }}</label>
        <select id="portal-theme-select" v-model="selectedID" :disabled="busy || !!draft" @change="feedback = ''; failure = ''">
          <option value="">{{ translate('admin.theme_default') }}</option>
          <option v-for="theme in library.themes" :key="theme.id" :value="theme.id">{{ theme.name }}</option>
        </select>
        <button v-if="selected" type="button" :disabled="busy || !!draft" @click="edit($event, selected)">{{ translate('admin.theme_edit') }}</button>
        <button type="button" :disabled="busy || !!draft" @click="edit($event)">{{ translate('admin.theme_new') }}</button>
        <button type="button" :disabled="busy || !!draft" @click="edit($event, undefined, true)">{{ translate('admin.theme_from_editorial') }}</button>
      </div>
      <form v-if="draft" id="portal-theme-editor" class="theme-editor" @submit.prevent="save">
        <fieldset :disabled="busy">
          <div class="theme-fields">
            <label>{{ translate('admin.theme_name') }} <input ref="theme-name" v-model.trim="draft.name" required maxlength="80"></label>
            <label>
              {{ translate('admin.theme_layout') }}
              <select v-model="draft.configuration.layout">
                <option value="classic">{{ translate('admin.theme_classic') }}</option>
                <option value="editorial">{{ translate('admin.theme_editorial') }}</option>
              </select>
            </label>
          </div>
          <div class="theme-palettes">
            <fieldset v-for="mode in colorModes" :key="mode">
              <legend>{{ translate(`theme.${mode}`) }}</legend>
              <label v-for="token in paletteTokens" :key="token" class="theme-color">
                <span class="theme-color-label">{{ translate(`admin.theme_${token}`) }}</span>
                <span v-if="hexColor.test(draft.configuration[mode][token])" class="theme-swatch" :style="{ backgroundColor: draft.configuration[mode][token] }" aria-hidden="true" />
                <input v-model.trim="draft.configuration[mode][token]" dir="ltr" maxlength="7" pattern="#[0-9a-fA-F]{6}" required>
              </label>
            </fieldset>
          </div>
          <div class="theme-fields">
            <div v-for="field in brandFields" :key="field" class="theme-brand-upload">
              <label>
                {{ translate(`admin.theme_${field}`) }}
                <input type="file" accept=".svg,image/svg+xml" @change="loadBrand($event, field)">
              </label>
              <img v-if="draftBrandImage(draft.configuration, field)" :src="draftBrandImage(draft.configuration, field)" alt="">
              <button
                v-if="draft.configuration[field] || draft.configuration[`${field}_svg`]"
                type="button" :aria-label="`${translate('admin.theme_remove_image')} · ${translate(`admin.theme_${field}`)}`"
                @click="removeBrand(draft.configuration, field)"
              >{{ translate('admin.theme_remove_image') }}</button>
            </div>
          </div>
        </fieldset>
      </form>
    </template>
    <output v-if="feedback" ref="theme-feedback" class="theme-feedback" tabindex="-1">{{ translate(feedback) }}</output>
    <a v-if="feedback === 'admin.theme_published'" :href="`/${language}`" target="_blank" rel="noopener">{{ translate('admin.theme_open_portal') }}</a>
    <p v-if="failure" ref="theme-error" class="theme-error" role="alert" tabindex="-1">{{ translate(failure) }}</p>
    <button v-if="failure" type="button" :disabled="busy" @click="refresh">{{ translate(draft ? 'admin.settings_scoped_reload' : 'admin.retry') }}</button>
    <PortalThemePreview
      v-if="preview && visible" :configuration="previewConfiguration" :language="language" :translate="translate"
      :name="previewName" :unpublished="!!draft || hasPublicationChange"
    />
  </section>
</template>

<style scoped>
.theme-settings, .theme-editor > fieldset, .theme-fields { display: grid; gap: .75rem; }
.theme-settings h2, .theme-settings p { margin: 0; }
.theme-feedback, .theme-error { justify-self: start; padding: .4rem .65rem; border-inline-start: 3px solid currentColor; }
.theme-feedback { background: var(--admin-tint); }
.theme-error { color: var(--admin-error); background: var(--admin-error-bg); }
.theme-fields { grid-template-columns: repeat(auto-fit, minmax(min(100%, 14rem), 1fr)); }
.theme-brand-upload img { display: block; max-inline-size: 100%; inline-size: 12rem; block-size: 3rem; object-fit: contain; object-position: left center; }
.theme-brand-upload button { margin-block-start: .4rem; }
.theme-fields label { display: grid; gap: .25rem; }
.theme-actions { display: flex; flex-wrap: wrap; gap: .5rem .8rem; align-items: center; }
.theme-palettes { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 15rem), 1fr)); gap: .75rem; }
.theme-palettes fieldset { min-inline-size: 0; padding: .6rem; }
.theme-color { display: grid; grid-template-columns: minmax(0, 1fr) 1.25rem minmax(6.5rem, 30%); gap: .5rem; align-items: center; margin-block-end: .4rem; }
.theme-color-label { min-inline-size: 0; overflow-wrap: anywhere; }
.theme-color input { grid-column: 3; min-inline-size: 0; }
.theme-swatch { display: block; inline-size: 1.25rem; block-size: 1.25rem; border: 1px solid var(--admin-divider); border-radius: .2rem; }
</style>
