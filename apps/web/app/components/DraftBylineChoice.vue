<script setup lang="ts">
const anonymous = defineModel<string[]>({ required: true })
defineProps<{
  language: { code: string, native_name: string }
  login?: string
  publicEnabled?: boolean
  locked: boolean
  translate: (key: string) => string
}>()
</script>

<template>
  <fieldset :disabled="locked">
    <legend>{{ translate('publication_author') }} · <bdi>{{ language.native_name }}</bdi><template v-if="publicEnabled === false"> · {{ translate('admin.registry_private') }}</template></legend>
    <bdi>{{ login && !anonymous.includes(language.code) ? login : translate('anonymous_author') }}</bdi>
    <label v-if="login" class="draft-checkbox">
      <input v-model="anonymous" type="checkbox" :value="language.code">{{ translate('admin.publish_anonymously') }}
    </label>
  </fieldset>
</template>
