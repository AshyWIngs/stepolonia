<script setup lang="ts">
import { computed, onMounted, ref, useId, useTemplateRef } from 'vue'
import { useAsyncData } from '#imports'
import { usePublicContent } from '~/composables/usePublicContent'
import { usePublicUi } from '~/composables/usePublicUi'
import { contentCollectionTitle, contentPath, homePath, type ContentNamespace } from '~/utils/public-content'
import { firstHomeSection, homeSectionLabel, type HomeSectionLink, type HomeSectionOrder } from '~/utils/portal-home'

const props = defineProps<{
  collectionName?: string
  namespace?: ContentNamespace
  available?: readonly ContentNamespace[]
  language: string
  detail?: boolean
  editorial?: boolean
  author?: boolean
  order?: HomeSectionOrder
  sourceSections?: readonly HomeSectionLink[]
}>()

const { t, publication } = usePublicUi()
const content = usePublicContent()
const alternate = computed(() => props.namespace === 'articles' ? 'events' : 'articles')
const { data: alternateAvailable } = await useAsyncData(
  () => `collection-navigation:${props.namespace ?? 'home'}:${props.language}`,
  () => props.namespace ? content.collectionAvailable(alternate.value, props.language) : Promise.resolve(false),
)
const { data: authorSections } = await useAsyncData(
  () => `author-navigation:${props.language}`,
  () => content.homeSections(props.language, new Map([['articles', 1], ['events', 1]])),
  { immediate: props.author === true },
)
const sections = computed<ContentNamespace[]>(() => {
  if (props.available) return (['articles', 'events'] as const).filter(namespace => props.available?.includes(namespace))
  if (props.author) return authorSections.value?.map(section => section.namespace) ?? []
  const active = props.namespace
  if (!active) return []
  if (!alternateAvailable.value) return [active]
  return alternate.value === 'articles' ? [alternate.value, active] : [active, alternate.value]
})
const { data: editorialOrder } = await useAsyncData(
  () => `editorial-navigation-order:${props.language}`,
  () => content.homeOrder(props.language),
  { immediate: props.editorial === true && !props.sourceSections && !props.order },
)
const visible = computed(() => {
  const order = props.order ?? editorialOrder.value
  if (!props.editorial || !order) return sections.value
  const first = firstHomeSection(order)
  return sections.value.includes(first) ? [first, ...sections.value.filter(section => section !== first)] : sections.value
})
const links = computed(() => props.sourceSections?.map(section => ({
  namespace: section.namespace, name: homeSectionLabel(section, t),
})) ?? visible.value.map(namespace => ({ namespace, name: namespace === props.namespace && props.collectionName ? props.collectionName : t(contentCollectionTitle(namespace)) })))
const open = ref(false)
const interactive = ref(false)
onMounted(() => { interactive.value = true })
const id = useId()
const toggle = useTemplateRef('toggle')
function closeFromKeyboard() {
  if (!open.value) return
  open.value = false
  toggle.value?.focus()
}
</script>

<template>
  <nav :aria-label="t('navigation')" class="collection-nav" :class="{ 'editorial-nav': editorial, interactive }" @keydown.esc="closeFromKeyboard">
    <button
      v-if="editorial" ref="toggle" class="navigation-toggle" type="button" :aria-label="publication?.messages.menu ?? t('navigation')"
      :aria-expanded="open" :aria-controls="id" @click="open = !open"
    >
      <span aria-hidden="true">☰</span>
    </button>
    <div :id="id" class="navigation-links" :class="{ open }">
      <NuxtLink :to="homePath(language)" :aria-current="namespace || author ? undefined : 'page'">{{ t('errors.home') }}</NuxtLink>
      <NuxtLink
        v-for="entry in links" :key="entry.namespace" :to="contentPath(entry.namespace, language)"
        :aria-current="entry.namespace === namespace ? (detail ? 'location' : 'page') : undefined"
      >{{ entry.name }}</NuxtLink>
    </div>
  </nav>
</template>

<style scoped>
.navigation-links {
  display: flex;
  flex-wrap: wrap;
  gap: .25rem .75rem;
}

.collection-nav {
  border-block-end: 1px solid currentColor;
}

.navigation-toggle { display: none; }
.editorial-nav a { font: 650 .92rem/1.4 system-ui, sans-serif; text-decoration: none; }
.editorial-nav a:hover { text-decoration: underline; }
@container (max-width: 48rem) {
  .editorial-nav.interactive .navigation-toggle {
    display: grid; place-items: center; inline-size: 44px; block-size: 44px; padding: 0;
    background: var(--public-surface); color: var(--public-text); border: 0; border-radius: .25rem;
    font: 650 1.2rem/1 system-ui, sans-serif;
  }
  .editorial-nav .navigation-toggle:focus-visible { outline: .15rem solid var(--public-link); outline-offset: -.15rem; }
  .editorial-nav.interactive .navigation-links { display: none; }
  .editorial-nav .navigation-links.open { display: grid; gap: 0; }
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
