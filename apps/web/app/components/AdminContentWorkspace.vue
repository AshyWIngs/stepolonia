<script setup lang="ts">
import { AdminContentError } from '~/utils/admin-request'
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import type { components } from '@stepolonia/sdk'
import { usePublicApi } from '~/composables/usePublicApi'
import { createDraft, draftReference, listDrafts, readPortalHomeAssignment } from '~/utils/admin-content'
import type { CollectionChoice, DraftDisplayTitle, DraftSummary } from '~/utils/admin-content'
import { ownValue } from '~/utils/draft-edit-buffer'
import type { SlugRule } from '~/utils/slug-suggestion'
import type { PublicationFilters } from '~/utils/publication-filters'

const props = defineProps<{
  csrf: string
  collection: CollectionChoice
  collectionLabel: string
  itemId: string
  uiLanguage: string
  defaultLanguage: string
  slugRules: SlugRule[]
  translate: (key: string) => string
}>()
const emit = defineEmits<{
  'step-up': []
  'session-changed': []
  'editing-state': [state: { dirty: boolean, busy: boolean }]
  'select-draft': [itemID: string]
  'editor-open': [open: boolean]
}>()
const { client, request } = usePublicApi()
const languages = ref<components['schemas']['Language'][]>([])
const drafts = ref<DraftSummary[]>([])
const filters = ref<PublicationFilters>({})
const selectedType = computed(() => props.collection.type_key)
const selectedItem = ref('')
const portalHomeItem = ref<string>()
const editorTitle = ref<DraftDisplayTitle | null>()
const initialLanguage = ref('')
const lastLanguages = reactive(new Map<string, string>())
let draftChanged = false
const unknownPublications = ref(new Set<string>())
const openedType = ref('')
const draftOffset = ref<number | null>(null)
const opener = ref<HTMLElement | null>(null)
const listSection = ref<HTMLElement | null>(null)
const draftList = ref<HTMLUListElement | null>(null)
const busy = ref(false)
const creating = ref(false)
const editorState = ref({ dirty: false, busy: false })
const loaded = ref(false)
const failure = ref('')
const discarded = ref(false)
const active = ref(true)

watch([creating, editorState], ([creatingDraft, state]) => {
  emit('editing-state', { dirty: state.dirty, busy: creatingDraft || state.busy })
})

function titleLanguage(item: DraftSummary) {
  const otherLanguages = Object.keys(item.titles ?? {}).sort((left, right) => left.localeCompare(right, 'en'))
  return [lastLanguages.get(item.item_id) ?? '', props.uiLanguage, props.defaultLanguage, ...otherLanguages]
    .find(code => ownValue(item.titles, code)) ?? ''
}

const draftRows = computed(() => drafts.value.map(item => {
  if (item.item_id === selectedItem.value && editorTitle.value !== undefined) {
    return { item, language: editorTitle.value?.language ?? '', title: editorTitle.value?.text }
  }
  const language = titleLanguage(item)
  return { item, language, title: ownValue(item.titles, language) }
}))

function nativeName(code: string) {
  return languages.value.find(language => language.code === code)?.native_name ?? code
}

async function run(work: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  failure.value = ''
  try { await work() }
  catch (error: unknown) { if (active.value) showError(error) }
  finally { busy.value = false }
}

function showError(error: unknown) {
  failure.value = 'admin.unavailable'
  if (!(error instanceof AdminContentError)) return
  if (error.code === 'step_up_required') {
    failure.value = ''
    emit('step-up')
  }
  else if (error.status === 401 || error.code === 'csrf_failed') {
    failure.value = 'admin.changed'
    emit('session-changed')
  }
  else if (error.status === 403 || error.status === 404) {
    failure.value = 'admin.access_denied'
  }
  else if (error.status === 409) {
    failure.value = 'admin.content_conflict'
  }
}

async function loadWorkspace() {
  await run(async () => {
    const activeLanguages = await request(() => client.listLanguages())
    if (!activeLanguages.data) throw new AdminContentError(activeLanguages.response.status)
    if (!active.value) return
    languages.value = activeLanguages.data
    await loadDraftPage()
    if (!active.value) return
    const assignment = await readPortalHomeAssignment()
    if (!active.value) return
    portalHomeItem.value = assignment?.collection_key === selectedType.value ? assignment.item_id : undefined
  })
}

async function loadDraftPage(offset = 0, selection = filters.value, minimumItems = 0) {
  const type = selectedType.value
  const page = await listDrafts(type, offset, { ...selection, publication_order: selection.publication_order ?? 'newest' })
  if (!active.value || selectedType.value !== type) return
  for (const item of page.items) {
    unknownPublications.value.delete(item.item_id)
  }
  drafts.value = offset === 0 ? page.items : [...drafts.value, ...page.items]
  draftOffset.value = page.next_offset
  filters.value = selection
  loaded.value = true
  if (drafts.value.length < minimumItems && page.next_offset !== null) {
    await loadDraftPage(page.next_offset, selection, minimumItems)
  }
}

function filterDrafts(selection: PublicationFilters) {
  return run(() => loadDraftPage(0, selection))
}

function showDraft(itemID: string, target: EventTarget | null, language: string) {
  discarded.value = false
  draftChanged = false
  editorTitle.value = undefined
  openedType.value = selectedType.value
  initialLanguage.value = language || lastLanguages.get(itemID) || ''
  selectedItem.value = itemID
  emit('editor-open', true)
  opener.value = target instanceof HTMLElement ? target : null
}

async function openDraft(itemID: string, target: EventTarget | null, language = '') {
  const previous = selectedItem.value
  if (previous === itemID || editorState.value.dirty || editorState.value.busy) return
  if (previous && draftChanged) {
    await run(() => refreshDraftRow(previous))
    if (!active.value || failure.value || selectedItem.value !== previous || editorState.value.dirty || editorState.value.busy) return
  }
  showDraft(itemID, target, language)
  emit('select-draft', itemID)
}

watch([loaded, () => props.itemId], ([ready, itemID]) => {
  if (!ready || itemID === selectedItem.value) return
  if (!itemID) {
    void returnToList()
    return
  }
  const row = drafts.value.find(item => item.item_id === itemID)
  showDraft(itemID, null, row ? titleLanguage(row) : '')
})

function rememberDraftLanguage(language: string) {
  lastLanguages.set(selectedItem.value, language)
}

function updateDraftPublication(locales: string[] | null) {
  const itemID = selectedItem.value
  if (!itemID) return
  const row = drafts.value.find(item => item.item_id === itemID)
  if (locales === null) {
    unknownPublications.value.add(itemID)
    draftChanged = true
    return
  }
  if (!row) return
  if (draftChanged || unknownPublications.value.has(itemID) || (row.published_locales ?? []).join() !== locales.join()) {
    row.published_locales = locales
    // The editor knows the committed languages. Refresh timestamps and list position when it closes.
    delete row.published_translations
    unknownPublications.value.delete(itemID)
    draftChanged = true
  }
}

async function refreshDraftRow(itemID: string) {
  // Publication can move a row to another page or out of the active date range.
  await loadDraftPage(0, filters.value, drafts.value.length)
  unknownPublications.value.delete(itemID)
}

async function returnToList() {
  const closedItem = selectedItem.value
  const focusAtClose = document.activeElement
  selectedItem.value = ''
  emit('editor-open', false)
  openedType.value = ''
  editorState.value = { dirty: false, busy: false }
  if (draftChanged) await run(() => refreshDraftRow(closedItem))
  await nextTick()
  if (!active.value || selectedItem.value || (document.activeElement !== document.body && document.activeElement !== focusAtClose)) return
  const row = draftList.value?.querySelector<HTMLElement>(`[data-item-id="${CSS.escape(closedItem)}"] button`)
  const target = opener.value?.isConnected ? opener.value : row ?? listSection.value
  target?.focus()
}

function closeDraft() {
  const returning = returnToList()
  emit('select-draft', '')
  void returning
}

function closeDiscardedDraft() {
  drafts.value = drafts.value.filter(item => item.item_id !== selectedItem.value)
  draftChanged = true
  discarded.value = true
  closeDraft()
}

async function create(event: Event) {
  const collection = props.collection
  const target = event.currentTarget
  if (!collection?.can_create || selectedItem.value || busy.value) return
  creating.value = true
  try {
    await run(async () => {
      const receipt = await createDraft(collection.type_key, collection.schema_no, props.csrf)
      if (!active.value) return
      await openDraft(receipt.item_id, target)
      await loadDraftPage()
    })
  } finally {
    creating.value = false
  }
}

onMounted(() => { void loadWorkspace() })
onBeforeUnmount(() => {
  active.value = false
  if (selectedItem.value) emit('editor-open', false)
})
</script>

<template>
  <section :class="['content-workspace', { 'has-draft': selectedItem }]" :aria-label="collectionLabel">
    <fieldset ref="listSection" class="workspace-list" :aria-label="collectionLabel" tabindex="-1" :aria-busy="busy">
      <h2 v-if="selectedItem" class="draft-index-title">{{ collectionLabel }}</h2>
      <output v-if="discarded && !selectedItem">{{ translate('admin.content_discarded') }}</output>
      <div v-if="loaded && !selectedItem" class="admin-actions">
        <button v-if="!failure" type="button" class="admin-secondary" :disabled="busy" @click="loadWorkspace">
          {{ translate('admin.access_reload') }}
        </button>
        <button
          v-if="collection.can_create" type="button" class="admin-primary"
          :disabled="busy" @click="create"
        >{{ translate('admin.content_create') }}</button>
      </div>
      <PublicationFilterForm
        v-if="loaded && !selectedItem" :value="filters"
        :translate="translate" :disabled="busy" @apply="filterDrafts"
      />
      <p v-if="busy"><output>{{ translate('admin.working') }}</output></p>
      <p v-if="failure" role="alert">{{ translate(failure) }}</p>
      <button v-if="failure && !selectedItem" type="button" :disabled="busy" @click="loadWorkspace">{{ translate('admin.retry') }}</button>
      <template v-if="loaded">
        <p v-if="!busy && !failure && !drafts.length">
          {{ translate(filters.published_from || filters.published_before ? 'publication_empty' : 'admin.content_no_drafts') }}
        </p>
        <ul v-if="drafts.length" ref="draftList" class="draft-list" :aria-label="collectionLabel">
          <li v-for="{ item, language, title } in draftRows" :key="item.item_id" :data-item-id="item.item_id">
            <button
              type="button" class="admin-record draft-row" :disabled="busy || selectedItem === item.item_id || editorState.dirty || editorState.busy"
              :aria-current="selectedItem === item.item_id ? 'true' : undefined"
              @click="openDraft(item.item_id, $event.currentTarget, language)"
            >
              <span class="draft-record-copy">
                <span class="admin-record-name" :lang="language || undefined" dir="auto">
                  {{ title ?? translate('admin.draft_untitled') }}
                </span>
                <strong v-if="item.item_id === portalHomeItem">{{ translate('admin.registry_portal_home') }}</strong>
                <span v-if="item.author_login">{{ translate('publication_author') }} · <bdi>{{ item.author_login }}</bdi></span>
                <span class="draft-reference">{{ translate('admin.draft_reference') }} <bdi>{{ draftReference(item.item_id) }}</bdi></span>
                <span class="draft-summary">
                  <span :lang="language || undefined">{{ language ? nativeName(language) : '' }}</span>
                  <template v-if="!unknownPublications.has(item.item_id)">
                    <span v-if="item.published_locales?.length">
                      {{ translate('admin.draft_status_published') }}
                      <span v-for="(code, index) in item.published_locales" :key="code"><span v-if="index">, </span><span :lang="code">{{ nativeName(code) }}</span></span>
                    </span>
                    <span v-else>{{ translate('admin.draft_status_unpublished') }}</span>
                  </template>
                </span>
                <template v-if="!unknownPublications.has(item.item_id)">
                  <span v-for="(record, code) in item.published_translations" :key="code" class="draft-publication">
                    <bdi :lang="code">{{ nativeName(code) }}</bdi>
                    <PublicationDetails
                      :datetime="record.published_at" :name="record.publisher_login ?? translate('admin.publisher_unknown')"
                      :language="uiLanguage" :label="translate('published_label')"
                    />
                  </span>
                </template>
              </span>
            </button>
          </li>
        </ul>
        <button v-if="draftOffset !== null" type="button" class="admin-secondary" :disabled="busy || Boolean(selectedItem)" @click="run(() => loadDraftPage(draftOffset ?? 0))">
          {{ translate('admin.content_more_drafts') }}
        </button>
      </template>
    </fieldset>
    <AdminDraftEditor
      v-if="selectedItem" :key="selectedItem" :type-key="openedType" :item-id="selectedItem" :csrf="csrf"
      :portal-home="selectedItem === portalHomeItem"
      :translate="translate" :ui-language="uiLanguage" :languages="languages" :slug-rules="slugRules"
      :initial-language="initialLanguage" :default-language="defaultLanguage"
      @language-changed="rememberDraftLanguage" @changed="draftChanged = true"
      @display-title="editorTitle = $event"
      @published-languages="updateDraftPublication" @home-assigned="portalHomeItem = $event ? selectedItem : undefined"
      @editing-state="editorState = $event"
      @close="closeDraft" @discarded="closeDiscardedDraft" @step-up="emit('step-up')" @session-changed="emit('session-changed')"
    />
  </section>
</template>

<style scoped>
.content-workspace, .workspace-list {
  display: grid;
  min-width: 0;
  gap: .75rem;
}

.workspace-list {
  container-type: inline-size;
  align-content: start;
  margin: 0;
  padding: 0;
  border: 0;
}

.draft-index-title { margin: 0; overflow-wrap: anywhere; font-size: 1rem; }

.draft-list {
  display: grid;
  list-style: none;
  margin: 0;
  padding: 0;
  border-block-start: 1px solid var(--admin-border);
}

.draft-list li {
  min-inline-size: 0;
  border-block-end: 1px solid var(--admin-border);
}

.draft-record-copy {
  display: grid;
  gap: .25rem;
  min-inline-size: 0;
}

.draft-row[aria-current='true'] {
  background: color-mix(in srgb, var(--admin-action) 10%, transparent);
}

.draft-row[aria-current='true'] .admin-record-name {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  line-clamp: 2;
  overflow: hidden;
}

.draft-summary {
  display: flex;
  flex-wrap: wrap;
  column-gap: .85rem;
  color: var(--admin-muted);
  font-size: .875rem;
  font-weight: 400;
}

.draft-reference {
  color: var(--admin-muted);
  font-size: .875rem;
  font-weight: 400;
}

@container (min-width: 34rem) {
  .draft-record-copy {
    grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
    align-items: baseline;
  }

  .draft-summary {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 2fr);
  }
}

@media (min-width: 70rem) {
  .content-workspace.has-draft {
    grid-template-columns: minmax(13rem, 20rem) minmax(0, 1fr);
    align-items: start;
    gap: 1.5rem;
  }
}

@media (width < 70rem) {
  .content-workspace.has-draft > .workspace-list {
    display: none;
  }
}
</style>
