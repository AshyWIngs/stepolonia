<script setup lang="ts">
import { formatContentDate } from '~/utils/content-fields'

defineProps<{ datetime: string, name?: string, language: string, label: string }>()
</script>

<template>
  <span class="publication-details">
    {{ label }} · <time :datetime="datetime">{{ formatContentDate(datetime, language, 'long') }}</time>
    <span v-if="name"> · <bdi>{{ name }}</bdi></span>
  </span>
</template>

<style scoped>
.publication-details { display: block; font-size: .875em; overflow-wrap: anywhere; }
</style>
