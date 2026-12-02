import { computed, ref } from 'vue'
import { changeCollectionFields, type ManagedCollection, type PublicationFieldSettings, type RegistryField } from '~/utils/admin-content'
import type { FieldInputDraft } from './registry-field-input'
import { ownValue } from '~/utils/draft-edit-buffer'

interface BuilderRow {
  id: number
  field: RegistryField
  locked: boolean
  draft: FieldInputDraft
  originalLabels?: NonNullable<RegistryField['display_labels']>
}

function changedLocales({ field, originalLabels }: BuilderRow) {
  const current = field.display_labels
  if (current === originalLabels) return []
  const locales = new Set([...Object.keys(current ?? {}), ...Object.keys(originalLabels ?? {})])
  return [...locales].filter(locale => {
    const original = ownValue(originalLabels, locale)
    const edited = ownValue(current, locale)
    return original?.label !== edited?.label || original?.help !== edited?.help
  })
}

export function useRegistryFields() {
  const rows = ref<BuilderRow[]>([])
  const initialize = ref(false)
  let fieldSnapshot: RegistryField | undefined
  let draftSnapshot: FieldInputDraft = {}
  let nextRowID = 0

  const hasNewFields = computed(() => rows.value.some(row => !row.locked))
  const visibleRows = computed(() => rows.value.filter(({ field }) =>
    field.key !== 'slug' || field.config?.slug !== true,
  ))
  const changes = computed(() => rows.value.flatMap(row => {
    const locales = changedLocales(row)
    return !row.locked || locales.length ? [{ id: row.id, field: row.field, added: !row.locked, locales }] : []
  }))
  const dirty = computed(() => initialize.value || changes.value.length > 0)

  function replace(list: RegistryField[], keepDetails = false) {
    const previousIDs = new Map(keepDetails ? rows.value.map(row => [row.field.key, row.id]) : [])
    rows.value = list.map(field => ({
      id: previousIDs.get(field.key) ?? nextRowID++,
      locked: true,
      draft: {},
      originalLabels: field.display_labels,
      field: {
        key: field.key,
        kind: field.kind,
        scope: field.scope,
        visibility: field.visibility,
        required: field.required,
        target_type_id: field.target_type_id,
        config: field.config,
        display_labels: field.display_labels,
      },
    }))
    initialize.value = false
  }

  function add() {
    const id = nextRowID++
    rows.value.push({ id, locked: false, draft: {}, field: { key: '', kind: 'string', scope: 'localized', visibility: 'private', required: false } })
    return id
  }

  function remove(id: number, existingCollection: boolean) {
    rows.value = rows.value.filter(row => row.id !== id)
    if (existingCollection && !hasNewFields.value) initialize.value = false
  }

  function rememberField(field?: RegistryField) {
    fieldSnapshot = field ? { ...field } : undefined
    draftSnapshot = { ...rows.value.find(row => row.field === field)?.draft }
  }

  function fieldChanged(field: RegistryField) {
    return !fieldSnapshot || JSON.stringify(field) !== JSON.stringify(fieldSnapshot)
  }

  function discardField(row: BuilderRow, existingCollection: boolean) {
    if (fieldSnapshot) {
      row.field = fieldSnapshot
      row.draft = draftSnapshot
    }
    else remove(row.id, existingCollection)
  }

  function saveChanges(current: ManagedCollection, csrf: string, publicationFields?: PublicationFieldSettings) {
    const additions = rows.value.filter(row => !row.locked).map(row => row.field)
    const labels = new Map(rows.value.filter(row => row.locked && changedLocales(row).length > 0).map(row => [row.field.key, row.field.display_labels]))
    const updates = current.fields.filter(field => labels.has(field.key)).map(field => ({
      key: field.key,
      expected_version: field.label_version,
      display_labels: labels.get(field.key) ?? {},
    }))
    return changeCollectionFields(current, additions, updates, initialize.value, csrf, publicationFields)
  }

  return { rows, initialize, hasNewFields, visibleRows, dirty, changes, replace, add, remove, saveChanges, rememberField, fieldChanged, discardField }
}
