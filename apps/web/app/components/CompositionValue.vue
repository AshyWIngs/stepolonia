<script setup lang="ts">
import { computed } from 'vue'
import { formatContentValue, readableContentKey } from '~/utils/content-fields'
import { isManagedImage } from '~/utils/markdown-urls'
import { compositionLink, type DisplayBlock } from '~/utils/public-composition'
const props = defineProps<{ block: DisplayBlock, language: string, translate: (key: string) => string, draft?: boolean, pageHeading?: boolean, headingLink?: string }>()
const button = computed(() => ['primary', 'secondary'].includes(props.block.tone ?? ''))
const value = computed(() => props.block.value)
const label = computed(() => props.block.label || readableContentKey(props.block.field_key ?? ''))
const target = computed(() => compositionLink(props.block.url))
</script>
<template>
  <component :is="pageHeading ? 'h1' : 'h2'" v-if="block.kind === 'heading'" :tabindex="pageHeading ? -1 : undefined">
    <NuxtLink v-if="headingLink" :to="headingLink">{{ block.label }}</NuxtLink><template v-else>{{ block.label }}</template>
  </component>
  <figure v-else-if="block.kind === 'image' && block.url && isManagedImage(block.url)">
    <img :src="block.url" :alt="block.label ?? ''" loading="lazy" decoding="async">
  </figure>
  <NuxtLink v-else-if="block.kind === 'link' && target" :to="target" :class="button ? ['action', block.tone] : undefined" :target="draft ? '_blank' : undefined">
    {{ label || target }} <span v-if="button" aria-hidden="true">→</span>
  </NuxtLink>
  <div v-else-if="value" :data-field="block.field_key">
    <template v-if="value.kind === 'markdown'">
      <h3 v-if="block.label && !block.tone">{{ block.label }}</h3>
      <ContentMarkdown :source="value.value" :draft="draft" />
    </template>
    <p v-else-if="block.tone && (value.kind === 'string' || value.kind === 'text')" :class="block.tone">{{ value.value }}</p>
    <ContentTime v-else-if="value.kind === 'datetime' && block.format === 'date'" :datetime="value.value" :language="language" />
    <dl v-else>
      <dt v-if="label">{{ label }}</dt>
      <dd>
        <ContentTime v-if="value.kind === 'datetime'" :datetime="value.value" :language="language" :with-time="block.format !== 'date'" />
        <img v-else-if="typeof value.value === 'string' && String(value.kind) === 'image' && isManagedImage(value.value)" :src="value.value" :alt="label">
        <template v-else-if="value.kind === 'boolean'">{{ translate(value.value ? 'common.yes' : 'common.no') }}</template>
        <template v-else>{{ formatContentValue(value, language) }}</template>
      </dd>
    </dl>
  </div>
</template>
<style scoped>
dl,dd,figure {margin:0}
dt {font-weight:600}
dd {white-space:pre-line;overflow-wrap:anywhere}
img {max-inline-size:100%;height:auto}
p { margin: 0; }
.eyebrow { color: var(--public-link); font-size: .76rem; font-weight: 750; letter-spacing: .08em; text-transform: uppercase; }
.lead { color: var(--public-muted); font-size: 1.125rem; line-height: 1.6; max-inline-size: 46ch; }
.action[href] { box-sizing: border-box; display: inline-flex; align-items: center; gap: .65rem; min-block-size: 44px; padding: .55rem 1rem; border-radius: .35rem; border: 1px solid var(--public-border); color: var(--public-text); background: var(--public-surface); font: 650 .9rem/1.3 system-ui,sans-serif; text-decoration: none; }
.action.primary[href] { background: var(--public-link); border-color: var(--public-link); color: var(--public-surface); }
.action:hover { text-decoration: underline; }
</style>
