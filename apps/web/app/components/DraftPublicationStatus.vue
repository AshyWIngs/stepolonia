<script setup lang="ts">
import type { EditorMetadata } from '~/utils/admin-content'

defineProps<{
  author?: string
  links: EditorMetadata['published']
  portalHome?: boolean
  uiLanguage: string
  languageName: (code: string) => string
  translate: (key: string) => string
}>()
</script>

<template>
  <div class="reader-status">
    <span v-if="author">{{ translate('publication_author') }} · <bdi>{{ author }}</bdi></span>
    <span v-if="links.length" class="published-languages">
      {{ translate('admin.draft_status_published') }}
      <template v-for="(item, index) in links" :key="item.language">
        <span v-if="index">, </span><a
          :href="item.canonical_url" :lang="portalHome ? undefined : item.language" :hreflang="item.language" target="_blank" rel="noopener"
          :title="translate('admin.content_links_new_tab')"
        ><template v-if="portalHome">{{ translate('admin.home_open_published') }} · </template><bdi :lang="item.language">{{ languageName(item.language) }}</bdi></a>
      </template>
    </span>
    <span v-else>{{ translate('admin.content_not_published') }}</span>
    <span v-if="links.length">{{ translate('admin.content_reader_draft') }}</span>
    <span v-for="item in links" :key="item.language" class="draft-publication">
      <bdi :lang="item.language">{{ languageName(item.language) }}</bdi>
      <PublicationDetails
        :datetime="item.published_at" :name="item.publisher_login ?? translate('admin.publisher_unknown')"
        :language="uiLanguage" :label="translate('published_label')"
      />
    </span>
  </div>
</template>

<style scoped>
.reader-status { display: grid; gap: .25rem; color: var(--admin-muted); font-size: .9rem; }
.published-languages { color: var(--admin-text); }
</style>
