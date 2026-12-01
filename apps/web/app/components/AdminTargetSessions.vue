<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { accountPageLimit, hasLaterAccountPage, listSessions, revokeSession } from '~/utils/admin-account'
import type { AccountSession } from '~/utils/admin-account'
import { accessNotice } from '~/utils/admin-access-feedback'

const props = defineProps<{ userId: string, login: string, csrf: string, uiLanguage: string, translate: (key: string) => string }>()
const emit = defineEmits<{ 'step-up': [], 'session-changed': [], busy: [value: boolean], confirming: [value: boolean] }>()
const selected = ref<AccountSession>()
const sessions = ref<AccountSession[]>([])
const offset = ref(0)
const busy = ref(false)
const loaded = ref(false)
const title = ref<HTMLElement>()
let opener: HTMLButtonElement | undefined
watch(busy, value => emit('busy', value))
watch(() => Boolean(selected.value), value => emit('confirming', value))
const failure = ref('')
const revoked = ref(false)
let active = true

async function run(work: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  failure.value = ''
  try { await work() }
  catch (error: unknown) {
    if (!active) return
    failure.value = accessNotice(error, () => { emit('step-up') }, () => { emit('session-changed') })
  } finally { busy.value = false }
}

async function load(next: number) {
  loaded.value = false
  const result = await listSessions(next, props.userId)
  if (!active) return
  sessions.value = result.items
  offset.value = next
  loaded.value = true
}

async function revoke() {
  const session = selected.value
  if (!session) return
  await run(async () => {
    await revokeSession(session.id, props.csrf)
    if (!active) return
    selected.value = undefined
    if (session.current) emit('session-changed')
    else {
      revoked.value = true
      sessions.value = sessions.value.filter(item => item.id !== session.id)
      await nextTick()
      title.value?.focus()
      await load(offset.value)
    }
  })
}

function select(session: AccountSession, event: MouseEvent) {
  opener = event.currentTarget instanceof HTMLButtonElement ? event.currentTarget : undefined
  failure.value = ''
  revoked.value = false
  selected.value = session
}

async function cancel() {
  selected.value = undefined
  failure.value = ''
  await nextTick()
  opener?.focus()
  opener = undefined
}

function date(value: string) {
  return Intl.DateTimeFormat(props.uiLanguage, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
}

onMounted(() => { void run(() => load(0)) })
onBeforeUnmount(() => {
  active = false
  if (selected.value) emit('confirming', false)
})
</script>

<template>
  <section class="access-panel access-detail-section" aria-labelledby="target-sessions-heading" :aria-busy="busy">
    <h3 id="target-sessions-heading" ref="title" tabindex="-1">{{ translate('admin.account_sessions') }}</h3>
    <output v-if="revoked">{{ translate('admin.account_session_revoked') }}</output>
    <p v-if="failure && !selected" role="alert">{{ translate(failure) }}</p>
    <p v-else-if="busy"><output>{{ translate('admin.working') }}</output></p>
    <p v-else-if="loaded && !sessions.length">{{ translate('admin.account_no_sessions') }}</p>
    <ul v-if="loaded && sessions.length" class="access-sessions">
      <li v-for="session in sessions" :key="session.id">
        <strong v-if="session.current">{{ translate('admin.account_current_session') }}</strong>
        <dl>
          <div><dt>{{ translate('admin.account_started') }}</dt><dd>{{ date(session.created_at) }}</dd></div>
          <div><dt>{{ translate('admin.account_last_seen') }}</dt><dd>{{ date(session.last_seen) }}</dd></div>
          <div><dt>{{ translate('admin.account_expires') }}</dt><dd>{{ date(session.expires_at) }}</dd></div>
        </dl>
        <button type="button" class="access-quiet" :disabled="busy || Boolean(selected)" @click="select(session, $event)">{{ translate('admin.account_revoke_session') }}</button>
      </li>
    </ul>
    <AdminConfirmationDialog
      v-if="selected" :title="translate('admin.account_revoke_session')" :cancel-label="translate('admin.cancel')"
      :busy="busy" :error="failure && translate(failure)" @confirm="revoke" @cancel="cancel"
    >
      <bdi>{{ login }}</bdi> · {{ translate('admin.account_revoke_confirmation') }} <time :datetime="selected.created_at">{{ date(selected.created_at) }}</time>
      <strong v-if="selected.current"> · {{ translate('admin.account_current_session') }}</strong>
    </AdminConfirmationDialog>
    <div class="access-actions">
      <button v-if="failure || !loaded" type="button" :disabled="busy || Boolean(selected)" @click="run(() => load(offset))">{{ translate('admin.access_reload') }}</button>
      <button v-if="offset" type="button" :disabled="busy || Boolean(selected)" @click="run(() => load(offset - accountPageLimit))">{{ translate('previous') }}</button>
      <button v-if="hasLaterAccountPage(offset, sessions.length)" type="button" :disabled="busy || Boolean(selected)" @click="run(() => load(offset + accountPageLimit))">{{ translate('next') }}</button>
    </div>
  </section>
</template>

<style scoped>
@import '../assets/admin-access.css';
</style>
