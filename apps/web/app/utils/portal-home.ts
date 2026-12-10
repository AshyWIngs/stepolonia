import type { components } from '@stepolonia/sdk'
import type { PublicContent } from './content-fields'
import { isContentNamespace, type ContentNamespace } from './public-content'

export type HomeSectionOrder = components['schemas']['HomeIntroResponse']['section_order']
export type HomeSectionName = 'articles' | 'events'

export interface HomeSection {
  namespace: ContentNamespace
  slot: HomeSectionName
  name?: string
  items: PublicContent[]
}

export type HomeSectionLink = Pick<HomeSection, 'namespace'> & (Pick<HomeSection, 'slot' | 'name'> | { name: string, slot?: never })

export function homeSectionLabel(section: HomeSectionLink, translate: (slot: HomeSectionName) => string) {
  if (section.slot === undefined) return section.name
  const key = section.namespace === 'articles' || section.namespace === 'events' ? section.namespace : section.slot
  return section.name ?? translate(key)
}

export function resolveHomeSections(sections: readonly { namespace: string, slot?: HomeSectionName, name?: string, items: PublicContent[] }[]): HomeSection[] {
  return sections.flatMap(section => {
    const slot = section.slot ?? section.namespace
    if (!isContentNamespace(section.namespace) || (slot !== 'articles' && slot !== 'events')) return []
    return [{ ...section, namespace: section.namespace, slot }]
  })
}

export function firstHomeSection(order: HomeSectionOrder): HomeSectionName {
  return order === 'articles_first' ? 'articles' : 'events'
}
