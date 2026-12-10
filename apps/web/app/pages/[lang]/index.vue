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
    <PublicSiteHeader :languages="data.languages" :current="data.language" :current-path="homePath(language)" :source-sections="data.navigation" />

    <MaterialComposition v-if="data.composition.item" :composition="data.composition" :language="language" :dir="data.language.direction" :translate="t" />
    <PortalHomeIntro v-else :title="site.title" :language="site.default_language" :layout="publication?.theme?.layout" :source-sections="data.navigation" />
    <p v-if="language === site.default_language && site.notice" class="note" :lang="site.default_language">{{ site.notice }}</p>

    <PortalHomeSections v-if="data.fallback" :sections="data.fallback.sections" :order="data.fallback.order" :language="language" :ui-language="publication?.language.code ?? language" :direction="data.language.direction" :translate="t" :layout="publication?.theme?.layout" />
  </div>
</template>
