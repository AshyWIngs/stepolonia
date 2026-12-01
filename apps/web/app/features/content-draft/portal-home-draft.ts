import type { EditableDraft, EditorMetadata } from '~/utils/admin-content'
import { ownValue } from '~/utils/draft-edit-buffer'

export interface PortalHomeDraftIntro {
  title: string
  body: string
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
