<script setup lang="ts">
import { computed } from 'vue'
import type { ThemeMode } from '~/composables/usePublicTheme'
import { draftBrandImage, themeImageURL, type EditableTheme } from '~/utils/theme-appearance'

const props = defineProps<{
  name: string
  theme?: EditableTheme
  mode: ThemeMode
  draft?: boolean
}>()
const lightLogo = computed(() => props.draft ? draftBrandImage(props.theme, 'light_logo') : themeImageURL(props.theme?.light_logo))
const darkLogo = computed(() => props.draft ? draftBrandImage(props.theme, 'dark_logo') : themeImageURL(props.theme?.dark_logo))
const logo = computed(() => props.mode === 'dark'
  ? darkLogo.value || lightLogo.value
  : lightLogo.value || darkLogo.value)
</script>

<template>
  <picture v-if="logo" class="theme-brand">
    <source v-if="mode === 'system' && darkLogo" media="(prefers-color-scheme: dark)" :srcset="darkLogo">
    <img :src="logo" :alt="name" referrerpolicy="no-referrer" fetchpriority="high">
  </picture>
  <template v-else>{{ name }}</template>
</template>

<style scoped>
.theme-brand { display: inline-block; vertical-align: middle; max-inline-size: 100%; }
.theme-brand img { display: block; inline-size: clamp(8rem, 23cqi, 15rem); max-inline-size: 100%; block-size: 3.5rem; object-fit: contain; }
.editorial-header .theme-brand img { inline-size: clamp(9rem, 17cqi, 15rem); block-size: auto; max-block-size: 5rem; object-position: left center; }
@container (max-width: 48rem) {
  .editorial-header .theme-brand img { max-block-size: 3.5rem; }
}
</style>
