import { computed, ref } from 'vue'
import { saveCollectionNames, type ManagedCollection } from '~/utils/admin-content'
import { changedLocales } from './registry-localized-text'

export function useRegistryNames() {
  const name = ref('')
  const translations = ref<Record<string, string>>({})
  const baseline = ref<ManagedCollection>()
  const baseChanged = computed(() => name.value !== (baseline.value?.display_name ?? ''))
  const languagesChanged = computed(() => changedLocales(translations.value, baseline.value?.display_names ?? {}))
  const dirty = computed(() => baseChanged.value || languagesChanged.value.length > 0)
  const conflict = ref(false)
  function reset(value?: ManagedCollection) {
    baseline.value = value
    name.value = value?.display_name ?? ''
    translations.value = { ...value?.display_names }
    conflict.value = false
  }
  function accept(value: ManagedCollection) {
    if (!dirty.value) reset(value)
    else if (baseline.value?.display_name !== value.display_name ||
      changedLocales(baseline.value?.display_names ?? {}, value.display_names ?? {}).length > 0) conflict.value = true
  }
  async function save(current: ManagedCollection, csrf: string) {
    const result = await saveCollectionNames(current, name.value.trim(),
      Object.fromEntries(Object.entries(translations.value).map(([key, value]) => [key, value.trim()]).filter(([, value]) => value)), csrf)
    reset(result)
    return result
  }
  return { name, translations, dirty, baseChanged, languagesChanged, conflict, reset, accept, save }
}
