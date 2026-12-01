import type { EditableDraft, EditorField, EditorMetadata, Scalar } from '~/utils/admin-content'
import { ownValue, savedFieldValue } from '~/utils/draft-edit-buffer'
import type { HomeSectionName } from '~/utils/portal-home'

export const homeCurationLimit = 3
export const homeCurationSections = ['events', 'articles'] as const
type Mode = 'latest' | 'manual'

const fieldsBySection = {
  articles: { type: 'article', mode: 'home_articles_mode', slots: ['home_article_1', 'home_article_2', 'home_article_3'] },
  events: { type: 'event', mode: 'home_events_mode', slots: ['home_event_1', 'home_event_2', 'home_event_3'] },
} as const

export interface HomeCurationGroup {
  section: HomeSectionName
  mode: EditorField
  slots: EditorField[]
}

export interface HomeCurationSelection {
  mode: Mode
  items: string[]
}

export function isHomeCurationField(key: string) {
  return homeCurationSections.some(section => {
    const { mode, slots } = fieldsBySection[section]
    return key === mode || slots.some(slot => slot === key)
  })
}

function isPublicLocalizedOptional(field: EditorField) {
  return field.scope === 'localized' && field.visibility === 'public' && !field.required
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

export function readHomeCurationSelection(group: HomeCurationGroup, value: (field: EditorField) => Scalar | undefined): HomeCurationSelection {
  if (value(group.mode) !== 'manual') return { mode: 'latest', items: [] }
  return { mode: 'manual', items: group.slots.map(value).filter((id): id is string => typeof id === 'string' && !!id) }
}

export function savedHomeCurationSelection(draft: EditableDraft, group: HomeCurationGroup, language: string) {
  return readHomeCurationSelection(group, field => savedFieldValue(draft, field, language))
}
