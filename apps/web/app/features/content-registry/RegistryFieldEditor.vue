<script setup lang="ts">
import { computed, ref, watchEffect } from 'vue'
import type { FieldKind, RegistryCollection, RegistryField } from '~/utils/admin-content'
import type { SlugRule } from '~/utils/slug-suggestion'
import RegistryRelationTarget from './RegistryRelationTarget.vue'
import { enumInputError, fieldKeyError, fieldTranslationError, parseEnumCodes, suggestFieldKey, type FieldInputDraft } from './registry-field-input'
import type { DisplayPart, FieldEditorText, TranslationLanguage } from './useRegistryFieldTranslations'

const props = defineProps<{
  rowId: number
  locked: boolean
  existing: boolean
  busy: boolean
  readOnly: boolean
  targets: RegistryCollection[]
  collectionLabel: (entry: RegistryCollection) => string
  slugRules: SlugRule[]
  usedKeys: string[]
  language?: TranslationLanguage
  text: FieldEditorText
  translate: (key: string) => string
}>()
const emit = defineEmits<{
  translation: [part: DisplayPart, value: string]
  'translation-locale': [locale: string]
  remove: []
}>()
const field = defineModel<RegistryField>({ required: true })
const draft = defineModel<FieldInputDraft>('draft', { required: true })
const kinds: FieldKind[] = ['string', 'text', 'markdown', 'boolean', 'integer', 'decimal', 'datetime', 'enum', 'relation']

function editProperty<Key extends 'scope' | 'visibility'>(key: Key) {
  return computed({
    get: () => field.value[key],
    set: value => { field.value = { ...field.value, [key]: value } },
  })
}

const fieldKey = computed({
  get: () => field.value.key,
  set: (key: string) => {
    draft.value = { ...draft.value, manualKey: true }
    field.value = { ...field.value, key }
  },
})
const scope = editProperty('scope')
const visibility = editProperty('visibility')
const enumInput = computed({
  get: () => draft.value.enumText ?? field.value.config?.codes?.join(', ') ?? '',
  set: (enumText: string) => {
    draft.value = { ...draft.value, enumText }
    field.value = { ...field.value, config: { codes: parseEnumCodes(enumText) } }
  },
})
const targetTypeID = computed({
  get: () => field.value.target_type_id ?? '',
  set: (relationTarget?: string) => {
    draft.value = { ...draft.value, relationTarget }
    field.value = { ...field.value, target_type_id: relationTarget }
  },
})
const fieldKind = computed({
  get: () => field.value.kind,
  set: (kind: FieldKind) => {
    field.value = {
      ...field.value, kind,
      config: kind === 'enum' ? { codes: parseEnumCodes(enumInput.value) } : undefined,
      target_type_id: kind === 'relation' ? draft.value.relationTarget : undefined,
    }
  },
})

function editTranslation(part: DisplayPart, event: Event) {
  const control = event.currentTarget
  const locale = props.language?.code
  if (!locale || (!(control instanceof HTMLInputElement) && !(control instanceof HTMLTextAreaElement))) return
  const value = control.value
  if (part === 'label' && !props.locked && !draft.value.manualKey && (!draft.value.keyLocale || draft.value.keyLocale === locale)) {
    field.value = { ...field.value, key: suggestFieldKey(value, locale, props.slugRules, props.usedKeys) }
    draft.value = { ...draft.value, keyLocale: value ? locale : undefined }
  }
  emit('translation', part, value)
}

const keyInput = ref<HTMLInputElement>()
const codesInput = ref<HTMLInputElement>()
const labelInput = ref<HTMLInputElement>()
const helpInput = ref<HTMLTextAreaElement>()
const keyMessage = computed(() => {
  const error = fieldKeyError(field.value.key, props.usedKeys)
  return error ? props.translate(error) : ''
})
const codesMessage = computed(() => {
  const error = enumInputError(enumInput.value)
  return error ? props.translate(error.key).replace('{code}', () => error.code ?? '') : ''
})
const translationError = computed(() => fieldTranslationError(field.value.display_labels))
const translationMessage = computed(() => {
  const error = translationError.value
  if (!error) return ''
  const message = props.translate(error.key)
  return error.locale ? `${error.locale} · ${message}` : message
})
watchEffect(() => {
  keyInput.value?.setCustomValidity(keyMessage.value)
  codesInput.value?.setCustomValidity(codesMessage.value)
  labelInput.value?.setCustomValidity(translationError.value?.part === 'label' ? translationMessage.value : '')
  helpInput.value?.setCustomValidity(translationError.value?.part === 'help' ? translationMessage.value : '')
})
</script>

<template>
  <fieldset class="builder-field-editor" aria-labelledby="registry-selected-field-heading">
    <h2 id="registry-selected-field-heading" tabindex="-1" class="builder-name" :lang="text.label || text.defaultLabel ? language?.code : undefined" dir="auto">
      {{ text.heading }}
    </h2>
    <div v-if="locked" class="builder-metadata">
      <span>{{ translate(`admin.registry_kind_${field.kind}`) }}</span>
      <span>{{ translate(`admin.registry_scope_${field.scope}`) }}</span>
      <span>{{ translate(`admin.registry_${field.visibility}`) }}</span>
      <span>{{ translate(field.required ? 'admin.registry_required' : 'admin.registry_optional') }}</span>
    </div>
    <fieldset :disabled="busy || readOnly">
      <template v-if="language">
        <slot />
        <div class="builder-field-controls">
          <div class="builder-control">
            <label :for="`registry-label-${rowId}`">{{ translate('admin.registry_label') }}</label>
            <input
              :id="`registry-label-${rowId}`" ref="labelInput" :value="text.label" :placeholder="text.defaultLabel"
              :aria-describedby="`registry-default-${rowId}`" :aria-invalid="translationError?.part === 'label' || undefined"
              :aria-errormessage="translationError?.part === 'label' ? `registry-translation-error-${rowId}` : undefined"
              :lang="language.code" :dir="language.direction ?? 'auto'" @input="editTranslation('label', $event)"
            >
          </div>
          <div class="builder-control">
            <label :for="`registry-help-${rowId}`">{{ translate('admin.registry_help') }}</label>
            <textarea
              :id="`registry-help-${rowId}`" ref="helpInput" :value="text.help" rows="2"
              :aria-describedby="text.helpExample ? `registry-help-default-${rowId} registry-default-${rowId}` : `registry-default-${rowId}`"
              :aria-invalid="translationError?.part === 'help' || undefined"
              :aria-errormessage="translationError?.part === 'help' ? `registry-translation-error-${rowId}` : undefined"
              :lang="language.code" :dir="language.direction ?? 'auto'" @input="editTranslation('help', $event)"
            />
            <p v-if="text.helpExample" :id="`registry-help-default-${rowId}`" class="builder-hint" :lang="language.code" :dir="language.direction">
              {{ text.helpExample }}
            </p>
          </div>
        </div>
        <p :id="`registry-default-${rowId}`" class="builder-hint">{{ translate('admin.registry_translation_help') }}</p>
        <p v-if="translationMessage" :id="`registry-translation-error-${rowId}`" role="alert">
          {{ translationMessage }}
          <button
            v-if="translationError?.locale && translationError.locale !== language.code" type="button" class="admin-secondary"
            @click="emit('translation-locale', translationError.locale)"
          >{{ translate('admin.registry_edit_translation') }}</button>
        </p>
      </template>
      <div v-if="!locked" class="builder-field-controls">
        <div class="builder-control">
          <label :for="`registry-kind-${rowId}`">{{ translate('admin.registry_kind') }}</label>
          <select :id="`registry-kind-${rowId}`" v-model="fieldKind">
            <option v-for="kind in kinds" :key="kind" :value="kind">{{ translate(`admin.registry_kind_${kind}`) }}</option>
          </select>
        </div>
        <div class="builder-control">
          <label :for="`registry-key-${rowId}`">{{ translate('admin.registry_field_key') }}</label>
          <input
            :id="`registry-key-${rowId}`" ref="keyInput" v-model="fieldKey" required dir="ltr"
            :aria-describedby="`registry-key-hint-${rowId}`" :aria-invalid="Boolean(fieldKey && keyMessage) || undefined"
          >
          <p :id="`registry-key-hint-${rowId}`" class="builder-hint">{{ keyMessage || translate('admin.registry_key_format') }}</p>
        </div>
        <div class="builder-control">
          <label :for="`registry-scope-${rowId}`">{{ translate('admin.registry_scope') }}</label>
          <select :id="`registry-scope-${rowId}`" v-model="scope">
            <option value="localized">{{ translate('admin.registry_scope_localized') }}</option>
            <option value="shared">{{ translate('admin.registry_scope_shared') }}</option>
          </select>
        </div>
        <div class="builder-control">
          <label :for="`registry-visibility-${rowId}`">{{ translate('admin.registry_visibility') }}</label>
          <select :id="`registry-visibility-${rowId}`" v-model="visibility">
            <option value="private">{{ translate('admin.registry_private') }}</option>
            <option value="public">{{ translate('admin.registry_public') }}</option>
          </select>
        </div>
        <div v-if="field.kind === 'enum'" class="builder-control">
          <label :for="`registry-codes-${rowId}`">{{ translate('admin.registry_codes') }}</label>
          <input
            :id="`registry-codes-${rowId}`" ref="codesInput" v-model="enumInput" required dir="ltr"
            :aria-invalid="Boolean(enumInput && codesMessage) || undefined" :aria-describedby="`registry-codes-hint-${rowId}`"
          >
          <p :id="`registry-codes-hint-${rowId}`" class="builder-hint">{{ (enumInput && codesMessage) || translate('admin.registry_codes_format') }}</p>
        </div>
      </div>
      <RegistryRelationTarget
        v-if="field.kind === 'relation'" v-model="targetTypeID" :row-id="rowId" :locked="locked"
        :targets="targets" :collection-label="collectionLabel" :translate="translate"
      />
      <button v-if="!locked" type="button" class="admin-secondary" @click="emit('remove')">{{ translate('admin.registry_remove_field') }}</button>
    </fieldset>
    <template v-if="locked">
      <dl class="registry-field-definition">
        <div><dt>{{ translate('admin.registry_field_key') }}</dt><dd><code>{{ field.key }}</code></dd></div>
        <div v-if="field.kind === 'enum'"><dt>{{ translate('admin.registry_codes') }}</dt><dd><code>{{ field.config?.codes?.join(', ') }}</code></dd></div>
      </dl>
      <p v-if="!readOnly" class="builder-hint">{{ translate(existing ? 'admin.registry_field_locked' : 'admin.registry_template_locked') }}</p>
    </template>
  </fieldset>
</template>
