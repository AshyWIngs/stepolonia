<script setup lang="ts">
import type { components } from '@stepolonia/sdk'

defineProps<{
  languages: components['schemas']['Language'][]
  busy: boolean
  review: boolean
  byline: boolean
  author?: string
  cannotReveal: (code: string) => boolean
  translate: (key: string) => string
}>()
const selected = defineModel<string[]>('selected', { required: true })
const anonymous = defineModel<string[]>('anonymous', { required: true })
</script>

<template>
  <fieldset :disabled="busy">
    <legend>{{ translate('admin.content_publish_languages') }}</legend>
    <p v-if="review">{{ translate('admin.content_publication_translations_need_checks') }}</p>
    <label v-for="language in languages" :key="language.code" class="draft-checkbox">
      <input v-model="selected" type="checkbox" :value="language.code">
      <span :lang="language.code" :dir="language.direction">{{ language.native_name }}</span>
    </label>
    <template v-if="byline">
      <DraftBylineChoice
        v-for="language in languages.filter(item => selected.includes(item.code))" :key="language.code"
        v-model="anonymous" :language="language" :login="author" :locked="busy || cannotReveal(language.code)" :translate="translate"
      />
    </template>
  </fieldset>
</template>

<style scoped>
.draft-checkbox { display: flex; align-items: center; gap: .65rem; }
.draft-checkbox input { width: 1.25rem; min-height: 1.25rem; margin: 0; }
</style>
