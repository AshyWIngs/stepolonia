<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { changeHomeAssignment, draftReference, type DraftDisplayTitle, type HomeAssignment } from '~/utils/admin-content'
import { AdminContentError } from '~/utils/admin-request'

const props = defineProps<{
  itemId: string
  csrf: string
  title?: DraftDisplayTitle
  state: HomeAssignment
  language: string
  defaultLanguage: string
  languages: { code: string, native_name: string }[]
  disabled: boolean
  translate: (key: string) => string
}>()
const emit = defineEmits<{ changed: [state: HomeAssignment], pending: [busy: boolean], 'session-changed': [], reload: [] }>()
const button = ref<HTMLButtonElement>()
const open = ref(false)
const pending = ref(false)
const stale = ref(false)
const message = ref('')
const command = computed(() => props.state.assigned ? 'admin.material_home_clear' : 'admin.material_home_assign')
const previous = computed(() => props.languages.flatMap(lang => {
  const text = props.state.previous_titles?.[lang.code]
  return text ? [{ ...lang, text }] : []
}))
const publishedTitle = computed(() => localizedTitle(props.state.titles) ?? props.title)

function localizedTitle(titles?: Record<string, string>) {
  if (!titles) return
  const language = [props.language, props.defaultLanguage, ...Object.keys(titles)].find(code => Object.hasOwn(titles, code))
  return language ? { text: titles[language]!, language } : undefined
}

async function close() {
  open.value = false
  await nextTick()
  button.value?.focus()
}

async function submit() {
  if (pending.value || stale.value) return
  emit('pending', true)
  pending.value = true
  try {
    const receipt = await changeHomeAssignment(props.itemId, !props.state.assigned, props.state.version, props.csrf)
    emit('changed', receipt)
    open.value = false
  } catch (error) {
    if (error instanceof AdminContentError && (error.status === 401 || error.code === 'csrf_failed')) emit('session-changed')
    stale.value = true
    message.value = error instanceof AdminContentError && error.status === 409 ? 'admin.material_home_conflict' : 'admin.unavailable'
  } finally {
    pending.value = false
    emit('pending', false)
    if (!open.value) {
      await nextTick()
      button.value?.focus()
    }
  }
}

function cancel() {
  if (stale.value) emit('reload')
  void close()
}

function confirm() {
  stale.value = false
  message.value = ''
  open.value = true
}
</script>

<template>
  <button ref="button" type="button" class="admin-secondary" :disabled="disabled || pending" @click="confirm">
    {{ translate(command) }}
  </button>
  <AdminConfirmationDialog
    v-if="open" :title="translate(command)" :confirm-label="translate(command)" :cancel-label="translate('admin.cancel')"
    :busy="pending" :confirm-disabled="stale" :error="message ? translate(message) : undefined"
    @confirm="submit" @cancel="cancel"
  >
    <p><strong :lang="publishedTitle?.language" dir="auto">{{ publishedTitle?.text || translate('admin.draft_untitled') }}</strong> · {{ draftReference(itemId) }}</p>
    <div v-if="previous.length">
      <p>{{ translate('admin.home_material_published') }}</p>
      <ul><li v-for="entry in previous" :key="entry.code" :lang="entry.code"><bdi>{{ entry.native_name }} · {{ entry.text }}</bdi></li></ul>
    </div>
    <p>{{ translate(state.assigned ? 'admin.material_home_clear_help' : 'admin.material_home_assign_help') }}</p>
  </AdminConfirmationDialog>
</template>
