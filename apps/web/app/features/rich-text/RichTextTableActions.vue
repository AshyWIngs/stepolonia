<script setup lang="ts">
import { computed, ref } from 'vue'
import type { EditorState } from 'prosemirror-state'
import type { EditorView } from 'prosemirror-view'
import { isInTable } from 'prosemirror-tables'
import { tableActions } from './tables'

const props = defineProps<{
  state: EditorState
  view: EditorView
  disabled: boolean
  translate: (key: string) => string
}>()
const label = (key: string) => props.translate('admin.rich_' + key)
const panel = ref<HTMLDetailsElement>()
const visible = computed(() => isInTable(props.state))
const keys = Object.keys(tableActions) as (keyof typeof tableActions)[]

function close(event: KeyboardEvent) {
  if (!panel.value?.open) return
  event.preventDefault()
  event.stopPropagation()
  panel.value.open = false
  props.view.focus()
}

function run(key: keyof typeof tableActions) {
  if (props.disabled) return
  tableActions[key](props.view.state, props.view.dispatch)
  props.view.focus()
}
</script>

<template>
  <details v-if="visible" ref="panel" class="rich-table-actions" @keydown.escape="close">
    <summary>{{ label('table_edit') }}</summary>
    <div class="admin-actions">
      <button
        v-for="key in keys" :key="key" type="button"
        :class="{ 'admin-danger': key === 'table_delete' }" :disabled="disabled || !tableActions[key](state)"
        @mousedown.prevent @click="run(key)"
      >
        {{ label(key) }}
      </button>
    </div>
  </details>
</template>

<style scoped>
.rich-table-actions { padding: .25rem .5rem; }
.rich-table-actions summary { width: fit-content; padding-inline: .35rem; font-size: var(--admin-control-font-size); }
.rich-table-actions .admin-actions { padding-block: .25rem .4rem; }
</style>
