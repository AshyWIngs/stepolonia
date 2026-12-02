<script setup lang="ts">
defineProps<{ datetime?: string, name?: string, language: string, label: string }>()
</script>

<template>
  <span v-if="datetime || name || $slots.default" class="publication-details">
    <template v-if="datetime">{{ label }} · <ContentTime :datetime="datetime" :language="language" time-style="long" /></template>
    <span v-if="name"> · <bdi>{{ name }}</bdi></span>
    <slot />
  </span>
</template>

<style scoped>
.publication-details { display: block; font-size: .875em; overflow-wrap: anywhere; }
</style>
