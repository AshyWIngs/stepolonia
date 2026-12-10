<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { readAssignees, replaceAssignees } from '~/utils/admin-access'
import type { AssigneeSet } from '~/utils/admin-access'
import { accessNotice } from '~/utils/admin-access-feedback'

const props = defineProps<{ csrf: string, typeKey: string, itemId: string, translate: (key: string) => string }>()
const emit = defineEmits<{ 'step-up': [], 'session-changed': [], saved: [], close: [], 'editing-state': [state: { dirty: boolean, busy: boolean }] }>()
const set = ref<AssigneeSet>()
const chosen = ref<string[]>([])
const confirm = ref(false)
const busy = ref(false)
const failure = ref('')
const heading = ref<HTMLElement>()
const reviewButton = ref<HTMLButtonElement>()
const changes = computed(() => {
  const saved = set.value
  return saved?.options.filter(account => chosen.value.includes(account.id) !== saved.assignee_ids.includes(account.id)) ?? []
})
watch([() => changes.value.length > 0, busy], ([dirty, saving]) => {
  emit('editing-state', { dirty, busy: saving })
})
let active = true

async function run(action: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  failure.value = ''
  try { await action() }
  catch (error: unknown) {
    if (active) failure.value = accessNotice(error, () => { emit('step-up') }, () => { emit('session-changed') })
  } finally { busy.value = false }
}

function load() {
  return run(async () => {
    const current = await readAssignees(props.typeKey, props.itemId)
    if (!active) return
    set.value = current
    chosen.value = current.assignee_ids.slice()
    confirm.value = false
  })
}

async function cancelReview() {
  confirm.value = false
  await nextTick()
  reviewButton.value?.focus()
}

function save() {
  const current = set.value
  if (!current || !confirm.value) return
  return run(async () => {
    await replaceAssignees(props.typeKey, current, chosen.value, props.csrf)
    if (active) emit('saved')
  })
}

onMounted(async () => {
  await nextTick()
  heading.value?.focus()
  await load()
})
onBeforeUnmount(() => { active = false })
</script>

<template>
  <section class="access-panel" aria-labelledby="draft-assignee-heading" :aria-busy="busy">
    <button type="button" class="admin-back" :disabled="busy" @click="emit('close')">{{ translate('admin.content_editor') }}</button>
    <AdminDomainHeader>
      <template #heading><h3 id="draft-assignee-heading" ref="heading" tabindex="-1">{{ translate('admin.assignees') }}</h3></template>
      <template #actions>
        <button v-if="set" ref="reviewButton" type="button" class="admin-primary" :disabled="busy || !changes.length" @click="confirm = true">{{ translate('admin.assignees_save') }}</button>
        <button v-if="failure" type="button" :disabled="busy" @click="load">{{ translate('admin.access_reload') }}</button>
      </template>
    </AdminDomainHeader>
    <p v-if="failure && !confirm" role="alert">{{ translate(failure) }}</p>
    <p v-if="busy"><output>{{ translate('admin.working') }}</output></p>
    <fieldset v-if="set" :disabled="busy || confirm">
      <legend>{{ translate('admin.assignees_choose') }}</legend>
      <label v-for="account in set.options" :key="account.id" class="access-check">
        <input v-model="chosen" type="checkbox" :value="account.id" :disabled="!chosen.includes(account.id) && (account.state !== 'active' || chosen.length >= set.max_assignees)">
        {{ account.login }} · {{ translate(`admin.access_state_${account.state}`) }}
      </label>
    </fieldset>
    <AdminConfirmationDialog
      v-if="confirm" :title="translate('admin.assignees_confirm')" :confirm-label="translate('admin.assignees_apply')"
      :cancel-label="translate('admin.cancel')" :busy="busy" :error="failure ? translate(failure) : undefined"
      @confirm="save" @cancel="cancelReview"
    >
      <ul class="assignee-changes">
        <li v-for="account in changes" :key="account.id">
          {{ chosen.includes(account.id) ? '+' : '−' }} <bdi>{{ account.login }}</bdi>
        </li>
      </ul>
    </AdminConfirmationDialog>
  </section>
</template>

<style scoped>
@import '../assets/admin-access.css';

.assignee-changes { margin: 0; padding: 0; list-style: none; }
</style>
