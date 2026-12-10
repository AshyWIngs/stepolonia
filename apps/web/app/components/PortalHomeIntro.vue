<script setup lang="ts">
import { computed } from 'vue'
import type { components } from '@stepolonia/sdk'
import { leadingMarkdownCover } from '~/utils/markdown'
import { contentPath } from '~/utils/public-content'
import type { HomeSectionLink, HomeSectionName } from '~/utils/portal-home'
import type { ThemeConfiguration } from '~/utils/theme-appearance'

const props = defineProps<{
  title: string
  body?: string
  language: string
  direction?: 'ltr' | 'rtl'
  draft?: boolean
  preview?: boolean
  layout?: ThemeConfiguration['layout']
  hero?: components['schemas']['PublicHomeHero']
  available?: readonly HomeSectionName[]
  sourceSections?: readonly HomeSectionLink[]
  disableCover?: boolean
}>()
const editorial = computed(() => props.layout === 'editorial')
const legacyCover = computed(() => !props.disableCover && editorial.value && props.body ? leadingMarkdownCover(props.body) : undefined)
const dedicatedCover = computed(() => !props.disableCover && props.hero?.cover ? leadingMarkdownCover(props.hero.cover)?.image : undefined)
const cover = computed(() => dedicatedCover.value ?? legacyCover.value?.image)
const text = computed(() => props.hero?.lead ? undefined : (dedicatedCover.value ? props.body : legacyCover.value?.remainder ?? props.body))
const actions = computed(() => [
  { link: props.hero?.primary, primary: true },
  { link: props.hero?.secondary, primary: false },
].flatMap(({ link, primary }) => {
  if (!link) return []
  const namespace = props.sourceSections
    ? props.sourceSections.find(section => section.slot === link.section)?.namespace
    : props.available?.includes(link.section) ? link.section : undefined
  return namespace ? [{ ...link, primary, path: contentPath(namespace, props.language) }] : []
}))
</script>

<template>
  <section class="home-intro" :class="{ 'with-cover': cover, 'editorial-intro': editorial }" :lang="language" :dir="direction">
    <div class="intro-copy">
      <p v-if="hero?.eyebrow" class="intro-eyebrow">{{ hero.eyebrow }}</p>
      <h1 tabindex="-1">{{ title }}</h1>
      <ContentTime v-if="hero?.date" :datetime="hero.date" :language="language" />
      <p v-if="hero?.lead" class="intro-lead">{{ hero.lead }}</p>
      <ContentMarkdown v-if="text" :source="text" :draft="draft" />
      <div v-if="actions.length" class="intro-actions">
        <a
          v-for="action in actions" :key="String(action.primary)" :href="action.path"
          :class="{ primary: action.primary }" :target="draft || preview ? '_blank' : undefined" :rel="draft || preview ? 'noopener' : undefined"
        >{{ action.label }} <span aria-hidden="true">→</span></a>
      </div>
    </div>
    <img v-if="cover" class="home-cover" :src="cover.src" :alt="cover.alt" fetchpriority="high" :referrerpolicy="draft ? 'same-origin' : 'no-referrer'">
  </section>
</template>

<style scoped>
.home-intro {
  padding-block: clamp(1.75rem, 5vw, 3.25rem);
  border-block-end: 1px solid var(--public-border, currentColor);
}
.home-intro h1 {
  margin: 0;
  color: var(--public-text);
  font: 400 clamp(2.5rem, 8vw, 5rem)/1.15 Georgia, serif;
  letter-spacing: normal;
}
.home-intro :deep(.article-body) {
  max-inline-size: 54ch;
  margin-block-start: .75rem;
  font-size: clamp(1.125rem, 2vw, 1.5rem);
  overflow-wrap: anywhere;
}
.home-intro :deep(.article-body > :first-child) { margin-block-start: 0; }
.home-intro :deep(.article-body > :last-child) { margin-block-end: 0; }
.home-intro.with-cover { display: grid; gap: 1.5rem; align-items: center; }
.home-cover { inline-size: 100%; aspect-ratio: 16 / 10; object-fit: cover; border-radius: .45rem; }
.intro-copy { min-inline-size: 0; overflow-wrap: anywhere; }
.intro-eyebrow { color: var(--public-link); font-size: .76rem; font-weight: 750; letter-spacing: .08em; text-transform: uppercase; }
.intro-lead { color: var(--public-muted); font-size: 1.125rem; line-height: 1.6; max-inline-size: 46ch; margin-block-end: 1.3rem; }
.intro-actions { display: flex; flex-wrap: wrap; gap: .65rem; margin-block-start: 1rem; }
.intro-actions a[href] {
  box-sizing: border-box;
  display: inline-flex; align-items: center; gap: .65rem; padding: .55rem 1rem; min-block-size: 44px;
  color: var(--public-text); background: var(--public-surface); border: 1px solid var(--public-border);
  border-radius: .35rem; text-decoration: none; font: 650 .9rem/1.3 system-ui, sans-serif;
}
.intro-actions a.primary[href] { color: var(--public-surface); background: var(--public-link); border-color: var(--public-link); }
.intro-actions a[href]:hover { text-decoration: underline; }
.editorial-intro { background: var(--public-surface); padding-block: 1.5rem; }
.editorial-intro h1 { font-size: clamp(2.15rem, 5cqi, 3.55rem); font-weight: 700; letter-spacing: -.035em; }
.editorial-intro .home-cover { border-radius: .3rem; }
@container (min-width: 51rem) {
  .home-intro.with-cover { grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr); }
  .editorial-intro.with-cover { padding-block: 0; gap: 0; }
  .editorial-intro.with-cover .intro-copy { padding: 2rem; }
  .editorial-intro .home-cover { block-size: 100%; min-block-size: 26rem; border-radius: 0; }
}
</style>
