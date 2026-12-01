import { usePublicApi } from '~/composables/usePublicApi'
import { usePublicContent } from '~/composables/usePublicContent'
import { readDraft, type EditableDraft, type EditorMetadata } from '~/utils/admin-content'
import { AdminContentError } from '~/utils/admin-request'
import type { PublicContent } from '~/utils/content-fields'
import { contentType, publicError } from '~/utils/public-content'
import { homeSectionOrders, type HomeSection, type HomeSectionName } from '~/utils/portal-home'
import { homeCurationSections, isHomeCurationLocked, readHomeCurationGroup, savedHomeCurationSelection } from './home-curation'
import { readHomeCandidate } from './home-candidates'
import { portalHomeDraftIntro, portalHomeDraftOrder, portalHomeOrderField, type PortalHomePreviewData } from './portal-home-draft'

type PreviewRequest = {
  typeKey: string
  itemId: string
  draft: EditableDraft
  metadata: EditorMetadata
  language: PortalHomePreviewData['language']
}

function getSelections(draft: EditableDraft, metadata: EditorMetadata, language: string) {
  return new Map(homeCurationSections.flatMap((section) => {
    if (isHomeCurationLocked(metadata, language, section)) return []
    const group = readHomeCurationGroup(metadata.fields, section)
    return group ? [[section, savedHomeCurationSelection(draft, group, language)] as const] : []
  }))
}

export function usePortalHomeDraftPreview() {
  const { client, request } = usePublicApi()
  const { homeSections } = usePublicContent()

  async function readManualCard(section: HomeSectionName, language: string, itemID: string): Promise<PublicContent | undefined> {
    const candidate = await readHomeCandidate(section, language, itemID).catch((error: unknown) => {
      if (error instanceof AdminContentError && (error.status === 403 || error.status === 404)) return undefined
      throw error
    })
    if (!candidate) return
    const type = contentType(section)
    const { data, response } = await request(() => client.getContent({ path: { type_key: type, slug: candidate.slug }, query: { language } }))
    if (response.type === 'opaqueredirect' || response.status === 301 || response.status === 404) return
    if (!data) throw publicError(response.status)
    if (data.item_id === itemID && data.language === language && data.type_key === type) return data
  }

  async function load(target: PreviewRequest): Promise<PortalHomePreviewData> {
    const { draft, metadata, language } = target
    const selected = getSelections(draft, metadata, language.code)
    const canShowSections = selected.size > 0 || portalHomeOrderField(metadata.fields) !== undefined
    const [site, latest, cards] = await Promise.all([
      request(() => client.getSite({ query: { lang: language.code } })),
      canShowSections ? homeSections(language.code) : undefined,
      Promise.all([...selected].map(async ([section, selection]) => {
        const items = await Promise.all(selection.items.map(id => readManualCard(section, language.code, id)))
        return [section, items.filter(item => item !== undefined)] as const
      })),
    ])
    // These lookups are slower than the draft read. Read the current authorized
    // draft and metadata last so a concurrent save or grant change cannot leave a stale preview.
    const saved = await readDraft(target.typeKey, target.itemId)
    if (saved.draft.version !== draft.version) throw new AdminContentError(409)
    const intro = portalHomeDraftIntro(saved.draft, saved.metadata, language.code)
    if (!intro) throw new AdminContentError(403)
    if (!site.data) throw new AdminContentError(503)

    const fresh = getSelections(saved.draft, saved.metadata, language.code)
    const order = portalHomeDraftOrder(saved.draft, saved.metadata, language.code)
    const sections: HomeSection[] = (latest ?? [])
      .filter(({ namespace }) => selected.has(namespace) === fresh.has(namespace) &&
        !isHomeCurationLocked(metadata, language.code, namespace) &&
        !isHomeCurationLocked(saved.metadata, language.code, namespace))
      .map((section) => {
        const selection = fresh.get(section.namespace)
        if (selection?.mode !== 'manual') return section
        const resolved = cards.find(([namespace]) => namespace === section.namespace)?.[1] ?? []
        return { namespace: section.namespace, items: selection.items.flatMap(id => resolved.filter(item => item.item_id === id)) }
      })
    return {
      intro, language,
      layout: (order || fresh.size) && latest ? { order: order ?? homeSectionOrders[0], sections } : undefined,
      catalog: { language: site.data.language, messages: site.data.messages },
      accent: site.data.settings.accent,
    }
  }

  return { load }
}
