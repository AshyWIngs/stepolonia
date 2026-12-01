<script setup lang="ts">
import { useAsyncData, useRoute } from '#imports'
import { usePublicContent } from '~/composables/usePublicContent'
import { providePublicUi } from '~/composables/usePublicUi'
import { contentBody, contentTitle, formatContentDate, type PublicContent } from '~/utils/content-fields'
import { markdownDescription } from '~/utils/markdown'
import { contentPath, homePath, publicError, routeSegment } from '~/utils/public-content'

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

function eventDate(item: PublicContent) {
  const field = item.shared.starts_at
  return field?.kind === 'datetime' ? { value: field.value, label: formatContentDate(field.value, item.language) } : null
}

const sections = data.value.sections.map(section => ({
  namespace: section.namespace,
  cards: section.items.map(item => ({
    id: item.item_id,
    title: contentTitle(item),
    href: contentPath(section.namespace, item.language, item.slug),
    excerpt: markdownDescription(contentBody(item)),
    date: section.namespace === 'events' ? eventDate(item) : null,
  })),
}))
</script>

<template>
  <div v-if="data" class="portal-home">
    <PublicSiteHeader :languages="data.languages" :current="data.language" :current-path="homePath(language)" />
    <ContentCollectionNav :language="language" :available="sections.map(section => section.namespace)" />

    <PortalHomeIntro
      :title="data.intro?.title ?? site.title" :body="data.intro?.body"
      :language="data.intro ? data.language.code : site.default_language"
      :direction="data.intro ? data.language.direction : undefined"
    />
    <p v-if="language === site.default_language && site.notice" class="note" :lang="site.default_language">{{ site.notice }}</p>

    <section v-for="section in sections" :key="section.namespace" class="home-section" :aria-labelledby="`home-${section.namespace}`">
      <h2 :id="`home-${section.namespace}`">
        <NuxtLink :to="contentPath(section.namespace, language)">
          {{ t(section.namespace) }} <span aria-hidden="true">→</span>
        </NuxtLink>
      </h2>
      <ul v-if="section.cards.length" class="home-cards" :lang="language" :dir="data.language.direction">
        <li v-for="card in section.cards" :key="card.id" class="home-card">
          <time v-if="card.date" :datetime="card.date.value">{{ card.date.label }}</time>
          <h3><NuxtLink :to="card.href">{{ card.title }}</NuxtLink></h3>
          <p v-if="card.excerpt">{{ card.excerpt }}</p>
        </li>
      </ul>
      <p v-else class="note">{{ t('empty') }}</p>
    </section>
  </div>
</template>

<style scoped>
.home-section { padding-block-start: 1.5rem; }
.home-section h2 { margin: 0 0 .85rem; font-size: clamp(1.5rem, 4vw, 2.25rem); }
.home-section h2 a { display: inline-block; min-block-size: 44px; }
.home-cards {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 17rem), 1fr));
  gap: .85rem;
  list-style: none;
  margin: 0;
  padding: 0;
}
.home-card {
  min-inline-size: 0;
  padding: 1rem 1.15rem;
  background: var(--public-surface);
  border-block-start: 2px solid var(--public-border);
  overflow-wrap: anywhere;
}
.home-card h3 { margin: 0; line-height: 1.3; font-size: 1.35rem; }
.home-card time { display: block; margin-block-end: .35rem; color: var(--public-muted); }
.home-card p {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  overflow: hidden;
  margin-block: .5rem 0;
}
</style>
