import type { EditableDraft, EditorField, EditorMetadata, Scalar } from '~/utils/admin-content'
import { ownValue, savedFieldValue } from '~/utils/draft-edit-buffer'
import { defaultHomeCardCount, maxHomeCardCount, type HomeSectionName } from '~/utils/portal-home'

export const homePinLimit = 3
export const homeCurationSections = ['events', 'articles'] as const

const fieldsBySection = {
  articles: { type: 'article', count: 'home_articles_count', mode: 'home_articles_mode', slots: ['home_article_1', 'home_article_2', 'home_article_3'] },
  events: { type: 'event', count: 'home_events_count', mode: 'home_events_mode', slots: ['home_event_1', 'home_event_2', 'home_event_3'] },
} as const

export interface HomeCurationGroup {
  section: HomeSectionName
  mode: EditorField
  slots: EditorField[]
}

export function isHomeCurationField(key: string) {
  return homeCurationSections.some(section => {
    const { mode, slots, count } = fieldsBySection[section]
    return key === count || key === mode || slots.some(slot => slot === key)
  })
}

function isPublicLocalizedOptional(field: EditorField) {
  return field.scope === 'localized' && field.visibility === 'public' && !field.required
}

export function homeCardCountField(fields: EditorField[], section: HomeSectionName) {
  return fields.find(field => field.key === fieldsBySection[section].count && isPublicLocalizedOptional(field) &&
    field.kind === 'integer' && field.config.min === '1' && field.config.max === String(maxHomeCardCount))
}

export function homeCardCount(value: Scalar | undefined) {
  const count = typeof value === 'string' ? Number(value) : NaN
  return Number.isInteger(count) && count >= 1 && count <= maxHomeCardCount ? count : defaultHomeCardCount
}

export function savedCardCounts(draft: EditableDraft, metadata: EditorMetadata, language: string) {
  const count = (section: HomeSectionName) => {
    const field = homeCardCountField(metadata.fields, section)
    return homeCardCount(field && savedFieldValue(draft, field, language))
  }
  return { events: count('events'), articles: count('articles') }
}

export function readHomeCurationGroup(fields: EditorField[], section: HomeSectionName): HomeCurationGroup | undefined {
  const spec = fieldsBySection[section]
  const available = fields.filter(isPublicLocalizedOptional)
  const mode = available.find(field => field.key === spec.mode && field.kind === 'enum' &&
    field.config.codes?.length === 2 && field.config.codes.includes('latest') && field.config.codes.includes('manual'))
  const slots = spec.slots.map(slot => available.find(field => field.key === slot && field.kind === 'relation' &&
    (!field.relation_target || field.relation_target === spec.type)))
  if (mode && slots.every(slot => slot !== undefined)) return { section, mode, slots }
}

export function canEditHomeCuration(group: HomeCurationGroup) {
  return group.mode.editable && group.slots.every(slot => slot.editable)
}

export function isHomeCurationLocked(metadata: EditorMetadata | undefined, language: string, section: HomeSectionName) {
  return ownValue(metadata?.home_curation_locks, language)?.includes(section) ?? false
}

export function readHomeCurationSelection(group: HomeCurationGroup, value: (field: EditorField) => Scalar | undefined): string[] {
  if (value(group.mode) !== 'manual') return []
  return group.slots.map(value).filter((id): id is string => typeof id === 'string' && !!id)
}

export function savedHomeCurationSelection(draft: EditableDraft, group: HomeCurationGroup, language: string) {
  return readHomeCurationSelection(group, field => savedFieldValue(draft, field, language))
}
