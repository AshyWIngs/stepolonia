<script setup lang="ts">
defineProps<{ datetime?: string, name?: string, language: string, label: string }>()
</script>

<template>
  <span v-if="datetime || name || $slots.default" class="publication-details">
    <ContentTime v-if="datetime" :datetime="datetime" :language="language" :label="label" with-time />
    <bdi v-if="name">{{ name }}</bdi>
    <slot />
  </span>
</template>

<style scoped>
.publication-details { display: flex; flex-wrap: wrap; column-gap: .6em; font-size: .875em; overflow-wrap: anywhere; }
</style>
