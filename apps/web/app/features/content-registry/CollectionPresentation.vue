<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { ManagedCollection, ManagedRegistryField, RegistryCollection } from '~/utils/admin-content'
import { useCollectionLayouts } from './useCollectionLayouts'
import PresentationCanvas from './PresentationCanvas.vue'
import type { PresentationView } from './collection-presentation'
const props = defineProps<{
  collection: ManagedCollection
  collections: RegistryCollection[]
  languages: { code: string, native_name: string }[]
  locale: string
  csrf: string
  fieldLabel: (field: ManagedRegistryField) => string
  collectionLabel: (collection: RegistryCollection) => string
  translate: (key: string) => string
}>()
const emit = defineEmits<{ state: [dirty: boolean, busy: boolean], sessionChanged: [], back: [] }>()
const {
  view, language, variant, current, dirty, anyDirty, busy, loaded, message, error, variants, openVariant, read, edit, undo, write,
} = useCollectionLayouts(() => props.collection, () => props.csrf, () => emit('sessionChanged'))
const views: PresentationView[] = ['detail', 'card', 'list']
const newVariant = ref('')
const fieldNames = computed(() => Object.fromEntries(props.collection.fields.map(field => [field.field_id, props.fieldLabel(field)])))
const addingVariant = ref(false)
const previewing = ref(false)
const historyOpen = ref(false)
const restoring = ref('')
const inheriting = ref(false)
const otherVersions = computed(() => current.value?.history.filter(version => version !== current.value?.version) ?? [])
watch([view, language, variant], () => { restoring.value = ''; historyOpen.value = false; inheriting.value = false })
const reload = ref<HTMLDialogElement>()
const published = computed(() => current.value?.published !== '0' && current.value?.published === current.value?.version)
const canSave = computed(() => props.collection.enabled && !busy.value && !current.value?.conflict && (dirty.value || current.value?.version === '0'))
function chooseView(value: PresentationView) {
  variant.value = ''
  view.value = value
  addingVariant.value = false
}
function createVariant() {
  const name = newVariant.value.trim()
  if (!name) return
  openVariant(name)
  newVariant.value = ''
  addingVariant.value = false
}
watch([anyDirty, busy], ([modified, pending]) => emit('state', modified, pending))
</script>
<template>
  <div class="builder" :aria-busy="busy">
    <button type="button" class="admin-back" @click="emit('back')">{{ translate('admin.registry_back_to_fields') }}</button>
    <AdminDomainHeader :more-label="translate('admin.object_actions')">
      <template #heading><h2 id="registry-presentation-heading" tabindex="-1">{{ translate('admin.layout_title') }}</h2></template>
      <template #status>
        <p v-if="current" class="builder-hint">{{ translate(dirty ? 'admin.draft_unsaved' : published ? 'admin.layout_published' : current.inherited ? 'admin.layout_inherited' : 'admin.layout_saved') }}</p>
      </template>
      <template #actions>
        <button type="button" :disabled="!canSave" @click="write('save')">{{ translate('admin.save_draft') }}</button>
        <button type="button" class="admin-secondary" :disabled="busy || !current" @click="previewing = true">{{ translate('admin.layout_preview') }}</button>
        <button type="button" :disabled="busy || !current || dirty || current.inherited || published || !collection.enabled || current.conflict" @click="write('publish')">{{ translate('admin.layout_publish') }}</button>
        <button v-if="current?.undo" type="button" class="admin-secondary" :disabled="busy" @click="undo">{{ translate('admin.layout_undo') }}</button>
      </template>
      <template v-if="current && (otherVersions.length || (language && current.published !== '0'))" #other-actions>
        <button v-if="otherVersions.length" type="button" class="admin-secondary" :disabled="dirty || busy" @click="historyOpen = !historyOpen">{{ translate('admin.layout_history') }}</button>
        <button v-if="language && current.published !== '0'" type="button" class="admin-secondary" :disabled="dirty || busy" @click="inheriting = true">{{ translate('admin.layout_inherit') }}</button>
      </template>
    </AdminDomainHeader>
    <form v-if="historyOpen" class="layout-scope" @submit.prevent="write('publish', { restore_version: restoring }); historyOpen = false">
      <label>{{ translate('admin.layout_revision') }}
        <select v-model="restoring" required><option value="" disabled>{{ translate('admin.layout_revision') }}</option>
          <option v-for="version in otherVersions" :key="version" :value="version">{{ version }}</option>
        </select>
      </label>
      <button type="submit" :disabled="!restoring || busy">{{ translate('admin.layout_restore') }}</button>
    </form>
    <AdminConfirmationDialog
      v-if="inheriting" :title="translate('admin.layout_inherit')" :cancel-label="translate('admin.cancel')" :busy="busy"
      @cancel="inheriting = false" @confirm="write('publish', { inherit: true }); inheriting = false">
      <p>{{ translate('admin.layout_inherit_effect') }} · {{ languages.find(entry => entry.code === language)?.native_name }}</p>
    </AdminConfirmationDialog>
    <p v-if="error" role="alert">{{ translate(error) }}
      <button v-if="!loaded || current?.conflict" type="button" class="admin-secondary" @click="current?.conflict ? reload?.showModal() : read()">{{ translate('admin.registry_reload') }}</button>
    </p>
    <output v-if="message">{{ translate(message) }}</output>
    <div class="layout-scope">
      <div class="layout-views" role="group" :aria-label="translate('admin.layout_view')">
        <button v-for="choice in views" :key="choice" class="admin-secondary" type="button" :aria-pressed="view === choice" :disabled="busy" @click="chooseView(choice)">{{ translate('admin.layout_' + choice) }}</button>
      </div>
      <label>{{ translate('admin.layout_scope') }}
        <select v-model="language" :disabled="busy">
          <option value="">{{ translate('admin.layout_all_languages') }}</option>
          <option v-for="entry in languages" :key="entry.code" :value="entry.code" :lang="entry.code">{{ entry.native_name }}</option>
        </select>
      </label>
      <label v-if="view === 'detail' && (variants.length || variant)">{{ translate('admin.layout_variant') }}
        <select v-model="variant" :disabled="busy">
          <option value="">{{ translate('admin.layout_default') }}</option>
          <option v-for="name in new Set([...variants, variant].filter(Boolean))" :key="name" :value="name">{{ name }}</option>
        </select>
      </label>
      <button v-if="view === 'detail' && !addingVariant && collection.enabled" type="button" class="admin-secondary" :disabled="busy" @click="addingVariant = true">{{ translate('admin.layout_add_variant') }}</button>
    </div>
    <form v-if="addingVariant" class="layout-scope" @submit.prevent="createVariant">
      <label>{{ translate('admin.layout_variant') }} <input v-model="newVariant" required maxlength="120" dir="auto"></label>
      <button type="submit">{{ translate('admin.layout_add_variant') }}</button>
      <button type="button" class="admin-secondary" @click="addingVariant = false">{{ translate('admin.cancel') }}</button>
    </form>
    <fieldset v-if="current" class="layout-canvas-fieldset" :disabled="busy || !collection.enabled">
      <PresentationCanvas
        :key="JSON.stringify([view, variant, language])" :sections="current.sections" :view="view" :fields="collection.fields"
        :collections="collections" :languages="languages" :locale="language || locale" :field-label="fieldLabel" :collection-label="collectionLabel" :translate="translate" @edit="edit" />
    </fieldset>
    <PresentationPreview
      v-if="previewing && current" :type-key="collection.type_key" :csrf="csrf" :view="view" :variant="variant" :sections="current.sections" :field-names="fieldNames"
      :languages="languages" :locale="language || locale" :translate="translate" @close="previewing = false" @session-changed="emit('sessionChanged')" />
    <dialog ref="reload" class="admin-dialog">
      <p>{{ translate('admin.content_confirm_reload') }}</p>
      <button autofocus type="button" @click="reload?.close()">{{ translate('admin.stay_editing') }}</button>
      <button type="button" @click="reload?.close(); read(true)">{{ translate('admin.reload_settings') }}</button>
    </dialog>
  </div>
</template>
<style scoped>
.layout-scope,.layout-views {display:flex;gap:.5rem;align-items:end;flex-wrap:wrap}
.layout-scope label {display:grid;gap:.25rem}
.layout-views [aria-pressed=true] {font-weight:700;box-shadow:inset 0 -3px currentColor}
.layout-canvas-fieldset {border:0;margin:0;padding:0;min-width:0}
</style>
