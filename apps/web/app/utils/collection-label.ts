import { ownValue } from './draft-edit-buffer'

export interface CollectionIdentity {
  type_key: string
  display_name?: string
  display_names?: Record<string, string>
}

export function collectionDisplayName(entry: CollectionIdentity, locale: string, translate: (key: string) => string) {
  const name = ownValue(entry.display_names, locale) || entry.display_name
  if (name) return name
  const key = `admin.registry_${entry.type_key}`
  const fallback = translate(key)
  return fallback && fallback !== key ? fallback : entry.type_key
}

// Disambiguate within the caller's visible set without exposing other collections.
export function collectionChoiceNames<T extends CollectionIdentity>(entries: Iterable<T>, label: (entry: T) => string) {
  const names = new Map<string, string>()
  for (const entry of entries) names.set(entry.type_key, label(entry))
  const counts = new Map<string, number>()
  for (const name of names.values()) counts.set(name, (counts.get(name) ?? 0) + 1)
  for (const [key, name] of names) {
    if ((counts.get(name) ?? 0) > 1) names.set(key, `${name} (${key})`)
  }
  return names
}
