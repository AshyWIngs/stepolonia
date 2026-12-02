import type { RegistryField } from '~/utils/admin-content'
import { suggestSlug, type SlugRule } from '~/utils/slug-suggestion'

export interface FieldInputDraft {
  manualKey?: boolean
  keyLocale?: string
  enumText?: string
  relationTarget?: string
}

const identifierPattern = /^[a-z][a-z0-9_]{0,63}$/u
const maxIdentifierLength = 64
const maxVariants = 128
const maxLabelValueBytes = 4096
const maxFieldJSONBytes = 8192
const utf8 = new TextEncoder()

function storedJSONBytes(value: object) {
  // Both field columns constrain jsonb text, which includes spaces after separators.
  const spaced = JSON.stringify(value, null, 1).replaceAll(/,\n */gu, ', ').replaceAll(/\n */gu, '')
  return utf8.encode(spaced).length
}

export function suggestFieldKey(label: string, locale: string, rules: SlugRule[], used: readonly string[]) {
  const slug = suggestSlug(label, locale, rules, maxIdentifierLength)
  if (!slug) return ''
  const base = (/^[a-z]/u.test(slug) ? slug : `field-${slug}`).replaceAll('-', '_').slice(0, maxIdentifierLength)
  let candidate = base
  let suffix = 2
  while (used.includes(candidate)) {
    const ordinal = `_${suffix}`
    candidate = base.slice(0, maxIdentifierLength - ordinal.length) + ordinal
    suffix++
  }
  return candidate
}

export function fieldKeyError(key: string, used: readonly string[]) {
  if (!identifierPattern.test(key)) return 'admin.registry_key_format'
  if (used.includes(key)) return 'admin.registry_key_duplicate'
  return ''
}

export function parseEnumCodes(input: string) {
  return input.split(',').map(code => code.trim())
}

export function enumInputError(input: string) {
  const codes = parseEnumCodes(input)
  if (codes.length > maxVariants) return { key: 'admin.registry_codes_limit' }
  const seen = new Set<string>()
  for (const code of codes) {
    if (!code) return { key: 'admin.registry_codes_empty' }
    if (!identifierPattern.test(code)) return { key: 'admin.registry_code_invalid', code }
    if (seen.has(code)) return { key: 'admin.registry_code_duplicate', code }
    seen.add(code)
  }
  if (storedJSONBytes({ codes }) > maxFieldJSONBytes) return { key: 'admin.registry_codes_bytes' }
}

export function fieldTranslationError(labels: RegistryField['display_labels']) {
  if (!labels) return
  for (const [locale, values] of Object.entries(labels)) {
    const inputs = [['label', values.label ?? ''], ['help', values.help ?? '']] as const
    for (const [part, value] of inputs) {
      if (/[<>]/u.test(value) || value.includes('\0')) return { key: 'admin.registry_plain_text', part, locale }
      if (utf8.encode(value).length > maxLabelValueBytes) return { key: 'admin.registry_translation_bytes', part, locale }
    }
  }
  if (storedJSONBytes(labels) > maxFieldJSONBytes) {
    return { key: 'admin.registry_translations_bytes', part: 'label' as const }
  }
}
