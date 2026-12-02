<script setup lang="ts">
import type { PublicContent } from '~/utils/content-fields'
import { authorPath } from '~/utils/public-content'

defineProps<{
  item: PublicContent
  language: string
  translate: (key: 'published_label' | 'publication_author' | 'anonymous_author') => string
  preview?: boolean
}>()
</script>

<template>
  <PublicationDetails
    v-if="item.published_at || item.author" :datetime="item.published_at" :language="language"
    :label="item.publication_date_label || translate('published_label')"
  >
    <template v-if="item.author">
      <span v-if="item.published_at"> · </span>{{ item.author.label || translate('publication_author') }} ·
      <NuxtLink v-if="item.author.login && item.author.profile_id" :to="authorPath(item.language, item.author.profile_id)" :target="preview ? '_blank' : undefined">
        <bdi>{{ item.author.login }}</bdi>
      </NuxtLink>
      <bdi v-else>{{ item.author.credit || translate('anonymous_author') }}</bdi>
    </template>
  </PublicationDetails>
</template>
