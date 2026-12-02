import { computed, ref, watch, type Ref } from 'vue'
import type { EditorMetadata, ContentPatch } from '~/utils/admin-content'

export function useDraftAnonymity(metadata: Ref<EditorMetadata | undefined>) {
  const editing = ref<string[]>([])
  const overrides = ref(new Map<string, boolean>())
  const publishing = computed({
    get() {
      const hidden = new Set(metadata.value?.anonymous_locales ?? [])
      for (const [code, anonymous] of overrides.value) {
        if (anonymous || cannotReveal(code)) hidden.add(code)
        else hidden.delete(code)
      }
      return [...hidden]
    },
    set(selected: string[]) {
      const previous = publishing.value
      for (const code of new Set([...previous, ...selected])) {
        const anonymous = selected.includes(code)
        if (anonymous !== previous.includes(code)) overrides.value.set(code, anonymous)
      }
    },
  })
  function resetPublicationChoices() { overrides.value.clear() }
  function publicationChoices(locales: string[]) {
    return Object.fromEntries([...overrides.value].filter(([code, anonymous]) =>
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
      patch.locales = { ...Object.fromEntries(changes.value.map(code => [code, {}])), ...patch.locales }
    }
    return patch
  }

  function saved() {
    if (changes.value.length && metadata.value) {
      metadata.value = { ...metadata.value, anonymous_locales: [...editing.value] }
    }
  }
  async function preservePublicationChoices(refresh: () => Promise<void>) {
    const staged = new Map(overrides.value)
    await refresh()
    overrides.value = staged
  }
  function cannotReveal(code: string) {
    return !metadata.value?.is_author && metadata.value?.anonymous_locales.includes(code) === true
  }
  return { editing, publishing, changed: computed(() => changes.value.length > 0), withAnonymity, saved, cannotReveal, preservePublicationChoices, resetPublicationChoices, publicationChoices }
}
