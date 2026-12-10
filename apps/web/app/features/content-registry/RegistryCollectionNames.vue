<script setup lang="ts">
import { computed, nextTick, ref, watchEffect } from 'vue'
import { ownValue } from '~/utils/draft-edit-buffer'
import { collectionNameError, updateTranslation } from './registry-localized-text'
import type { TranslationLanguage } from './useRegistryFieldTranslations'

const props = defineProps<{
  languages: TranslationLanguage[]
  fallback: string
  disabled: boolean
  saveBlocked: boolean
  baseChanged: boolean
  changedLocales: string[]
  conflict: boolean
  requiredName: boolean
  translate: (key: string) => string
}>()
const emit = defineEmits<{ save: [], discard: [] }>()
const dirty = computed(() => props.baseChanged || props.changedLocales.length > 0)
const name = defineModel<string>('name', { required: true })
const labels = defineModel<Record<string, string>>('labels', { required: true })
const locale = defineModel<string>('locale', { required: true })
const label = computed({
  get: () => ownValue(labels.value, locale.value) ?? '',
  set(value) {
    labels.value = updateTranslation(labels.value, locale.value, value)
  },
})
const nameInput = ref<HTMLInputElement>()
const translatedInput = ref<HTMLInputElement>()
const nameError = computed(() => collectionNameError(name.value))
const invalidTranslation = computed(() => {
  for (const [code, value] of Object.entries(labels.value)) {
    const issue = collectionNameError(value)
    if (issue) {
      const language = props.languages.find(item => item.code === code)?.native_name ?? code
      return { code, message: `${language} · ${props.translate(issue)}` }
    }
  }
  return undefined
})
watchEffect(() => {
  nameInput.value?.setCustomValidity(nameError.value ? props.translate(nameError.value) : '')
  translatedInput.value?.setCustomValidity(invalidTranslation.value?.message ?? '')
})

async function openInvalidTranslation() {
  if (!invalidTranslation.value) return
  locale.value = invalidTranslation.value.code
  await nextTick(() => translatedInput.value?.focus())
}
</script>

<template>
  <form class="builder" @submit.prevent="emit('save')">
    <AdminDomainHeader :save-label="translate('admin.registry_save_names')" :disabled="saveBlocked || !dirty || conflict" :more-label="translate('admin.object_actions')">
      <template #heading><h2 id="registry-name-heading" tabindex="-1">{{ translate('admin.registry_names') }}</h2></template>
      <template v-if="dirty && !conflict" #other-actions>
        <button type="button" class="admin-secondary" :disabled="disabled" @click="emit('discard')">{{ translate('admin.discard_changes') }}</button>
      </template>
    </AdminDomainHeader>
    <fieldset :disabled="disabled" class="builder" aria-labelledby="registry-name-heading">
      <div class="builder-control">
        <label for="registry-default-name">{{ translate('admin.registry_base_name') }}</label>
        <input
          id="registry-default-name" ref="nameInput" v-model.trim="name" :required="requiredName" dir="auto"
          :aria-invalid="Boolean(nameError) || undefined" :aria-errormessage="nameError ? 'registry-default-name-error' : undefined">
        <p v-if="nameError" id="registry-default-name-error" role="alert">{{ translate(nameError) }}</p>
      </div>
      <div class="builder-control">
        <label for="registry-name-locale">{{ translate('admin.registry_name_language') }}</label>
        <select id="registry-name-locale" v-model="locale">
          <option v-for="language in languages" :key="language.code" :value="language.code" :lang="language.code" :dir="language.direction">
            {{ language.native_name }}
          </option>
        </select>
      </div>
      <div class="builder-control">
        <label for="registry-translated-name">{{ translate('admin.registry_translated_name') }}</label>
        <input
          id="registry-translated-name" ref="translatedInput" v-model="label" :lang="locale" dir="auto" :placeholder="fallback"
          :aria-invalid="Boolean(invalidTranslation) || undefined" :aria-errormessage="invalidTranslation ? 'registry-translated-name-error' : undefined"
          @invalid="openInvalidTranslation">
        <p v-if="invalidTranslation" id="registry-translated-name-error" role="alert">
          {{ invalidTranslation.message }}
          <button v-if="invalidTranslation.code !== locale" type="button" @click="openInvalidTranslation">{{ translate('admin.registry_edit_translation') }}</button>
        </p>
      </div>
      <p class="builder-hint">{{ translate('admin.registry_displayed_name') }} · <bdi :lang="locale">{{ label.trim() || fallback }}</bdi></p>
    </fieldset>
    <div v-if="dirty" class="registry-save-summary">
      <h3>{{ translate('admin.registry_changes_to_save') }}</h3>
      <ul>
        <li v-if="baseChanged">{{ translate('admin.registry_base_name') }}</li>
        <li v-for="code in changedLocales" :key="code">{{ translate('admin.registry_translated_name') }} · {{ languages.find(item => item.code === code)?.native_name ?? code }}</li>
      </ul>
    </div>
  </form>
</template>
