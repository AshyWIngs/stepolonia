<script setup lang="ts">
import { useAsyncData, useHead, useRoute } from '#imports'
import { providePublicUi } from '~/composables/usePublicUi'
import { usePublicContent } from '~/composables/usePublicContent'
import { contentTitle } from '~/utils/content-fields'
import { authorPath, contentListPage, contentPageSize, publicError, routeSegment } from '~/utils/public-content'

defineOptions({ name: 'PublishedAuthorProfile' })

const route = useRoute()
const language = routeSegment(route.params.lang).toLowerCase()
const profileID = routeSegment(route.params.profile)
const page = contentListPage(route.query.page)
const { publication, t } = providePublicUi()
const content = usePublicContent()
const { data, error } = await useAsyncData(`author:${language}:${profileID}:${page}`,
  () => content.authorProfile(profileID, language, (page - 1) * contentPageSize), {
    getCachedData: (key, app) => app.isHydrating ? app.payload.data[key] : undefined,
  })
if (error.value) throw publicError(error.value.status ?? 503)
const path = authorPath(language, profileID)
useHead(() => ({ title: `${data.value?.login} | ${publication?.settings.title}` }))
</script>

<template>
  <section v-if="data" :lang="publication?.language.code" :dir="publication?.language.direction">
    <PublicSiteHeader :languages="data.languages" :current="data.language" :current-path="route.fullPath" author />
    <h1 tabindex="-1"><bdi>{{ data.login }}</bdi></h1>
    <h2>{{ t('author_publications') }}</h2>
    <ul v-if="data.items.length" class="article-list" :lang="data.language.code" :dir="data.language.direction">
      <li v-for="item in data.items" :key="item.item_id">
        <NuxtLink :to="item.canonical_url">{{ contentTitle(item) }}</NuxtLink>
      </li>
    </ul>
    <p v-else>{{ t('empty') }}</p>
    <nav v-if="page > 1 || data.next_offset !== null" :aria-label="t('pagination')" class="pagination">
      <NuxtLink v-if="page > 1" :to="{ path, query: { page: page > 2 ? page - 1 : undefined } }">{{ t('previous') }}</NuxtLink>
      <NuxtLink v-if="data.next_offset !== null" :to="{ path, query: { page: page + 1 } }">{{ t('next') }}</NuxtLink>
    </nav>
  </section>
</template>
