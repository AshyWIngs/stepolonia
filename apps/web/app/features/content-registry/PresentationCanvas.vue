<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import type { PresentationBlock, PresentationSection, BlockKind, PresentationView } from './collection-presentation'
import { moveBlock } from './collection-presentation'
import type { ManagedRegistryField, RegistryCollection } from '~/utils/admin-content'
import PresentationInspector from './PresentationInspector.vue'
const props = defineProps<{
  sections: PresentationSection[]
  view: PresentationView
  fields: ManagedRegistryField[]
  collections: RegistryCollection[]
  languages: { code: string, native_name: string }[]
  locale: string
  fieldLabel: (field: ManagedRegistryField) => string
  collectionLabel: (collection: RegistryCollection) => string
  translate: (key: string) => string
}>()
const emit = defineEmits<{ edit: [change: (sections: PresentationSection[]) => void] }>()
const selected = ref('')
const dragged = ref('')
const over = ref('')
const palette = ref('')
const host = ref<HTMLElement>()
const captionLanguage = ref(props.locale)
const section = computed(() => props.sections.find(entry => entry.blocks.some(block => block.id === selected.value)))
const block = computed(() => section.value?.blocks.find(entry => entry.id === selected.value))
const usableFields = computed(() => props.view === 'list' ? [] : props.fields.filter(field => field.visibility === 'public' && !field.public_hidden && !field.config?.slug))
const kinds = computed<BlockKind[]>(() => {
  if (props.view === 'list') return props.sections.some(row => row.blocks.some(node => node.kind === 'results')) ? ['heading'] : ['heading', 'results']
  const result: BlockKind[] = ['heading']
  if (props.view !== 'card') result.push('feed')
  result.push('link')
  if (usableFields.value.some(field => field.kind === 'markdown' || field.kind === 'image')) result.push('image')
  return result
})
function sectionName(index: number) { return props.translate('admin.layout_section') + ' ' + (index + 1) }
function blockName(node: PresentationBlock) {
  const source = props.fields.find(value => value.field_id === node.field_id)
  if (node.field_id && (!source || source.public_hidden)) return props.translate('admin.layout_unavailable_field') + (source ? ' · ' + props.fieldLabel(source) : '')
  return (source && props.fieldLabel(source)) || node.captions?.[props.locale] || props.translate('admin.layout_' + node.kind)
}
function focus(id: string) { void nextTick(() => host.value?.querySelector<HTMLElement>(`[data-focus="${CSS.escape(id)}"]`)?.focus()) }
function addSection() {
  const id = crypto.randomUUID()
  emit('edit', sections => sections.push({ id, layout: 'flow', blocks: [] }))
  palette.value = id
  focus(id)
}
function add(sectionID: string, kind: BlockKind, fieldID?: string) {
  const node: PresentationBlock = { id: crypto.randomUUID(), kind }
  if (fieldID) node.field_id = fieldID
  if (kind === 'feed') { node.order = 'newest'; node.limit = 5; node.source_type_id = props.collections.find(entry => entry.enabled)?.type_id }
  emit('edit', sections => sections.find(entry => entry.id === sectionID)?.blocks.push(node))
  palette.value = ''
  selected.value = node.id
  focus(node.id)
}
function move(id: string, sectionID: string, before?: string) {
  emit('edit', sections => moveBlock(sections, id, sectionID, before))
  selected.value = id
  focus(id)
}
function shift(offset: number) {
  const current = section.value
  if (!current || !block.value) return
  const index = current.blocks.indexOf(block.value)
  move(selected.value, current.id, current.blocks[index + (offset === 1 ? 2 : -1)]?.id)
}
function shiftSection(index: number, delta: number) {
  emit('edit', sections => {
    const item = sections.splice(index, 1)[0]!
    sections.splice(index + delta, 0, item)
    focus(item.id)
  })
}
function drop(sectionID: string, before?: string) {
  if (dragged.value) move(dragged.value, sectionID, before)
  dragged.value = ''
  over.value = ''
}
function drag(event: DragEvent, id: string) {
  dragged.value = id
  if (event.dataTransfer) { event.dataTransfer.effectAllowed = 'move'; event.dataTransfer.setData('text/plain', id) }
}
function updateBlock(patch: Partial<PresentationBlock>) {
  const node = block.value
  if (node) emit('edit', () => Object.assign(node, patch))
}
function removeBlock() {
  const parent = section.value
  if (!parent || !block.value) return
  const position = parent.blocks.indexOf(block.value)
  emit('edit', () => parent.blocks.splice(position, 1))
  selected.value = ''
  focus(parent.id)
}
</script>
<template>
  <div ref="host" class="layout-editor">
    <div class="layout-outline">
      <section v-for="(row, index) in sections" :key="row.id" class="layout-section">
        <header>
          <h3>{{ sectionName(index) }}</h3>
          <div class="layout-tools">
            <label>{{ translate('admin.layout_arrangement') }}
              <select :value="row.layout" @change="emit('edit', () => { row.layout = ($event.target as HTMLSelectElement).value as PresentationSection['layout'] })">
                <option value="flow">{{ translate('admin.layout_flow') }}</option>
                <option v-if="view === 'detail'" value="feature">{{ translate('admin.layout_feature') }}</option>
                <option value="columns">{{ translate('admin.layout_columns') }}</option>
              </select>
            </label>
            <details><summary>{{ translate('admin.layout_actions') }}</summary>
              <button type="button" :disabled="index === 0" @click="shiftSection(index, -1)">{{ translate('admin.layout_up') }}</button>
              <button type="button" :disabled="index === sections.length - 1" @click="shiftSection(index, 1)">{{ translate('admin.layout_down') }}</button>
              <button type="button" :disabled="row.blocks.length > 0" @click="emit('edit', values => values.splice(index, 1))">{{ translate('admin.layout_remove_section') }}</button>
            </details>
          </div>
        </header>
        <ol :class="['layout-blocks', { columns: row.layout === 'columns' }]">
          <li
            v-for="node in row.blocks" :key="node.id" :class="{ 'layout-insert': over === node.id }"
            @dragover.prevent.stop="over = node.id" @drop.prevent.stop="drop(row.id, node.id)">
            <button
              type="button" draggable="true" :data-focus="node.id" :aria-pressed="selected === node.id"
              @dragstart="drag($event, node.id)" @dragend="dragged = ''; over = ''" @click="selected = node.id; palette = ''">
              <span aria-hidden="true">⠿</span> {{ blockName(node) }}
            </button>
          </li>
        </ol>
        <button
          class="admin-secondary layout-add" type="button" :data-focus="row.id" :aria-expanded="palette === row.id"
          :class="{ 'layout-insert': over === row.id }" @dragover.prevent="over = row.id" @drop.prevent="drop(row.id)"
          @click="palette = palette === row.id ? '' : row.id">{{ translate('admin.layout_add_block') }}</button>
        <div v-if="palette === row.id" class="layout-palette">
          <button v-for="field in usableFields.filter(entry => entry.kind !== 'relations')" :key="field.field_id" type="button" class="admin-secondary" @click="add(row.id, 'field', field.field_id)">{{ fieldLabel(field) }}</button>
          <button v-for="kind in kinds" :key="kind" type="button" class="admin-secondary" @click="add(row.id, kind)">{{ translate('admin.layout_' + kind) }}</button>
        </div>
      </section>
      <button type="button" class="admin-secondary" @click="addSection">{{ translate('admin.layout_add_section') }}</button>
    </div>
    <aside v-if="block && section" class="layout-properties">
      <PresentationInspector
        v-model:caption-language="captionLanguage" :block="block" :fields="usableFields" :collections="collections" :languages="languages"
        :locale="locale" :field-label="fieldLabel" :collection-label="collectionLabel" :translate="translate" @update="updateBlock" />
      <div class="layout-tools">
        <button type="button" class="admin-secondary" :disabled="section.blocks[0]?.id === selected" @click="shift(-1)">{{ translate('admin.layout_up') }}</button>
        <button type="button" class="admin-secondary" :disabled="section.blocks.at(-1)?.id === selected" @click="shift(1)">{{ translate('admin.layout_down') }}</button>
        <label v-if="sections.length > 1">{{ translate('admin.layout_move_section') }}
          <select :value="section.id" @change="move(selected, ($event.target as HTMLSelectElement).value)">
            <option v-for="(row, index) in sections" :key="row.id" :value="row.id">{{ sectionName(index) }}</option>
          </select>
        </label>
        <button type="button" class="admin-secondary" @click="removeBlock">{{ translate('admin.layout_remove_block') }}</button>
      </div>
    </aside>
  </div>
</template>
<style scoped>
.layout-editor {display:grid;gap:1rem;align-items:start;grid-template-columns:minmax(0, 3fr) minmax(13rem, 2fr)}
.layout-outline:only-child {grid-column:1 / -1}
.layout-outline,.layout-section,.layout-properties {display:grid;gap:.75rem;min-width:0}
.layout-section,.layout-properties {border:1px solid var(--admin-border, currentColor);padding:1rem;border-radius:.4rem}
.layout-section h3 {margin:0}
.layout-section header,.layout-palette,.layout-tools {display:flex;align-items:center;flex-wrap:wrap;gap:.5rem;justify-content:space-between}
.layout-tools label,.layout-inspector label {display:grid;gap:.25rem}
.layout-blocks {padding:0;margin:0;list-style:none;display:grid;gap:.5rem}
.layout-blocks.columns {grid-template-columns:repeat(2,minmax(0,1fr))}
.layout-blocks button {width:100%;text-align:start;overflow-wrap:anywhere;cursor:grab}
.layout-blocks [aria-pressed=true] {outline:2px solid currentColor;outline-offset:2px}
.layout-insert {box-shadow:0 -4px var(--admin-accent, currentColor)}
.layout-add {border-style:dashed}
@media(max-width:52rem) {.layout-editor {grid-template-columns:minmax(0,1fr)}}
</style>
