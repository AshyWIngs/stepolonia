<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { EditorState, Selection } from 'prosemirror-state'
import { EditorView } from 'prosemirror-view'
import 'prosemirror-view/style/prosemirror.css'
import { active, buttons, commands, editorPlugins, type Button } from '~/features/rich-text/commands'
import { editableDocument, serializer } from '~/features/rich-text/document'
import { applyTarget, insertTarget, type InsertTarget, type InsertKind } from '~/features/rich-text/insert'
import RichTextInsertDialog from '~/features/rich-text/RichTextInsertDialog.vue'
import RichTextTableActions from '~/features/rich-text/RichTextTableActions.vue'
import '~/features/rich-text/table.css'

const props = defineProps<{
  id: string, value: string, editable: boolean, locked: boolean, invalid: boolean, describedBy?: string,
  uploadImage?: (file: File, signal: AbortSignal) => Promise<string>,
  translate: (key: string) => string,
}>()
const emit = defineEmits<{ change: [source: string] }>()
const surface = ref<HTMLElement>()
const toolbar = ref<HTMLElement>()
const view = shallowRef<EditorView>()
const current = shallowRef<EditorState>()
const sourceMode = ref(false)
const tabButton = ref<Button>('heading')
const target = ref<InsertTarget>()
const initialFile = shallowRef<File>()
let lastSource: string
const label = (key: string) => props.translate('admin.rich_' + key)
const attributes = computed(() => ({
  id: props.id, role: 'textbox', 'aria-multiline': 'true', 'aria-labelledby': props.id + '-label',
  'aria-invalid': String(props.invalid), tabindex: props.locked ? '-1' : '0',
  ...(props.describedBy ? { 'aria-describedby': props.describedBy } : {}),
}))

function open(kind: InsertKind) {
  if (!view.value || props.locked || !props.editable) return false
  initialFile.value = undefined
  target.value = insertTarget(view.value.state, kind)
  return !!target.value
}

function openImageFile(editor: EditorView, file: File | undefined, position?: number) {
  if (!file || !props.uploadImage || props.locked || !props.editable || target.value) return false
  let state = editor.state
  if (position !== undefined) {
    state = state.apply(state.tr.setSelection(Selection.near(state.doc.resolve(position))))
  }
  const image = insertTarget(state, 'image')
  if (!image) return false
  initialFile.value = file
  target.value = image
  return true
}

function start() {
  view.value?.destroy()
  view.value = undefined
  current.value = undefined
  target.value = undefined
  lastSource = props.value
  if (!props.editable || !surface.value) return
  const doc = editableDocument(props.value)
  sourceMode.value = !doc
  if (!doc) return
  const originalSource = props.value
  const state = EditorState.create({ doc, plugins: editorPlugins(() => open('link')) })
  const editor = new EditorView(surface.value, {
    state, attributes: attributes.value, editable: () => !props.locked && props.editable,
    handlePaste(editor, event) {
      return openImageFile(editor, event.clipboardData?.files[0])
    },
    handleDrop(editor, event, _slice, moved) {
      if (moved || !event.dataTransfer?.files.length) return false
      const hit = editor.posAtCoords({ left: event.clientX, top: event.clientY })
      if (hit) openImageFile(editor, event.dataTransfer.files[0], hit.pos)
      return true
    },
    dispatchTransaction(transaction) {
      if (transaction.docChanged && (props.locked || !props.editable)) return
      const updated = editor.state.apply(transaction)
      editor.updateState(updated)
      current.value = updated
      if (transaction.docChanged) {
        lastSource = updated.doc.eq(doc) ? originalSource : serializer.serialize(updated.doc)
        emit('change', lastSource)
      }
    },
  })
  view.value = editor
  current.value = state
}

onMounted(start)
onBeforeUnmount(() => view.value?.destroy())
watch(() => props.editable, start, { flush: 'post' })
watch(() => props.value, value => { if (value !== lastSource) start() })
watch([attributes, () => props.locked], () => {
  view.value?.setProps({ attributes: attributes.value })
  if (props.locked) target.value = undefined
})
function editSource(event: Event) {
  lastSource = (event.target as HTMLTextAreaElement).value
  emit('change', lastSource)
}

const items = computed(() => buttons.map(name => {
  const state = current.value
  const available = state && (name === 'image' || name === 'link' ? !!insertTarget(state, name) : commands[name](state))
  const toggle = ['bold', 'italic', 'heading', 'bullets', 'numbers'].includes(name)
  return { name, unavailable: !available, pressed: toggle && state ? active(state, name) : undefined }
}))

function run(button: Button) {
  const editor = view.value
  if (!editor || props.locked) return
  if (button === 'link' || button === 'image') open(button)
  else {
    commands[button](editor.state, editor.dispatch)
    editor.focus()
  }
}

function moveFocus(event: KeyboardEvent) {
  const index = buttons.indexOf(tabButton.value)
  const next = { ArrowRight: (index + 1) % buttons.length, ArrowLeft: (index - 1 + buttons.length) % buttons.length, Home: 0, End: buttons.length - 1 }[event.key]
  if (next === undefined) return
  event.preventDefault()
  toolbar.value?.querySelectorAll('button')[next]?.focus()
}

function close() {
  target.value = undefined
  void nextTick(() => view.value?.focus())
}
function apply(address: string, text: string) {
  if (!view.value || !target.value || props.locked) return
  applyTarget(view.value, target.value, address, text)
  close()
}
function unlink() {
  const editor = view.value
  if (editor && target.value && !props.locked) {
    const { from, to } = target.value
    editor.dispatch(editor.state.tr.removeMark(from, to, editor.state.schema.marks.link))
  }
  close()
}
</script>

<template>
  <section v-if="!editable" :id="id" class="rich-readonly" :aria-labelledby="id + '-label'" :aria-describedby="describedBy" tabindex="0">
    <ContentMarkdown :source="value" draft />
  </section>
  <div v-else class="rich-field" :class="{ 'rich-invalid': invalid }">
    <template v-if="sourceMode">
      <span :id="id + '-source'">{{ label('source') }}</span>
      <textarea :id="id" rows="5" :value="value" :disabled="locked" :aria-invalid="invalid" :aria-describedby="[describedBy, id + '-source'].filter(Boolean).join(' ')" @input="editSource" />
    </template>
    <div v-else ref="toolbar" class="rich-tools" role="toolbar" :aria-label="label('toolbar')" @keydown="moveFocus">
      <button
v-for="item in items" :key="item.name" type="button" :aria-label="label(item.name)" :title="label(item.name)"
        :aria-pressed="item.pressed" :aria-disabled="item.unavailable || undefined" :tabindex="tabButton === item.name ? 0 : -1"
        @focus="tabButton = item.name" @mousedown.prevent @click="!item.unavailable && run(item.name)">
        <AdminIcon :name="item.name" />
      </button>
    </div>
    <RichTextTableActions v-if="current && view && !sourceMode" :state="current" :view="view" :disabled="locked" :translate="translate" />
    <div v-show="!sourceMode" ref="surface" class="rich-surface" />
    <RichTextInsertDialog v-if="target" :target="target" :translate="translate" :initial-file="initialFile" :upload-image="uploadImage" @apply="apply" @unlink="unlink" @cancel="close" />
  </div>
</template>

<style scoped>
.rich-field, .rich-readonly {
  min-inline-size: 0;
  border: 1px solid var(--admin-border);
  border-radius: .65rem;
  background: var(--admin-card);
}
.rich-field:focus-within { border-color: var(--admin-action); }
.rich-field.rich-invalid { border-color: var(--admin-error); }
.rich-tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: .125rem;
  padding: .25rem;
  border-radius: .65rem .65rem 0 0;
  background: var(--admin-field-fill);
}
.rich-tools button {
  display: inline-grid;
  place-items: center;
  inline-size: var(--admin-control-size);
  padding: 0;
  border-radius: .4rem;
  color: var(--admin-muted);
  background: transparent;
}
.rich-tools button:is(:hover, [aria-pressed='true']):not([aria-disabled]) { background: var(--admin-button-fill); color: var(--admin-action); }
.rich-tools button[aria-pressed='true'] { box-shadow: inset 0 0 0 1px var(--admin-action); }
.rich-tools button[aria-disabled] { background: transparent; opacity: .65; }
.rich-tools button:nth-child(4), .rich-tools button:nth-child(6), .rich-tools button:nth-child(8) { margin-inline-start: .25rem; }
.rich-surface :deep(.ProseMirror), .rich-readonly { padding: .65rem .85rem; line-height: 1.55; }
.rich-surface :deep(.ProseMirror) { min-block-size: 4.65em; border-radius: 0 0 .6rem .6rem; overflow-wrap: anywhere; }
.rich-surface :deep(.ProseMirror:focus-visible) { outline: 2px solid var(--admin-action); outline-offset: -2px; }
.rich-surface :deep(.ProseMirror > *), .rich-readonly :deep(.article-body > *) { margin-block: 0 .5em; }
.rich-surface :deep(.ProseMirror > :last-child), .rich-readonly :deep(.article-body > :last-child) { margin-block-end: 0; }
.rich-surface :deep(img), .rich-readonly :deep(img) { max-inline-size: 100%; block-size: auto; }
.rich-field > span { display: block; padding: .5rem .65rem; color: var(--admin-muted); font-size: .875rem; }
.rich-field > textarea { inline-size: 100%; }
</style>
