<script setup lang="ts">
import { useAsyncData, useRoute } from '#imports'
import { usePublicContent } from '~/composables/usePublicContent'
import { providePublicUi } from '~/composables/usePublicUi'
import { homePath, publicError, routeSegment } from '~/utils/public-content'

defineOptions({ name: 'LocalizedPortalHome' })

const route = useRoute()
const language = routeSegment(route.params.lang).toLowerCase()
const content = usePublicContent()
const { publication, t } = providePublicUi()
const site = publication?.settings
if (!site) throw publicError(503)
const { data, error } = await useAsyncData(`portal-home:${language}`, () => content.home(language), {
  getCachedData: (key, app) => app.isHydrating ? app.payload.data[key] : undefined,
})
if (error.value) throw publicError(error.value.status ?? 503)
if (!data.value) throw publicError(503)
</script>

<template>
  <div v-if="data" class="portal-home">
    <PublicSiteHeader :languages="data.languages" :current="data.language" :current-path="homePath(language)" />
    <ContentCollectionNav :language="language" :available="data.sections.map(section => section.namespace)" />

    <PortalHomeIntro
      :title="data.intro?.title ?? site.title" :body="data.intro?.body"
      :language="data.intro ? data.language.code : site.default_language"
      :direction="data.intro ? data.language.direction : undefined"
    />
    <p v-if="language === site.default_language && site.notice" class="note" :lang="site.default_language">{{ site.notice }}</p>

    <PortalHomeSections :sections="data.sections" :order="data.sectionOrder" :language="language" :ui-language="publication?.language.code ?? language" :direction="data.language.direction" :translate="t" />
  </div>
</template>
