<script setup lang="ts">
defineProps<{ title?: string, headingId?: string, saveLabel?: string, disabled?: boolean }>()
</script>

<template>
  <header class="admin-domain-header">
    <h3 v-if="title" :id="headingId">{{ title }}</h3>
    <div v-if="saveLabel || $slots.actions" class="admin-domain-actions">
      <button v-if="saveLabel" type="submit" :disabled="disabled">{{ saveLabel }}</button>
      <slot name="actions" />
    </div>
  </header>
</template>

<style>
.admin-domain {
  min-inline-size: 0;
}

.admin-domain-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: .5rem 1rem;
}

.admin-domain-header h3 {
  flex: 1 1 10rem;
  margin: 0;
  min-inline-size: 0;
  overflow-wrap: anywhere;
}

.admin-domain-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: .5rem;
  margin-inline-start: auto;
  min-inline-size: 0;
}
</style>
