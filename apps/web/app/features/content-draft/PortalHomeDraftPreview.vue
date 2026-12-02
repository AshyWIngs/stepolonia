<script setup lang="ts">
import { onMounted, ref, useId } from 'vue'
import type { PortalHomePreviewData } from './portal-home-draft'

defineProps<PortalHomePreviewData & {
  translate: (key: string) => string
}>()
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement>()
const titleID = useId()

onMounted(() => dialog.value?.showModal())
</script>

<template>
  <dialog ref="dialog" class="home-draft-preview" :aria-labelledby="titleID" @close="emit('close')">
    <header class="home-draft-header">
      <h2 :id="titleID">
        {{ translate('admin.home_preview') }} · <bdi :lang="language.code">{{ language.native_name }}</bdi>
      </h2>
      <form method="dialog">
        <button type="submit" autofocus>{{ translate('admin.close') }}</button>
      </form>
    </header>
    <div class="public-site home-draft-surface" :lang="catalog.language.code" :dir="catalog.language.direction" :style="{ '--site-accent': accent }">
      <PortalHomeIntro v-bind="intro" :language="language.code" :direction="language.direction" draft />
      <PortalHomeSections
        v-if="layout" v-bind="layout" :language="language.code" :ui-language="catalog.language.code" :direction="language.direction"
        :translate="key => catalog.messages[key] ?? translate(key)" preview
      />
    </div>
  </dialog>
</template>

<style scoped>
.home-draft-preview {
  box-sizing: border-box;
  inline-size: min(72rem, calc(100% - 2rem));
  max-inline-size: none;
  max-block-size: calc(100dvh - 2rem);
  padding: 0;
  border: 1px solid var(--admin-border);
  border-radius: .75rem;
  overflow: hidden;
  background: var(--admin-card);
  color: var(--admin-text);
}
.home-draft-preview[open] { display: flex; flex-direction: column; }
.home-draft-preview::backdrop { background: rgb(0 0 0 / 55%); }
.home-draft-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: .5rem 1rem;
  padding: .75rem 1.25rem;
  border-block-end: 1px solid var(--admin-divider);
}
.home-draft-header h2 { margin: 0; overflow-wrap: anywhere; }
.home-draft-header button { min-block-size: 44px; }
.home-draft-surface {
  overflow: auto;
  margin: 0;
  border: 0;
  background: var(--public-background);
  color: var(--public-text);
}
@media (max-width: 40rem) {
  .home-draft-preview { inline-size: 100%; block-size: 100dvh; max-block-size: none; margin: 0; border: 0; border-radius: 0; }
  .home-draft-surface { flex: 1; }
}
</style>
