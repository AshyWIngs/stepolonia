<script setup lang="ts">
import { onMounted, ref, useId } from 'vue'

defineProps<{ title: string, cancelLabel: string, busy: boolean, confirmLabel?: string, confirmDisabled?: boolean, error?: string }>()
const emit = defineEmits<{ cancel: [], confirm: [] }>()
const dialog = ref<HTMLDialogElement>()
const titleID = useId()
const descriptionID = useId()

onMounted(() => dialog.value?.showModal())
</script>

<template>
  <dialog ref="dialog" class="admin-confirmation" :aria-labelledby="titleID" :aria-describedby="descriptionID" @cancel.prevent="!busy && emit('cancel')">
    <h2 :id="titleID">{{ title }}</h2>
    <div :id="descriptionID"><slot /></div>
    <p v-if="error" role="alert">{{ error }}</p>
    <div class="confirmation-actions">
      <button type="button" autofocus :disabled="busy" @click="emit('cancel')">{{ cancelLabel }}</button>
      <button type="button" class="confirmation-submit" :disabled="busy || confirmDisabled" @click="emit('confirm')">{{ confirmLabel ?? title }}</button>
    </div>
  </dialog>
</template>

<style scoped>
.admin-confirmation {
  box-sizing: border-box;
  max-inline-size: min(30rem, calc(100% - 2rem));
  padding: 1.25rem;
  border: 1px solid var(--admin-border);
  border-radius: .75rem;
  background: var(--admin-card);
  color: var(--admin-text);
  overflow-wrap: anywhere;
}
.admin-confirmation::backdrop { background: rgb(0 0 0 / 55%); }
.admin-confirmation h2 { margin-block: 0 .75rem; }
.admin-confirmation [role="alert"] { color: var(--admin-error); }
.confirmation-actions { display: flex; flex-wrap: wrap; gap: .5rem; margin-block-start: 1rem; }
.admin-confirmation .confirmation-actions button { min-inline-size: 0; max-inline-size: 100%; min-block-size: 44px; padding: .5rem .75rem; border: 1px solid var(--admin-border); border-radius: .4rem; background: var(--admin-card); color: var(--admin-text); font: inherit; cursor: pointer; }
.admin-confirmation .confirmation-actions button.confirmation-submit { border-color: var(--admin-action); background: var(--admin-action); color: var(--admin-action-text); }
.admin-confirmation :focus-visible { outline: 3px solid var(--admin-focus); outline-offset: 2px; }
</style>
