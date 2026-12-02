<script setup lang="ts">
import { computed } from 'vue'
import { useAsyncData } from '#imports'
import { usePublicContent } from '~/composables/usePublicContent'
import { usePublicUi } from '~/composables/usePublicUi'
import { contentCollectionTitle, contentPath, homePath, type ContentNamespace } from '~/utils/public-content'

const props = defineProps<{
  namespace?: ContentNamespace
  available?: readonly ContentNamespace[]
  language: string
  detail?: boolean
}>()

const { t } = usePublicUi()
const content = usePublicContent()
const alternate = computed(() => props.namespace === 'articles' ? 'events' : 'articles')
const { data: alternateAvailable } = await useAsyncData(
  () => `collection-navigation:${props.namespace ?? 'home'}:${props.language}`,
  () => props.namespace ? content.collectionAvailable(alternate.value, props.language) : Promise.resolve(false),
)
const visible = computed<ContentNamespace[]>(() => {
  if (props.available) return (['articles', 'events'] as const).filter(namespace => props.available?.includes(namespace))
  const active = props.namespace
  if (!active) return []
  if (!alternateAvailable.value) return [active]
  return alternate.value === 'articles' ? [alternate.value, active] : [active, alternate.value]
})
</script>

<template>
  <nav :aria-label="t('navigation')" class="collection-nav">
    <NuxtLink :to="homePath(language)" :aria-current="namespace ? undefined : 'page'">{{ t('errors.home') }}</NuxtLink>
    <NuxtLink
      v-for="entry in visible" :key="entry" :to="contentPath(entry, language)"
      :aria-current="entry === namespace ? (detail ? 'location' : 'page') : undefined"
    >{{ t(contentCollectionTitle(entry)) }}</NuxtLink>
  </nav>
</template>

<style scoped>
.collection-nav {
  display: flex;
  flex-wrap: wrap;
  gap: .25rem .75rem;
  border-block-end: 1px solid currentColor;
}

.collection-nav a {
  display: inline-flex;
  align-items: center;
  min-height: 44px;
  box-sizing: border-box;
  padding: .5rem .75rem;
  border-block-end: .2rem solid transparent;
  color: inherit;
  overflow-wrap: anywhere;
}

.collection-nav a[aria-current] {
  border-block-end-color: currentColor;
  font-weight: 700;
  text-decoration: none;
}
</style>
