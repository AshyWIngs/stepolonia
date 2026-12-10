<script setup lang="ts">
import type { ManagedCollection, RegistryField } from '~/utils/admin-content'
import { operationName } from '~/utils/admin-role-rules'

defineProps<{
  collection: ManagedCollection
  access: NonNullable<ManagedCollection['applied_access']>
  fieldLabel: (field: RegistryField) => string
  translate: (key: string) => string
}>()
</script>

<template>
  <NuxtLink
    v-if="access.grants.some(grant => grant.operation === 'content.items.read')"
    :to="{ path: '/admin', query: { ...$route.query, section: 'content', view: collection.type_key, draft: undefined, group: undefined } }"
  >
    {{ translate('admin.registry_open_materials') }}
  </NuxtLink>
  <details>
    <summary>{{ translate('admin.registry_access_applied') }}</summary>
    <ul>
      <li v-for="grant in access.grants" :key="`${grant.operation}:${grant.object_scope}`">
        {{ operationName(grant.operation, translate) }}
        <template v-if="grant.object_scope"> · {{ translate(`admin.role_rule_scope_${grant.object_scope}`) }}</template>
        <template v-if="grant.field_ids?.length"> · {{ collection.fields.filter(field => grant.field_ids?.includes(field.field_id)).map(fieldLabel).join(', ') }}</template>
      </li>
    </ul>
  </details>
</template>
