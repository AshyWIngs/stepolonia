<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from 'vue'
import type { HomeSectionName } from '~/utils/portal-home'
import { readHomeCandidate, type HomeCandidate } from './home-candidates'
import { homeCurationLimit, type HomeCurationSelection } from './home-curation'
import HomeCurationPicker from './HomeCurationPicker.vue'

const props = defineProps<{
  section: HomeSectionName
  language: string
  revision: string
  selection: HomeCurationSelection
  disabled: boolean
  translate: (key: string) => string
}>()
const emit = defineEmits<{ change: [selection: HomeCurationSelection] }>()
const modeID = useId()
const picker = ref(false)
const addButton = ref<HTMLButtonElement>()
const list = ref<HTMLOListElement>()
const names = ref(new Map<string, string>())
const pending = ref(false)
const selectionKey = computed(() => [...props.selection.items].sort().join('/'))
const canAdd = computed(() => !props.disabled && props.selection.items.length < homeCurationLimit)
let rememberedManual: string[] = []

watch(() => props.revision, () => {
  rememberedManual = []
})
watch([selectionKey, () => props.revision], async (_, __, onCleanup) => {
  let current = true
  onCleanup(() => { current = false })
  const ids = [...props.selection.items]
  if (!ids.length) {
    names.value = new Map()
    pending.value = false
    return
  }
  pending.value = true
  const results = await Promise.allSettled(ids.map(id => readHomeCandidate(props.section, props.language, id)))
  if (!current) return
  const updated = new Map<string, string>()
  for (const result of results) {
    if (result.status === 'fulfilled' && result.value) updated.set(result.value.item_id, result.value.title)
  }
  names.value = updated
  pending.value = false
}, { immediate: true })

function title(id: string) {
  return names.value.get(id) ?? props.translate(pending.value ? 'admin.working' : 'admin.home_curation_unavailable')
}

function actionLabel(key: string, id: string) {
  return `${props.translate(key)} · ${title(id)}`
}

function changeMode(event: Event) {
  const mode = (event.target as HTMLSelectElement).value
  if (props.disabled || (mode !== 'manual' && mode !== 'latest')) return
  if (mode === 'latest') rememberedManual = [...props.selection.items]
  picker.value = false
  emit('change', { mode, items: mode === 'manual' ? rememberedManual : [] })
}

function focusRow(index: number, action?: 'up' | 'down') {
  const row = list.value?.children[index]
  const preferred = action && row?.querySelector<HTMLButtonElement>(`.${action}:enabled`)
  const available = row?.querySelector<HTMLButtonElement>('button:enabled')
  const target = preferred || available || addButton.value
  target?.focus()
}

async function move(index: number, step: -1 | 1) {
  const items = [...props.selection.items]
  const next = index + step
  const item = items[index]
  if (props.disabled || !item || next < 0 || next >= items.length) return
  items.splice(index, 1)
  items.splice(next, 0, item)
  emit('change', { mode: 'manual', items })
  await nextTick()
  focusRow(next, step < 0 ? 'up' : 'down')
}

async function remove(index: number) {
  if (props.disabled) return
  const items = props.selection.items.filter((_, position) => position !== index)
  emit('change', { mode: 'manual', items })
  await nextTick()
  focusRow(Math.min(index, items.length - 1))
}

async function closePicker() {
  picker.value = false
  await nextTick()
  addButton.value?.focus()
}

async function choose(candidate: HomeCandidate) {
  if (!canAdd.value || props.selection.items.includes(candidate.item_id)) return
  const items = [...props.selection.items, candidate.item_id]
  names.value.set(candidate.item_id, candidate.title)
  emit('change', { mode: 'manual', items })
  picker.value = false
  await nextTick()
  if (canAdd.value) addButton.value?.focus()
  else focusRow(items.length - 1)
}
</script>

<template>
  <fieldset class="home-curation-control" :disabled="disabled">
    <legend>{{ translate(section) }}</legend>
    <label :for="modeID">{{ translate('admin.home_curation_mode') }}</label>
    <select :id="modeID" :value="selection.mode" @change="changeMode">
      <option value="latest">{{ translate('admin.home_curation_automatic') }}</option>
      <option value="manual">{{ translate('admin.home_curation_manual') }}</option>
    </select>
    <template v-if="selection.mode === 'manual'">
      <p v-if="!selection.items.length">{{ translate('admin.home_curation_empty') }}</p>
      <ol v-else ref="list" class="home-curation-items">
        <li v-for="(id, index) in selection.items" :key="id">
          <bdi :lang="names.has(id) ? language : undefined">{{ title(id) }}</bdi>
          <div class="home-curation-actions">
            <button
              type="button" class="admin-secondary up" :disabled="index === 0"
              :aria-label="actionLabel('admin.home_curation_move_up', id)" @click="move(index, -1)"
            >{{ translate('admin.home_curation_move_up') }}</button>
            <button
              type="button" class="admin-secondary down" :disabled="index === selection.items.length - 1"
              :aria-label="actionLabel('admin.home_curation_move_down', id)" @click="move(index, 1)"
            >{{ translate('admin.home_curation_move_down') }}</button>
            <button type="button" class="admin-secondary" :aria-label="actionLabel('admin.home_curation_remove', id)" @click="remove(index)">
              {{ translate('admin.home_curation_remove') }}
            </button>
          </div>
        </li>
      </ol>
      <button
        v-if="!picker && canAdd" ref="addButton" type="button" class="admin-secondary"
        @click="picker = true"
      >{{ translate('admin.home_curation_add') }}</button>
      <HomeCurationPicker
        v-if="picker && canAdd" :section="section" :language="language" :selected="selection.items"
        :translate="translate" @choose="choose" @close="closePicker"
      />
    </template>
  </fieldset>
</template>

<style scoped>
.home-curation-control { display: grid; justify-items: start; gap: .5rem; min-inline-size: 0; }
.home-curation-control p { margin: 0; }
.home-curation-control button { min-block-size: 44px; }
.home-curation-items { display: grid; gap: .5rem; box-sizing: border-box; inline-size: 100%; padding-inline-start: 1.65rem; margin: .15rem 0; }
.home-curation-items li { overflow-wrap: anywhere; }
.home-curation-actions { display: flex; flex-wrap: wrap; gap: .35rem; margin-block-start: .2rem; }
</style>
