<script setup lang="ts">
import { computed } from 'vue'
import { contentTitle } from '~/utils/content-fields'
import { firstManagedMarkdownImage, markdownDescription } from '~/utils/markdown'
import { compositionLink, type ComposedCard } from '~/utils/public-composition'
const props = defineProps<{
  cards: ComposedCard[], language: string, translate: (key: string) => string
  styleName?: string, draft?: boolean
}>()
function summarize(card: ComposedCard) {
  const fields = [...Object.values(card.item.localized), ...Object.values(card.item.shared)]
  const body = fields.find(field => field.kind === 'markdown')?.value || ''
  const date = fields.find(field => field.kind === 'datetime')?.value
  return { image: props.styleName === 'grid' ? firstManagedMarkdownImage(body) : undefined, excerpt: markdownDescription(body), date }
}
const rows = computed(() => props.cards.map(card => ({
  card, path: compositionLink(card.item.canonical_url), title: contentTitle(card.item),
  heading: card.sections.flatMap(section => section.blocks).find(block => block.kind === 'heading'),
  summary: props.styleName && !card.configured ? summarize(card) : undefined,
})))
</script>
<template>
  <ul :class="styleName ? ['composition-cards', styleName] : 'article-list'">
    <li v-for="row in rows" :key="row.card.item.item_id">
      <img v-if="row.summary?.image" :src="row.summary.image.src" :alt="row.summary.image.alt" loading="lazy" decoding="async" referrerpolicy="no-referrer">
      <ContentTime v-if="styleName === 'compact' && row.summary?.date" :datetime="row.summary.date" :language="language" />
      <component :is="styleName ? 'h3' : 'h2'" v-if="!row.heading">
        <NuxtLink v-if="row.path" :to="row.path" :target="draft ? '_blank' : undefined">{{ row.title }}</NuxtLink>
        <template v-else>{{ row.title }}</template>
      </component>
      <template v-if="row.card.configured">
        <div v-for="(section, index) in row.card.sections" :key="index" :class="['composition-section', section.layout]">
          <CompositionValue
            v-for="(block, position) in section.blocks" :key="position" :block="block" :heading-link="row.heading === block ? row.path : undefined"
            :language="language" :translate="translate" :draft="draft"
          />
        </div>
      </template>
      <template v-else>
        <PublicPublicationDetails :item="row.card.item" :language="language" :translate="translate" :preview="draft" />
        <p v-if="row.summary?.excerpt">{{ row.summary.excerpt }}</p>
      </template>
    </li>
  </ul>
</template>
<style scoped>
.composition-cards { display: grid; gap: .85rem; list-style: none; padding: 0; margin: 0; }
.composition-cards.grid { grid-template-columns: repeat(auto-fill, minmax(min(100%, 17rem),1fr)); }
.composition-cards li { min-inline-size: 0; padding: 1rem 1.15rem; background: var(--public-surface); border: 1px solid var(--public-border); border-radius: .45rem; overflow-wrap: anywhere; }
.composition-cards h3 { margin: 0; line-height: 1.3; font-size: 1.35rem; }
.composition-cards img { display: block; width: 100%; aspect-ratio: 16/9; object-fit: cover; margin-block-end: .7rem; border-radius: .35rem; }
.composition-cards p { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 3; overflow: hidden; margin-block: .5rem 0; }
</style>
