<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{
  id: string
  name?: string
  label: string
  modelValue?: number | string
  saved?: number
  min: number
  max: number
  busy: boolean
  helpId?: string
  translate: (key: string) => string
}>()
const emit = defineEmits<{ 'update:modelValue': [value: number | string] }>()
const draft = computed({
  get: () => props.modelValue ?? '',
  set: (value: number | string) => emit('update:modelValue', value),
})
const description = computed(() => [`${props.id}-current`, `${props.id}-draft`, `${props.id}-range`, props.helpId].filter(Boolean).join(' '))
</script>

<template>
  <fieldset class="policy-field">
    <legend><label :for="id">{{ label }}</label></legend>
    <div class="policy-values">
      <span :id="`${id}-current`">
        <span>{{ translate('admin.policy_current_value') }}</span>
        <strong>{{ saved }}</strong>
      </span>
      <span>
        <span :id="`${id}-draft`">{{ translate('admin.policy_draft_value') }}</span>
        <input :id="id" v-model.number="draft" :name="name" type="number" :min="min" :max="max" step="1" required :readonly="busy" :aria-describedby="description">
        <small :id="`${id}-range`">{{ translate('admin.policy_allowed_range') }} <bdi>{{ min }}–{{ max }}</bdi></small>
      </span>
    </div>
  </fieldset>
</template>

<style scoped>
.access-panel fieldset.policy-field {
  min-inline-size: 0;
  margin: 0;
  padding: .5rem 0 .75rem;
  border: 0;
  border-block-end: 1px solid var(--admin-divider);
  border-radius: 0;
}
.policy-field legend { padding: 0; font-weight: 650; }
.policy-values { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: .75rem; }
.policy-values > span { display: grid; align-content: start; gap: .25rem; }
.policy-values > span > :is(span, small) { color: var(--admin-muted); font-size: .875rem; }
.policy-values strong { padding-block: .5rem; }
.policy-values input { box-sizing: border-box; min-inline-size: 0; inline-size: 100%; min-block-size: 44px; border: 1px solid var(--admin-border); border-radius: .4rem; padding: .5rem .75rem; background: var(--admin-card); color: var(--admin-text); font: inherit; }
</style>
