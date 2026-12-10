<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { isManagedImage } from '~/utils/markdown-urls'
import { imageFileProblem, imageFileTypes, imageUploadProblem } from '~/utils/image-file'
const props = defineProps<{
  id: string
  label: string
  value: string
  disabled?: boolean
  describedBy?: string
  upload?: (file: File, signal: AbortSignal) => Promise<string>
  translate: (key: string) => string
}>()
const emit = defineEmits<{ change: [url: string | undefined] }>()
const pending = ref(false)
const error = ref('')
const controller = new AbortController()
async function select(event: Event) {
  const input = event.currentTarget as HTMLInputElement
  const file = input.files?.[0]
  if (!props.upload || !file || pending.value) return
  input.value = ''
  error.value = imageFileProblem(file) ?? ''
  if (error.value) return
  pending.value = true
  try {
    const url = await props.upload(file, controller.signal)
    if (!controller.signal.aborted) emit('change', url)
  }
  catch (cause) { if (!controller.signal.aborted) error.value = imageUploadProblem(cause) }
  finally { pending.value = false }
}
onBeforeUnmount(() => controller.abort())
</script>
<template>
  <div class="draft-image">
    <img v-if="isManagedImage(value)" :src="value" :alt="label" referrerpolicy="same-origin">
    <input v-if="upload && !disabled" :id="id" type="file" :accept="imageFileTypes" :aria-describedby="describedBy" :disabled="pending" @change="select">
    <button v-if="value && !disabled" class="admin-secondary" type="button" :disabled="pending" @click="emit('change', undefined)">{{ translate('admin.theme_remove_image') }}</button>
    <output v-if="pending">{{ translate('admin.rich_image_uploading') }}</output>
    <p v-if="error" role="alert">{{ translate('admin.rich_' + error) }}</p>
  </div>
</template>
<style scoped>
.draft-image {display:grid;gap:.5rem;justify-items:start}
img {max-width:min(100%,20rem);max-height:12rem;object-fit:contain}
</style>
