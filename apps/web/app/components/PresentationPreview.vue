<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { AdminContentError, administrationRequest } from '~/utils/admin-request'
import { draftReference, listDrafts, type DraftSummary } from '~/utils/admin-content'
import { usePublicApi } from '~/composables/usePublicApi'
import { themeVariables } from '~/utils/theme-appearance'
import type { DraftComposition } from '~/utils/public-composition'
import type { components } from '@stepolonia/sdk'
const props = defineProps<{
  typeKey: string
  itemId?: string
  csrf: string
  view: string
  variant: string
  sections?: { id: string, layout: string, blocks: { id: string, kind: string, field_id?: string, captions?: Record<string, string> }[] }[]
  fieldNames?: Record<string, string>
  languages: { code: string, native_name: string, direction?: string }[]
  locale: string
  translate: (key: string) => string
}>()
const emit = defineEmits<{ close: [], sessionChanged: [] }>()
const dialog = ref<HTMLDialogElement>()
const selectedLanguage = ref(props.locale)
const selectedItem = ref(props.itemId ?? '')
const choices = ref<DraftSummary[]>([])
const more = ref<number | null>(null)
const fetching = ref(false)
const busy = ref(false)
const error = ref('')
const composition = ref<DraftComposition>()
const site = ref<components['schemas']['Publication']>()
const { client, request } = usePublicApi()
let sequence = 0
function failed(cause: unknown) {
  if (cause instanceof AdminContentError && (cause.status === 401 || cause.code === 'csrf_failed')) emit('sessionChanged')
  if (cause instanceof AdminContentError && cause.status === 403) return 'admin.access_denied'
  return cause instanceof AdminContentError && cause.status === 400 ? 'admin.layout_invalid' : 'admin.unavailable'
}
async function readChoices(offset = 0) {
  fetching.value = true
  try {
    const page = await listDrafts(props.typeKey, offset)
    choices.value = [...(offset ? choices.value : []), ...page.items]
    more.value = page.next_offset
  }
  catch (cause) {
    if (!(cause instanceof AdminContentError && cause.status === 403)) error.value = failed(cause)
  }
  finally { fetching.value = false }
}
async function preview() {
  const token = ++sequence
  const language = selectedLanguage.value
  busy.value = true
  composition.value = undefined
  error.value = ''
  try {
    const [page, publication] = await Promise.all([
      administrationRequest<DraftComposition>(`/api/v1/admin/content-types/${encodeURIComponent(props.typeKey)}/presentations/preview`, props.csrf, 'POST', {
        view: props.view, variant: props.variant, language, sections: props.sections, item_id: selectedItem.value || undefined,
      }),
      request(() => client.getSite({ query: { lang: language } })),
    ])
    if (token !== sequence) return
    if (!publication.data) throw new AdminContentError(publication.response.status)
    site.value = publication.data
    composition.value = page
  }
  catch (cause) { if (token === sequence) error.value = failed(cause) }
  finally { if (token === sequence) busy.value = false }
}
function title(item: DraftSummary) {
  return item.titles?.[selectedLanguage.value] || Object.values(item.titles ?? {}).find(Boolean) || props.translate('admin.draft_untitled') + ' · ' + draftReference(item.item_id)
}
watch([selectedLanguage, selectedItem], preview)
onMounted(() => {
  dialog.value?.showModal()
  if (!props.itemId) void readChoices()
  void preview()
})
</script>
<template>
  <dialog ref="dialog" class="layout-preview" aria-labelledby="presentation-preview-title" @close="emit('close')">
    <header>
      <h2 id="presentation-preview-title">{{ translate('admin.layout_preview') }}</h2>
      <form method="dialog"><button autofocus type="submit">{{ translate('admin.close') }}</button></form>
    </header>
    <div class="preview-controls">
      <label>{{ translate('admin.layout_preview_language') }}
        <select v-model="selectedLanguage"><option v-for="entry in languages" :key="entry.code" :value="entry.code" :lang="entry.code">{{ entry.native_name }}</option></select>
      </label>
      <label v-if="!itemId">{{ translate('admin.layout_sample') }}
        <select v-model="selectedItem"><option value="">{{ translate('admin.layout_no_sample') }}</option>
          <option v-for="item in choices" :key="item.item_id" :value="item.item_id">{{ title(item) }}</option>
        </select>
      </label>
      <button v-if="!itemId && more !== null" type="button" :disabled="fetching" @click="readChoices(more)">{{ translate('admin.content_more_drafts') }}</button>
    </div>
    <p v-if="error" role="alert">{{ translate(error) }}</p>
    <output v-if="busy">{{ translate('admin.working') }}</output>
    <div
      v-if="composition && site" class="public-site preview-surface" :data-appearance="site.theme?.layout" :lang="selectedLanguage"
      :dir="languages.find(entry => entry.code === selectedLanguage)?.direction" :style="themeVariables(site.theme)">
      <div v-if="!selectedItem && sections" class="preview-placeholder">
        <section v-for="section in sections" :key="section.id" :class="['composition-section', section.layout]">
          <div v-for="block in section.blocks" :key="block.id">
            <strong>{{ block.captions?.[selectedLanguage] || fieldNames?.[block.field_id ?? ''] || translate('admin.layout_' + block.kind) }}</strong>
            <p v-if="block.field_id">{{ translate('admin.layout_empty') }}</p>
          </div>
        </section>
      </div>
      <template v-else-if="view === 'list' && composition.item">
        <div v-for="(section, index) in composition.sections" :key="index" :class="['composition-section', section.layout]">
          <template v-for="(block, position) in section.blocks" :key="position">
            <PreviewResult v-if="block.kind === 'results'" :page="composition" :language="selectedLanguage" :translate="key => site?.messages[key] ?? key" />
            <CompositionValue v-else :block="block" :language="selectedLanguage" :translate="key => site?.messages[key] ?? key" draft />
          </template>
        </div>
        <PreviewResult v-if="!composition.configured" :page="composition" :language="selectedLanguage" :translate="key => site?.messages[key] ?? key" />
      </template>
      <MaterialComposition v-else :composition="composition" :language="selectedLanguage" :translate="key => site?.messages[key] ?? key" draft />
      <p v-if="(!sections?.length || selectedItem) && !composition.item && !composition.sections.some(section => section.blocks.length)">{{ translate('admin.layout_empty') }}</p>
    </div>
  </dialog>
</template>
<style scoped>
.layout-preview {width:min(72rem,calc(100% - 2rem));max-height:90dvh;box-sizing:border-box;background:var(--admin-card);color:var(--admin-text);border:1px solid var(--admin-border);padding:1rem}
.layout-preview header,.preview-controls {display:flex;justify-content:space-between;gap:.75rem;align-items:center;flex-wrap:wrap}
.layout-preview h2 {margin:0}
.preview-controls label {display:grid;gap:.25rem}
.preview-controls {justify-content:start;margin-block:1rem}
.preview-surface {min-width:0;background:var(--public-background);color:var(--public-text)}
.layout-preview::backdrop {background:rgb(0 0 0 / 55%)}
</style>
