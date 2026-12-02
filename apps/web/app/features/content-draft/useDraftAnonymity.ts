import { computed, ref, watch, type Ref } from 'vue'
import type { EditorMetadata, ContentPatch } from '~/utils/admin-content'

export function useDraftAnonymity(metadata: Ref<EditorMetadata | undefined>) {
  const editing = ref<string[]>([])
  const overrides = ref<Record<string, boolean>>({})
  const publishing = computed({
    get() {
      const hidden = new Set(metadata.value?.anonymous_locales ?? [])
      for (const [code, anonymous] of Object.entries(overrides.value)) {
        if (anonymous || cannotReveal(code)) hidden.add(code)
        else hidden.delete(code)
      }
      return [...hidden]
    },
    set(selected: string[]) {
      const previous = publishing.value
      for (const code of new Set([...previous, ...selected])) {
        if (selected.includes(code) !== previous.includes(code)) overrides.value[code] = selected.includes(code)
      }
    },
  })
  function resetPublicationChoices() { overrides.value = {} }
  function publicationChoices(locales: string[]) {
    return Object.fromEntries(Object.entries(overrides.value).filter(([code, anonymous]) =>
      locales.includes(code) && (anonymous || !cannotReveal(code))))
  }
  watch(metadata, (value) => {
    editing.value = [...(value?.anonymous_locales ?? [])]
    resetPublicationChoices()
  }, { flush: 'sync' })

  const changes = computed(() => {
    const saved = metadata.value?.anonymous_locales ?? []
    return [...new Set([...saved, ...editing.value])].filter(code => saved.includes(code) !== editing.value.includes(code))
  })

  function withAnonymity(patch: ContentPatch) {
    if (changes.value.length) {
      patch.anonymous_by_locale = Object.fromEntries(changes.value.map(code => [code, editing.value.includes(code)]))
      patch.locales ??= {}
      for (const code of changes.value) patch.locales[code] ??= {}
    }
    return patch
  }

  function saved() {
    if (changes.value.length && metadata.value) {
      metadata.value = { ...metadata.value, anonymous_locales: [...editing.value] }
    }
  }
  async function preservePublicationChoices(refresh: () => Promise<void>) {
    const staged = { ...overrides.value }
    await refresh()
    overrides.value = staged
  }
  function cannotReveal(code: string) {
    return !metadata.value?.is_author && metadata.value?.anonymous_locales.includes(code) === true
  }
  return { editing, publishing, changed: computed(() => changes.value.length > 0), withAnonymity, saved, cannotReveal, preservePublicationChoices, resetPublicationChoices, publicationChoices }
}
