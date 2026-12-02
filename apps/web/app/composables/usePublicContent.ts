import { usePublicApi } from './usePublicApi'
import { usePublicSite } from './usePublicSite'
import { contentRedirect, contentPath, contentType, contentPageSize, publicError, type ContentNamespace } from '~/utils/public-content'
import type { HomeSection, HomeSectionName } from '~/utils/portal-home'
import type { PublicationFilters } from '~/utils/publication-filters'

export function usePublicContent() {
  const { client, request } = usePublicApi()
  const { publication } = usePublicSite()

  async function listLanguages() {
    const defaultLanguage = publication.value?.settings.default_language
    if (!defaultLanguage) throw publicError(503)
    const { data, response } = await request(() => client.listLanguages())
    if (!data) throw publicError(response.status)
    if (!data.some(item => item.code === defaultLanguage)) throw publicError(503)
    return data
  }

  async function language(code: string) {
    const languages = await listLanguages()
    const selected = languages.find(item => item.code === code)
    if (!selected) throw publicError(404)
    return { selected, languages }
  }

  async function list(namespace: ContentNamespace, code: string, offset: number, filters: PublicationFilters) {
    const { selected, languages } = await language(code)
    const { data, error, response } = await request(() => client.listContent({ path: { type_key: contentType(namespace) }, query: { language: selected.code, limit: contentPageSize, offset, ...filters } }))
    if (response.status === 400 && error?.code === 'publication_date_unavailable') {
      return { staleDateFilters: true, items: [], publicationDateEnabled: false, nextOffset: null, language: selected, languages }
    }
    if (!data) throw publicError(response.status)
    return { staleDateFilters: false, items: data.items, publicationDateEnabled: data.publication_date_enabled, nextOffset: data.next_offset, language: selected, languages }
  }

  async function authorProfile(profileID: string, code: string, offset: number) {
    const { selected, languages } = await language(code)
    const { data, response } = await request(() => client.getAuthorProfile({
      path: { profile_id: profileID }, query: { language: selected.code, limit: contentPageSize, offset },
    }))
    if (!data) throw publicError(response.status)
    return { ...data, language: selected, languages }
  }

  async function homeSections(code: string, limits: Record<HomeSectionName, number>): Promise<HomeSection[]> {
    const sections = await Promise.all((['events', 'articles'] as const).map(async (namespace) => {
      const { data, response } = await request(() => client.listContent({
        path: { type_key: contentType(namespace) }, query: { language: code, limit: limits[namespace] },
      }))
      if (response.status === 404) return null
      if (!data) throw publicError(response.status)
      return { namespace, items: data.items }
    }))
    return sections.filter(section => section !== null)
  }

  async function home(code: string) {
    const { selected, languages } = await language(code)
    const { data, response } = await request(() => client.getHome({ query: { language: selected.code } }))
    if (!data) throw publicError(response.status)
    return { language: selected, languages, intro: data.intro, sectionOrder: data.section_order, sections: data.sections }
  }

  async function collectionAvailable(namespace: ContentNamespace, language: string) {
    const { data } = await request(() => client.listContent({
      path: { type_key: contentType(namespace) }, query: { language, limit: 1 },
    }))
    return Boolean(data)
  }

  async function detail(namespace: ContentNamespace, code: string, slug: string) {
    const { selected, languages } = await language(code)
    const result = await request(() => client.getContent({ path: { type_key: contentType(namespace), slug }, query: { language: selected.code } }))
    const source = contentPath(namespace, selected.code, slug)
    // Manual redirects hide Location in browsers. Navigate normally so the server handles the 301.
    if (import.meta.client && result.response.type === 'opaqueredirect') {
      return { kind: 'redirect' as const, path: source }
    }
    if (result.response.status === 301) {
      return { kind: 'redirect' as const, path: contentRedirect(result.response.headers.get('location'), namespace, selected.code, source) }
    }
    if (!result.data) throw publicError(result.response.status)
    return { kind: 'content' as const, item: result.data, language: selected, languages }
  }

  return { list, detail, authorProfile, home, homeSections, listLanguages, collectionAvailable }
}
