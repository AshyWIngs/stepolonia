import type { ManagedCollection } from '~/utils/admin-content'
import { administrationRequest } from '~/utils/admin-request'

export type PresentationView = 'detail' | 'card' | 'list'
export type BlockKind = 'field' | 'heading' | 'feed' | 'image' | 'link' | 'results'
export interface PresentationBlock {
  id: string
  kind: BlockKind
  field_id?: string
  label_field_id?: string
  captions?: Record<string, string>
  source_type_id?: string
  pin_field_ids?: string[]
  limit_field_id?: string
  mode_field_id?: string
  destination_field_id?: string
  order?: 'oldest' | 'newest'
  limit?: number
  format?: 'date'
  tone?: 'eyebrow' | 'lead' | 'prose' | 'primary' | 'secondary'
  card_style?: 'grid' | 'compact'
  omit_if_field_id?: string
  fill_from_feed?: boolean
}
export interface PresentationSection {
  id: string
  layout: 'flow' | 'columns' | 'feature'
  blocks: PresentationBlock[]
}
export interface LayoutIdentity {
  view: PresentationView
  variant: string
  language: string
}
export interface LayoutBase {
  variant: string
  language: string
  version: string
}
export interface LayoutRevision extends LayoutIdentity {
  version: string
  inherited?: boolean
  recent_versions?: string[]
  published_sections?: PresentationSection[]
  published_version: string
  sections: PresentationSection[]
}

export function layoutKey(value: LayoutIdentity) {
  return JSON.stringify([value.view, value.variant, value.language])
}

export function defaultSections(collection: ManagedCollection, view: PresentationView): PresentationSection[] {
  if (view === 'list') return [{ id: crypto.randomUUID(), layout: 'flow', blocks: [{ id: crypto.randomUUID(), kind: 'results' }] }]
  const fields = collection.fields.filter(field => field.visibility === 'public' && !field.public_hidden && !field.config?.slug && field.kind !== 'relations')
  const blocks: PresentationBlock[] = fields.filter(field => view === 'detail' || field.kind !== 'markdown')
    .map(field => ({ id: crypto.randomUUID(), kind: field.key === 'title' && field.kind === 'string' ? 'heading' : 'field', field_id: field.field_id }))
  return [{ id: crypto.randomUUID(), layout: 'flow', blocks }]
}

export function readLayouts(key: string) {
  return administrationRequest<{ items: LayoutRevision[] }>(layoutPath(key))
}

export function writeLayout(key: string, csrf: string, action: 'save' | 'publish', identity: LayoutIdentity, version: string, sections?: PresentationSection[], promotion?: { restore_version?: string, inherit?: boolean }, base?: LayoutBase) {
  const { view, variant, language } = identity
  return administrationRequest<LayoutRevision>(`${layoutPath(key)}/${action}`, csrf, 'POST', {
    view, variant, language, expected_version: version, sections, base: action === 'save' ? base : undefined, ...promotion,
  })
}

function layoutPath(key: string) {
  return `/api/v1/admin/content-types/${encodeURIComponent(key)}/presentations`
}

export function copySections(sections: PresentationSection[]): PresentationSection[] {
  return sections.map(section => ({ ...section, blocks: section.blocks.map(block =>
    ({ ...block, ...(block.captions && { captions: { ...block.captions } }), ...(block.pin_field_ids && { pin_field_ids: [...block.pin_field_ids] }) })) }))
}

// The destination is the block to insert before, or the end of the target section.
export function moveBlock(sections: PresentationSection[], id: string, sectionID: string, before?: string) {
  const source = sections.find(section => section.blocks.some(block => block.id === id))
  const target = sections.find(section => section.id === sectionID)
  if (!source || !target || id === before) return
  const index = source.blocks.findIndex(block => block.id === id)
  const block = source.blocks[index]!
  source.blocks.splice(index, 1)
  const destination = target.blocks.findIndex(entry => entry.id === before)
  target.blocks.splice(destination < 0 ? target.blocks.length : destination, 0, block)
}
