<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { changeUserState, createAccessUser, listAccessUsers, readMembership, replaceMembership, roleDisplayName } from '~/utils/admin-access'
import type { AccessUser, Membership, MembershipSet } from '~/utils/admin-access'
import { accessNotice, useAccessActions } from '~/utils/admin-access-feedback'
import { AdminContentError } from '~/utils/admin-request'

type UserAction = 'activate' | 'disable'

const membershipLabels: Record<Membership['domain'], string> = {
  content: 'admin.content',
  structure: 'admin.workspace_structure',
  settings: 'admin.settings',
  access: 'admin.access',
  mixed: 'admin.users_roles_mixed',
  other: 'admin.users_roles_other',
}

const props = defineProps<{ csrf: string, uiLanguage: string, translate: (key: string) => string }>()
const emit = defineEmits<{ 'step-up': [], 'session-changed': [], 'editing-state': [state: { dirty: boolean, busy: boolean }] }>()
const users = ref<AccessUser[]>([])
const selected = ref<AccessUser>()
const membership = ref<MembershipSet>()
const membershipConflict = ref(false)
const membershipHeading = ref<HTMLElement>()
const chosen = ref<string[]>([])
const nextOffset = ref<number | null>(null)
const pageOffset = ref(0)
const sessionsOpen = ref(false)
const sessionsBusy = ref(false)
const sessionsConfirming = ref(false)
const creating = ref(false)
const createButton = ref<HTMLButtonElement>()
const name = ref('')
const password = ref('')
const loginField = ref<HTMLInputElement>()
const passwordField = ref<HTMLInputElement>()
const creationError = ref<'login' | 'password'>()
const panel = ref<HTMLElement>()
const confirmation = ref<UserAction>()
const stateCommand = ref<HTMLButtonElement>()
const currentMembership = ref<MembershipSet>()
const membershipFailure = ref('')
const membershipNotice = ref<HTMLElement>()
const { active, busy, error, feedback, run } = useAccessActions(() => { emit('step-up') }, () => { emit('session-changed') })
const assignedRoles = computed(() => currentMembership.value?.options.filter(role => currentMembership.value?.role_ids.includes(role.id)) ?? [])
const membershipDirty = computed(() => {
  const current = membership.value?.role_ids
  return Boolean(current && (current.length !== chosen.value.length || current.some(id => !chosen.value.includes(id))))
})
const membershipGroups = computed(() => {
  const options = membership.value?.options ?? []
  return Object.entries(membershipLabels).flatMap(([domain, label]) => {
    const roles = options.filter(role => (role.domain ?? 'other') === domain)
    return roles.length ? [{ domain, label, roles }] : []
  })
})
const usersBusy = computed(() => busy.value || sessionsBusy.value)
const usersLocked = computed(() => usersBusy.value || sessionsConfirming.value || Boolean(confirmation.value) || membershipDirty.value || membershipConflict.value)
watch([() => Boolean(name.value || password.value || membershipDirty.value), usersBusy], ([edited, saving]) => {
  emit('editing-state', { dirty: edited, busy: saving })
})

function load(offset = 0) {
  return run(async () => {
    const page = await listAccessUsers(offset)
    if (!active.value) return
    users.value = page.items
    pageOffset.value = offset
    nextOffset.value = page.next_offset
  })
}

function updateUser(user: AccessUser) {
  selected.value = user
  const existing = users.value.some(item => item.id === user.id)
  users.value = existing ? users.value.map(item => item.id === user.id ? user : item) : [user, ...users.value]
}

async function select(user: AccessUser) {
  if (membershipDirty.value || membershipConflict.value) return
  selected.value = user
  membership.value = undefined
  currentMembership.value = undefined
  membershipFailure.value = ''
  sessionsOpen.value = false
  chosen.value = []
  confirmation.value = undefined
  feedback.value = ''
  error.value = ''
  await nextTick()
  if (active.value) panel.value?.focus()
}

async function readAssignments(user: AccessUser) {
  currentMembership.value = undefined
  membershipFailure.value = ''
  if (user.state === 'pending') return
  try {
    const found = await readMembership(user)
    if (active.value && selected.value?.id === user.id) {
      currentMembership.value = found
      return found
    }
  } catch (error: unknown) {
    if (active.value && selected.value?.id === user.id) {
      membershipFailure.value = accessNotice(error, () => emit('step-up'), () => emit('session-changed'))
    }
  }
}

function openUser(user: AccessUser) {
  return run(async () => {
    await select(user)
    await readAssignments(user)
  })
}

async function startCreation() {
  if (usersLocked.value) return
  creating.value = true
  error.value = ''
  feedback.value = ''
  await nextTick()
  loginField.value?.focus()
}

async function cancelCreation() {
  creating.value = false
  name.value = ''
  password.value = ''
  creationError.value = undefined
  error.value = ''
  await nextTick()
  createButton.value?.focus()
}

async function create() {
  if (usersLocked.value) return
  creationError.value = undefined
  error.value = ''
  const length = Array.from(password.value).length
  if (length < 15 || length > 128) {
    creationError.value = 'password'
    await nextTick()
    passwordField.value?.focus()
    return
  }
  await run(async () => {
    try {
      const user = await createAccessUser(name.value, password.value, props.csrf)
      if (!active.value) return
      name.value = ''
      password.value = ''
      creating.value = false
      updateUser(user)
      await select(user)
      feedback.value = 'admin.users_created'
      await readAssignments(user)
    }
    catch (error: unknown) {
      if (!(error instanceof AdminContentError) || error.code !== 'version_conflict') throw error
      if (active.value) {
        password.value = ''
        creationError.value = 'login'
      }
    }
  })
  if (creationError.value === 'login') {
    await nextTick()
    loginField.value?.focus()
  }
}

function mergeMembershipChoices(before: MembershipSet, latest: MembershipSet, pending: string[]) {
  const kept = latest.role_ids.filter(id => !before.role_ids.includes(id) || pending.includes(id))
  const additions = pending.filter(id => !before.role_ids.includes(id) && !kept.includes(id))
  const eligible = additions.filter(id => latest.options.some(role => role.id === id))
  if (eligible.length !== additions.length) feedback.value = 'admin.users_roles_unavailable'
  return [...kept, ...eligible]
}

async function loadMembership(user: AccessUser, before?: MembershipSet) {
  const found = await readAssignments(user)
  if (!found) return
  chosen.value = before ? mergeMembershipChoices(before, found, chosen.value) : found.role_ids.slice()
  membership.value = found
  membershipConflict.value = false
  await nextTick()
  if (active.value) membershipHeading.value?.focus()
}

function saveMembership() {
  const current = membership.value
  if (!current || !membershipDirty.value || membershipConflict.value || chosen.value.length > current.max_roles) return
  return run(async () => {
    const updated = await replaceMembership(current, chosen.value, props.csrf).catch((error_: unknown) => {
      if (active.value && error_ instanceof AdminContentError && error_.code === 'version_conflict') {
        membershipConflict.value = true
        currentMembership.value = undefined
      }
      throw error_
    })
    if (!active.value) return
    updateUser(updated)
    feedback.value = 'admin.access_saved'
    membership.value = undefined
    chosen.value = []
    await loadMembership(updated)
    if (active.value && membershipFailure.value) {
      await nextTick()
      membershipNotice.value?.focus()
    }
  })
}

async function resetMembership() {
  if (!membership.value) return
  const conflictedUser = membershipConflict.value ? selected.value : undefined
  if (!conflictedUser) chosen.value = membership.value.role_ids.slice()
  else membership.value = undefined
  membershipConflict.value = false
  error.value = ''
  feedback.value = ''
  if (conflictedUser) {
    await retryAssignments(conflictedUser)
    return
  }
  await nextTick()
  if (active.value) membershipHeading.value?.focus()
}

function openConfirmation(action: UserAction) {
  error.value = ''
  confirmation.value = action
}

async function closeConfirmation() {
  confirmation.value = undefined
  error.value = ''
  await nextTick()
  stateCommand.value?.focus()
}

function saveUser(user: AccessUser, action: UserAction) {
  return run(async () => {
    await applyUserCommand(user, action)
    if (!active.value) return
    confirmation.value = undefined
    feedback.value = 'admin.access_saved'
    await nextTick()
    panel.value?.focus()
  })
}

async function applyUserCommand(user: AccessUser, action: UserAction) {
  const updated = await changeUserState(user, action, props.csrf)
  if (!active.value) return
  updateUser(updated)
  membership.value = undefined
  sessionsOpen.value = false
  await readAssignments(updated)
}

function openMembership() {
  const user = selected.value
  const before = membershipConflict.value ? membership.value : undefined
  if (user) return run(() => loadMembership(user, before))
}

function retryAssignments(user: AccessUser) {
  const saved = feedback.value
  return run(async () => {
    feedback.value = saved
    await readAssignments(user)
    if (!active.value) return
    await nextTick()
    const target = membershipNotice.value ?? panel.value
    target?.focus()
  })
}

function confirm() {
  const user = selected.value
  const action = confirmation.value
  if (!user || !action) return
  return saveUser(user, action)
}

async function backToDirectory() {
  const id = selected.value?.id
  selected.value = undefined
  sessionsOpen.value = false
  membership.value = undefined
  currentMembership.value = undefined
  confirmation.value = undefined
  error.value = ''
  feedback.value = ''
  await nextTick()
  const record = id ? document.getElementById(`access-account-${id}`) : undefined
  const target = record ?? createButton.value
  target?.focus()
}

async function reload() {
  const id = selected.value?.id
  await load(pageOffset.value)
  if (!id || !active.value || error.value) return
  const updated = users.value.find(user => user.id === id)
  if (updated) await openUser(updated)
  else await backToDirectory()
}

onMounted(() => { void load() })
</script>

<template>
  <section class="access-panel" aria-labelledby="admin-heading" :aria-busy="usersBusy">
    <p v-if="error && !confirmation" role="alert">{{ translate(error) }}</p>
    <p v-if="feedback"><output>{{ translate(feedback) }}</output></p>
    <form v-if="creating" class="access-create-form" aria-labelledby="access-create-heading" @submit.prevent="create">
      <AdminDomainHeader :save-label="translate('admin.users_create')" :disabled="usersLocked">
        <template #heading><h2 id="access-create-heading">{{ translate('admin.users_create') }}</h2></template>
        <template #actions><button type="button" :disabled="usersBusy" @click="cancelCreation">{{ translate('admin.cancel') }}</button></template>
      </AdminDomainHeader>
      <label for="access-new-login">{{ translate('admin.login') }}</label>
      <input
        id="access-new-login" ref="loginField" v-model="name" :disabled="usersLocked" required maxlength="256" autocomplete="off"
        :aria-invalid="creationError === 'login' || undefined" :aria-describedby="creationError === 'login' ? 'access-create-error' : undefined"
        @input="creationError = undefined"
      >
      <label for="access-new-password">{{ translate('admin.users_initial_password') }}</label>
      <input
        id="access-new-password" ref="passwordField" v-model="password" :disabled="usersLocked" type="password" required autocomplete="new-password"
        :aria-invalid="creationError === 'password' || undefined" aria-describedby="access-create-password-hint"
        @input="creationError = undefined"
      >
      <p id="access-create-password-hint" :role="creationError === 'password' ? 'alert' : undefined">{{ translate('admin.users_initial_password_hint') }}</p>
      <p v-if="creationError === 'login'" id="access-create-error" role="alert">{{ translate('admin.users_login_conflict') }}</p>
    </form>
    <output v-if="usersBusy">{{ translate('admin.working') }}</output>
    <template v-if="!creating && !selected">
      <div class="admin-actions">
        <button ref="createButton" type="button" class="access-primary" :disabled="usersLocked" @click="startCreation">{{ translate('admin.users_create') }}</button>
        <button type="button" class="access-quiet" :disabled="usersLocked" @click="reload">{{ translate('admin.access_reload') }}</button>
      </div>
      <ul class="access-directory">
        <li v-for="user in users" :key="user.id">
          <button
            :id="`access-account-${user.id}`" type="button" class="admin-record" :aria-label="user.login"
            :aria-describedby="`account-state-${user.id}`" :disabled="usersLocked" @click="openUser(user)"
          >
            <bdi class="admin-record-name">{{ user.login }}</bdi>
            <span :id="`account-state-${user.id}`" class="admin-state">{{ translate(`admin.access_state_${user.state}`) }}</span>
          </button>
        </li>
      </ul>
      <div v-if="pageOffset || nextOffset !== null" class="admin-actions">
        <button v-if="pageOffset" type="button" :disabled="usersLocked" @click="load(Math.max(0, pageOffset - 20))">{{ translate('previous') }}</button>
        <button v-if="nextOffset !== null" type="button" :disabled="usersLocked" @click="load(nextOffset)">{{ translate('next') }}</button>
      </div>
    </template>
    <section v-if="selected" aria-labelledby="access-target-account">
      <div class="admin-actions access-context">
        <button type="button" class="admin-back" :disabled="usersLocked" @click="backToDirectory">{{ translate('admin.users_back') }}</button>
        <button type="button" class="access-quiet" :disabled="usersLocked" @click="reload">{{ translate('admin.access_reload') }}</button>
      </div>
      <AdminDomainHeader :key="selected.id" :more-label="translate('admin.object_actions')">
        <template #heading><h2 id="access-target-account" ref="panel" tabindex="-1"><bdi>{{ selected.login }}</bdi></h2></template>
        <template #status><span class="admin-state">{{ translate(`admin.access_state_${selected.state}`) }}</span></template>
        <template v-if="selected.state !== 'pending'" #actions>
          <button v-if="!membership && !membershipFailure" type="button" class="access-primary" :disabled="usersBusy || sessionsConfirming || Boolean(confirmation)" @click="openMembership">{{ translate('admin.users_view_roles') }}</button>
          <button v-if="selected.state === 'active'" type="button" :disabled="usersBusy || sessionsConfirming || Boolean(confirmation)" :aria-expanded="sessionsOpen" @click="sessionsOpen = !sessionsOpen">{{ translate('admin.account_sessions') }}</button>
        </template>
        <template v-if="selected.state !== 'pending'" #other-actions>
          <button ref="stateCommand" type="button" :class="{ 'admin-danger': selected.state === 'active' }" :disabled="usersLocked" @click="openConfirmation(selected.state === 'active' ? 'disable' : 'activate')">
            {{ translate(selected.state === 'active' ? 'admin.access_disable' : 'admin.users_activate') }}
          </button>
        </template>
      </AdminDomainHeader>
      <section v-if="!membership && (currentMembership || membershipFailure)" aria-labelledby="access-current-roles" class="access-detail-section">
        <h3 id="access-current-roles">{{ translate('admin.users_memberships') }}</h3>
        <template v-if="currentMembership">
          <ul v-if="assignedRoles.length" class="membership-assigned">
            <li v-for="role in assignedRoles" :key="role.id"><bdi>{{ roleDisplayName(role, uiLanguage, currentMembership.options) }}</bdi></li>
          </ul>
          <p v-else>{{ translate('admin.users_no_assignments') }}</p>
        </template>
        <template v-else>
          <p ref="membershipNotice" role="alert" tabindex="-1">{{ translate(membershipFailure) }}</p>
          <button v-if="membershipFailure !== 'admin.access_denied'" type="button" :disabled="usersLocked" @click="retryAssignments(selected)">{{ translate('admin.retry') }}</button>
        </template>
      </section>
      <AdminTargetSessions
        v-if="sessionsOpen" :key="selected.id" :user-id="selected.id" :login="selected.login" :csrf="csrf" :ui-language="uiLanguage" :translate="translate"
        @step-up="emit('step-up')" @session-changed="emit('session-changed')" @busy="sessionsBusy = $event" @confirming="sessionsConfirming = $event"
      />
      <form v-if="membership" class="admin-domain" @submit.prevent="saveMembership">
        <fieldset class="membership-editor" :disabled="usersBusy || sessionsConfirming || Boolean(confirmation)">
          <legend ref="membershipHeading" tabindex="-1">{{ translate('admin.users_memberships') }} · <bdi>{{ selected.login }}</bdi></legend>
          <AdminDomainHeader :save-label="translate('admin.users_apply_roles')" :disabled="!membershipDirty || membershipConflict || chosen.length > membership.max_roles">
            <template #actions>
              <button v-if="membershipConflict" type="button" @click="openMembership">{{ translate('admin.access_reload') }}</button>
              <button v-if="membershipDirty || membershipConflict" type="button" @click="resetMembership">{{ translate('admin.cancel') }}</button>
            </template>
          </AdminDomainHeader>
          <p v-if="membershipFailure" role="alert">{{ translate(membershipFailure) }}</p>
          <p v-if="!membershipGroups.length">{{ translate('admin.users_roles_none') }}</p>
          <div v-else class="membership-groups">
            <section v-for="group in membershipGroups" :key="group.domain" class="membership-group">
              <h4 :id="`membership-domain-${group.domain}`">{{ translate(group.label) }}</h4>
              <table :aria-labelledby="`membership-domain-${group.domain}`">
                <thead>
                  <tr>
                    <th scope="col">{{ translate('admin.roles_name') }}</th>
                    <th scope="col">{{ translate('admin.users_roles_assigned') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="role in group.roles" :key="role.id">
                    <th scope="row">
                      <bdi :id="`membership-role-${role.id}`">{{ roleDisplayName(role, uiLanguage, membership.options) }}</bdi>
                      <small>{{ translate(`admin.access_state_${role.state}`) }}</small>
                    </th>
                    <td>
                      <label class="access-check">
                        <input
                          v-model="chosen" type="checkbox" :value="role.id" :aria-labelledby="`membership-role-${role.id}`"
                          :disabled="!chosen.includes(role.id) && chosen.length >= membership.max_roles"
                        >
                      </label>
                    </td>
                  </tr>
                </tbody>
              </table>
            </section>
          </div>
          <p v-if="chosen.length >= membership.max_roles">{{ translate('admin.users_roles_limit') }}</p>
        </fieldset>
      </form>
      <AdminConfirmationDialog
        v-if="confirmation" :title="translate(confirmation === 'disable' ? 'admin.access_disable' : 'admin.users_activate')"
        :cancel-label="translate('admin.cancel')" :busy="usersBusy" :error="error && translate(error)"
        @confirm="confirm" @cancel="closeConfirmation"
      >
        <bdi>{{ selected.login }}</bdi> · {{ translate(`admin.users_confirm_${confirmation}`) }}
      </AdminConfirmationDialog>
    </section>
  </section>
</template>

<style scoped>
@import '../assets/admin-access.css';

.access-create-form { max-inline-size: 36rem; }
.membership-assigned { margin-block: .25rem; padding-inline-start: 1.25rem; }

.membership-groups {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 22rem), 1fr));
  gap: 1rem;
}

.membership-group { min-inline-size: 0; }
.membership-group h4 { margin-block: 0 .5rem; }

.membership-group table {
  border-collapse: collapse;
  inline-size: 100%;
  text-align: start;
}

.membership-group :is(th, td) {
  border-block-end: 1px solid var(--admin-border);
  padding-inline: .25rem;
  text-align: start;
}

.membership-group th[scope='row'] { overflow-wrap: anywhere; }
.membership-group :is(th, td):last-child { inline-size: 1%; text-align: center; white-space: nowrap; }
.membership-group .access-check { justify-content: center; min-inline-size: 44px; }
.membership-group .access-check input { accent-color: var(--admin-action); }

.membership-group small { display: block; color: var(--admin-muted); font-weight: normal; }

</style>
