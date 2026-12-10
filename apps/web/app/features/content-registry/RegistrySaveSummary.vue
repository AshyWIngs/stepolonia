<script setup lang="ts">
defineProps<{
  fieldChanges: string[]
  existing: boolean
  hasNewFields: boolean
  rulesChanged: boolean
  labelsChanged: boolean
  publicationChanged: boolean
  translate: (key: string) => string
}>()
</script>

<template>
  <div v-if="fieldChanges.length" class="registry-save-summary">
    <h3>{{ translate('admin.registry_changes_to_save') }}</h3>
    <ul><li v-for="(change, index) in fieldChanges" :key="index">{{ change }}</li></ul>
    <p v-if="hasNewFields && existing" class="builder-hint">{{ translate('admin.registry_schema_help') }}</p>
    <p v-if="existing && rulesChanged" class="builder-hint">{{ translate('admin.registry_rules_schema_effect') }}</p>
    <p v-if="labelsChanged" class="builder-hint">{{ translate('admin.registry_field_publication_effect') }}</p>
    <p v-if="publicationChanged" class="builder-hint">{{ translate('admin.registry_publication_effect') }}</p>
  </div>
</template>
