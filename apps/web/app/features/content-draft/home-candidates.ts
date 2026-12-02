import { administrationRequest } from '~/utils/admin-request'
import type { HomeSectionName } from '~/utils/portal-home'

export interface HomeCandidate {
  item_id: string
  title: string
  slug: string
}

export interface HomeCandidatePage {
  items: HomeCandidate[]
  next_offset: number | null
}

export function readHomeCandidates(section: HomeSectionName, language: string, filter: { q?: string, offset?: number } | { item_id: string } = {}) {
  const params = new URLSearchParams({ section, language })
  if ('item_id' in filter) {
    params.set('item_id', filter.item_id)
  }
  else {
    if (filter.q) params.set('q', filter.q)
    if (filter.offset) params.set('offset', String(filter.offset))
  }
  return administrationRequest<HomeCandidatePage>(`/api/v1/admin/portal-home/candidates?${params.toString()}`)
}

export async function readHomeCandidate(section: HomeSectionName, language: string, itemID: string) {
  const page = await readHomeCandidates(section, language, { item_id: itemID })
  return page.items.find(item => item.item_id === itemID)
}
