<script setup lang="ts">
import { computed, nextTick, onMounted, ref, useId, watch } from 'vue'
import type { HomeSectionName } from '~/utils/portal-home'
import { readHomeCandidates, type HomeCandidate } from './home-candidates'

const props = defineProps<{
  section: HomeSectionName
  language: string
  selected: string[]
  translate: (key: string) => string
}>()
const emit = defineEmits<{ choose: [candidate: HomeCandidate], close: [] }>()
const searchID = useId()
const searchInput = ref<HTMLInputElement>()
const query = ref('')
const results = ref<HomeCandidate[]>()
const pageStart = ref(0)
const pageSize = ref(0)
const resultList = ref<HTMLUListElement>()
const nextOffset = ref<number | null>(null)
const failedOffset = ref<number>()
const pending = ref(false)
const available = computed(() => results.value?.filter(item => !props.selected.includes(item.item_id)) ?? [])
let requestNumber = 0

function reset() {
  requestNumber++
  results.value = undefined
  pageStart.value = 0
  pageSize.value = 0
  nextOffset.value = null
  failedOffset.value = undefined
  pending.value = false
}

async function search(offset = 0) {
  if (pending.value) return
  const current = ++requestNumber
  const q = query.value.trim()
  failedOffset.value = undefined
  pending.value = true
  try {
    const page = await readHomeCandidates(props.section, props.language, { q, offset })
    if (current !== requestNumber) return
    const changedPage = pageStart.value !== offset
    pageStart.value = offset
    results.value = page.items
    nextOffset.value = page.next_offset
    if (page.next_offset !== null) pageSize.value = page.next_offset - offset
    if (changedPage) {
      await nextTick()
      if (current === requestNumber) (resultList.value?.querySelector('button') ?? searchInput.value)?.focus()
    }
  } catch {
    if (current === requestNumber) failedOffset.value = offset
  } finally {
    if (current === requestNumber) pending.value = false
  }
}

watch(query, reset)
onMounted(() => {
  searchInput.value?.focus()
  void search()
})
</script>

<template>
  <div class="home-candidate-picker" @keydown.esc.stop.prevent="emit('close')">
    <div class="home-candidate-actions">
      <input
        :id="searchID" ref="searchInput" v-model="query" type="search" maxlength="120"
        :aria-label="translate('admin.home_curation_search')" autocomplete="off" @keydown.enter.prevent="search()"
      >
      <button type="button" class="admin-secondary" :disabled="pending" @click="search()">
        {{ translate('admin.home_curation_search') }}
      </button>
      <button type="button" class="admin-secondary" @click="emit('close')">{{ translate('admin.cancel') }}</button>
    </div>
    <output v-if="pending">{{ translate('admin.working') }}</output>
    <div v-if="failedOffset !== undefined" role="alert" class="home-candidate-actions">
      <span>{{ translate('admin.unavailable') }}</span>
      <button type="button" class="admin-secondary" @click="search(failedOffset)">{{ translate('admin.retry') }}</button>
    </div>
    <output v-if="results && !available.length && !pending && failedOffset === undefined && nextOffset === null">
      {{ translate('admin.home_curation_no_matches') }}
    </output>
    <ul v-if="available.length" ref="resultList" class="home-candidate-results">
      <li v-for="item in available" :key="item.item_id">
        <button type="button" class="admin-secondary" :lang="language" dir="auto" @click="emit('choose', item)">
          <bdi>{{ item.title }}</bdi>
          <small>{{ item.slug }}</small>
        </button>
      </li>
    </ul>
    <nav v-if="pageStart || nextOffset !== null" class="home-candidate-actions" :aria-label="translate('pagination')">
      <button type="button" class="admin-secondary" :disabled="pending || !pageStart" @click="search(Math.max(0, pageStart - pageSize))">
        {{ translate('previous') }}
      </button>
      <button type="button" class="admin-secondary" :disabled="pending || nextOffset === null" @click="search(nextOffset ?? 0)">
        {{ translate('next') }}
      </button>
    </nav>
  </div>
</template>

<style scoped>
.home-candidate-picker {
  display: grid;
  justify-items: start;
  gap: .5rem;
  min-inline-size: 0;
  padding-block: .5rem;
}
.home-candidate-actions { display: flex; flex-wrap: wrap; gap: .5rem; align-items: center; inline-size: 100%; }
.home-candidate-actions input { flex: 1 1 12rem; min-inline-size: 0; }
.home-candidate-results { display: grid; gap: .35rem; inline-size: 100%; list-style: none; padding: 0; margin: 0; }
.home-candidate-results button { display: grid; gap: .2rem; text-align: start; max-inline-size: 100%; overflow-wrap: anywhere; }
</style>
