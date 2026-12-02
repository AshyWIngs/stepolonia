<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { accessRoleChanges, applyRoleChanges, changeAccessRole, copyAccessRole, createAccessRole, listAccessRoles, readAccessRole, roleDisplayName, roleGrantOptions, rolePolicyGrantKey, updateRoleState } from '~/utils/admin-access'
import type { AccessRole, RoleAction, RoleDirectoryActions, RoleGrant, RoleGrantOption } from '~/utils/admin-access'
import { useAccessActions } from '~/utils/admin-access-feedback'
import { ownValue } from '~/utils/draft-edit-buffer'
import { AdminContentError } from '~/utils/admin-request'
import { collectionChoiceNames, collectionDisplayName, type CollectionIdentity } from '~/utils/collection-label'
import { fieldName, grantDetails, groupRules, operationName, ruleDomain, ruleKey, ruleScope } from '~/utils/admin-role-rules'

type RoleEditorMode = 'edit' | 'create' | 'copy'

const props = defineProps<{ csrf: string, uiLanguage: string, translate: (key: string) => string }>()
const emit = defineEmits<{ 'step-up': [], 'session-changed': [], 'permission-texts': [], 'editing-state': [state: { dirty: boolean, busy: boolean }] }>()
const optionCollections = ref<Record<string, CollectionIdentity>>({})
const collectionNames = computed(() => collectionChoiceNames([
  ...Object.values(optionCollections.value),
  ...Object.values(selected.value?.collections ?? {}),
  ...Object.values(latest.value?.collections ?? {}),
], entry => collectionDisplayName(entry, props.uiLanguage, props.translate)))

function nameForCollection(key: string) {
  return collectionNames.value.get(key) ?? collectionDisplayName({ type_key: key }, props.uiLanguage, props.translate)
}

const roles = ref<AccessRole[]>([])
const listedCollectionNames = computed(() => collectionChoiceNames(
  roles.value.flatMap(role => Object.values(role.collections ?? {})),
  entry => collectionDisplayName(entry, props.uiLanguage, props.translate),
))
const selected = ref<AccessRole>()

function preferredRoleName(role: AccessRole) {
  const collection = role.generated_collection_role && ownValue(role.collections, role.generated_collection_role)
  if (!collection || ownValue(role.display_names, props.uiLanguage)) {
    return roleDisplayName(role, props.uiLanguage, roles.value)
  }
  const fragment = role.id.slice(0, 8)
  const duplicate = roles.value.some(peer => peer.id !== role.id && peer.id.startsWith(fragment))
  return `${listedCollectionNames.value.get(collection.type_key) ?? collectionDisplayName(collection, props.uiLanguage, props.translate)} · ${duplicate ? role.id : fragment}`
}

const listedRoleNames = computed(() => {
  const names = new Map(roles.value.map(role => [role.id, preferredRoleName(role)]))
  const counts = new Map<string, number>()
  for (const name of names.values()) counts.set(name, (counts.get(name) ?? 0) + 1)
  const reserved = new Set(counts.keys())
  for (const [id, name] of names) {
    if ((counts.get(name) ?? 0) < 2) continue
    let label = `${name} · ${id}`
    let suffix = 2
    while (reserved.has(label)) {
      label = `${name} · ${id} · ${suffix}`
      suffix++
    }
    reserved.add(label)
    names.set(id, label)
  }
  return names
})

function displayRole(role: AccessRole) {
  return listedRoleNames.value.get(role.id) ?? preferredRoleName(role)
}

const next = ref<number | null>(null)
const offset = ref(0)
const { active, busy, error, feedback, run } = useAccessActions(() => { emit('step-up') }, () => { emit('session-changed') })
const heading = ref<HTMLElement>()
const mode = ref<RoleEditorMode>()
const editor = ref<HTMLFormElement>()
const name = ref('')
const nameField = ref<HTMLInputElement>()
const staged = ref<RoleGrant[]>([])
const options = ref<RoleGrantOption[]>([])
const latest = ref<AccessRole>()
const versionConflict = ref(false)
const reviewButton = ref<HTMLButtonElement>()
const reviewHeading = ref<HTMLElement>()
const reloadButton = ref<HTMLButtonElement>()
const createButton = ref<HTMLButtonElement>()
const namesButton = ref<HTMLButtonElement>()
const confirmCommand = ref<RoleAction>()
let confirmationOpener: HTMLButtonElement | undefined
const namesOpen = ref(false)
const commandsOpen = ref(false)
const namesState = ref({ dirty: false, busy: false })
const controlsLocked = computed(() => busy.value || Boolean(mode.value) || namesOpen.value)
watch([() => Boolean(mode.value) || namesState.value.dirty, () => busy.value || namesState.value.busy], ([edited, saving]) => {
  emit('editing-state', { dirty: edited, busy: saving })
})
const groupedRoles = computed(() => groupRules(roles.value, (role) => {
  const domains = new Set(role.grants.map(grant => ruleDomain(grant.operation)))
  if (domains.size > 1) return 'mixed'
  return domains.values().next().value ?? 'other'
}))
const groupedGrants = computed(() => groupRules(selected.value?.grants ?? [], grant => ruleDomain(grant.operation)))
const incomplete = computed(() => mode.value !== 'copy' && staged.value.some(grant =>
  grant.target_scope && !grant.delegate_operations?.length,
))
const changes = computed(() => selected.value ? accessRoleChanges(selected.value, name.value, staged.value) : undefined)
const unchanged = computed(() => mode.value === 'edit' && changes.value &&
  changes.value.name === undefined && !changes.value.upsert && !changes.value.remove)
const comparedGrants = computed(() => {
  if (!latest.value || !selected.value || !changes.value) return []
  const published = new Map(latest.value.grants.map(grant => [rolePolicyGrantKey(grant), grant]))
  const local = new Map(staged.value.map(grant => [rolePolicyGrantKey(grant), grant]))
  const original = new Map(selected.value.grants.map(grant => [rolePolicyGrantKey(grant), grant]))
  return [...changes.value.upsert ?? [], ...changes.value.remove ?? []].flatMap((grant) => {
    const key = rolePolicyGrantKey(grant)
    const current = published.get(key)
    const draft = local.get(key)
    const identity = draft ?? current ?? original.get(key)
    return identity ? [{ key, current, draft, identity }] : []
  })
})
const directoryActions = ref<RoleDirectoryActions>()
const policyCommands = computed(() => {
  return selected.value ? ownValue(directoryActions.value?.roles, selected.value.id) ?? [] : []
})
const actions = computed(() => policyCommands.value.filter((command): command is RoleAction => command !== 'edit' && command !== 'copy'))
const canEdit = computed(() => policyCommands.value.includes('edit'))
const canCopy = computed(() => policyCommands.value.includes('copy'))
const hasOtherActions = computed(() => canEdit.value || canCopy.value || actions.value.some(action => action !== 'enable'))

async function load(page = 0) {
  directoryActions.value = undefined
  const result = await listAccessRoles(page)
  if (!active.value) return
  offset.value = page
  roles.value = result.items
  directoryActions.value = result.available_actions
  next.value = result.next_offset
}

async function loadSavedRole(id: string, page = 0) {
  await load(page)
  const nextPage = next.value
  if (active.value && nextPage !== null && nextPage > page && !roles.value.some(role => role.id === id)) {
    await loadSavedRole(id, nextPage)
  }
}

async function select(role: AccessRole) {
  selected.value = role
  commandsOpen.value = false
  mode.value = undefined
  clearConflict()
  confirmCommand.value = undefined
  error.value = ''
  feedback.value = ''
  await nextTick()
  if (active.value) heading.value?.focus()
}

async function backToDirectory() {
  const id = selected.value?.id
  selected.value = undefined
  error.value = ''
  feedback.value = ''
  await nextTick()
  const record = id ? document.getElementById(`access-role-${id}`) : undefined
  const target = record ?? reloadButton.value
  target?.focus()
}

function updateDisplayNames(updated: AccessRole) {
  selected.value = updated
  roles.value = roles.value.map(role => role.id === updated.id ? updated : role)
}

async function closeNames() {
  namesOpen.value = false
  namesState.value = { dirty: false, busy: false }
  await nextTick()
  namesButton.value?.focus()
}

function startEdit(value: RoleEditorMode) {
  const allowed = { create: directoryActions.value?.create, edit: canEdit.value, copy: canCopy.value }
  if (!ownValue(allowed, value)) return
  return run(async () => {
    const available = value === 'copy' ? undefined : await roleGrantOptions()
    if (!active.value) return
    options.value = available?.options ?? []
    optionCollections.value = available?.collections ?? {}
    if (value === 'create') selected.value = undefined
    staged.value = value === 'edit' ? selected.value?.grants.slice() ?? [] : []
    name.value = value === 'edit' ? selected.value?.name ?? '' : ''
    clearConflict()
    mode.value = value
  })
    .then(async () => {
      if (!active.value || !mode.value) return
      await nextTick()
      editor.value?.scrollIntoView({ block: 'start' })
      nameField.value?.focus({ preventScroll: true })
    })
}

function label(grant: RoleGrant) {
  const key = grant.type_id && (latest.value?.collection_keys?.[grant.type_id] ??
    selected.value?.collection_keys?.[grant.type_id] ?? options.value.find(option => option.type_id === grant.type_id)?.type_key)
  const collection = key ? nameForCollection(key) : grant.type_id
  return `${operationName(grant.operation, props.translate)} · ${ruleScope(grant, collection, props.translate)}`
}

function roleFieldName(grant: RoleGrant, id: string) {
  const key = grant.type_id && selected.value?.field_keys?.[grant.type_id]?.[id]
  return key ? fieldName(key, props.translate) : id
}

function describeGrant(grant: RoleGrant | undefined) {
  if (!grant) return props.translate('admin.roles_rule_absent')
  return grantDetails(grant, options.value, props.translate) || props.translate('admin.roles_rule_present')
}

async function save() {
  const action = mode.value
  const role = selected.value
  if (!action || incomplete.value || unchanged.value || versionConflict.value || (action !== 'create' && !role)) return
  const change = changes.value
  await run(async () => {
    let saved: Awaited<ReturnType<typeof saveRoleCommand>>
    try {
      saved = await saveRoleCommand(action, role, change)
    }
    catch (error: unknown) {
      if (active.value && action === 'edit' && error instanceof AdminContentError && error.code === 'version_conflict') {
        versionConflict.value = true
      } else throw error
      return
    }
    if (!active.value) return
    selected.value = saved
    mode.value = undefined
    feedback.value = 'admin.access_saved'
    await nextTick()
    heading.value?.focus()
    try {
      await loadSavedRole(saved.id)
    } catch {
      if (active.value) error.value = 'admin.unavailable'
    }
  })
  if (versionConflict.value) {
    await nextTick()
    reviewButton.value?.focus()
  }
}

async function reviewRole() {
  const current = selected.value
  if (!current) return
  await run(async () => {
    const role = await readAccessRole(current)
    if (!active.value) return
    if (role.version === current.version) {
      clearConflict()
      error.value = 'admin.roles_name_in_use'
      return
    }
    const available = await roleGrantOptions()
    if (!active.value) return
    options.value = available.options
    optionCollections.value = available.collections ?? {}
    latest.value = role
  })
  await nextTick()
  if (latest.value) reviewHeading.value?.focus()
  else if (versionConflict.value) reviewButton.value?.focus()
  else nameField.value?.focus()
}

function clearConflict() {
  versionConflict.value = false
  latest.value = undefined
}

async function keepRoleChanges() {
  if (!latest.value || !changes.value) return
  const draft = applyRoleChanges(latest.value, changes.value)
  updateDisplayNames(latest.value)
  name.value = draft.name
  staged.value = draft.grants
  clearConflict()
  await nextTick()
  nameField.value?.focus()
}

async function cancelEdit() {
  if (latest.value) updateDisplayNames(latest.value)
  mode.value = undefined
  clearConflict()
  error.value = ''
  await nextTick()
  const target = heading.value ?? createButton.value ?? reloadButton.value
  target?.focus()
}

function startTransition(action: RoleAction, event: MouseEvent) {
  if (!actions.value.includes(action)) return
  confirmationOpener = event.currentTarget instanceof HTMLButtonElement ? event.currentTarget : undefined
  error.value = ''
  confirmCommand.value = action
}

async function cancelTransition() {
  confirmCommand.value = undefined
  error.value = ''
  await nextTick()
  confirmationOpener?.focus()
  confirmationOpener = undefined
}

function saveRoleCommand(action: RoleEditorMode, role: AccessRole | undefined, change: typeof changes.value) {
  if (action === 'edit' && role && change) return changeAccessRole(role, change, props.csrf)
  if (action === 'copy' && role) return copyAccessRole(role, name.value, props.csrf)
  return createAccessRole(name.value, staged.value, props.csrf)
}

async function transition() {
  const role = selected.value
  const action = confirmCommand.value
  if (!role || !action) return
  await run(async () => {
    const updated = await updateRoleState(role, action, props.csrf)
    if (!active.value) return
    if (updated) updateDisplayNames(updated)
    else {
      selected.value = undefined
      roles.value = roles.value.filter(entry => entry.id !== role.id)
    }
    confirmCommand.value = undefined
    confirmationOpener = undefined
    feedback.value = 'admin.access_saved'
    await load(offset.value)
    if (!roles.value.length && offset.value) await load()
  })
  if (active.value && !confirmCommand.value) {
    await nextTick()
    const target = heading.value ?? reloadButton.value
    target?.focus()
  }
}

async function reload() {
  await run(async () => {
    await load(mode.value ? offset.value : 0)
    if (!active.value) return
    if (mode.value) feedback.value = 'admin.roles_list_refreshed'
    else {
      selected.value = undefined
      confirmCommand.value = undefined
    }
  })
  await nextTick()
  reloadButton.value?.focus()
}

onMounted(() => { void run(() => load()) })
</script>

<template>
  <section class="access-panel" aria-labelledby="admin-heading" :aria-busy="busy">
    <p v-if="error && !mode && !confirmCommand" role="alert">{{ translate(error) }}</p>
    <p v-if="feedback"><output>{{ translate(feedback) }}</output></p>
    <p v-if="busy"><output>{{ translate('admin.working') }}</output></p>
    <template v-if="!selected && !mode">
      <div class="admin-actions">
        <button v-if="directoryActions?.create" ref="createButton" type="button" class="access-primary" :disabled="controlsLocked" @click="startEdit('create')">{{ translate('admin.roles_create') }}</button>
        <button ref="reloadButton" type="button" class="access-quiet" :disabled="busy" @click="reload">{{ translate('admin.access_reload') }}</button>
        <button v-if="directoryActions?.permission_texts" type="button" class="access-quiet" :disabled="busy" @click="emit('permission-texts')">{{ translate('admin.role_permission_texts') }}</button>
      </div>
      <section v-for="[domain, entries] in groupedRoles" :key="domain" class="role-directory">
        <h2>{{ translate(`admin.role_rule_group_${domain}`) }}</h2>
        <ul class="access-directory">
          <li v-for="role in entries" :key="role.id">
            <button
              :id="`access-role-${role.id}`" type="button" class="admin-record" :aria-labelledby="`role-name-${role.id}`"
              :aria-describedby="`role-state-${role.id}`" :disabled="controlsLocked" @click="select(role)"
            >
              <bdi :id="`role-name-${role.id}`" class="admin-record-name">{{ displayRole(role) }}</bdi>
              <span :id="`role-state-${role.id}`" class="admin-state">{{ translate(`admin.access_state_${role.state}`) }}</span>
            </button>
          </li>
        </ul>
      </section>
      <div v-if="offset || next !== null" class="admin-actions">
        <button v-if="offset" type="button" :disabled="controlsLocked" @click="run(() => load(Math.max(0, offset - 20)))">{{ translate('previous') }}</button>
        <button v-if="next !== null" type="button" :disabled="controlsLocked" @click="run(() => load(next ?? 0))">{{ translate('next') }}</button>
      </div>
    </template>
    <section v-if="selected && !mode" aria-labelledby="access-role-title">
      <div class="admin-actions access-context">
        <button type="button" class="admin-back" :disabled="controlsLocked || Boolean(confirmCommand)" @click="backToDirectory">{{ translate('admin.roles_back') }}</button>
      </div>
      <header class="access-detail-header">
        <h2 id="access-role-title" ref="heading" tabindex="-1"><bdi>{{ displayRole(selected) }}</bdi></h2>
        <span class="admin-state">{{ translate(`admin.access_state_${selected.state}`) }}</span>
      </header>
      <div v-if="policyCommands.length" v-show="!namesOpen" class="role-commands">
        <div class="admin-actions">
          <button v-if="canEdit" type="button" class="access-primary" :disabled="busy || Boolean(confirmCommand)" @click="startEdit('edit')">{{ translate('admin.roles_edit') }}</button>
          <button v-if="actions.includes('enable')" type="button" :disabled="busy || Boolean(confirmCommand)" @click="startTransition('enable', $event)">{{ translate('admin.access_enable') }}</button>
          <button
            v-if="hasOtherActions" type="button" class="admin-disclosure-trigger" :aria-expanded="commandsOpen" aria-controls="role-other-commands"
            :disabled="busy || Boolean(confirmCommand)" @click="commandsOpen = !commandsOpen"
          >{{ translate('admin.roles_actions') }}</button>
        </div>
        <div v-if="hasOtherActions" v-show="commandsOpen" id="role-other-commands" class="admin-actions role-other-commands">
          <button v-if="canEdit" ref="namesButton" type="button" :disabled="busy || Boolean(confirmCommand)" @click="namesOpen = true">{{ translate('admin.role_names_title') }}</button>
          <button v-if="canCopy" type="button" :disabled="busy || Boolean(confirmCommand)" @click="startEdit('copy')">{{ translate('admin.roles_copy') }}</button>
          <template v-for="action in actions" :key="action">
            <button v-if="action !== 'enable'" type="button" :disabled="busy || Boolean(confirmCommand)" @click="startTransition(action, $event)">{{ translate(`admin.access_${action}`) }}</button>
          </template>
        </div>
      </div>
      <AdminConfirmationDialog
        v-if="confirmCommand" :title="translate(`admin.access_${confirmCommand}`)" :cancel-label="translate('admin.cancel')"
        :busy="busy" :error="error && translate(error)" @confirm="transition" @cancel="cancelTransition"
      >
        <bdi>{{ displayRole(selected) }}</bdi> · {{ translate(`admin.roles_confirm_${confirmCommand}`) }}
      </AdminConfirmationDialog>
      <div v-if="!namesOpen" class="role-summary">
        <section v-for="[domain, grants] in groupedGrants" :key="domain">
          <h3>{{ translate(`admin.role_rule_group_${domain}`) }}</h3>
          <ul>
            <li v-for="grant in grants" :key="ruleKey(grant)">
              <strong><bdi>{{ label(grant) }}</bdi></strong>
              <dl v-if="grant.field_ids?.length">
                <div>
                  <dt>{{ translate('admin.roles_fields') }}</dt>
                  <dd>
                    <template v-for="(id, index) in grant.field_ids" :key="id">
                      <span v-if="index" aria-hidden="true"> · </span><bdi>{{ roleFieldName(grant, id) }}</bdi>
                    </template>
                  </dd>
                </div>
              </dl>
              <details v-if="grant.can_delegate || grant.target_scope" class="role-delegation">
                <summary>{{ translate('admin.roles_delegation_details') }}</summary>
                <dl>
                  <div v-if="grant.delegate_operations?.length">
                    <dt>{{ translate('admin.roles_delegated_operations') }}</dt>
                    <dd>{{ grant.delegate_operations.map(operation => operationName(operation, translate)).join(' · ') }}</dd>
                  </div>
                  <div v-if="grant.object_ceiling">
                    <dt>{{ translate('admin.roles_delegation_scope') }}</dt>
                    <dd>{{ translate(`admin.roles_scope_${grant.object_ceiling}`) }}</dd>
                  </div>
                  <div v-if="grant.may_delegate_content !== undefined">
                    <dt>{{ translate('admin.roles_allow_delegable_content') }}</dt>
                    <dd>{{ translate(grant.may_delegate_content ? 'common.yes' : 'common.no') }}</dd>
                  </div>
                  <div>
                    <dt>{{ translate('admin.roles_allow_delegation') }}</dt>
                    <dd>{{ translate(grant.can_delegate ? 'common.yes' : 'common.no') }}</dd>
                  </div>
                </dl>
              </details>
            </li>
          </ul>
        </section>
      </div>
      <AdminRoleNames
        v-if="namesOpen" :role="selected" :csrf="csrf" :ui-language="uiLanguage" :translate="translate"
        @saved="updateDisplayNames" @close="closeNames" @editing-state="namesState = $event"
        @step-up="emit('step-up')" @session-changed="emit('session-changed')"
      />
    </section>
    <form v-if="mode" ref="editor" class="admin-domain role-editor" aria-labelledby="role-editor-heading" @submit.prevent="save">
      <div class="role-edit-actions">
        <AdminDomainHeader
          :title="translate(`admin.roles_${mode}`)" heading-id="role-editor-heading"
          :save-label="translate('admin.roles_save')"
          :disabled="busy || incomplete || unchanged || versionConflict"
        >
          <template #actions>
            <button v-if="versionConflict && !latest" ref="reviewButton" type="button" :disabled="busy" @click="reviewRole">
              {{ translate('admin.roles_review_latest') }}
            </button>
            <button v-if="mode === 'edit'" ref="reloadButton" type="button" class="access-quiet" :disabled="busy" @click="reload">{{ translate('admin.access_reload') }}</button>
            <button type="button" :disabled="busy" @click="cancelEdit">{{ translate('admin.cancel') }}</button>
          </template>
        </AdminDomainHeader>
        <output v-if="incomplete">{{ translate('admin.role_rule_choose_delegated_operation') }}</output>
        <p v-if="versionConflict" role="alert">{{ translate('admin.roles_conflict') }}</p>
        <p v-if="error" role="alert">{{ translate(error) }}</p>
      </div>
      <label for="access-role-name">{{ translate('admin.roles_name') }}</label>
      <input id="access-role-name" ref="nameField" v-model="name" required maxlength="128" :disabled="busy">
      <section v-if="latest" aria-labelledby="access-role-review">
        <h3 id="access-role-review" ref="reviewHeading" tabindex="-1">{{ translate('admin.roles_review_latest') }}</h3>
        <p>{{ translate('admin.roles_merge_explanation') }}</p>
        <dl v-if="changes?.name !== undefined || latest.name !== selected?.name">
          <dt>{{ translate('admin.roles_latest_name') }}</dt>
          <dd><bdi>{{ latest.name }}</bdi></dd>
          <dt>{{ translate('admin.roles_draft_name') }}</dt>
          <dd><bdi>{{ name }}</bdi></dd>
        </dl>
        <div v-for="entry in comparedGrants" :key="entry.key">
          <h4>{{ label(entry.identity) }}</h4>
          <dl>
            <dt>{{ translate('admin.roles_latest_rule') }}</dt>
            <dd>{{ describeGrant(entry.current) }}</dd>
            <dt>{{ translate('admin.roles_draft_rule') }}</dt>
            <dd>{{ describeGrant(entry.draft) }}</dd>
          </dl>
        </div>
        <button type="button" :disabled="busy" @click="keepRoleChanges">{{ translate('admin.roles_keep_changes') }}</button>
      </section>
      <template v-if="mode !== 'copy'">
        <h4>{{ translate('admin.roles_grants') }}</h4>
        <AdminRoleRules
          v-model="staged" :options="options" :collection-name="nameForCollection" :collection-keys="mode === 'edit' ? selected?.collection_keys : undefined"
          :original="mode === 'edit' ? selected?.grants ?? [] : []" :busy="busy" :translate="translate"
        />
      </template>
    </form>
  </section>
</template>

<style scoped>
@import '../assets/admin-access.css';

.role-directory h2, .role-summary h3, .role-editor h4 { margin-block: .25rem; }
.role-directory h2 { font-size: 1.125rem; }
.role-commands, .role-summary { margin-block: .75rem; }
.role-commands .admin-actions { align-items: flex-start; }
.role-other-commands { margin-block-start: .5rem; }
.role-summary section + section { margin-block-start: 1rem; }
.role-summary ul { list-style: none; margin: 0; padding: 0; }
.role-summary li { border-block-end: 1px solid var(--admin-border); padding-block: .5rem; }
.role-summary dl { margin-block: .25rem 0; color: var(--admin-muted); font-size: .875rem; }
.role-summary dl > div { display: flex; flex-wrap: wrap; gap: 0 .5rem; }
.role-summary dl dd { margin: 0; overflow-wrap: anywhere; }
.role-delegation { margin-block-start: .25rem; }
.role-delegation summary { border-color: transparent; padding-inline: 0; }
.role-editor { scroll-margin-block-start: .5rem; }
.role-edit-actions { position: sticky; inset-block-start: 0; z-index: 1; padding-block: .5rem; border-block-end: 1px solid var(--admin-border); background: var(--admin-card); }
.role-edit-actions output { margin: 0; }
</style>
