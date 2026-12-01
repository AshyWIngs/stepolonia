<script setup lang="ts">
defineProps<{
  title: string
  body?: string
  language: string
  direction?: 'ltr' | 'rtl'
}>()
</script>

<template>
  <section class="home-intro" :lang="language" :dir="direction">
    <h1 tabindex="-1">{{ title }}</h1>
    <ContentMarkdown v-if="body" :source="body" />
  </section>
</template>

<style scoped>
.home-intro {
  padding-block: clamp(1.75rem, 5vw, 3.25rem);
  border-block-end: 1px solid var(--public-border, currentColor);
}
.home-intro h1 { margin: 0; font-size: clamp(2.5rem, 8vw, 5rem); }
.home-intro :deep(.article-body) {
  max-inline-size: 54ch;
  margin-block-start: .75rem;
  font-size: clamp(1.125rem, 2vw, 1.5rem);
  overflow-wrap: anywhere;
}
.home-intro :deep(.article-body > :first-child) { margin-block-start: 0; }
.home-intro :deep(.article-body > :last-child) { margin-block-end: 0; }
</style>
