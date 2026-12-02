<script setup lang="ts">
import { computed } from 'vue'
import { ownValue } from '~/utils/draft-edit-buffer'
import { updateTranslation } from './registry-localized-text'
import type { TranslationLanguage } from './useRegistryFieldTranslations'

defineProps<{
  languages: TranslationLanguage[]
  fallback: string
  disabled: boolean
  requiredName: boolean
  translate: (key: string) => string
}>()
const name = defineModel<string>('name', { required: true })
const labels = defineModel<Record<string, string>>('labels', { required: true })
const locale = defineModel<string>('locale', { required: true })
const label = computed({
  get: () => ownValue(labels.value, locale.value) ?? '',
  set(value) {
    labels.value = updateTranslation(labels.value, locale.value, value)
  },
})
</script>

<template>
  <fieldset :disabled="disabled" class="builder" aria-labelledby="registry-name-heading">
    <h2 id="registry-name-heading" tabindex="-1">{{ translate('admin.registry_names') }}</h2>
    <div class="builder-control">
      <label for="registry-default-name">{{ translate('admin.registry_base_name') }}</label>
      <input id="registry-default-name" v-model.trim="name" :required="requiredName" maxlength="120" dir="auto">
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
      <input id="registry-translated-name" v-model="label" :lang="locale" dir="auto" maxlength="120" :placeholder="fallback">
    </div>
    <p class="builder-hint">{{ translate('admin.registry_displayed_name') }} · <bdi :lang="locale">{{ label.trim() || fallback }}</bdi></p>
  </fieldset>
</template>
