<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { findRelationDrafts, type DraftSummary } from '~/utils/admin-content'
import { ownValue } from '~/utils/draft-edit-buffer'

const props = defineProps<{
  id: string
  editable: boolean
  target?: string
  selectedId?: string
  exclude?: string[]
  language?: string
  describedBy?: string
  translate: (key: string) => string
}>()
const emit = defineEmits<{ select: [itemID: string], clear: [] }>()

const searchText = ref('')
const results = ref<DraftSummary[]>()
const offset = ref<number | null>(null)
const pending = ref(false)
const failure = ref(false)
const selected = ref<DraftSummary>()
const loadingSelected = ref(false)
const searchInput = ref<HTMLInputElement>()
let searchRequest = 0
const searchEnabled = computed(() => props.editable && Boolean(props.target))
const searchQuery = computed(() => searchText.value.trim())

function title(item: DraftSummary, query = '') {
  const values = Object.entries(item.titles ?? {})
  const preferred = ownValue(item.titles, props.language ?? '')
  if (query) {
    const contains = (text: string) => text.toLocaleLowerCase().includes(query.toLocaleLowerCase())
    if (preferred && contains(preferred)) return preferred
    const found = values.find(([, text]) => contains(text))
    if (found) return found[1]
  }
  return preferred ?? values[0]?.[1]
}

async function search(nextOffset = 0) {
  if (!props.target || !searchEnabled.value || !searchQuery.value || pending.value) return
  const request = ++searchRequest
  pending.value = true
  failure.value = false
  try {
    const page = await findRelationDrafts(props.target, { q: searchQuery.value }, nextOffset)
    if (request !== searchRequest) return
    const available = props.exclude ? page.items.filter(item => !props.exclude?.includes(item.item_id) && (!props.language || item.published_locales?.includes(props.language))) : page.items
    results.value = nextOffset ? [...results.value ?? [], ...available] : available
    offset.value = page.next_offset
  } catch {
    if (request === searchRequest) failure.value = true
  } finally {
    if (request === searchRequest) pending.value = false
  }
}

function resetSearch() {
  ++searchRequest
  results.value = undefined
  offset.value = null
  pending.value = false
  failure.value = false
}

watch([searchText, () => props.target], resetSearch)

watch([() => props.target, () => props.selectedId], async ([target, selectedId], _, onCleanup) => {
  let current = true
  onCleanup(() => { current = false })
  selected.value = undefined
  loadingSelected.value = false
  if (!target || !selectedId) return
  loadingSelected.value = true
  try {
    const page = await findRelationDrafts(target, { item_id: selectedId })
    if (current) selected.value = page.items[0]
  } catch {
    // A target may become unavailable after the source draft has loaded.
  } finally {
    if (current) loadingSelected.value = false
  }
}, { immediate: true })

function choose(item: DraftSummary) {
  emit('select', item.item_id)
  searchInput.value?.focus()
  searchText.value = ''
  resetSearch()
}
</script>

<template>
  <fieldset class="relation-control" :aria-labelledby="`${id}-label`">
    <output v-if="!exclude" dir="auto">
      {{ loadingSelected ? translate('admin.working') : selected && title(selected) ||
        translate(selectedId ? 'admin.access_unavailable_target' : 'admin.content_empty_value') }}
    </output>
    <div v-if="searchEnabled" class="relation-search">
      <input
        :id="id" ref="searchInput" v-model="searchText" type="search" maxlength="120" autocomplete="off"
        :aria-describedby="describedBy" @keydown.enter.prevent="search()"
      >
      <button type="button" class="admin-secondary" :disabled="!searchQuery || pending" @click="search()">
        {{ translate('admin.content_search_relation') }}
      </button>
    </div>
    <output v-if="pending">{{ translate('admin.working') }}</output>
    <p v-if="failure" role="alert">{{ translate('admin.unavailable') }}</p>
    <template v-if="results">
      <output v-if="!pending && !failure && !results.length">{{ translate('admin.content_no_matching_drafts') }}</output>
      <ul v-if="results.length" class="relation-results">
        <li v-for="item in results" :key="item.item_id">
          <button type="button" class="admin-secondary" :disabled="!editable" dir="auto" @click="choose(item)">
            {{ title(item, searchQuery) }}
          </button>
        </li>
      </ul>
    </template>
    <div v-if="(results && offset !== null) || editable" class="admin-actions">
      <button
        v-if="results && offset !== null" type="button" :disabled="pending"
        @click="search(offset)"
      >{{ translate('admin.content_more_drafts') }}</button>
      <button v-if="editable && !exclude" type="button" @click="emit('clear')">{{ translate('admin.content_clear_relation') }}</button>
    </div>
  </fieldset>
</template>

<style scoped>
.relation-control, .relation-results {
  display: grid;
  gap: .5rem;
  min-width: 0;
}

.relation-control p { margin: 0; }

.relation-control {
  margin: 0;
  padding: 0;
  border: 0;
}

.relation-search {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: .5rem;
}

.relation-search input {
  flex: 1 1 12rem;
}

.relation-control button { justify-self: start; }

.relation-results {
  list-style: none;
  padding: 0;
  margin: 0;
}
</style>
