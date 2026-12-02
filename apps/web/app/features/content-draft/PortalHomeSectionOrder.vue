<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { firstHomeSection, homeSectionOrders, type HomeSectionName, type HomeSectionOrder } from '~/utils/portal-home'

const props = defineProps<{
  label: string
  value: HomeSectionOrder
  language: string
  disabled: boolean
  translate: (key: string) => string
}>()
const emit = defineEmits<{ change: [order: HomeSectionOrder] }>()
const list = useTemplateRef('list')
const first = computed(() => firstHomeSection(props.value))
const sections = computed<HomeSectionName[]>(() => [first.value, first.value === 'articles' ? 'events' : 'articles'])
const drag = ref<{ pointer: number, section: HomeSectionName, target?: HomeSectionName }>()
const announcement = ref('')

watch(() => [props.disabled, props.language], () => {
  drag.value = undefined
  announcement.value = ''
})

function startDrag(event: PointerEvent, section: HomeSectionName) {
  if (props.disabled || drag.value || !event.isPrimary || event.button !== 0) return
  const handle = event.currentTarget
  if (!(handle instanceof HTMLElement)) return
  handle.setPointerCapture(event.pointerId)
  drag.value = { pointer: event.pointerId, section }
}

function updateDropTarget(event: PointerEvent) {
  if (drag.value?.pointer !== event.pointerId) return
  const row = document.elementFromPoint(event.clientX, event.clientY)?.closest<HTMLElement>('[data-home-section]')
  const target = row?.dataset.homeSection
  drag.value.target = list.value?.contains(row ?? null) && (target === 'articles' || target === 'events')
    && target !== drag.value.section ? target : undefined
}

function cancelDrag(event: PointerEvent) {
  if (drag.value?.pointer === event.pointerId) drag.value = undefined
}

function dropSection(event: PointerEvent) {
  updateDropTarget(event)
  const result = drag.value
  if (result?.pointer !== event.pointerId) return
  drag.value = undefined
  if (result.target) void moveSection(result.section)
}

function moveLabel(index: number) {
  return props.translate(index === 0 ? 'admin.home_curation_move_down' : 'admin.home_curation_move_up')
}

async function moveSection(section: HomeSectionName, keepFocus = false) {
  if (props.disabled) return
  const leading = section === first.value ? sections.value[1] : section
  if (!leading) return
  emit('change', leading === 'articles' ? homeSectionOrders[1] : homeSectionOrders[0])
  announcement.value = `${props.translate(section)} · ${leading === section ? 1 : 2}/2`
  if (keepFocus) {
    await nextTick()
    list.value?.querySelector<HTMLElement>(`[data-home-section="${section}"] button`)?.focus()
  }
}
</script>

<template>
  <fieldset class="home-section-order" :disabled="disabled" @keydown.esc="drag = undefined">
    <legend>{{ label }}</legend>
    <p v-if="!disabled" class="admin-muted">{{ translate('admin.home_section_drag') }}</p>
    <ol ref="list" class="home-section-list">
      <li
        v-for="(section, index) in sections" :key="section" :data-home-section="section" class="home-section-row"
        :class="{ 'home-section-row--dragged': drag?.section === section, 'home-section-row--target': drag?.target === section }"
      >
        <span
          v-if="!disabled" class="home-section-handle" aria-hidden="true"
          @pointerdown="startDrag($event, section)" @pointermove="updateDropTarget" @pointerup="dropSection"
          @pointercancel="cancelDrag" @lostpointercapture="cancelDrag"
        >⠿</span>
        <span class="home-section-name">{{ translate(section) }}</span>
        <button
          v-if="!disabled" type="button" class="admin-secondary"
          :aria-label="`${moveLabel(index)} · ${translate(section)}`" @click="moveSection(section, true)"
        >{{ moveLabel(index) }}</button>
      </li>
    </ol>
    <span class="home-order-announcement" aria-live="polite">{{ announcement }}</span>
  </fieldset>
</template>

<style scoped>
.home-section-order { gap: .5rem; }
.home-section-order p { margin: 0; }
.home-section-list { display: grid; gap: .4rem; margin: 0; padding-inline-start: 1.7rem; }
.home-section-row {
  display: list-item;
  padding: .25rem;
  border: 1px solid currentColor;
  border-radius: .4rem;
}
.home-section-handle,
.home-section-name { display: inline-block; padding-inline: .3rem; vertical-align: middle; }
.home-section-handle {
  display: inline-grid;
  place-items: center;
  min-inline-size: 44px;
  min-block-size: 44px;
  cursor: grab;
  touch-action: none;
  user-select: none;
  font-size: 1.35em;
}
.home-section-handle:active { cursor: grabbing; }
.home-section-row button { min-block-size: 44px; margin-inline-start: .4rem; }
.home-section-row--dragged { opacity: .55; }
.home-section-row--target { outline: 2px solid currentColor; outline-offset: 2px; }
.home-order-announcement {
  position: absolute;
  inline-size: 1px;
  block-size: 1px;
  overflow: hidden;
  clip-path: inset(50%);
}
</style>
