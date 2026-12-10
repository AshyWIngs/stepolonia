<script setup lang="ts">
import { computed, ref } from 'vue'
import type { ManagedRegistryField } from '~/utils/admin-content'
import type { PresentationBlock } from './collection-presentation'
const props = defineProps<{
  block: PresentationBlock
  fields: ManagedRegistryField[]
  fieldLabel: (field: ManagedRegistryField) => string
  translate: (key: string) => string
}>()
const emit = defineEmits<{ update: [patch: Partial<PresentationBlock>] }>()
const choice = ref('')
const slots = computed(() => props.block.pin_field_ids ?? [])
const available = computed(() => props.fields.filter(field => field.kind === 'relation' && field.target_type_id === props.block.source_type_id && !slots.value.includes(field.field_id)))
const selections = computed(() => props.fields.filter(field => field.kind === 'relations' && field.target_type_id === props.block.source_type_id))
const modes = computed(() => props.fields.filter(field => field.kind === 'enum' && field.config?.codes?.includes('manual')))
const limits = computed(() => props.fields.filter(field => field.kind === 'integer'))
function label(id: string) {
  const field = props.fields.find(entry => entry.field_id === id)
  return field ? props.fieldLabel(field) : props.translate('admin.layout_unavailable_field')
}
function change(index: number, offset: number) {
  const values = [...slots.value]
  const id = values.splice(index, 1)[0]
  if (id && offset !== 0) values.splice(index + offset, 0, id)
  emit('update', { pin_field_ids: values })
}
function add() {
  if (!available.value.some(field => field.field_id === choice.value)) return
  emit('update', { pin_field_ids: [...slots.value, choice.value] })
  choice.value = ''
}
</script>
<template>
  <details v-if="selections.length || slots.length || available.length || limits.length || modes.length">
    <summary>{{ translate('admin.layout_material_sources') }}</summary>
    <label v-if="selections.length">{{ translate('admin.registry_kind_relations') }}
      <select :value="block.field_id ?? ''" @change="emit('update', { field_id: ($event.target as HTMLSelectElement).value || undefined, pin_field_ids: undefined, fill_from_feed: undefined, mode_field_id: undefined })">
        <option value="">{{ translate('admin.layout_default') }}</option>
        <option v-for="entry in selections" :key="entry.field_id" :value="entry.field_id">{{ fieldLabel(entry) }}</option>
      </select>
    </label>
    <label v-if="block.field_id"><input type="checkbox" :checked="block.fill_from_feed" @change="emit('update', { fill_from_feed: ($event.target as HTMLInputElement).checked })"> {{ translate('admin.layout_fill_feed') }}</label>
    <label v-if="limits.length">{{ translate('admin.layout_limit') }}
      <select :value="block.limit_field_id ?? ''" @change="emit('update', { limit_field_id: ($event.target as HTMLSelectElement).value || undefined })">
        <option value="">{{ translate('admin.layout_default') }}</option>
        <option v-for="entry in limits" :key="entry.field_id" :value="entry.field_id">{{ fieldLabel(entry) }}</option>
      </select>
    </label>
    <label v-if="modes.length && !block.field_id">{{ translate('admin.layout_feed_mode') }}
      <select :value="block.mode_field_id ?? ''" @change="emit('update', { mode_field_id: ($event.target as HTMLSelectElement).value || undefined })">
        <option value="">{{ translate('admin.layout_default') }}</option>
        <option v-for="entry in modes" :key="entry.field_id" :value="entry.field_id">{{ fieldLabel(entry) }}</option>
      </select>
    </label>
    <ol v-if="slots.length">
      <li v-for="(id, index) in slots" :key="id">
        <span>{{ label(id) }}</span>
        <button type="button" :disabled="index === 0" @click="change(index, -1)">{{ translate('admin.layout_up') }}</button>
        <button type="button" :disabled="index === slots.length - 1" @click="change(index, 1)">{{ translate('admin.layout_down') }}</button>
        <button type="button" @click="change(index, 0)">{{ translate('admin.layout_remove_block') }}</button>
      </li>
    </ol>
    <label v-if="available.length && !block.field_id">{{ translate('admin.layout_pinned_field') }}
      <select v-model="choice"><option value="" disabled>{{ translate('admin.layout_choose') }}</option>
        <option v-for="entry in available" :key="entry.field_id" :value="entry.field_id">{{ fieldLabel(entry) }}</option>
      </select>
    </label>
    <button v-if="available.length && !block.field_id" type="button" :disabled="!choice || slots.length >= 12" @click="add">{{ translate('admin.layout_add_pin') }}</button>
  </details>
</template>
