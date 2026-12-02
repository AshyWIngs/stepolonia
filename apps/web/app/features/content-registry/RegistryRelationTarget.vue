<script setup lang="ts">
import { computed, ref } from 'vue'
import type { RegistryCollection } from '~/utils/admin-content'
import { collectionChoiceNames } from '~/utils/collection-label'

const props = defineProps<{
  rowId: number
  targets: RegistryCollection[]
  collectionLabel: (entry: RegistryCollection) => string
  locked: boolean
  translate: (key: string) => string
}>()
const targetID = defineModel<string>()
const query = ref('')
const choices = computed(() => {
  const relevant = props.targets.filter(entry => entry.enabled || entry.type_id === targetID.value)
  const names = collectionChoiceNames(relevant, props.collectionLabel)
  return relevant.map(entry => ({
    id: entry.type_id, key: entry.type_key, name: names.get(entry.type_key) ?? entry.type_key,
  })).sort((a, b) => a.name.localeCompare(b.name))
})
const selectedName = computed(() => choices.value.find(choice => choice.id === targetID.value)?.name)
const matches = computed(() => {
  const needle = query.value.trim().toLocaleLowerCase()
  return choices.value.filter(choice => choice.name.toLocaleLowerCase().includes(needle) || choice.key.includes(needle))
})
const visibleOptions = computed(() => {
  if (matches.value.some(choice => choice.id === targetID.value)) return matches.value
  const current = choices.value.find(choice => choice.id === targetID.value)
  return current ? [current, ...matches.value] : matches.value
})
</script>

<template>
  <dl v-if="locked" class="registry-field-definition">
    <div>
      <dt>{{ translate('admin.registry_target') }}</dt>
      <dd dir="auto">{{ selectedName ?? translate('admin.registry_target_unavailable') }}</dd>
    </div>
  </dl>
  <div v-else class="builder-control">
    <template v-if="choices.length > 1">
      <label :for="`registry-target-search-${rowId}`">{{ translate('admin.registry_find_target') }}</label>
      <input :id="`registry-target-search-${rowId}`" v-model="query" type="search">
    </template>
    <label :for="`registry-target-${rowId}`">{{ translate('admin.registry_target') }}</label>
    <select :id="`registry-target-${rowId}`" v-model="targetID" required>
      <option disabled value="">{{ translate('admin.registry_choose_target') }}</option>
      <option v-for="choice in visibleOptions" :key="choice.id" :value="choice.id">{{ choice.name }}</option>
    </select>
    <p v-if="!matches.length" role="status">{{ translate('admin.registry_no_targets') }}</p>
  </div>
</template>
