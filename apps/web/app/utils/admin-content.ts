import type { CollectionIdentity } from './collection-label'
import { isManagedImage } from './markdown-urls'
import { AdminContentError, administrationRequest, checkedAdministrationResponse } from './admin-request'
import type { HomeSectionName } from './portal-home'
import type { PublicationFilters } from './publication-filters'

export function publicationOutcomeUnknown(error: unknown) {
  return !(error instanceof AdminContentError) || error.status >= 500 || error.status === 408
}

export interface CollectionChoice extends CollectionIdentity {
  type_id: string
  icon_svg?: string
  schema_no: string
  can_create: boolean
}

interface ContentPage<T> {
  items: T[]
  next_offset: number | null
}

export interface DraftSummary {
  author_login?: string
  item_id: string
  type_id: string
  schema_no: string
  version: string
  titles?: Record<string, string>
  published_locales?: string[]
  published_translations?: Record<string, { published_at: string, publisher_login?: string }>
  publication_id?: string
}

export interface DraftDisplayTitle {
  language: string
  text: string
}

export interface DraftRelation {
  field_id: string
  locale: string
  target_type_id: string
  target_item_id: string
}

export interface EditableDraft extends DraftSummary {
  shared: Record<string, Scalar>
  shared_ready_seq: string | null
  locales: Record<string, { values: Record<string, Scalar>, ready: object | null } | undefined>
  relations: DraftRelation[]
}

export type Scalar = string | boolean
export type FieldKind = 'string' | 'text' | 'markdown' | 'enum' | 'integer' | 'decimal' | 'datetime' | 'boolean' | 'relation'

export interface EditorField {
  field_id: string
  key: string
  kind: FieldKind
  scope: 'shared' | 'localized'
  visibility: 'public' | 'private'
  required: boolean
  editable: boolean
  relation_target?: string
  config: { min_length?: number, max_length?: number, min?: string, max?: string, codes?: string[], slug?: boolean }
  display_labels: Record<string, { label?: string, help?: string }>
}

export interface EditorMetadata {
  is_author: boolean
  author_login?: string
  public_author_enabled: boolean
  anonymous_locales: string[]
  item_id: string
  schema_no: string
  current_schema_no: string
  version: string
  fields: EditorField[]
  actions: { shared_ready: boolean, ready: boolean, publish: boolean, unpublish: boolean, adopt: boolean }
  published: { language: string, canonical_url: string, published_at: string, publisher_login?: string }[]
  ready_locales: string[]
  home_curation_locks?: Record<string, HomeSectionName[]>
}

interface ScalarPatch {
  values?: Record<string, { kind: FieldKind, value: Scalar }>
  unset?: string[]
}

export interface ContentPatch {
  anonymous_by_locale?: Record<string, boolean>
  shared?: NonNullable<ScalarPatch['values']>
  unset_shared?: string[]
  locales?: Record<string, ScalarPatch>
  relation_changes?: { field_id: string, locale?: string, target_item_id?: string }[]
}

export type DraftCommand = 'ready-shared' | 'ready' | 'publish' | 'unpublish' | 'adopt-schema'

const collectionsPath = '/api/v1/admin/content-types'
const contentPrefix = '/api/v1/admin/content'
export const portalHomeTypeKey = 'portal_home'

function collectionPath(type: string) {
  return `${contentPrefix}/${encodeURIComponent(type)}`
}

function draftPath(type: string, itemID: string) {
  return `${collectionPath(type)}/${encodeURIComponent(itemID)}`
}

interface ImageUploadTarget {
  type: string
  itemID: string
  fieldID: string
  locale: string
  revision: Pick<EditableDraft, 'schema_no' | 'version'>
  csrf: string
}

export async function uploadContentImage(target: ImageUploadTarget, file: File, signal: AbortSignal) {
  const { type, itemID, fieldID, locale, revision, csrf } = target
  const headers = {
    'Content-Type': file.type,
    'X-CSRF-Token': csrf,
    'X-Expected-Version': revision.version,
    'X-Schema-No': revision.schema_no,
    ...(locale ? { 'X-Content-Language': locale } : {}),
  }
  const path = `${draftPath(type, itemID)}/images/${encodeURIComponent(fieldID)}`
  const response = await checkedAdministrationResponse(path, {
    method: 'POST', headers, body: file, signal: AbortSignal.any([signal, AbortSignal.timeout(15000)]),
    credentials: 'same-origin', cache: 'no-store', redirect: 'error', referrerPolicy: 'same-origin',
  })
  const body: unknown = await response.json()
  if (typeof body !== 'object' || !body || !('url' in body) || typeof body.url !== 'string' ||
    !isManagedImage(body.url)) throw new AdminContentError(503)
  return body.url
}

export function listCollections(offset = 0) {
  return administrationRequest<ContentPage<CollectionChoice>>(`${collectionsPath}?offset=${offset}`)
}

export function listDrafts(type: string, offset = 0, filters: PublicationFilters = {}) {
  const params = new URLSearchParams({ offset: String(offset) })
  for (const [key, value] of Object.entries(filters)) {
    if (value) params.set(key, value)
  }
  return administrationRequest<ContentPage<DraftSummary>>(`${collectionPath(type)}?${params.toString()}`)
}

export async function readPortalHomeItem(): Promise<string | undefined> {
  try {
    const result = await administrationRequest<{ item_id: string }>('/api/v1/admin/portal-home')
    return result.item_id
  }
  catch (error: unknown) {
    if (error instanceof AdminContentError && error.status === 404) return
    throw error
  }
}

export function findRelationDrafts(type: string, filter: { q: string } | { item_id: string }, offset = 0) {
  const params = new URLSearchParams({ ...filter, offset: String(offset) })
  return administrationRequest<ContentPage<DraftSummary>>(`${collectionPath(type)}?${params.toString()}`)
}

export function createDraft(type: string, schemaNo: string, csrf: string) {
  return administrationRequest<DraftSummary>(collectionPath(type), csrf, 'POST', { schema_no: schemaNo })
}

export async function readDraft(type: string, itemID: string) {
  const path = draftPath(type, itemID)
  const [draft, metadata] = await Promise.all([
    administrationRequest<EditableDraft>(path),
    administrationRequest<EditorMetadata>(`${path}/schema`),
  ])
  if (draft.item_id !== itemID || metadata.item_id !== itemID || draft.schema_no !== metadata.schema_no || draft.version !== metadata.version) {
    throw new AdminContentError(409)
  }
  return { draft, metadata }
}

export function saveDraft(type: string, draft: EditableDraft, csrf: string, patch: ContentPatch) {
  return administrationRequest<EditableDraft>(draftPath(type, draft.item_id), csrf, 'PATCH', {
    expected_version: draft.version,
    schema_no: draft.schema_no,
    ...patch,
  })
}

export function commandDraft(
  type: string,
  draft: DraftSummary,
  action: DraftCommand,
  csrf: string,
  input: { locale?: string, intended_locales?: string[], schema_no?: string, allocate_slug?: boolean, anonymous_by_locale?: Record<string, boolean> } = {},
) {
  return administrationRequest<DraftSummary>(`${draftPath(type, draft.item_id)}/${action}`, csrf, 'POST', {
    expected_version: draft.version,
    schema_no: draft.schema_no,
    ...input,
  })
}

export interface RegistryField {
  key: string
  kind: FieldKind
  scope: EditorField['scope']
  visibility: EditorField['visibility']
  required: boolean
  target_type_id?: string
  config?: EditorField['config']
  display_labels?: EditorField['display_labels']
}

export interface RegistryRenderer {
  type_key: string
  route_namespace: string
  available: boolean
  fields: RegistryField[]
}

export interface RegistryCollection extends CollectionIdentity {
  type_id: string
  icon_svg?: string
  enabled: boolean
}

export type PublicationFieldSettings = Record<'author' | 'date', { enabled: boolean, labels: Record<string, string> }>

export interface ManagedCollection extends RegistryCollection {
  publication_fields: PublicationFieldSettings
  route_namespace: string
  icon_version: string
  version: string
  schema_no: string
  fields: (RegistryField & { field_id: string, label_version: string })[]
  applied_access?: {
    role_id: string
    grants: { operation: string, object_scope?: string, field_ids?: string[] }[]
  }
}

function registryPath(type: string) {
  return `${collectionsPath}/${encodeURIComponent(type)}`
}

export function listRegistryRenderers() {
  return administrationRequest<{ items: RegistryRenderer[], collections: (RegistryCollection & { can_extend_field_access: boolean })[], can_initialize_access: boolean }>(`${collectionsPath}/renderers`)
}

export function readManagedCollection(type: string) {
  return administrationRequest<ManagedCollection>(registryPath(type))
}

export function createCollection(renderer: RegistryRenderer, fields: RegistryField[], initialize: boolean, csrf: string, metadata?: { type_key?: string, display_name?: string, display_names?: Record<string, string>, icon_svg?: string }) {
  return administrationRequest<ManagedCollection>(collectionsPath, csrf, 'POST', {
    route_namespace: renderer.route_namespace,
    ...metadata,
    initial_access: initialize,
    fields,
  })
}

interface FieldLabelUpdate {
  key: string
  expected_version: string
  display_labels: NonNullable<RegistryField['display_labels']>
}

export function changeCollectionFields(collection: ManagedCollection, add: RegistryField[], labels: FieldLabelUpdate[], initialize: boolean, csrf: string, publicationFields?: PublicationFieldSettings) {
  return administrationRequest<ManagedCollection>(`${registryPath(collection.type_key)}/fields`, csrf, 'POST', {
    publication_fields: publicationFields,
    expected_version: publicationFields ? collection.version : undefined,
    expected_schema_no: add.length ? collection.schema_no : undefined,
    add: add.length ? add : undefined,
    labels: labels.length ? labels : undefined,
    initialize_new_field_access: add.length && initialize ? true : undefined,
  })
}

export function saveCollectionNames(collection: ManagedCollection, name: string, names: Record<string, string>, csrf: string) {
  return administrationRequest<ManagedCollection>(`${registryPath(collection.type_key)}/names`, csrf, 'POST', {
    expected_version: collection.version, display_name: name, display_names: names,
  })
}

export function saveCollectionIcon(collection: ManagedCollection, svg: string, csrf: string) {
  return administrationRequest<{ previous_version: string, version: string, icon_svg: string, icon_version: string }>(
    `${registryPath(collection.type_key)}/icon`, csrf, 'POST', { expected_version: collection.icon_version, icon_svg: svg },
  )
}


export function setCollectionAvailability(collection: ManagedCollection, enabled: boolean, csrf: string) {
  return administrationRequest<ManagedCollection>(`${registryPath(collection.type_key)}/availability`, csrf, 'PATCH', {
    expected_version: collection.version,
    enabled,
  })
}
