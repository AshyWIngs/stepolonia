<script setup lang="ts">
import { computed, ref, watchEffect } from 'vue'
import type { PublicationFieldSettings } from '~/utils/admin-content'
import { ownValue } from '~/utils/draft-edit-buffer'
import { updateTranslation } from './registry-localized-text'
import type { TranslationLanguage } from './useRegistryFieldTranslations'

const props = defineProps<{
  fieldKey: keyof PublicationFieldSettings
  languageLabel: string
  fallback?: string
  languages: TranslationLanguage[]
  translate: (key: string) => string
  disabled: boolean
}>()
const model = defineModel<PublicationFieldSettings>({ required: true })
const locale = defineModel<string>('locale', { required: true })
const input = ref<HTMLInputElement>()
const encoder = new TextEncoder()
const invalidTranslation = computed(() => {
  for (const [language, text] of Object.entries(model.value[props.fieldKey].labels)) {
    if (/[<>]/u.test(text) || text.includes('\0')) return { language, key: 'admin.registry_plain_text' }
    if (encoder.encode(text).length > 512) return { language, key: 'admin.registry_publication_label_size' }
  }
  return undefined
})
const error = computed(() => {
  const invalid = invalidTranslation.value
  return invalid ? `${invalid.language} · ${props.translate(invalid.key)}` : ''
})
watchEffect(() => input.value?.setCustomValidity(error.value))
const label = computed({
  get: () => ownValue(model.value[props.fieldKey].labels, locale.value) ?? '',
  set(value) {
    const field = model.value[props.fieldKey]
    const labels = updateTranslation(field.labels, locale.value, value)
    model.value = { ...model.value, [props.fieldKey]: { ...field, labels } }
  },
})
</script>

<template>
  <fieldset class="builder-field-editor" :disabled="disabled" aria-labelledby="registry-publication-heading">
    <h2 id="registry-publication-heading" tabindex="-1">{{ translate(languageLabel) }}</h2>
    <label class="builder-check">
      <input v-model="model[fieldKey].enabled" type="checkbox" aria-describedby="registry-visibility-effect">
      {{ translate('admin.registry_show_all_languages') }}
    </label>
    <p id="registry-visibility-effect" class="builder-hint">
      {{ translate(fieldKey === 'author' ? 'admin.registry_author_effect' : 'admin.registry_date_effect') }}
    </p>
    <div class="builder-control">
      <label for="registry-publication-locale">{{ translate('admin.registry_translation_language') }}</label>
      <select id="registry-publication-locale" v-model="locale">
        <option v-for="language in languages" :key="language.code" :value="language.code" :lang="language.code" :dir="language.direction">
          {{ language.native_name }}
        </option>
      </select>
    </div>
    <div class="builder-control">
      <label for="registry-publication-label">{{ translate('admin.registry_label') }}</label>
      <input
        id="registry-publication-label" ref="input" v-model.trim="label" :lang="locale" dir="auto" :placeholder="fallback" :aria-invalid="Boolean(error) || undefined"
        :aria-errormessage="error ? 'registry-publication-error' : undefined">
    </div>
    <p v-if="invalidTranslation" id="registry-publication-error" role="alert">
      {{ error }}
      <button v-if="locale !== invalidTranslation.language" type="button" @click="locale = invalidTranslation.language">{{ translate('admin.registry_edit_translation') }}</button>
    </p>
    <p v-if="model[fieldKey].enabled && (label.trim() || fallback)" class="builder-hint">
      {{ translate('admin.registry_reader_label') }} · <bdi :lang="locale">{{ label.trim() || fallback }}</bdi>
    </p>
  </fieldset>
</template>
