<script setup lang="ts">
defineProps<{
  scope: string
  status: string
  error: string
  reload: string
  review: string
  values: string[]
  disabled: boolean
}>()

defineEmits<{ reload: [] }>()
</script>

<template>
  <output v-if="status" class="scope-saved" data-testid="scoped-settings-status" :data-saved-scope="scope" tabindex="-1">{{ status }}</output>
  <p v-if="error" :id="scope === 'language-flags' ? 'scoped-settings-error' : `portal-${scope}-error`" class="scope-error" role="alert">{{ error }}</p>
  <button v-if="reload" type="button" :data-reload-scope="scope" :disabled="disabled" @click="$emit('reload')">{{ reload }}</button>
  <details v-if="values.length" open>
    <summary>{{ review }}</summary>
    <ul>
      <li v-for="(value, index) in values" :key="index">{{ value }}</li>
    </ul>
  </details>
</template>

<style scoped>
.scope-saved, .scope-error {
  justify-self: start;
  margin: 0;
  padding: .4rem .65rem;
  border-inline-start: 3px solid currentColor;
  overflow-wrap: anywhere;
}
.scope-saved { color: var(--admin-text); background: var(--admin-tint); }
.scope-error { color: var(--admin-error); background: var(--admin-error-bg); }
</style>
