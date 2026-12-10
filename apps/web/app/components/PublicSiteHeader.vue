<script setup lang="ts">
import { useNuxtApp, useRoute, useRouter, useState } from '#imports'
import { computed, onMounted, useTemplateRef, watch } from 'vue'
import type { components } from '@stepolonia/sdk'
import { usePortalLanguagePreference } from '~/composables/usePortalLanguagePreference'
import { usePublicTheme } from '~/composables/usePublicTheme'
import { usePublicUi } from '~/composables/usePublicUi'
import { contentPath, homePath, type ContentNamespace } from '~/utils/public-content'
import type { HomeSectionLink, HomeSectionOrder } from '~/utils/portal-home'

type Language = components['schemas']['LanguageDTO']

const props = defineProps<{
  languages: Language[]
  collectionName?: string
  namespace?: ContentNamespace
  current: Language
  currentPath?: string
  translations?: { language: string, slug: string }[]
  available?: readonly ContentNamespace[]
  sourceSections?: readonly HomeSectionLink[]
  detail?: boolean
  author?: boolean
  order?: HomeSectionOrder
}>()

const preference = usePortalLanguagePreference()
const route = useRoute()
const router = useRouter()
const nuxt = useNuxtApp()
const focusTarget = useState<{ path: string } | null>('public-language-focus', () => null)
const preferences = useTemplateRef('preferences')
const { publication, t } = usePublicUi()
const theme = usePublicTheme()
const site = publication?.settings
const editorial = publication?.theme?.layout === 'editorial'
const showIntroduction = computed(() => props.namespace && props.current.code === site?.default_language)
const publishedLanguages = new Set(publication?.languages.map(language => language.code))
function languageHref(code: string, slug?: string) {
  if (code === props.current.code && props.currentPath) return props.currentPath
  return props.namespace ? contentPath(props.namespace, code, slug) : homePath(code)
}
const choices = computed(() => {
  const slugs = new Map(props.translations?.map(translation => [translation.language, translation.slug]))
  return props.languages
    .filter(language => publishedLanguages.has(language.code) && (!props.translations || slugs.has(language.code)))
    .map(language => ({
      ...language,
      href: languageHref(language.code, slugs.get(language.code)),
    }))
})
const hasAlternateLanguage = computed(() => choices.value.some(language => language.code !== props.current.code))

function restoreFocusOnArrival(path: string) {
  focusTarget.value = { path }
  const request = focusTarget.value
  let arrived = false
  function clear() {
    if (focusTarget.value === request) focusTarget.value = null
    document.removeEventListener('focusin', clear)
    window.removeEventListener('popstate', clear)
    stopRoute()
    stopPage()
    stopError()
  }
  const stopRoute = watch(router.currentRoute, (to) => {
    if (arrived || to.fullPath !== path) clear()
    else arrived = true
  }, { flush: 'sync' })
  const stopPage = nuxt.hook('page:finish', () => {
    if (router.currentRoute.value.fullPath === path) clear()
  })
  const stopError = nuxt.hook('app:error', clear)
  document.addEventListener('focusin', clear, { once: true })
  window.addEventListener('popstate', clear, { once: true })
  return clear
}

async function followLanguage(code: string, href: string, keyboard: boolean) {
  preference.value = code
  const path = router.resolve(href).fullPath
  const clearFocus = keyboard && code !== props.current.code ? restoreFocusOnArrival(path) : undefined
  const failure = await router.push(href).catch(() => true)
  if (failure || router.currentRoute.value.fullPath !== path) clearFocus?.()
}

onMounted(() => {
  if (focusTarget.value?.path !== route.fullPath) return
  focusTarget.value = null
  // The theme control is the next header control when the destination has no alternate language.
  preferences.value?.querySelector('summary')?.focus()
})
</script>

<template>
  <header class="site-header" :class="{ 'editorial-header': editorial }">
    <div class="site-identity" :lang="site?.default_language">
      <p v-if="!editorial && showIntroduction && site?.tagline" class="eyebrow">{{ site.tagline }}</p>
      <NuxtLink :to="homePath(current.code)" class="site-name">
        <ThemeBrand :name="site?.title ?? ''" :theme="publication?.theme" :mode="theme" />
      </NuxtLink>
      <p v-if="editorial && current.code === site?.default_language && site.tagline" class="brand-tagline">{{ site.tagline }}</p>
    </div>
    <div v-if="publication" ref="preferences" class="site-preferences">
      <LanguageSwitcher
        :label="t('common.language')" :current="current" :choices="choices"
        :flags="publication.language_flags"
        :static-label-visible="!hasAlternateLanguage"
        @follow="followLanguage"
      />
      <ThemeSwitcher v-model="theme" :translate="t" />
    </div>
    <div v-if="namespace && site && ((showIntroduction && site.description) || site.notice)" class="site-blurb" :lang="site.default_language">
      <p v-if="showIntroduction && site.description" class="site-description">{{ site.description }}</p>
      <p v-if="site.notice" class="note">{{ site.notice }}</p>
    </div>
    <p v-if="!hasAlternateLanguage" class="site-interface-language site-content-language">
      {{ t('common.language') }} ·
      <span :lang="current.code" :dir="current.direction">{{ current.native_name }}</span>
    </p>
    <p v-if="publication && current.code !== publication.language.code" class="site-interface-language">
      {{ t('common.interface_texts') }}
      <span :lang="publication.language.code" :dir="publication.language.direction">{{ publication.language.native_name }}</span>
    </p>
    <ContentCollectionNav
      v-if="!author || editorial" :key="route.path" :namespace="namespace" :collection-name="collectionName" :language="current.code" :available="available"
      :detail="detail" :editorial="editorial" :author="author" :order="order" :source-sections="sourceSections"
    />
  </header>
</template>

<style scoped>
.site-header > .collection-nav { grid-column: 1 / -1; }
.editorial-header {
  --toolbar-height: 44px;
  --mobile-brand-height: 4rem;
  position: relative;
  isolation: isolate;
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 0;
  background: var(--public-surface);
}
.editorial-header::before, .editorial-header .site-preferences::before {
  content: "";
  position: absolute;
  z-index: -1;
  inset: 0;
  box-shadow: 0 0 0 100vmax var(--public-surface);
  clip-path: inset(0 -100vmax);
  pointer-events: none;
}
.editorial-header .site-preferences {
  position: relative;
  isolation: isolate;
  z-index: 1;
  grid-row: 1;
  grid-column: 1 / -1;
  min-block-size: var(--toolbar-height);
  justify-content: end;
  padding-inline: .5rem;
  color: var(--theme-toolbar-text, #f5f7fa);
  background: var(--theme-toolbar-background, #0b2545);
  color-scheme: dark;
}
.editorial-header .site-preferences::before { box-shadow: 0 0 0 100vmax var(--theme-toolbar-background, #0b2545); }
.editorial-header .site-identity {
  box-sizing: border-box;
  grid-column: 1 / -1; display: flex; align-items: center; flex-wrap: wrap; gap: .65rem 1.25rem;
  min-block-size: 6rem; padding: .65rem .75rem;
}
.brand-tagline { margin: 0; max-inline-size: 24ch; padding-inline-start: 1rem; border-inline-start: 1px solid var(--public-border); color: var(--public-muted); font-size: .8rem; }
.editorial-header .site-interface-language { padding-inline: .75rem; }
.editorial-header .site-blurb { grid-row: 4; padding-inline: .75rem; }
@container (max-width: 48rem) {
  .editorial-header .site-preferences { justify-content: space-between; }
  .editorial-header .site-identity { min-block-size: var(--mobile-brand-height); padding-inline-end: 3.5rem; }
  .brand-tagline, .editorial-header .site-description { display: none; }
  .editorial-header :deep(.navigation-toggle) {
    position: absolute;
    inset-block-start: calc(var(--toolbar-height) + (var(--mobile-brand-height) - 44px) / 2);
    inset-inline-end: 0;
  }
}
</style>
