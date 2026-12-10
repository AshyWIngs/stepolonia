<script setup lang="ts">
import { localDate } from '~/utils/formatting'
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { accountPageLimit, changePassword, hasLaterAccountPage, listSessions, readProfile, revokeAllSessions, revokeSession } from '~/utils/admin-account'
import type { AccountProfile, AccountSession } from '~/utils/admin-account'
import { AdminContentError } from '~/utils/admin-request'

const props = defineProps<{ csrf: string, uiLanguage: string, translate: (key: string) => string }>()
const emit = defineEmits<{ 'step-up': [], 'session-changed': [], 'editing-state': [state: { dirty: boolean, busy: boolean }] }>()

const profile = ref<AccountProfile>()
const sessions = ref<AccountSession[]>([])
const offset = ref(0)
const busy = ref(false)
const errorKey = ref('')
const sessionNotice = ref('')
const confirmation = ref<'password' | 'all' | AccountSession>()
const password = ref('')
const passwordField = ref<HTMLInputElement>()
const sessionsHeading = ref<HTMLElement>()
const sessionsFailed = ref(false)
let actionOpener: HTMLButtonElement | undefined
watch([() => Boolean(password.value), busy], ([edited, saving]) => {
  emit('editing-state', { dirty: edited, busy: saving })
})
let active = true
let sessionsNeedRefresh = false

watch([() => props.csrf, busy], ([token, working], [previousToken]) => {
  if (token !== previousToken) {
    sessionsNeedRefresh = Boolean(token)
  }
  if (!working && sessionsNeedRefresh && profile.value) {
    sessionsNeedRefresh = false
    void run(() => loadSessions(offset.value))
  }
})
onBeforeUnmount(() => {
  active = false
  password.value = ''
})

function showError(error: unknown) {
  errorKey.value = 'admin.unavailable'
  if (!(error instanceof AdminContentError)) return
  if (error.code === 'step_up_required') {
    errorKey.value = ''
    emit('step-up')
  } else if (error.code === 'invalid_credentials') {
    errorKey.value = 'admin.invalid_credentials'
  } else if (error.status === 401 || error.code === 'csrf_failed') {
    emit('session-changed')
  } else if (error.status === 400) {
    errorKey.value = 'admin.account_validation'
  } else if (error.status === 404 || error.status === 409) {
    errorKey.value = 'admin.changed'
  } else if (error.status === 429) {
    errorKey.value = 'admin.limited'
  }
}

async function run(action: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  errorKey.value = ''
  try { await action() }
  catch (error: unknown) { if (active) showError(error) }
  finally { busy.value = false }
}

async function loadSessions(next: number) {
  const token = props.csrf
  let out: Awaited<ReturnType<typeof listSessions>>
  try {
    out = await listSessions(next)
  } catch (error) {
    if (active && props.csrf === token) sessionsFailed.value = true
    throw error
  }
  if (!active || props.csrf !== token) return
  sessionsFailed.value = false
  sessions.value = out.items
  offset.value = next
  if (typeof confirmation.value === 'object' && confirmation.value.current) {
    confirmation.value = out.items.find(session => session.current)
  }
}

function load() {
  return run(async () => {
    const current = await readProfile()
    if (!active) return
    profile.value = current
    await loadSessions(0)
  })
}

function date(value: string) {
  return localDate(value, props.uiLanguage, 'short')
}

async function selectAction(action: NonNullable<typeof confirmation.value>, event: MouseEvent) {
  if (confirmation.value) return
  actionOpener = event.currentTarget instanceof HTMLButtonElement ? event.currentTarget : undefined
  sessionNotice.value = ''
  errorKey.value = ''
  confirmation.value = action
  await nextTick()
  if (action === 'password') passwordField.value?.focus()
}

async function confirmAction() {
  const action = confirmation.value
  if (!action) return
  await run(async () => {
    switch (action) {
      case 'password': {
        await changePassword(password.value, props.csrf)
        password.value = ''
        if (active) emit('session-changed')
        return
      }
      case 'all':
        await revokeAllSessions(props.csrf)
        if (active) emit('session-changed')
        return
      default:
        await revokeSession(action.id, props.csrf)
        if (!active) return
        if (action.current) emit('session-changed')
        else {
          confirmation.value = undefined
          sessionNotice.value = 'admin.account_session_revoked'
          sessions.value = sessions.value.filter(session => session.id !== action.id)
          await nextTick()
          sessionsHeading.value?.focus()
          await loadSessions(offset.value)
        }
    }
  })
}

async function cancel() {
  password.value = ''
  confirmation.value = undefined
  errorKey.value = ''
  await nextTick()
  actionOpener?.focus()
  actionOpener = undefined
}

onMounted(() => { void load() })
</script>

<template>
  <section class="access-panel" aria-labelledby="admin-heading" :aria-busy="busy">
    <p v-if="!profile && errorKey" role="alert">{{ translate(errorKey) }}</p>
    <p v-if="busy"><output>{{ translate('admin.working') }}</output></p>
    <button v-if="!profile && errorKey" type="button" :disabled="busy" @click="load">{{ translate('admin.retry') }}</button>
    <template v-if="profile">
      <header class="access-detail-header account-identity"><span>{{ translate('admin.login') }}</span><h2><bdi>{{ profile.login }}</bdi></h2></header>
      <section class="account-section" aria-labelledby="account-password-heading">
        <h2 id="account-password-heading">{{ translate('admin.password') }}</h2>
        <button v-show="confirmation !== 'password'" type="button" :disabled="busy || Boolean(confirmation)" @click="selectAction('password', $event)">
          {{ translate('admin.account_change_password') }}
        </button>
        <form v-if="confirmation === 'password'" class="account-password-form" aria-labelledby="account-password-heading" @submit.prevent="confirmAction">
          <AdminDomainHeader :save-label="translate('admin.account_change_password')" :disabled="busy">
            <template #actions><button type="button" class="admin-secondary" :disabled="busy" @click="cancel">{{ translate('admin.cancel') }}</button></template>
          </AdminDomainHeader>
          <p>{{ translate('admin.account_logout_warning') }}</p>
          <label for="account-new-password">{{ translate('admin.account_new_password') }}</label>
          <input id="account-new-password" ref="passwordField" v-model="password" type="password" required :readonly="busy" autocomplete="new-password" aria-describedby="account-password-hint">
          <p id="account-password-hint">{{ translate('admin.users_initial_password_hint') }}</p>
          <p v-if="errorKey" role="alert">{{ translate(errorKey) }}</p>
        </form>
      </section>

      <section class="account-section" aria-labelledby="account-sessions-heading">
        <AdminDomainHeader :more-label="translate('admin.object_actions')">
          <template #heading><h2 id="account-sessions-heading" ref="sessionsHeading" tabindex="-1">{{ translate('admin.account_sessions') }}</h2></template>
          <template #other-actions>
            <button type="button" class="admin-danger" :disabled="busy || sessionsFailed || Boolean(confirmation)" @click="selectAction('all', $event)">{{ translate('admin.account_revoke_all') }}</button>
          </template>
        </AdminDomainHeader>
        <output v-if="sessionNotice">{{ translate(sessionNotice) }}</output>
        <p v-if="errorKey && !confirmation" role="alert">{{ translate(errorKey) }}</p>
        <button v-if="sessionsFailed" type="button" class="admin-secondary" :disabled="busy || Boolean(confirmation)" @click="run(() => loadSessions(offset))">{{ translate('admin.retry') }}</button>
        <AdminConfirmationDialog
          v-if="confirmation && confirmation !== 'password'"
          :title="translate(confirmation === 'all' ? 'admin.account_revoke_all' : 'admin.account_revoke_session')"
          :cancel-label="translate('admin.cancel')" :busy="busy" :error="errorKey && translate(errorKey)" @confirm="confirmAction" @cancel="cancel"
        >
          <bdi>{{ profile.login }}</bdi> ·
          <template v-if="confirmation === 'all'">{{ translate('admin.account_logout_warning') }}</template>
          <template v-else>
            {{ translate('admin.account_revoke_confirmation') }} <time :datetime="confirmation.created_at">{{ date(confirmation.created_at) }}</time>
            <strong v-if="confirmation.current"> · {{ translate('admin.account_current_session') }}</strong>
          </template>
        </AdminConfirmationDialog>
        <p v-if="!busy && !sessionsFailed && !sessions.length">{{ translate('admin.account_no_sessions') }}</p>
        <ul v-if="sessions.length" class="access-sessions">
          <li v-for="session in sessions" :key="session.id">
            <strong v-if="session.current">{{ translate('admin.account_current_session') }}</strong>
            <dl>
              <div><dt>{{ translate('admin.account_started') }}</dt><dd>{{ date(session.created_at) }}</dd></div>
              <div><dt>{{ translate('admin.account_last_seen') }}</dt><dd>{{ date(session.last_seen) }}</dd></div>
              <div><dt>{{ translate('admin.account_expires') }}</dt><dd>{{ date(session.expires_at) }}</dd></div>
            </dl>
            <button type="button" class="access-quiet" :disabled="busy || sessionsFailed || Boolean(confirmation)" @click="selectAction(session, $event)">
              {{ translate('admin.account_revoke_session') }}
            </button>
          </li>
        </ul>
        <div class="admin-actions">
          <button v-if="offset" type="button" class="admin-secondary" :disabled="busy || Boolean(confirmation)" @click="run(() => loadSessions(offset - accountPageLimit))">{{ translate('previous') }}</button>
          <button v-if="hasLaterAccountPage(offset, sessions.length)" type="button" class="admin-secondary" :disabled="busy || Boolean(confirmation)" @click="run(() => loadSessions(offset + accountPageLimit))">{{ translate('next') }}</button>
        </div>
      </section>
    </template>
  </section>
</template>

<style scoped>
@import '../assets/admin-access.css';

.account-section { display: grid; gap: .5rem; justify-items: start; padding-block: .5rem; }
.account-section + .account-section { border-block-start: 1px solid var(--admin-border); }
.account-identity { flex-direction: column; align-items: flex-start; }
.account-identity > span { color: var(--admin-muted); font-size: .875rem; }
.account-password-form { inline-size: min(100%, 36rem); }
</style>
