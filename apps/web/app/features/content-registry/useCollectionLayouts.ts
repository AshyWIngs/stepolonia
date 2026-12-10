import { computed, onMounted, ref, watch } from 'vue'
import type { ManagedCollection } from '~/utils/admin-content'
import { AdminContentError } from '~/utils/admin-request'
import { copySections, defaultSections, layoutKey, readLayouts, writeLayout } from './collection-presentation'
import type { LayoutBase, LayoutIdentity, LayoutRevision, PresentationSection, PresentationView } from './collection-presentation'

interface Buffer {
  inherited: boolean
  base?: LayoutBase
  sections: PresentationSection[]
  baseline: string
  version: string
  published: string
  history: string[]
  undo?: PresentationSection[]
  conflict?: boolean
}

function initialBuffer(row: LayoutRevision | undefined, inherited: LayoutRevision | undefined, collection: ManagedCollection, view: PresentationView): Buffer {
  const own = row && !row.inherited ? row.sections : undefined
  const base = !own && inherited ? { variant: inherited.variant, language: inherited.language, version: inherited.published_version } : undefined
  const sections = copySections(own ?? inherited?.published_sections ?? defaultSections(collection, view))
  return {
    sections, base, inherited: own === undefined, version: row?.version ?? '0',
    published: row?.published_version ?? '0', history: row?.recent_versions ?? [], baseline: JSON.stringify(sections),
  }
}

function useLayoutBuffers(collection: () => ManagedCollection) {
  const view = ref<PresentationView>('detail')
  const language = ref('')
  const variant = ref('')
  const identity = computed<LayoutIdentity>(() => ({ view: view.value, variant: variant.value, language: language.value }))
  const key = computed(() => layoutKey(identity.value))
  const records = ref<LayoutRevision[]>([])
  const buffers = ref(new Map<string, Buffer>())
  const current = computed(() => buffers.value.get(key.value))
  const changed = (buffer: Buffer) => JSON.stringify(buffer.sections) !== buffer.baseline
  const dirty = computed(() => Boolean(current.value && changed(current.value)))
  const anyDirty = computed(() => [...buffers.value.values()].some(changed))
  const unsavedVariants = ref<string[]>([])
  const variants = computed(() => [...new Set([...unsavedVariants.value, ...records.value.filter(row => row.view === 'detail' && row.variant).map(row => row.variant)])])
  function openVariant(name: string) {
    if (!variants.value.includes(name)) unsavedVariants.value.push(name)
    variant.value = name
  }
  function inheritedRecord() {
    return [
      { ...identity.value, language: '' },
      { ...identity.value, variant: '' },
      { ...identity.value, variant: '', language: '' },
    ].filter(scope => layoutKey(scope) !== key.value)
      .map(scope => records.value.find(record => layoutKey(record) === layoutKey(scope) && record.published_sections))
      .find(record => record !== undefined)
  }
  function open() {
    if (buffers.value.has(key.value)) return
    const row = records.value.find(record => layoutKey(record) === key.value)
    const inherited = inheritedRecord()
    buffers.value.set(key.value, initialBuffer(row, inherited, collection(), view.value))
  }
  function refreshInherited() {
    for (const [id, buffer] of buffers.value) {
      if ((buffer.version === '0' || records.value.find(row => layoutKey(row) === id)?.inherited) && !changed(buffer)) buffers.value.delete(id)
    }
  }
  return { identity, key, view, language, variant, variants, openVariant, records, buffers, current, dirty, anyDirty, open, refreshInherited }
}

export function useCollectionLayouts(collection: () => ManagedCollection, csrf: () => string, sessionChanged: () => void) {
  const state = useLayoutBuffers(collection)
  const { current, key, open, records, buffers, identity } = state
  const busy = ref(false)
  const loaded = ref(false)
  const message = ref('')
  const error = ref('')
  function showError(cause: unknown) {
    if (!(cause instanceof AdminContentError)) { error.value = 'admin.unavailable'; return }
    if (cause.status === 401 || cause.code === 'csrf_failed') sessionChanged()
    const errors: Record<number, string> = { 400: 'admin.layout_invalid', 403: 'admin.access_denied', 409: 'admin.registry_conflict', 429: 'admin.limited' }
    error.value = errors[cause.status] ?? 'admin.unavailable'
    if (cause.status === 409 && current.value) current.value.conflict = true
  }
  async function read(reset = false) {
    if (busy.value) return
    busy.value = true
    error.value = ''
    try {
      const response = await readLayouts(collection().type_key)
      records.value = response.items ?? []
      if (reset) buffers.value.delete(key.value)
      loaded.value = true
      open()
    }
    catch (cause) { showError(cause) }
    finally { busy.value = false }
  }
  watch(key, () => { message.value = ''; error.value = ''; if (loaded.value) open() }, { flush: 'sync' })
  function edit(change: (sections: PresentationSection[]) => void) {
    const buffer = current.value
    if (!buffer || busy.value || !collection().enabled) return
    buffer.undo = copySections(buffer.sections)
    change(buffer.sections)
    message.value = ''
  }
  function undo() {
    const buffer = current.value
    if (buffer?.undo) { buffer.sections = buffer.undo; buffer.undo = undefined }
  }
  async function write(action: 'save' | 'publish', promotion?: { restore_version?: string, inherit?: boolean }) {
    const buffer = current.value
    if (!buffer || busy.value || buffer.conflict) return
    busy.value = true
    error.value = ''
    message.value = ''
    try {
      const row = await writeLayout(collection().type_key, csrf(), action, identity.value, buffer.version,
        action === 'save' ? buffer.sections : undefined, promotion, buffer.base)
      records.value = [...records.value.filter(record => layoutKey(record) !== key.value), row]
      buffers.value.delete(key.value)
      if (action === 'publish') state.refreshInherited()
      open()
      message.value = promotion?.inherit ? 'admin.layout_inherited' : action === 'save' ? 'admin.layout_saved' : 'admin.layout_published'
    }
    catch (cause) { showError(cause) }
    finally { busy.value = false }
  }
  onMounted(() => read())
  return { ...state, busy, loaded, message, error, read, edit, undo, write }
}
