<script setup lang="ts">
import { AdminContentError } from '~/utils/admin-request'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { components } from '@stepolonia/sdk'
import { commandDraft, readDraft, saveDraft, uploadContentImage } from '~/utils/admin-content'
import type { DraftCommand, DraftDisplayTitle, DraftSummary, EditableDraft, EditorMetadata } from '~/utils/admin-content'
import { draftPatch, ownValue } from '~/utils/draft-edit-buffer'
import { homePath } from '~/utils/public-content'
import { useDraftAnonymity } from '~/features/content-draft/useDraftAnonymity'
import { DraftFields } from '~/features/content-draft/DraftFields'
import { portalHomeDraftIntro, portalHomeOrderField, type PortalHomePreviewData } from '~/features/content-draft/portal-home-draft'
import PortalHomeDraftPreview from '~/features/content-draft/PortalHomeDraftPreview.vue'
import PortalHomeDraftControls from '~/features/content-draft/PortalHomeDraftControls.vue'
import { isHomeCurationField } from '~/features/content-draft/home-curation'
import { usePortalHomeDraftPreview } from '~/features/content-draft/usePortalHomeDraftPreview'
import type { SlugRule } from '~/utils/slug-suggestion'

const props = defineProps<{
  typeKey: string
  itemId: string
  csrf: string
  portalHome?: boolean
  uiLanguage: string
  initialLanguage: string
  defaultLanguage: string
  slugRules: SlugRule[]
  languages: components['schemas']['Language'][]
  translate: (key: string) => string
}>()
const emit = defineEmits<{
  close: [], 'step-up': [], 'session-changed': [], 'language-changed': [locale: string], changed: [],
  'published-languages': [languages: string[] | null],
  'display-title': [title: DraftDisplayTitle | null],
  'editing-state': [state: { dirty: boolean, busy: boolean }],
}>()
const draft = ref<EditableDraft>()
const metadata = ref<EditorMetadata>()
const heading = ref<HTMLElement | null>(null)
const form = ref<HTMLFormElement | null>(null)
const publicationHeading = ref<HTMLElement | null>(null)
const saveButton = ref<HTMLButtonElement | null>(null)
const homePreviewButton = ref<HTMLButtonElement>()
const homePreview = ref<PortalHomePreviewData>()
const { load: loadHomePreview } = usePortalHomeDraftPreview()
const draftFeedback = ref<HTMLOutputElement | null>(null)
const publishButton = ref<HTMLButtonElement>()
const unpublishButton = ref<HTMLButtonElement>()
const fields = new DraftFields(draft, metadata, props)
const { edits, invalid, selectedLanguage, sharedFields, localeFields, addressField, visibleLocaleFields, hiddenLanguages, missingAddress } = fields
const selectedPublications = ref<string[]>([])
const { editing: draftAnonymity, publishing: anonymousLocales, changed: bylineChanged, withAnonymity, saved: bylineSaved, cannotReveal, preservePublicationChoices, resetPublicationChoices, publicationChoices } = useDraftAnonymity(metadata)
const confirmation = ref<'publish' | 'unpublish' | 'reload' | 'close' | 'close_assignments' | null>(null)
const reviewPublishedTranslations = ref(false)
const busy = ref(false)
const conflict = ref(false)
const feedback = ref('')
const failure = ref('')
const publicationRefreshRequired = ref(false)
const publicationPending = ref(false)
const publicationFeedback = ref(false)
const publicationResult = ref<HTMLOutputElement>()
const errorNotice = ref<HTMLElement>()
const assignmentsOpen = ref(false)
const assignmentsState = ref({ dirty: false, busy: false })
const assignmentsButton = ref<HTMLElement>()
let confirmationOpener: HTMLElement | undefined
let active = true

const titleField = computed(() => localeFields.value.find(field => field.key === 'title' && field.kind === 'string'))
const savedTitle = computed(() => {
  const locales = draft.value?.locales
  if (!locales || !titleField.value) return undefined
  const otherLanguages = Object.keys(locales).sort((left, right) => left.localeCompare(right, 'en'))
  for (const language of [selectedLanguage.value, props.uiLanguage, props.defaultLanguage, ...otherLanguages]) {
    const value = ownValue(ownValue(locales, language)?.values, 'title')
    if (typeof value === 'string' && value.trim()) return { text: value.trim(), language }
  }
  return undefined
})
watch([draft, savedTitle], ([record, title]) => {
  if (record) emit('display-title', title ?? null)
})
const publicationConfirmation = computed(() => confirmation.value === 'publish' || confirmation.value === 'unpublish')
const confirmationAction = computed(() => {
  if (publicationConfirmation.value) return `admin.content_${confirmation.value}`
  return confirmation.value === 'reload' ? 'admin.content_reload' : 'admin.discard_changes'
})
const publicLinks = computed(() => metadata.value?.published
  .filter(item => /^\/[a-z0-9-]+\/[a-z0-9-]+\/[a-z0-9-]+$/u.test(item.canonical_url))
  .map(item => props.portalHome ? { ...item, canonical_url: homePath(item.language) } : item) ?? [])
const draftDirty = computed(() => edits.value.size > 0 || bylineChanged.value)
const locked = computed(() => busy.value || conflict.value || draftDirty.value)
const outdated = computed(() => draft.value?.schema_no !== metadata.value?.current_schema_no)
const hasChanges = computed(() => draftDirty.value || assignmentsState.value.dirty)
const editorBusy = computed(() => busy.value || assignmentsState.value.busy || confirmation.value !== null || Boolean(homePreview.value))
const needsSave = computed(() => draftDirty.value || Boolean(missingAddress.value))
const homePreviewLanguage = computed(() => props.portalHome ? props.languages.find(locale => locale.code === selectedLanguage.value) : undefined)
const homePreviewSaved = computed(() => homePreviewLanguage.value && portalHomeDraftIntro(draft.value, metadata.value, homePreviewLanguage.value.code))
const homePreviewHint = computed(() => needsSave.value ? 'admin.home_preview_save' : !homePreviewSaved.value ? 'admin.home_preview_incomplete' : '')
const genericLocaleFields = computed(() => props.portalHome
  ? visibleLocaleFields.value.filter(field => !isHomeCurationField(field.key) && field !== portalHomeOrderField(localeFields.value))
  : visibleLocaleFields.value)
const genericSharedFields = computed(() => props.portalHome ? sharedFields.value.filter(field => !isHomeCurationField(field.key)) : sharedFields.value)
const canEditDraft = computed(() => metadata.value?.fields.some(field => field.editable) === true)
const hasTranslation = computed(() => fields.activeLanguage(selectedLanguage.value) && Boolean(ownValue(draft.value?.locales, selectedLanguage.value)))
const publishLanguages = computed(() => {
  const actions = metadata.value?.actions
  if (!actions?.publish || outdated.value || (!draft.value?.shared_ready_seq && !actions.shared_ready)) return []
  return props.languages.filter(language => ownValue(draft.value?.locales, language.code) && (actions.ready || localeReady(language.code)))
})
const directPublishLanguage = computed(() => {
  const languages = publishLanguages.value
  const only = languages[0]
  return languages.length === 1 && only?.code === selectedLanguage.value ? only : undefined
})
const publishedChecksMissing = computed(() => metadata.value?.actions.publish === true && reviewPublishedTranslations.value && publicLinks.value.some(item =>
  !publishLanguages.value.some(language => language.code === item.language),
))
const publicationSelectionIncomplete = computed(() => !selectedPublications.value.length ||
  (reviewPublishedTranslations.value && omitsPublishedTranslations(selectedPublications.value)),
)
const canPrepareTranslation = computed(() => {
  const actions = metadata.value?.actions
  const sharedReady = !!draft.value?.shared_ready_seq
  return !outdated.value && hasTranslation.value && !!actions?.ready && (sharedReady ? !localeReady(selectedLanguage.value) : actions.shared_ready)
})
const canPrepareShared = computed(() => !outdated.value && !draft.value?.shared_ready_seq && metadata.value?.actions.shared_ready === true &&
  (!metadata.value.actions.ready || hasTranslation.value),
)
const primaryAction = computed(() => {
  if (needsSave.value) return 'save'
  if (outdated.value) return metadata.value?.actions.adopt ? 'adopt-schema' : ''
  if (publishLanguages.value.length && !publishedChecksMissing.value) return 'publish'
  if (canPrepareTranslation.value) return 'prepare'
  if (canPrepareShared.value) return 'ready-shared'
  return ''
})

const publicationHint = computed(() => {
  if (conflict.value) return 'admin.content_conflict'
  if (needsSave.value) return 'admin.content_save_before_publication'
  if (outdated.value) return metadata.value?.actions.adopt ? 'admin.content_schema_outdated' : 'admin.content_publication_schema_access'
  if (primaryAction.value === 'publish') return reviewPublishedTranslations.value
    ? 'admin.content_publication_translations_need_checks' : 'admin.content_publication_publish_hint'
  if (primaryAction.value === 'prepare' || primaryAction.value === 'ready-shared') return 'admin.content_publication_check_hint'
  return publicationIdleHint()
})

function publicationIdleHint() {
  if (publishedChecksMissing.value) return 'admin.content_publication_await_published_checks'
  if (hasTranslation.value && draft.value?.shared_ready_seq && localeReady(selectedLanguage.value)) return 'admin.content_publication_handoff'
  if (selectedLanguage.value && !fields.activeLanguage(selectedLanguage.value)) return 'admin.content_language_disabled'
  if (!hasTranslation.value && metadata.value?.fields.some(field => field.editable && field.scope === 'localized')) return 'admin.content_publication_add_translation'
  if (metadata.value?.actions.publish) return 'admin.content_publication_await_checks'
  return 'admin.content_publication_access'
}
watch(draftDirty, (dirty) => {
  if (dirty) feedback.value = ''
})
watch([hasChanges, editorBusy], ([dirty, isBusy]) => {
  emit('editing-state', { dirty, busy: isBusy })
})

function uploadImage(fieldID: string, locale: string, file: File, signal: AbortSignal) {
  const revision = draft.value
  if (!revision || busy.value || confirmation.value) return Promise.reject(new AdminContentError(409))
  return uploadContentImage({ type: props.typeKey, itemID: props.itemId, fieldID, locale, revision, csrf: props.csrf }, file, signal)
}

function omitsPublishedTranslations(locales: string[]) {
  return publicLinks.value.some(item => !locales.includes(item.language))
}

function localeReady(code: string) {
  return metadata.value?.ready_locales.includes(code) === true && ownValue(draft.value?.locales, code)?.ready != null
}

function showError(error: unknown) {
  if (!(error instanceof AdminContentError)) {
    failure.value = 'admin.unavailable'
    return
  }
  if (error.code === 'step_up_required') {
    emit('step-up')
  }
  else if (error.status === 401 || error.code === 'csrf_failed') {
    emit('session-changed')
    failure.value = 'admin.changed'
  }
  else if (error.status === 409) {
    showCandidateConflict(error.code)
  }
  else if (error.code === 'invalid_image_reference') {
    failure.value = 'admin.rich_image_reference_invalid'
  }
  else if (error.status === 403 || error.status === 404) {
    failure.value = 'admin.access_denied'
  }
  else {
    failure.value = error.status === 400 || error.status === 413 ? 'admin.content_invalid' : 'admin.unavailable'
  }
}

function showCandidateConflict(code?: string) {
  if (code === 'schema_conflict' && outdated.value) {
    failure.value = 'admin.content_schema_outdated'
    return
  }
  if (code === 'version_conflict' || code === 'schema_conflict' || !code) {
    markPublicationStale()
    confirmation.value = null
    failure.value = 'admin.content_conflict'
    return
  }
  const hints = new Map([
    ['not_ready', 'admin.content_publication_translations_need_checks'],
    ['translation_anonymity_conflict', 'admin.translation_anonymity_conflict'],
    ['route_conflict', 'admin.content_publication_route_conflict'],
    ['locale_unavailable', 'admin.content_language_disabled'],
    ['relation_unavailable', 'admin.content_publication_relation_unavailable'],
  ])
  failure.value = hints.get(code) ?? 'admin.content_transition_failed'
}

async function refresh() {
  const result = await readDraft(props.typeKey, props.itemId)
  if (!active) return
  if (draft.value?.publication_id !== result.draft.publication_id) reviewPublishedTranslations.value = false
  draft.value = result.draft
  metadata.value = result.metadata
  publicationRefreshRequired.value = false
  emit('published-languages', result.metadata.published.map(item => item.language))
  fields.selectExistingLanguage(result.draft)
  emit('language-changed', selectedLanguage.value)
  conflict.value = false
}

function changeDraftLanguage() {
  invalid.value.clear()
  emit('language-changed', selectedLanguage.value)
}

async function openHomePreview() {
  const language = homePreviewLanguage.value
  if (!language || !draft.value || !metadata.value || !homePreviewSaved.value || editorBusy.value || needsSave.value || conflict.value) return
  const target = { typeKey: props.typeKey, itemId: props.itemId, draft: draft.value, metadata: metadata.value, language }
  await run(async () => {
    const preview = await loadHomePreview(target)
    if (active && selectedLanguage.value === language.code) homePreview.value = preview
  })
  if (active && failure.value) await nextTick(() => errorNotice.value?.focus())
}

async function closeHomePreview() {
  homePreview.value = undefined
  await nextTick()
  if (active) homePreviewButton.value?.focus({ preventScroll: true })
}

async function run(work: () => Promise<void>, inPublication = false) {
  if (busy.value) return
  busy.value = true
  publicationFeedback.value = inPublication
  feedback.value = ''
  failure.value = ''
  try { await work() }
  catch (error: unknown) { if (active) showError(error) }
  finally {
    busy.value = false
    publicationPending.value = false
  }
  if (!active || !inPublication || confirmation.value) return
  await nextTick()
  if (failure.value) errorNotice.value?.focus()
  else if (feedback.value) publicationResult.value?.focus()
}

async function closeAssignments(saved = false) {
  const previousFocus = document.activeElement
  assignmentsState.value = { dirty: false, busy: false }
  assignmentsOpen.value = false
  if (saved) await run(refresh)
  await nextTick()
  if (active && (document.activeElement === previousFocus || document.activeElement === document.body)) {
    assignmentsButton.value?.focus()
  }
}

async function save() {
  const source = draft.value
  const address = missingAddress.value
  if (!source || (!draftDirty.value && !address) || conflict.value) return
  const savingFromToolbar = document.activeElement === saveButton.value
  await run(async () => {
    const changes = [...edits.value.values()]
    if (address) changes.push(address)
    const saved = await saveDraft(props.typeKey, source, props.csrf, withAnonymity(draftPatch(changes)))
    if (!active) return
    if (publicLinks.value.length && changes.some(edit => edit.field.scope === 'shared')) reviewPublishedTranslations.value = true
    bylineSaved()
    draft.value = saved
    edits.value.clear()
    invalid.value.clear()
    feedback.value = 'admin.draft_saved'
    emit('changed')
  })
  if (!active || !savingFromToolbar || failure.value || needsSave.value) return
  await nextTick()
  if (document.activeElement === document.body || document.activeElement === saveButton.value) {
    draftFeedback.value?.focus({ preventScroll: true })
  }
}

async function checkRequired(locales: string[]) {
  const locale = locales.find(code => fields.missingFields(localeFields.value, code).length > 0)
  const missing = [...fields.missingFields(sharedFields.value, ''), ...(locale ? fields.missingFields(localeFields.value, locale) : [])]
  if (missing.length === 0) return true
  confirmation.value = null
  if (locale && selectedLanguage.value !== locale) {
    selectedLanguage.value = locale
    changeDraftLanguage()
  }
  invalid.value = new Set(missing.map(field => field.field_id))
  failure.value = 'admin.content_required_missing'
  await nextTick()
  const firstError = form.value?.querySelector<HTMLElement>('[aria-invalid="true"]:not([readonly]):not(:disabled)')
  if (firstError) firstError.focus()
  else {
    if (addressField.value && missing.includes(addressField.value)) failure.value = 'admin.content_publication_address_required'
    publicationHeading.value?.focus()
  }
  return false
}

async function recordReadiness(source: EditableDraft, locales: string[]) {
  let latest: DraftSummary = source
  if (!source.shared_ready_seq) latest = await sendCandidateCommand(latest, 'ready-shared')
  return locales.filter(code => !localeReady(code)).reduce<Promise<DraftSummary>>(async (previous, locale) => {
    return sendCandidateCommand(await previous, 'ready', { locale })
  }, Promise.resolve(latest))
}

async function sendCandidateCommand(source: DraftSummary, action: DraftCommand, input?: Parameters<typeof commandDraft>[4]) {
  if (!active) throw new AdminContentError(409)
  const receipt = await commandDraft(props.typeKey, source, action, props.csrf, input)
  if (active) emit('changed')
  if (receipt.item_id !== source.item_id || (action === 'publish' && !receipt.publication_id)) throw new AdminContentError(503)
  return receipt
}

async function reconcileCandidate() {
  // Earlier readiness commands may already be committed.
  if (active) await preservePublicationChoices(refresh).catch(() => { markPublicationStale() })
}

function publicationOutcomeUnknown(error: unknown) {
  return !(error instanceof AdminContentError) || error.status >= 500 || error.status === 408
}

function requirePublicationReload(message: 'admin.content_publication_unknown' | 'admin.content_publication_reload_links', languages: string[] | null = null) {
  confirmation.value = null
  failure.value = message
  markPublicationStale(languages)
}

function markPublicationStale(languages: string[] | null = null) {
  conflict.value = true
  publicationRefreshRequired.value = true
  emit('published-languages', languages)
}

async function applyCandidate(locales: string[], publish: boolean) {
  const source = draft.value
  if (!source || locked.value || outdated.value || !(await checkRequired(locales))) return
  await run(async () => {
    let latest: DraftSummary
    try {
      latest = await recordReadiness(source, locales)
    }
    catch (error: unknown) {
      await reconcileCandidate()
      throw error
    }
    if (publish) return publishCandidate(latest, locales)
    if (!active) return
    confirmation.value = null
    await preservePublicationChoices(() => refreshAfterCommand('admin.content_ready_saved'))
  }, true)
}

async function publishCandidate(source: DraftSummary, locales: string[]) {
  publicationPending.value = true
  try {
    await sendCandidateCommand(source, 'publish', {
      intended_locales: locales, allocate_slug: true, anonymous_by_locale: publicationChoices(locales),
    })
  }
  catch (error: unknown) {
    await reconcileCandidate()
    if (!active) return
    if (publicationOutcomeUnknown(error)) {
      requirePublicationReload('admin.content_publication_unknown')
      return
    }
    if (error instanceof AdminContentError && ['not_ready', 'translation_anonymity_conflict'].includes(error.code ?? '') && omitsPublishedTranslations(locales)) {
      reviewPublishedTranslations.value = true
      if (publishedChecksMissing.value) confirmation.value = null
    }
    throw error
  }
  if (!active) return
  confirmation.value = null
  reviewPublishedTranslations.value = false
  feedback.value = 'admin.content_published'
  try { await refresh() }
  catch {
    if (!active) return
    requirePublicationReload('admin.content_publication_reload_links')
  }
}

function transition(action: 'adopt-schema' | 'unpublish') {
  const source = draft.value
  if (!source || locked.value) return
  return run(() => action === 'adopt-schema' ? adoptSchema(source) : removePublication(source), true)
}

async function adoptSchema(source: DraftSummary) {
  await sendCandidateCommand(source, 'adopt-schema', { schema_no: metadata.value?.current_schema_no })
  if (!active) return
  reviewPublishedTranslations.value = publicLinks.value.length > 0
  confirmation.value = null
  await refreshAfterCommand('admin.content_schema_adopted')
}

async function refreshAfterCommand(message: string) {
  feedback.value = message
  try { await refresh() }
  catch (error) {
    if (active) markPublicationStale()
    throw error
  }
}

async function removePublication(source: DraftSummary) {
  publicationPending.value = true
  try { await sendCandidateCommand(source, 'unpublish') }
  catch (error: unknown) {
    if (!publicationOutcomeUnknown(error)) throw error
    await reconcileCandidate()
    if (active) requirePublicationReload('admin.content_publication_reload_links')
    return
  }
  if (!active) return
  emit('published-languages', [])
  reviewPublishedTranslations.value = false
  confirmation.value = null
  try { await refresh() }
  catch {
    if (active) requirePublicationReload('admin.content_publication_reload_links', [])
    return
  }
  if (active) feedback.value = 'admin.content_unpublished'
}

function publish() {
  if (locked.value || needsSave.value || publishedChecksMissing.value) return
  if (directPublishLanguage.value) return applyCandidate([directPublishLanguage.value.code], true)
  if (publishLanguages.value.length) return ask('publish')
}

function ask(question: NonNullable<typeof confirmation.value>) {
  failure.value = ''
  const opener = document.activeElement
  confirmationOpener = opener instanceof HTMLElement ? opener : undefined
  if (question === 'publish') {
    selectedPublications.value = publishLanguages.value.filter(({ code }) => code === selectedLanguage.value).map(({ code }) => code)
  }
  confirmation.value = question
}

async function cancelConfirmation() {
  const previous = confirmation.value
  if (previous === 'publish') resetPublicationChoices()
  confirmation.value = null
  await nextTick()
  let opener = confirmationOpener
  if (previous === 'publish') opener = publishButton.value
  else if (previous === 'unpublish') opener = unpublishButton.value
  if (opener?.isConnected && !opener.matches(':disabled')) opener.focus()
  else heading.value?.focus()
}

function confirm() {
  switch (confirmation.value) {
    case 'close': emit('close'); return
    case 'close_assignments':
      confirmation.value = null
      return closeAssignments()
    case 'reload':
      return run(async () => {
        await refresh()
        if (!active) return
        edits.value.clear()
        invalid.value.clear()
        confirmation.value = null
        await nextTick()
        heading.value?.focus()
      })
    case 'publish':
      if (!publicationSelectionIncomplete.value) return applyCandidate(selectedPublications.value, true)
      return
    case 'unpublish':
      return transition('unpublish')
  }
}

onMounted(() => {
  heading.value?.focus()
  void run(refresh)
})
onBeforeUnmount(() => { active = false })
</script>

<template>
  <section class="draft-editor" :aria-label="translate('admin.content_editor')" :aria-busy="busy">
    <header class="draft-header">
      <div class="admin-actions draft-toolbar">
        <button type="button" class="admin-back" :disabled="editorBusy || confirmation !== null" @click="hasChanges ? ask('close') : emit('close')">
          {{ translate('admin.content_back') }}
        </button>
        <button
          v-if="canEditDraft && !assignmentsOpen" ref="saveButton" type="submit" form="draft-material-form"
          :disabled="busy || conflict || confirmation !== null || !needsSave"
        >{{ translate('admin.save_draft') }}</button>
        <button
          v-if="portalHome && metadata && !assignmentsOpen" ref="homePreviewButton" type="button" class="admin-secondary"
          :disabled="editorBusy || conflict || !!homePreviewHint" :aria-describedby="homePreviewHint ? 'home-preview-hint' : undefined"
          @click="openHomePreview"
        >{{ translate('admin.home_preview') }}</button>
      </div>
      <p v-if="portalHome && metadata && !assignmentsOpen" class="home-editor-context">{{ translate('admin.home_intro') }}</p>
      <p v-if="portalHome && metadata && homePreviewHint && !assignmentsOpen" id="home-preview-hint" class="home-editor-context">{{ translate(homePreviewHint) }}</p>
      <h1 id="draft-editor-heading" ref="heading" tabindex="-1" :lang="savedTitle?.language" dir="auto">
        {{ savedTitle?.text ?? translate(titleField ? 'admin.draft_untitled' : 'admin.content_editor') }}
      </h1>
      <div v-if="metadata && !publicationRefreshRequired && !publicationPending" class="reader-status">
        <span v-if="metadata.author_login">{{ translate('publication_author') }} · <bdi>{{ metadata.author_login }}</bdi></span>
        <span v-if="publicLinks.length" class="published-languages">
          {{ translate('admin.draft_status_published') }}
          <template v-for="(item, index) in publicLinks" :key="item.language">
            <span v-if="index">, </span><a
              :href="item.canonical_url" :lang="portalHome ? undefined : item.language" :hreflang="item.language" target="_blank" rel="noopener"
              :title="translate('admin.content_links_new_tab')"
            ><template v-if="portalHome">{{ translate('admin.home_open_published') }} · </template><bdi :lang="item.language">{{ fields.languageName(item.language) }}</bdi></a>
          </template>
        </span>
        <span v-else>{{ translate('admin.content_not_published') }}</span>
        <span v-if="publicLinks.length">{{ translate('admin.content_reader_draft') }}</span>
        <span v-for="item in publicLinks" :key="item.language" class="draft-publication">
          <bdi :lang="item.language">{{ fields.languageName(item.language) }}</bdi>
          <PublicationDetails
            :datetime="item.published_at" :name="item.publisher_login ?? translate('admin.publisher_unknown')"
            :language="uiLanguage" :label="translate('published_label')"
          />
        </span>
      </div>
      <span v-if="metadata && !canEditDraft && !assignmentsOpen" class="draft-readonly">{{ translate('admin.content_read_only') }}</span>
      <output v-if="busy">{{ translate('admin.working') }}</output>
      <output v-else-if="needsSave && !assignmentsOpen">{{ translate('admin.draft_unsaved') }}</output>
      <output v-else-if="feedback && !publicationFeedback" ref="draftFeedback" tabindex="-1">{{ translate(feedback) }}</output>
      <output v-else-if="homePreviewSaved && !assignmentsOpen">{{ translate('admin.draft_saved') }}</output>
    </header>
    <PortalHomeDraftPreview v-if="homePreview" v-bind="homePreview" :translate="translate" @close="closeHomePreview" />
    <p v-if="failure && !confirmation" ref="errorNotice" tabindex="-1" role="alert" class="draft-error">{{ translate(failure) }}</p>
    <button v-if="conflict || publishedChecksMissing || (!draft && failure)" type="button" class="admin-secondary draft-reload" :disabled="busy || confirmation !== null"
      @click="draftDirty ? ask('reload') : run(publishedChecksMissing ? () => preservePublicationChoices(refresh) : refresh)">
      {{ translate('admin.content_reload') }}
    </button>
    <AdminConfirmationDialog
      v-if="confirmation" :title="translate(confirmation === 'close_assignments' ? 'admin.leave_unsaved' : `admin.content_confirm_${confirmation}`)"
      :confirm-label="translate(confirmationAction)" :cancel-label="translate(publicationConfirmation ? 'admin.cancel' : 'admin.stay_editing')"
      :busy="busy" :error="failure ? translate(failure) : undefined"
      :confirm-disabled="publicationConfirmation && (conflict || (confirmation === 'publish' && publicationSelectionIncomplete))"
      @confirm="confirm" @cancel="cancelConfirmation"
    >
      <p v-if="savedTitle" class="confirmation-title" :lang="savedTitle.language" dir="auto"><strong>{{ savedTitle.text }}</strong></p>
      <fieldset v-if="confirmation === 'publish'" :disabled="busy">
        <legend>{{ translate('admin.content_publish_languages') }}</legend>
        <p v-if="reviewPublishedTranslations">{{ translate('admin.content_publication_translations_need_checks') }}</p>
        <label v-for="language in publishLanguages" :key="language.code" class="draft-checkbox">
          <input v-model="selectedPublications" type="checkbox" :value="language.code">
          <span :lang="language.code" :dir="language.direction">{{ language.native_name }}</span>
        </label>
        <template v-if="metadata?.public_author_enabled && !(metadata.is_author && canEditDraft)">
          <DraftBylineChoice
            v-for="language in publishLanguages.filter(item => selectedPublications.includes(item.code))" :key="language.code"
            v-model="anonymousLocales" :language="language" :login="metadata.author_login" :locked="busy || cannotReveal(language.code)" :translate="translate"
          />
        </template>
      </fieldset>
      <p v-else-if="confirmation === 'unpublish' && publicLinks.length">
        {{ translate('admin.draft_status_published') }}
        <template v-for="(item, index) in publicLinks" :key="item.language">
          <span v-if="index">, </span><bdi :lang="item.language">{{ fields.languageName(item.language) }}</bdi>
        </template>
      </p>
    </AdminConfirmationDialog>

    <AdminAssignees
      v-if="assignmentsOpen" :csrf="csrf" :type-key="typeKey" :item-id="itemId" :translate="translate"
      :inert="confirmation !== null"
      @step-up="emit('step-up')" @session-changed="emit('session-changed')" @saved="closeAssignments(true)"
      @close="assignmentsState.dirty ? ask('close_assignments') : closeAssignments()"
      @editing-state="assignmentsState = $event"
    />
    <template v-else-if="draft && metadata">
      <form id="draft-material-form" ref="form" @submit.prevent="save">
        <fieldset v-if="languages.length || hiddenLanguages.length" :disabled="busy || confirmation !== null" :aria-label="translate('admin.content_translation')">
          <div class="draft-language">
            <label for="content-edit-language">{{ translate('common.language') }}</label>
            <select id="content-edit-language" v-model="selectedLanguage" @change="changeDraftLanguage">
              <option v-for="language in languages" :key="language.code" :value="language.code" :lang="language.code" :dir="language.direction">
                {{ language.native_name }}
              </option>
              <option v-for="code in hiddenLanguages" :key="code" :value="code">{{ code }}</option>
            </select>
          </div>
          <p v-if="selectedLanguage && !fields.activeLanguage(selectedLanguage)">{{ translate('admin.content_language_disabled') }}</p>
          <template v-if="selectedLanguage">
            <DraftFieldControl
              v-for="field in genericLocaleFields" :key="`${field.field_id}/${selectedLanguage}`" :field="field" v-bind="fields.description(field)"
              :class="{ 'draft-title-field': field.key === 'title' }"
              :value="fields.valueFor(field, selectedLanguage)" :upload-image="(file, signal) => uploadImage(field.field_id, selectedLanguage, file, signal)" :locked="busy || confirmation !== null" :invalid="invalid.has(field.field_id)" :translate="translate"
              @change="fields.edit(field, selectedLanguage, $event)" @clear-relation="fields.clearRelation(field, selectedLanguage)"
            />
            <DraftBylineChoice
              v-if="metadata.is_author && canEditDraft && fields.activeLanguage(selectedLanguage)"
              v-model="draftAnonymity" :language="{ code: selectedLanguage, native_name: fields.languageName(selectedLanguage) }"
              :login="metadata.author_login" :public-enabled="metadata.public_author_enabled" :locked="busy || confirmation !== null" :translate="translate"
            />
            <PortalHomeDraftControls
              v-if="portalHome" :fields="fields" :language="selectedLanguage" :revision="draft.version" :translate="translate"
            />
          </template>
          <p v-if="!hasChanges && localeReady(selectedLanguage)">{{ translate('admin.content_locale_ready') }}</p>
        </fieldset>
        <fieldset v-if="genericSharedFields.length" :disabled="busy || confirmation !== null">
          <legend>{{ translate('admin.content_shared') }}</legend>
          <DraftFieldControl
            v-for="field in genericSharedFields" :key="field.field_id" :field="field" v-bind="fields.description(field)"
            :value="fields.valueFor(field, '')" :upload-image="(file, signal) => uploadImage(field.field_id, '', file, signal)" :locked="busy || confirmation !== null" :invalid="invalid.has(field.field_id)" :translate="translate"
            @change="fields.edit(field, '', $event)" @clear-relation="fields.clearRelation(field, '')"
          />
        </fieldset>
      </form>

      <section class="publication-panel" aria-labelledby="draft-publication-heading" :inert="confirmation !== null">
        <h2 id="draft-publication-heading" ref="publicationHeading" tabindex="-1">{{ translate('admin.content_publication_heading') }}</h2>
        <output v-if="feedback && publicationFeedback" ref="publicationResult" tabindex="-1">{{ translate(feedback) }}</output>
        <output v-if="!publicationRefreshRequired" id="draft-publication-next">{{ translate(publicationHint) }}</output>
        <span v-if="primaryAction === 'publish' && directPublishLanguage" id="draft-publish-language" :lang="directPublishLanguage.code" :dir="directPublishLanguage.direction">
          {{ directPublishLanguage.native_name }}
        </span>
        <DraftBylineChoice
          v-if="primaryAction === 'publish' && directPublishLanguage && metadata.public_author_enabled && !(metadata.is_author && canEditDraft)" v-model="anonymousLocales"
          :language="directPublishLanguage" :login="metadata.author_login" :locked="locked || cannotReveal(directPublishLanguage.code)" :translate="translate"
        />
        <div class="admin-actions">
          <button
            v-if="primaryAction === 'publish'" ref="publishButton" type="button" class="admin-primary" :disabled="locked"
            :aria-describedby="directPublishLanguage ? 'draft-publication-next draft-publish-language' : 'draft-publication-next'" @click="publish"
          >{{ translate('admin.content_publish') }}</button>
          <button
            v-else-if="primaryAction === 'prepare'" type="button" class="admin-primary" :disabled="locked"
            aria-describedby="draft-publication-next" @click="applyCandidate([selectedLanguage], false)"
          >{{ translate('admin.content_prepare_translation') }}</button>
          <button
            v-else-if="primaryAction === 'ready-shared'" type="button" class="admin-primary" :disabled="locked"
            aria-describedby="draft-publication-next" @click="applyCandidate([], false)"
          >{{ translate('admin.content_mark_shared') }}</button>
          <button
            v-else-if="primaryAction === 'adopt-schema'" type="button" class="admin-primary" :disabled="locked"
            aria-describedby="draft-publication-next" @click="transition('adopt-schema')"
          >{{ translate('admin.content_adopt_schema') }}</button>
          <button
            v-if="metadata.actions.unpublish && draft.publication_id" ref="unpublishButton" type="button" class="admin-danger"
            :disabled="locked" @click="ask('unpublish')"
          >{{ translate('admin.content_unpublish') }}</button>
          <button
            ref="assignmentsButton" type="button" class="draft-assignees"
            :disabled="locked || confirmation !== null" @click="assignmentsOpen = true"
          >{{ translate('admin.assignees') }}</button>
        </div>
      </section>
    </template>
  </section>
</template>

<style scoped src="../assets/admin-draft-editor.css"></style>
