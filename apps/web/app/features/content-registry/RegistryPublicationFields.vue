<script setup lang="ts">
import type { PublicationFieldSettings } from '~/utils/admin-content'

const model = defineModel<PublicationFieldSettings>({ required: true })
const locale = defineModel<string>('locale', { required: true })
defineProps<{
  languages: { code: string, native_name: string }[]
  translate: (key: string) => string
  disabled: boolean
}>()
const fields = [
  { key: 'author', label: 'publication_author' },
  { key: 'date', label: 'published_label' },
] as const

function editLabel(key: 'author' | 'date', event: Event) {
  const value = (event.target as HTMLInputElement).value
  const existing = model.value[key].labels
  const labels = value ? { ...existing, [locale.value]: value } : Object.fromEntries(Object.entries(existing).filter(([code]) => code !== locale.value))
  model.value = { ...model.value, [key]: { ...model.value[key], labels } }
}
</script>

<template>
  <fieldset :disabled="disabled">
    <legend>{{ translate('admin.registry_publication_fields') }}</legend>
    <label class="builder-control">{{ translate('admin.registry_translation_language') }}
      <select v-model="locale">
        <option v-for="language in languages" :key="language.code" :value="language.code">{{ language.native_name }}</option>
      </select>
    </label>
    <fieldset v-for="field in fields" :key="field.key">
      <legend>{{ translate(field.label) }}</legend>
      <label class="builder-check"><input v-model="model[field.key].enabled" type="checkbox">{{ translate('admin.registry_show_field') }}</label>
      <label v-if="locale" class="builder-control">{{ translate('admin.registry_label') }}
        <input :value="model[field.key].labels[locale] ?? ''" :lang="locale" dir="auto" maxlength="128" @input="editLabel(field.key, $event)">
      </label>
    </fieldset>
  </fieldset>
</template>
