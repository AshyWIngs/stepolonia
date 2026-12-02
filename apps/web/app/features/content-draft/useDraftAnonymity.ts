import { computed, ref, watch, type Ref } from 'vue'
import type { EditorMetadata, ContentPatch } from '~/utils/admin-content'

export function useDraftAnonymity(metadata: Ref<EditorMetadata | undefined>) {
  const editing = ref<string[]>([])
  const publishing = ref<string[]>([])
  watch(metadata, (value) => {
    editing.value = [...(value?.anonymous_locales ?? [])]
    publishing.value = [...editing.value]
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
    const hidden = publishing.value
    await refresh()
    publishing.value = [...new Set([...hidden, ...publishing.value])]
  }
  function cannotReveal(code: string) {
    return !metadata.value?.is_author && metadata.value?.anonymous_locales.includes(code) === true
  }
  return { editing, publishing, changed: computed(() => changes.value.length > 0), withAnonymity, saved, cannotReveal, preservePublicationChoices }
}
