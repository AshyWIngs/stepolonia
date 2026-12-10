<script setup lang="ts">
import { nextTick, ref } from 'vue'
import { discardDraft, draftReference, type DraftDisplayTitle, type DraftSummary } from '~/utils/admin-content'
import { AdminContentError } from '~/utils/admin-request'

const props = defineProps<{
  typeKey: string
  draft: DraftSummary
  csrf: string
  title?: DraftDisplayTitle
  disabled: boolean
  translate: (key: string) => string
}>()
const emit = defineEmits<{ discarded: [], pending: [pending: boolean], stale: [], 'session-changed': [] }>()
const button = ref<HTMLButtonElement>()
const confirmation = ref(false)
const pending = ref(false)
const stale = ref(false)
const failure = ref('')

function open() {
  failure.value = ''
  stale.value = false
  confirmation.value = true
}

async function cancel() {
  confirmation.value = false
  await nextTick()
  button.value?.focus()
}

function report(error: unknown) {
  if (error instanceof AdminContentError) {
    if (error.code === 'draft_in_use') return 'admin.content_discard_in_use'
    if (error.status === 401 || error.code === 'csrf_failed') {
      emit('session-changed')
      return 'admin.changed'
    }
    if (error.status === 403) return 'admin.access_denied'
  }
  stale.value = true
  emit('stale')
  return 'admin.content_discard_reload'
}

async function discard() {
  if (pending.value || stale.value) return
  pending.value = true
  emit('pending', true)
  failure.value = ''
  try {
    await discardDraft(props.typeKey, props.draft, props.csrf)
    emit('discarded')
  }
  catch (error: unknown) {
    failure.value = report(error)
  }
  finally {
    pending.value = false
    emit('pending', false)
  }
}
</script>

<template>
  <button ref="button" type="button" class="admin-danger" :disabled="disabled || pending" @click="open">
    {{ translate('admin.content_discard') }}
  </button>
  <AdminConfirmationDialog
    v-if="confirmation" :title="translate('admin.content_confirm_discard')" :confirm-label="translate('admin.content_discard')"
    :busy="pending" :confirm-disabled="stale" :cancel-label="translate('admin.cancel')" :error="failure ? translate(failure) : undefined"
    @confirm="discard" @cancel="cancel"
  >
    <p><strong :lang="title?.language" dir="auto">{{ title?.text ?? translate('admin.draft_untitled') }}</strong></p>
    <p>{{ translate('admin.draft_reference') }} <bdi>{{ draftReference(draft.item_id) }}</bdi></p>
    <p>{{ translate('admin.content_discard_explanation') }}</p>
  </AdminConfirmationDialog>
</template>
