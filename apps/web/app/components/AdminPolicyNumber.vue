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
const changed = computed(() => props.saved !== undefined && String(draft.value) !== String(props.saved))
const description = computed(() => [
  `${props.id}-range`, changed.value && `${props.id}-current`, props.helpId,
].filter(Boolean).join(' '))
</script>

<template>
  <fieldset class="policy-field">
    <legend><label :for="id">{{ label }}</label></legend>
    <div class="policy-number">
      <input
        :id="id" v-model.number="draft" :name="name" type="number" inputmode="numeric"
        :min="min" :max="max" step="1" required :readonly="busy" :aria-describedby="description"
      >
      <div class="policy-details">
        <small :id="`${id}-range`">{{ translate('admin.policy_allowed_range') }} <bdi>{{ min }}–{{ max }}</bdi></small>
        <small v-if="changed" :id="`${id}-current`">{{ translate('admin.policy_current_value') }} <strong>{{ saved }}</strong></small>
      </div>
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
.policy-number { display: grid; gap: .35rem; }
.policy-number input { inline-size: min(100%, 10rem); font-variant-numeric: tabular-nums; }
.policy-details { display: flex; flex-wrap: wrap; column-gap: .85rem; color: var(--admin-muted); }
.policy-details small { font-size: .875rem; }
</style>
