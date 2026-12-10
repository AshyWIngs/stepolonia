<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import { imageFileProblem, imageFileTypes, imageUploadProblem } from '~/utils/image-file'
import { validAddress, type InsertTarget } from './insert'

const props = defineProps<{
  target: InsertTarget, translate: (key: string) => string, initialFile?: File,
  uploadImage?: (file: File, signal: AbortSignal) => Promise<string>,
}>()
const emit = defineEmits<{ cancel: [], apply: [address: string, text: string], unlink: [] }>()
const dialog = ref<HTMLDialogElement>()
const addressField = ref<HTMLInputElement>()
const textField = ref<HTMLInputElement>()
const fileField = ref<HTMLInputElement>()
const chooseButton = ref<HTMLButtonElement>()
const file = ref(props.initialFile)
const fileError = ref(file.value ? imageFileProblem(file.value) : undefined)
const preview = ref('')
const uploading = ref(false)
let controller: AbortController | undefined
const id = useId()
const address = ref(props.target.address)
const text = ref(props.target.text)
const invalid = ref<'address' | 'text'>()
const label = (key: string) => props.translate(`admin.rich_${key}`)

const usingFile = computed(() => props.target.kind === 'image' && !!file.value)
const canUpload = computed(() => !!props.uploadImage && props.target.kind === 'image')

watch(file, (value, _, cleanup) => {
  if (!value || imageFileProblem(value)) {
    preview.value = ''
    return
  }
  const url = URL.createObjectURL(value)
  preview.value = url
  cleanup(() => URL.revokeObjectURL(url))
}, { immediate: true })

function chooseFile(event: Event) {
  const input = event.currentTarget as HTMLInputElement
  const selected = input.files?.[0]
  if (!selected) return
  file.value = selected
  fileError.value = imageFileProblem(selected)
  input.value = ''
  void nextTick(() => (fileError.value ? chooseButton.value : textField.value)?.focus())
}

function useAddress() {
  file.value = undefined
  fileError.value = undefined
  void nextTick(() => addressField.value?.focus())
}

async function upload(file: File) {
  if (!props.uploadImage || imageFileProblem(file) || uploading.value) return
  const request = new AbortController()
  controller = request
  uploading.value = true
  fileError.value = undefined
  try {
    const url = await props.uploadImage(file, request.signal)
    if (!request.signal.aborted) emit('apply', url, text.value.trim())
  }
  catch (error) {
    if (!request.signal.aborted) fileError.value = imageUploadProblem(error)
  }
  finally {
    uploading.value = false
  }
}
onBeforeUnmount(() => controller?.abort())

function submit() {
  if (!usingFile.value && !validAddress(props.target.kind, address.value.trim())) {
    invalid.value = 'address'
    addressField.value?.focus()
  }
  else if (!text.value.trim()) {
    invalid.value = 'text'
    textField.value?.focus()
  }
  else if (file.value) void upload(file.value)
  else emit('apply', address.value.trim(), text.value.trim())
}
onMounted(() => {
  dialog.value?.showModal()
  if (fileError.value) chooseButton.value?.focus()
  else if (usingFile.value) textField.value?.focus()
  else if (canUpload.value && !props.target.existing) chooseButton.value?.focus()
  else addressField.value?.focus()
})
</script>

<template>
  <dialog ref="dialog" class="rich-dialog" :aria-labelledby="id" @cancel.prevent="emit('cancel')">
    <h3 :id="id">{{ label(target.kind) }}</h3>
    <div v-if="canUpload" class="image-file">
      <label :for="id + '-image-file'" hidden>{{ label('image_choose_file') }}</label>
      <input :id="id + '-image-file'" ref="fileField" type="file" :accept="imageFileTypes" hidden @change="chooseFile">
      <div class="admin-actions">
        <button ref="chooseButton" type="button" :disabled="uploading" @click="fileField?.click()">{{ label(usingFile ? 'image_replace_file' : 'image_choose_file') }}</button>
        <button v-if="usingFile" type="button" :disabled="uploading" @click="useAddress">{{ label('image_use_address') }}</button>
      </div>
      <small v-if="usingFile">{{ file?.name }}</small>
      <img v-if="preview" :src="preview" alt="">
      <small v-else-if="!usingFile">{{ label('image_file_formats') }}</small>
    </div>
    <label v-if="!usingFile">{{ label(target.kind + '_address') }}
      <input
        ref="addressField" v-model="address" type="text" inputmode="url" dir="ltr" placeholder="https://…" :aria-invalid="invalid === 'address' || undefined"
        :aria-describedby="invalid === 'address' ? id + '-error' : undefined" @keydown.enter.prevent.stop="submit" @input="invalid = undefined">
    </label>
    <label>{{ label(target.kind === 'link' ? 'link_text' : 'alt') }}
      <input
        ref="textField" v-model="text" type="text" :disabled="uploading" :aria-invalid="invalid === 'text' || undefined"
        :aria-describedby="invalid === 'text' ? id + '-error' : undefined" @keydown.enter.prevent.stop="submit" @input="invalid = undefined">
    </label>
    <p v-if="invalid" :id="id + '-error'" role="alert">{{ label(invalid === 'text' ? 'text_required' : target.kind + '_invalid') }}</p>
    <p v-if="fileError" role="alert">{{ label(fileError) }}</p>
    <output v-if="uploading">{{ label('image_uploading') }}</output>
    <div class="admin-actions">
      <button type="button" class="admin-primary" :disabled="uploading || !!(file && imageFileProblem(file))" @click="submit">{{ label(usingFile ? 'image_insert_file' : 'apply') }}</button>
      <button type="button" @click="emit('cancel')">{{ translate('admin.cancel') }}</button>
      <button v-if="target.kind === 'link' && target.existing" type="button" @click="emit('unlink')">{{ label('unlink') }}</button>
    </div>
  </dialog>
</template>

<style scoped>
.rich-dialog {
  box-sizing: border-box;
  inline-size: min(26rem, calc(100% - 2rem));
  padding: 1.15rem;
  border: 1px solid var(--admin-border);
  border-radius: .85rem;
  background: var(--admin-card);
  color: var(--admin-text);
}
.rich-dialog[open], .rich-dialog label:not([hidden]) { display: grid; gap: .8rem; }
.image-file { display: grid; justify-items: start; gap: .45rem; min-inline-size: 0; overflow-wrap: anywhere; }
.image-file img { max-inline-size: 100%; max-block-size: 9rem; object-fit: contain; }
.image-file small { color: var(--admin-muted); }
.rich-dialog label:not([hidden]) { gap: .3rem; }
.rich-dialog h3 { margin: 0; }
.rich-dialog::backdrop { background: rgb(0 0 0 / 48%); }
.rich-dialog [role="alert"] { color: var(--admin-error); }
</style>
