<script setup lang="ts">
import { nextTick, ref } from 'vue'
const props = defineProps<{
  id: string, describedBy?: string, editable: boolean, target?: string, value: string[], language?: string,
  translate: (key: string) => string
}>()
const emit = defineEmits<{ change: [value: string[]] }>()
const host = ref<HTMLElement>()
const dragging = ref('')
function add(item: string) {
  if (props.editable && !props.value.includes(item) && props.value.length < 12) emit('change', [...props.value, item])
}
function move(item: string, to: number) {
  if (!props.editable || !props.value.includes(item)) return
  const order = props.value.filter(id => id !== item)
  if (to >= 0) order.splice(to, 0, item)
  emit('change', order)
  void nextTick(() => host.value?.querySelector<HTMLElement>(`[data-item="${CSS.escape(item)}"]`)?.focus())
}
</script>
<template>
  <div ref="host">
    <ol v-if="value.length" class="ordered-targets">
      <li
        v-for="(item, index) in value" :key="item" :draggable="editable" :data-item="item" tabindex="-1"
        @dragstart="dragging = item; $event.dataTransfer?.setData('text/plain', item)" @dragover.prevent @drop.prevent="move(dragging, index); dragging = ''" @dragend="dragging = ''">
        <DraftRelationControl :id="id + '-' + index" :target="target" :editable="false" :selected-id="item" :language="language" :translate="translate" />
        <div v-if="editable" class="admin-actions">
          <button type="button" class="admin-secondary" :disabled="index === 0" @click="move(item, index - 1)">{{ translate('admin.layout_up') }}</button>
          <button type="button" class="admin-secondary" :disabled="index === value.length - 1" @click="move(item, index + 1)">{{ translate('admin.layout_down') }}</button>
          <button type="button" class="admin-secondary" @click="move(item, -1)">{{ translate('admin.content_clear_relation') }}</button>
        </div>
      </li>
    </ol>
    <p v-if="!value.length">{{ translate('admin.content_empty_value') }}</p>
    <DraftRelationControl
      v-if="editable && value.length < 12" :id="id" :described-by="describedBy" :editable="editable" :target="target"
      :exclude="value" :language="language" :translate="translate" @select="add" />
  </div>
</template>
<style scoped>
.ordered-targets li {margin-block:.5rem}
</style>
