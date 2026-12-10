<script setup lang="ts">
import { computed } from 'vue'
import type { DraftComposition } from '~/utils/public-composition'
const props = defineProps<{ page: DraftComposition, language: string, translate: (key: string) => string }>()
const heading = computed(() => props.page.sample_card?.sections.some(section => section.blocks.some(block => block.kind === 'heading')))
const title = computed(() => props.page.item?.localized.title)
</script>
<template>
  <ul v-if="page.sample_card" class="article-list">
    <li>
      <h2 v-if="!heading && title?.kind === 'string'">{{ title.value }}</h2>
      <div v-for="(section, index) in page.sample_card.sections" :key="index" :class="['composition-section', section.layout]">
        <CompositionValue v-for="(block, position) in section.blocks" :key="position" :block="block" :language="language" :translate="translate" draft />
      </div>
    </li>
  </ul>
  <p v-else class="note">{{ translate('empty') }}</p>
</template>
