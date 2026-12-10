<script setup lang="ts">
import { localDate } from '~/utils/formatting'
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { accountPageLimit, hasLaterAccountPage, listAudit } from '~/utils/admin-account'
import type { AuditEntry } from '~/utils/admin-account'
import { AdminContentError } from '~/utils/admin-request'

const props = defineProps<{ translate: (key: string) => string, uiLanguage: string }>()
const emit = defineEmits<{ 'session-changed': [] }>()
const items = ref<AuditEntry[]>([])
const offset = ref(0)
const busy = ref(false)
const failure = ref('')
let active = true

const eventLabels = new Map([
  ['auth.denied', 'admin.audit_auth_denied'],
  ['bootstrap.completed', 'admin.audit_bootstrap_completed'],
  ['auth.login_completed', 'admin.sign_in'],
  ['auth.logout', 'admin.sign_out'],
  ['auth.password_changed', 'admin.account_change_password'],
  ['auth.session_revoked', 'admin.account_revoke_session'],
  ['auth.sessions_revoked', 'admin.account_revoke_all'],
  ['auth.step_up', 'admin.fresh_auth'],
  ['users.created', 'admin.users_create'],
  ['users.activated', 'admin.users_activate'],
  ['users.disabled', 'admin.permission.users.disable'],
  ['users.roles_replaced', 'admin.users_apply_roles'],
  ['roles.created', 'admin.roles_create'],
  ['roles.edited', 'admin.roles_edit'],
  ['roles.copied', 'admin.roles_copy'],
  ['roles.enabled', 'admin.permission.roles.enable'],
  ['roles.disabled', 'admin.permission.roles.disable'],
  ['roles.archived', 'admin.permission.roles.archive'],
  ['roles.restored', 'admin.permission.roles.restore'],
  ['roles.deleted', 'admin.permission.roles.delete'],
  ['content.assignees_replaced', 'admin.assignees_save'],
  ['content.draft_created', 'admin.content_create'],
  ['content.draft_saved', 'admin.save_draft'],
  ['content.image_uploaded', 'admin.rich_image_uploaded_audit'],
  ['content.draft_ready', 'admin.permission.content.items.ready'],
  ['content.draft_published', 'admin.content_publish'],
  ['content.publication_restored', 'admin.content_restore'],
  ['content.draft_discarded', 'admin.content_discard'],
  ['content.field_hidden', 'admin.registry_hide_field_on_site'],
  ['content.field_shown', 'admin.registry_show_field_on_site'],
  ['content.field_retired', 'admin.registry_retire_field'],
  ['content.draft_unpublished', 'admin.content_unpublish'],
  ['content.draft_schema_adopted', 'admin.content_adopt_schema'],
  ['content.collection_created', 'admin.registry_create'],
  ['content.collection_revised', 'admin.registry_save'],
  ['content.collection_enabled', 'admin.registry_enable'],
  ['content.collection_disabled', 'admin.registry_disable'],
  ['settings.published', 'admin.settings_save_changes'],
  ['settings.draft_saved', 'admin.save_draft'],
  ['settings.languages_changed', 'admin.language_directory'],
  ['security.session_policy_changed', 'admin.session_policy_save'],
  ['security.rate_policy_changed', 'admin.rate_policy_save'],
])

async function load(next = 0) {
  if (busy.value) return
  busy.value = true
  failure.value = ''
  try {
    const out = await listAudit(next)
    if (!active) return
    offset.value = next
    items.value = out.items
  } catch (error: unknown) {
    if (!active) return
    if (error instanceof AdminContentError && error.status === 401) emit('session-changed')
    else if (error instanceof AdminContentError && error.status === 403) {
      items.value = []
      failure.value = 'admin.access_denied'
    } else failure.value = 'admin.unavailable'
  } finally { busy.value = false }
}

function date(value: string) {
  return localDate(value, props.uiLanguage, 'short')
}

function eventLabel(operation: string) {
  const key = eventLabels.get(operation)
  const label = key && props.translate(key)
  return label && label !== key ? label : operation
}

onMounted(() => { void load() })
onBeforeUnmount(() => { active = false })
</script>

<template>
  <section class="access-panel" aria-labelledby="admin-heading" :aria-busy="busy">
    <p v-if="failure" role="alert">{{ translate(failure) }}</p>
    <p v-else-if="busy"><output>{{ translate('admin.working') }}</output></p>
    <p v-else-if="!items.length"><output>{{ translate('admin.audit_empty') }}</output></p>
    <button v-if="failure === 'admin.unavailable'" type="button" @click="load(offset)">{{ translate('admin.retry') }}</button>
    <div v-if="items.length" class="audit-columns" aria-hidden="true">
      <span>{{ translate('admin.audit_time') }}</span>
      <span>{{ translate('admin.audit_action') }}</span>
      <span>{{ translate('admin.audit_result') }}</span>
      <span>{{ translate('admin.audit_actor_name') }}</span>
      <span>{{ translate('admin.audit_target_name') }}</span>
    </div>
    <ol class="audit-events">
      <li v-for="item in items" :key="item.id">
        <details>
          <summary class="audit-event">
            <span class="audit-field"><span class="audit-label">{{ translate('admin.audit_time') }}</span><time :datetime="item.occurred_at">{{ date(item.occurred_at) }}</time></span>
            <span class="audit-field"><span class="audit-label">{{ translate('admin.audit_action') }}</span><strong>{{ eventLabel(item.operation) }}</strong></span>
            <span class="audit-field"><span class="audit-label">{{ translate('admin.audit_result') }}</span><span>{{ translate(`admin.audit_${item.result}`) }}</span></span>
            <span class="audit-field"><span class="audit-label">{{ translate('admin.audit_actor_name') }}</span><bdi>{{ item.actor_login || '—' }}</bdi></span>
            <span class="audit-field"><span class="audit-label">{{ translate('admin.audit_target_name') }}</span><bdi>{{ item.target_login || '—' }}</bdi></span>
          </summary>
          <dl>
            <div><dt>{{ translate('admin.audit_event_code') }}</dt><dd><bdi>{{ item.operation }}</bdi></dd></div>
            <div v-if="item.actor_id"><dt>{{ translate('admin.audit_actor') }}</dt><dd>{{ item.actor_id }}</dd></div>
            <div v-if="item.target_id"><dt>{{ translate('admin.audit_target') }}</dt><dd>{{ item.target_id }}</dd></div>
            <div v-if="item.request_id"><dt>{{ translate('admin.audit_request') }}</dt><dd>{{ item.request_id }}</dd></div>
            <div v-if="item.reason"><dt>{{ translate('admin.audit_reason') }}</dt><dd>{{ item.reason }}</dd></div>
          </dl>
        </details>
      </li>
    </ol>
    <div v-if="!failure" class="admin-actions">
      <button v-if="offset" type="button" :disabled="busy" @click="load(offset - accountPageLimit)">{{ translate('previous') }}</button>
      <button v-if="hasLaterAccountPage(offset, items.length)" type="button" :disabled="busy" @click="load(offset + accountPageLimit)">{{ translate('next') }}</button>
    </div>
  </section>
</template>

<style scoped>
@import '../assets/admin-access.css';

.audit-columns, .access-panel summary.audit-event {
  display: grid;
  grid-template-columns: 1rem minmax(6rem, 1fr) minmax(8rem, 1.35fr) repeat(3, minmax(4.5rem, 1fr));
  align-items: baseline;
  gap: .25rem .75rem;
  padding: .5rem .25rem;
}

.audit-columns { color: var(--admin-muted); font-size: .875rem; }
.audit-columns > :first-child { grid-column: 2; }
.audit-events { list-style: none; margin: 0; padding: 0; }
.audit-events > li { border-block-start: 1px solid var(--admin-divider); }
.audit-events summary { border: 0; border-radius: 0; }
.audit-events summary::-webkit-details-marker { display: none; }
.audit-events summary::before { content: ''; align-self: start; inline-size: .45rem; block-size: .45rem; margin: .4rem 0 0 .15rem; border-block-start: 1.5px solid var(--admin-muted); border-inline-end: 1.5px solid var(--admin-muted); transform: rotate(45deg); }
.audit-events summary:dir(rtl)::before { transform: rotate(-45deg); }
.audit-events details[open] > summary::before { transform: rotate(135deg); }
.audit-events details[open] > summary:dir(rtl)::before { transform: rotate(-135deg); }
.audit-events dl { margin-block: 0 .75rem; margin-inline: 2rem 0; }
.audit-label { position: absolute; inline-size: 1px; block-size: 1px; overflow: hidden; clip-path: inset(50%); }

@media (max-width: 1000px) {
  .audit-columns { display: none; }
  .access-panel summary.audit-event { grid-template-columns: 1rem minmax(0, 1fr); align-items: start; }
  .audit-field { grid-column: 2; display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); gap: .25rem .5rem; }
  .audit-label { position: static; inline-size: auto; block-size: auto; clip-path: none; color: var(--admin-muted); }
}
</style>
