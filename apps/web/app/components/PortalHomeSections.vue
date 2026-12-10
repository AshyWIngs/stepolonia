<script setup lang="ts">
import { computed } from 'vue'
import { contentBody, contentTitle, type PublicContent } from '~/utils/content-fields'
import { firstManagedMarkdownImage, markdownDescription } from '~/utils/markdown'
import { firstHomeSection, homeSectionLabel, type HomeSection, type HomeSectionName, type HomeSectionOrder } from '~/utils/portal-home'
import type { ThemeConfiguration } from '~/utils/theme-appearance'
import { contentPath } from '~/utils/public-content'

const props = defineProps<{
  sections: HomeSection[]
  order: HomeSectionOrder
  language: string
  uiLanguage: string
  direction: 'ltr' | 'rtl'
  translate: (key: HomeSectionName | 'empty' | 'published_label' | 'publication_author' | 'anonymous_author' | 'event_date') => string
  preview?: boolean
  layout?: ThemeConfiguration['layout']
}>()

function eventDate(item: PublicContent) {
  const field = item.shared.starts_at
  return field?.kind === 'datetime' ? field.value : null
}

const sectionsInOrder = computed(() => {
  const leading = props.sections.find(section => section.slot === firstHomeSection(props.order))
  return leading ? [leading, ...props.sections.filter(section => section !== leading)] : props.sections
})
const sectionCards = computed(() => sectionsInOrder.value.map(section => ({
  namespace: section.namespace,
  name: homeSectionLabel(section, props.translate),
  cards: section.items.map(item => ({
    id: item.item_id,
    title: contentTitle(item),
    href: contentPath(section.namespace, item.language, item.slug),
    excerpt: markdownDescription(contentBody(item)),
    image: props.layout === 'editorial' && section.slot === 'articles' ? firstManagedMarkdownImage(contentBody(item)) : undefined,
    date: section.slot === 'events' ? eventDate(item) : null,
    item,
  })),
})))
</script>

<template>
  <section v-for="section in sectionCards" :key="section.namespace" class="home-section" :aria-labelledby="`home-${section.namespace}`">
    <h2 :id="`home-${section.namespace}`">
      <NuxtLink :to="contentPath(section.namespace, language)" :target="preview ? '_blank' : undefined">
        {{ section.name }} <span aria-hidden="true">→</span>
      </NuxtLink>
    </h2>
    <ul v-if="section.cards.length" class="home-cards" :lang="language" :dir="direction">
      <li v-for="card in section.cards" :key="card.id" class="home-card">
        <img v-if="card.image" class="home-card-image" :src="card.image.src" :alt="card.image.alt" loading="lazy" decoding="async" referrerpolicy="no-referrer">
        <ContentTime v-if="card.date" class="event-date" :datetime="card.date" :language="uiLanguage" :label="translate('event_date')" />
        <h3><NuxtLink :to="card.href" :target="preview ? '_blank' : undefined">{{ card.title }}</NuxtLink></h3>
        <PublicPublicationDetails :item="card.item" :language="uiLanguage" :translate="translate" :preview="preview" />
        <p v-if="card.excerpt">{{ card.excerpt }}</p>
      </li>
    </ul>
    <p v-else class="note">{{ translate('empty') }}</p>
  </section>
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
.event-date { display: block; margin-block-end: .35rem; color: var(--public-muted); }
.home-card p {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  overflow: hidden;
  margin-block: .5rem 0;
}
</style>
