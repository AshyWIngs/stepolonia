import { ownValue } from '~/utils/draft-edit-buffer'

export function changedLocales(current: Record<string, string>, saved: Record<string, string>) {
  return [...new Set([...Object.keys(current), ...Object.keys(saved)])]
    .filter(language => ownValue(current, language) !== ownValue(saved, language))
}

export function updateTranslation(current: Record<string, string>, language: string, value: string) {
  const entries = new Map(Object.entries(current))
  if (value) entries.set(language, value)
  else entries.delete(language)
  return Object.fromEntries(entries)
}
