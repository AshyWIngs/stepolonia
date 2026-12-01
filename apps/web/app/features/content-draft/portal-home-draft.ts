import type { components } from '@stepolonia/sdk'
import type { EditableDraft, EditorField, EditorMetadata } from '~/utils/admin-content'
import { ownValue } from '~/utils/draft-edit-buffer'
import { homeSectionOrder, homeSectionOrders, type HomeSection, type HomeSectionOrder } from '~/utils/portal-home'

export interface PortalHomeDraftIntro {
  title: string
  body: string
}

export interface PortalHomePreviewData {
  intro: PortalHomeDraftIntro
  layout?: { sections: HomeSection[], order: HomeSectionOrder }
  language: components['schemas']['Language']
  catalog: Pick<components['schemas']['Publication'], 'language' | 'messages'>
  accent: string
}

export function portalHomeOrderField(fields: readonly EditorField[]) {
  return fields.find(field => {
    const codes = field.config.codes
    return field.key === 'home_sections_order' && field.kind === 'enum' && field.scope === 'localized' &&
      field.visibility === 'public' && !field.required && codes?.length === homeSectionOrders.length &&
      homeSectionOrders.every(order => codes.includes(order))
  })
}

export function portalHomeDraftOrder(draft: EditableDraft, metadata: EditorMetadata, language: string) {
  const field = portalHomeOrderField(metadata.fields)
  if (!field) return
  const values = ownValue(draft.locales, language)?.values
  return homeSectionOrder(ownValue(values, field.key))
}

export function portalHomeDraftIntro(draft: EditableDraft | undefined, metadata: EditorMetadata | undefined, language: string): PortalHomeDraftIntro | undefined {
  const publicFields = metadata?.fields.filter(field => field.scope === 'localized' && field.visibility === 'public') ?? []
  if (!publicFields.some(field => field.key === 'title' && field.kind === 'string') ||
    !publicFields.some(field => field.key === 'body' && field.kind === 'markdown')) return
  const values = ownValue(draft?.locales, language)?.values
  const title = ownValue(values, 'title')
  const body = ownValue(values, 'body')
  if (typeof title !== 'string' || typeof body !== 'string') return
  return { title, body }
}
