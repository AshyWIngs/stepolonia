import type { components } from '@stepolonia/sdk'
import type { HomeSectionLink } from './portal-home'
import { contentPath, isContentNamespace } from './public-content'
export type DisplayBlock = components['schemas']['DisplayBlock']
type PublicComposition = components['schemas']['PublicComposition']
export type CompositionMaterial = Pick<components['schemas']['CompositionItem'], 'item_id' | 'language' | 'shared' | 'localized' | 'relations' | 'field_labels'>
export type DraftComposition = Pick<PublicComposition, 'configured' | 'sections'> & {
  item?: CompositionMaterial
  sample_card?: Pick<ComposedCard, 'configured' | 'sections'>
}
export type PageComposition = PublicComposition | DraftComposition
export type ComposedCard = components['schemas']['ComposedCard']

// Composition links are material or collection routes within the current installation.
export function compositionLink(url: string | undefined): string | undefined {
  if (!url) return
  const [prefix, language, namespace, slug, ...extra] = url.split('/')
  if (prefix || !language || !/^[a-z]{2,8}(?:-[a-z0-9]{1,8})*$/u.test(language) || !namespace || !isContentNamespace(namespace) || extra.length) return
  if (slug !== undefined && !/^[a-z0-9]+(?:-[a-z0-9]+)*$/u.test(slug)) return
  return url
}

// The same published feeds supply the section headings and the homepage menu.
export function feedNavigation(composition: PublicComposition, language: string): HomeSectionLink[] {
  const links: HomeSectionLink[] = []
  for (const section of composition.sections) {
    for (const block of section.blocks) {
      if (block.kind !== 'feed' || !block.label) continue
      const namespace = compositionLink(block.url)?.split('/')[2]
      if (!namespace || !isContentNamespace(namespace) || block.url !== contentPath(namespace, language)) continue
      if (!links.some(link => link.namespace === namespace)) links.push({ namespace, name: block.label })
    }
  }
  return links
}
