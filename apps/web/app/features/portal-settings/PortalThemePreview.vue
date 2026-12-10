<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { components } from '@stepolonia/sdk'
import { usePublicApi } from '~/composables/usePublicApi'
import { themeVariables, type EditableTheme } from '~/utils/theme-appearance'
import { resolveHomeSections } from '~/utils/portal-home'

const props = defineProps<{
  configuration?: EditableTheme
  language: string
  name: string
  unpublished: boolean
  translate: (key: string) => string
}>()

const mode = ref<'light' | 'dark'>('light')
const narrow = ref(false)
const site = ref<components['schemas']['Publication']>()
const home = ref<components['schemas']['HomeResponse']>()
const sections = computed(() => resolveHomeSections(home.value?.sections ?? []))
const contentLanguage = computed(() => site.value?.languages.find(language => language.code === props.language))
const error = ref(false)
const { client, request } = usePublicApi()

async function load(language: string, active: () => boolean) {
  home.value = undefined
  error.value = false
  try {
    const [publication, page] = await Promise.all([
      request(() => client.getSite({ query: { lang: language } })),
      request(() => client.getHome({ query: { language } })),
    ])
    if (!active()) return
    if (!publication.data || !page.data) {
      error.value = true
      return
    }
    site.value = publication.data
    home.value = page.data
  }
  catch {
    if (active()) error.value = true
  }
}

watch(() => props.language, (language, _, onCleanup) => {
  if (!import.meta.client) return
  let current = true
  onCleanup(() => { current = false })
  void load(language, () => current)
}, { immediate: true })

function text(key: string) {
  return site.value?.messages[key] ?? props.translate(key)
}
</script>

<template>
  <section class="theme-preview" :aria-label="translate('admin.theme_preview')">
    <h3>{{ name }}</h3>
    <small>{{ translate(unpublished ? 'admin.draft_status_unpublished' : 'admin.theme_active') }}</small>
    <div class="theme-preview-controls">
      <label>
        {{ translate('theme.label') }}
        <select v-model="mode">
          <option value="light">{{ translate('theme.light') }}</option>
          <option value="dark">{{ translate('theme.dark') }}</option>
        </select>
      </label>
      <label><input v-model="narrow" type="checkbox"> {{ translate('admin.theme_narrow') }}</label>
    </div>
    <p v-if="error" role="alert">{{ translate('admin.theme_preview_error') }}</p>
    <p v-else-if="!home">{{ translate('admin.working') }}</p>
    <div
      v-else-if="site && contentLanguage" class="public-site theme-preview-page" :class="{ narrow }"
      :data-appearance="configuration?.layout"
      :style="{ ...themeVariables(configuration), '--site-accent': site.settings.accent, colorScheme: mode }"
      :lang="contentLanguage.code" :dir="contentLanguage.direction"
    >
      <header class="site-header"><div class="site-name"><ThemeBrand :name="site.settings.title" :theme="configuration" :mode="mode" draft /></div></header>
      <PortalHomeIntro
        :title="home.intro?.title ?? site.settings.title" :body="home.intro?.body" :hero="home.intro?.hero"
        :disable-cover="home.intro?.disable_cover"
        :source-sections="sections"
        :language="home.intro ? contentLanguage.code : site.settings.default_language"
        :layout="configuration?.layout" preview
      />
      <PortalHomeSections
        :sections="sections" :order="home.section_order" :language="contentLanguage.code"
        :layout="configuration?.layout" :ui-language="site.language.code" :direction="contentLanguage.direction" :translate="text" preview
      />
    </div>
  </section>
</template>

<style scoped>
.theme-preview-controls { display: flex; align-items: end; flex-wrap: wrap; gap: .75rem 1.25rem; margin-block: .75rem; }
.theme-preview h3 { margin-block: 0 .2rem; }
.theme-preview-page.public-site { min-block-size: 0; margin: 0; padding: 1rem; background: var(--public-background); color: var(--public-text); border: 1px solid var(--public-border); border-radius: .45rem; overflow-wrap: anywhere; }
.theme-preview-page.narrow { max-inline-size: 24rem; }
.theme-preview-page.public-site :deep(a[href]:not(.intro-actions a)) { color: var(--public-link); }
.theme-preview-page.public-site :deep(a[href]:focus-visible) { outline-color: var(--public-link); }
</style>
