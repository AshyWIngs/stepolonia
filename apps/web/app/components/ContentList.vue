<script setup lang="ts">
import { contentTitle } from '~/utils/content-fields'
import { computed, onMounted, useTemplateRef } from 'vue'
import { useAsyncData, useHead, useRoute, useRouter, useRuntimeConfig, useState } from '#imports'
import { usePublicContent } from '~/composables/usePublicContent'
import { usePublicUi } from '~/composables/usePublicUi'
import { contentCollectionTitle, contentPageSize, contentListPage, contentPath, contentSeoLinks, contentNamespace, publicError, routeSegment } from '~/utils/public-content'
import type { PublicationFilters } from '~/utils/publication-filters'

defineOptions({ name: 'PublishedContentList' })

const route = useRoute()
const router = useRouter()
const pathAtLoad = route.fullPath
const heading = useTemplateRef('heading')
const focusAfterFilter = useState<string | null>('publication-filter-focus', () => null)
onMounted(() => {
  if (focusAfterFilter.value !== pathAtLoad) return
  focusAfterFilter.value = null
  heading.value?.focus()
})
const namespace = contentNamespace(route.params.namespace)
const language = routeSegment(route.params.lang).toLowerCase()
const page = contentListPage(route.query.page)
function queryValue(key: string) {
  const value = route.query[key]
  if (value === undefined) return undefined
  if (typeof value !== 'string' || !value) throw publicError(400)
  return value
}
const order = queryValue('publication_order')
if (order !== undefined && order !== 'newest' && order !== 'oldest') throw publicError(400)
const filters: PublicationFilters = {
  published_from: queryValue('published_from'),
  published_before: queryValue('published_before'),
  publication_order: order,
}
const content = usePublicContent()
const { publication, t } = usePublicUi()
const { data, error } = await useAsyncData(`content-list:${route.fullPath}`, () => content.list(namespace, language, (page - 1) * contentPageSize, filters), {
  getCachedData: (key, app) => app.isHydrating ? app.payload.data[key] : undefined,
})
if (error.value) throw publicError(error.value.status ?? 503)
const site = publication?.settings
const origin = useRuntimeConfig().public.site.origin
const listPath = page > 1 ? `${contentPath(namespace, language)}?page=${page}` : contentPath(namespace, language)
const collectionPath = contentPath(namespace, language)
function pageLink(number: number) {
  return { path: collectionPath, query: { ...filters, page: number > 1 ? number : undefined } }
}
async function applyFilters(value: PublicationFilters) {
  const target = router.resolve({ path: collectionPath, query: { ...value } }).fullPath
  if (target === pathAtLoad) {
    heading.value?.focus()
    return
  }
  focusAfterFilter.value = target
  try {
    await router.push(target)
  }
  finally {
    if (focusAfterFilter.value === target && router.currentRoute.value.fullPath !== target) {
      focusAfterFilter.value = null
    }
  }
}
const seoLinks = computed(() => {
  if (!data.value) return []
  const translations = page === 1 ? data.value.languages.map(item => ({ language: item.code })) : []
  return contentSeoLinks(origin, listPath, namespace, translations)
})
useHead(() => ({
  title: `${t(contentCollectionTitle(namespace))} | ${site?.title}`,
  link: seoLinks.value,
  meta: [{ name: 'description', content: site?.description }],
}))
</script>

<template>
  <section v-if="data" :lang="publication?.language.code" :dir="publication?.language.direction">
    <PublicSiteHeader :namespace="namespace" :languages="data.languages" :current="data.language" :current-path="listPath" />
    <ContentCollectionNav :namespace="namespace" :language="data.language.code" />
    <h1 ref="heading" tabindex="-1">{{ t(contentCollectionTitle(namespace)) }}</h1>
    <PublicationFilterForm v-if="data.publicationDateEnabled" :value="filters" :translate="t" :disabled="focusAfterFilter !== null" @apply="applyFilters" />
    <p v-if="data.staleDateFilters"><NuxtLink :to="collectionPath">{{ t('publication_reset') }}</NuxtLink></p>
    <ul v-else-if="data.items.length" class="article-list" :lang="data.language.code" :dir="data.language.direction">
      <li v-for="article in data.items" :key="article.item_id">
        <h2><NuxtLink :to="contentPath(namespace, article.language, article.slug)">{{ contentTitle(article) }}</NuxtLink></h2>
        <PublicPublicationDetails :item="article" :language="publication?.language.code ?? language" :translate="t" />
      </li>
    </ul>
    <p v-else>{{ t(filters.published_from || filters.published_before ? 'publication_empty' : 'empty') }}</p>
    <nav v-if="!data.staleDateFilters && (page > 1 || data.nextOffset !== null)" :aria-label="t('pagination')" class="pagination">
      <NuxtLink v-if="page > 1" :to="pageLink(page - 1)">{{ t('previous') }}</NuxtLink>
      <NuxtLink v-if="data.nextOffset !== null" :to="pageLink(page + 1)">{{ t('next') }}</NuxtLink>
    </nav>
  </section>
</template>
