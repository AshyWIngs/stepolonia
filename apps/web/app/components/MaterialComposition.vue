<script setup lang="ts">
import { computed } from 'vue'
import { contentTitle } from '~/utils/content-fields'
import type { PageComposition } from '~/utils/public-composition'
const props = defineProps<{ composition: PageComposition, language: string, translate: (key: string) => string, draft?: boolean }>()
const title = computed(() => {
  const item = props.composition.item
  if (!item) return ''
  if (!props.draft) return contentTitle(item)
  const field = item.localized?.title
  return field?.kind === 'string' ? field.value : ''
})
const published = computed(() => {
  const item = props.composition.item
  return item && 'publication_id' in item ? item : undefined
})
const heading = computed(() => props.composition.sections.flatMap(section => section.blocks).find(block => block.kind === 'heading'))
</script>
<template>
  <article :lang="language" class="material-composition">
    <h1 v-if="title && !heading" tabindex="-1">{{ title }}</h1>
    <template v-if="composition.configured">
      <CompositionSection
        v-for="(section, index) in composition.sections" :key="index" :section="section" :heading="heading"
        :language="language" :translate="translate" :draft="draft"
      />
    </template>
    <template v-else-if="composition.item">
      <PublicPublicationDetails v-if="published" :item="published" :language="language" :translate="translate" />
      <ContentFields :item="composition.item" :draft="draft" :translate="translate" :language="language" />
    </template>
  </article>
</template>
<style>
.public-site article.material-composition { max-inline-size: none; }
.material-composition > h1, .composition-section.flow > .composition-value { max-inline-size: 50rem; }
.composition-section { display: grid; gap: 1rem; align-items: start; overflow-wrap: anywhere; margin-block: 1.5rem; }
.composition-section.columns { grid-template-columns: repeat(2,minmax(0,1fr)); }
@media(max-width:42rem) { .composition-section.columns { grid-template-columns: minmax(0,1fr); } }
</style>
