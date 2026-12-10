<script setup lang="ts">
import { nextTick, ref, useId } from 'vue'

defineProps<{
  title?: string
  headingId?: string
  saveLabel?: string
  saveForm?: string
  disabled?: boolean
  moreLabel?: string
}>()
const expanded = ref(false)
const toggle = ref<HTMLButtonElement>()
const commandsID = useId()

async function closeActions(event: KeyboardEvent) {
  if (event.target instanceof HTMLElement && event.target.closest('dialog')) return
  event.stopPropagation()
  expanded.value = false
  await nextTick()
  toggle.value?.focus()
}
</script>

<template>
  <header class="admin-domain-header">
    <div v-if="title || $slots.heading" class="admin-domain-identity">
      <slot name="heading"><h3 v-if="title" :id="headingId">{{ title }}</h3></slot>
    </div>
    <div v-if="saveLabel || $slots.actions || $slots['other-actions']" class="admin-actions admin-domain-actions">
      <button v-if="saveLabel" type="submit" :form="saveForm" :disabled="disabled">{{ saveLabel }}</button>
      <slot name="actions" />
      <button
        v-if="moreLabel && $slots['other-actions']" ref="toggle" type="button" class="admin-disclosure-trigger" :aria-expanded="expanded"
        :aria-controls="commandsID" @click="expanded = !expanded"
      >{{ moreLabel }}</button>
    </div>
    <div
      v-if="moreLabel && $slots['other-actions']" v-show="expanded" :id="commandsID"
      class="admin-actions admin-domain-secondary" @keydown.esc="closeActions"
    ><slot name="other-actions" /></div>
    <div v-if="$slots.status" class="admin-domain-status"><slot name="status" /></div>
  </header>
</template>

<style>
.admin-domain { min-inline-size: 0; }
.admin-domain-header {
  display: flex;
  flex-wrap: wrap;
  align-items: start;
  justify-content: space-between;
  gap: .5rem 1rem;
}
.admin-domain-identity {
  flex: 1 1 12rem;
  min-inline-size: 0;
  overflow-wrap: anywhere;
}
.admin-domain-identity :is(h1, h2, h3, p) { margin: 0; }
.admin-domain-status { flex-basis: 100%; min-inline-size: 0; }
.admin-domain-actions { margin-inline-start: auto; }
.admin-domain-secondary {
  flex-basis: 100%;
  justify-content: end;
}
@media (max-width: 40rem) {
  .admin-domain-identity { flex-basis: 100%; }
  .admin-domain-actions { margin-inline-start: 0; }
  .admin-domain-secondary { justify-content: start; }
}
</style>
