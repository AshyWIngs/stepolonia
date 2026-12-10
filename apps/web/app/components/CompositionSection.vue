<script setup lang="ts">
import { computed } from 'vue'
import { compositionLink, type DisplayBlock, type PageComposition } from '~/utils/public-composition'
type Section = PageComposition['sections'][number]
type Block = Section['blocks'][number]
const props = defineProps<{ section: Section, heading?: DisplayBlock, language: string, translate: (key: string) => string, draft?: boolean }>()
const groups = computed(() => {
  const result: Block[][] = []
  for (const block of props.section.blocks) {
    const previous = result.at(-1)
    if (block.kind === 'link' && previous?.[0]?.kind === 'link') previous.push(block)
    else result.push([block])
  }
  return result
})
const cover = computed(() => props.section.layout === 'feature' ? props.section.blocks.find(block => block.kind === 'image') : undefined)
</script>
<template>
  <div :class="['composition-section', section.layout, { 'has-cover': cover }]">
    <template v-for="(group, index) in groups" :key="index">
      <div v-if="group[0]?.kind === 'link'" class="composition-links">
        <CompositionValue v-for="(block, pos) in group" :key="pos" :block="block" :language="language" :translate="translate" :draft="draft" />
      </div>
      <section v-else-if="group[0]?.kind === 'feed'" class="composition-feed">
        <h2 v-if="group[0].label">
          <NuxtLink v-if="compositionLink(group[0].url)" :to="compositionLink(group[0].url)" :target="draft ? '_blank' : undefined">
            {{ group[0].label }} <span aria-hidden="true">→</span>
          </NuxtLink>
          <template v-else>{{ group[0].label }}</template>
        </h2>
        <CompositionCards v-if="group[0].cards?.length" :cards="group[0].cards" :language="language" :translate="translate" :style-name="group[0].card_style ?? 'grid'" :draft="draft" />
        <p v-else class="note">{{ translate('empty') }}</p>
      </section>
      <CompositionValue
        v-else-if="group[0]" :class="cover === group[0] ? 'composition-cover' : 'composition-value'"
        :block="group[0]" :page-heading="heading === group[0]" :language="language" :translate="translate" :draft="draft"
      />
    </template>
  </div>
</template>
<style scoped>
.composition-links { display: flex; flex-wrap: wrap; align-items: center; gap: .65rem; }
.composition-feed { min-inline-size: 0; }
.composition-feed h2 { margin: 0 0 .85rem; font-size: clamp(1.5rem, 4cqi, 2.25rem); }
.composition-feed h2 a { display: inline-flex; align-items: center; gap: .35em; min-block-size: 44px; }
.feature { position: relative; display: flex; flex-direction: column; justify-content: center; align-items: stretch; gap: .85rem; padding-block: 1.5rem; border-block-end: 1px solid var(--public-border); }
.feature h1 { font-size: clamp(2.15rem, 5cqi, 3.55rem); line-height: 1.12; margin: 0; }
[data-appearance="editorial"] .feature { margin-block-start: 0; background: var(--public-surface); }
[data-appearance="editorial"] .feature h1 { font-weight: 700; letter-spacing: -.035em; }
.feature :deep(.composition-cover img) { display: block; inline-size: 100%; aspect-ratio: 16 / 10; object-fit: cover; }
@container (min-width: 51rem) {
  .feature.has-cover { box-sizing: border-box; min-block-size: 26rem; padding: 2rem; padding-inline-end: calc(54.5% + 2rem); }
  .feature .composition-cover { position: absolute; inset-block: 0; inset-inline-end: 0; inline-size: 54.5%; }
  .feature :deep(.composition-cover img) { block-size: 100%; }
}
</style>
