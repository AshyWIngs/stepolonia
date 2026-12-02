import type { components } from '@stepolonia/sdk'
import type { PublicContent } from './content-fields'

export type HomeSectionOrder = components['schemas']['HomeIntroResponse']['section_order']
export type HomeSectionName = 'articles' | 'events'
export const defaultHomeCardCount = 3
export const maxHomeCardCount = 12
export const homeSectionOrders = ['events_first', 'articles_first'] as const satisfies readonly HomeSectionOrder[]

export interface HomeSection {
  namespace: HomeSectionName
  items: PublicContent[]
}

export function firstHomeSection(order: HomeSectionOrder): HomeSectionName {
  return order === 'articles_first' ? 'articles' : 'events'
}

export function homeSectionOrder(value: unknown): HomeSectionOrder {
  return value === 'articles_first' ? value : homeSectionOrders[0]
}
