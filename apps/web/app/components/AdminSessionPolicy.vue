<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { AdminContentError, administrationRequest } from '~/utils/admin-request'
import { useAccessActions } from '~/utils/admin-access-feedback'

interface SessionPolicy {
  version: string
  idle_timeout_minutes: number
  absolute_timeout_hours: number
}

const props = defineProps<{ csrf: string, translate: (key: string) => string }>()
const emit = defineEmits<{
  'step-up': []
  'session-changed': []
  'editing-state': [state: { dirty: boolean, busy: boolean }]
}>()

const endpoint = '/api/v1/admin/security/session-policy'
const idleMin = 15
const idleMax = 60
const absoluteMin = 1
const absoluteMax = 12
const saved = ref<SessionPolicy>()
const conflicted = ref(false)
const reviewed = ref(false)
const idleMinutes = ref<number | string>('')
const absoluteHours = ref<number | string>('')
const form = ref<HTMLFormElement>()
const conflictAction = ref<HTMLButtonElement>()
const savedNotice = ref<HTMLElement>()
const { active, busy, error, feedback, run } = useAccessActions(() => emit('step-up'), () => emit('session-changed'))

const dirty = computed(() => saved.value !== undefined &&
  (idleMinutes.value !== saved.value.idle_timeout_minutes || absoluteHours.value !== saved.value.absolute_timeout_hours))

watch([dirty, busy], ([dirty, busy]) => emit('editing-state', { dirty, busy }))

function integerInRange(value: unknown, min: number, max: number): value is number {
  return typeof value === 'number' && Number.isInteger(value) && value >= min && value <= max
}

function acceptPolicy(value: unknown) {
  if (!value || typeof value !== 'object' || !('version' in value) ||
      typeof value.version !== 'string' || !/^[1-9]\d{0,18}$/u.test(value.version) ||
      !('idle_timeout_minutes' in value) || !integerInRange(value.idle_timeout_minutes, idleMin, idleMax) ||
      !('absolute_timeout_hours' in value) || !integerInRange(value.absolute_timeout_hours, absoluteMin, absoluteMax)) {
    throw new AdminContentError(503)
  }

  saved.value = {
    version: value.version,
    idle_timeout_minutes: value.idle_timeout_minutes,
    absolute_timeout_hours: value.absolute_timeout_hours,
  }
  idleMinutes.value = value.idle_timeout_minutes
  absoluteHours.value = value.absolute_timeout_hours
}

async function load(keepEdits = false) {
  await run(async () => {
    const before = saved.value
    const idle = idleMinutes.value
    const absolute = absoluteHours.value
    const result = await administrationRequest<unknown>(endpoint)
    if (!active.value) return
    acceptPolicy(result)
    if (keepEdits && before) {
      if (idle !== before.idle_timeout_minutes) idleMinutes.value = idle
      if (absolute !== before.absolute_timeout_hours) absoluteHours.value = absolute
    }
    conflicted.value = false
    reviewed.value = keepEdits
  })
  if (keepEdits && active.value && !conflicted.value) {
    await nextTick()
    form.value?.querySelector('input')?.focus()
  }
}

async function save() {
  const current = saved.value
  const idle = idleMinutes.value
  const absolute = absoluteHours.value
  if (!current || !dirty.value || conflicted.value) return
  if (!integerInRange(idle, idleMin, idleMax) || !integerInRange(absolute, absoluteMin, absoluteMax) || idle > absolute * 60) {
    error.value = 'admin.access_input'
    feedback.value = ''
    return
  }
  await run(async () => {
    let result: unknown
    try {
      result = await administrationRequest<unknown>(endpoint, props.csrf, 'PUT', {
        expected_version: current.version,
        idle_timeout_minutes: idle,
        absolute_timeout_hours: absolute,
      })
    } catch (error: unknown) {
      if (active.value && error instanceof AdminContentError && error.code === 'version_conflict') conflicted.value = true
      throw error
    }
    if (!active.value) return
    acceptPolicy(result)
    reviewed.value = false
    feedback.value = 'admin.session_policy_saved'
  })
  if (active.value) {
    await nextTick()
    const target = conflictAction.value ?? savedNotice.value
    target?.focus()
  }
}

onMounted(() => { void load() })
</script>

<template>
  <section class="access-panel session-policy" aria-labelledby="admin-heading" :aria-busy="busy">
    <p id="session-policy-help">{{ translate('admin.session_policy_help') }}</p>
    <p v-if="error" role="alert">{{ translate(error) }}</p>
    <output v-if="feedback" ref="savedNotice" tabindex="-1">{{ translate(feedback) }}</output>
    <output v-if="busy">{{ translate('admin.working') }}</output>
    <button v-if="conflicted" ref="conflictAction" type="button" class="admin-secondary" :disabled="busy" @click="load(true)">
      {{ translate('admin.settings_scoped_reload') }}
    </button>
    <button v-else-if="!saved && error && error !== 'admin.access_denied'" type="button" class="admin-secondary" :disabled="busy" @click="load()">
      {{ translate('admin.retry') }}
    </button>
    <form v-if="saved" ref="form" class="admin-domain" aria-describedby="session-policy-help" @input="feedback = ''" @submit.prevent="save">
      <AdminDomainHeader :save-label="translate('admin.session_policy_save')" :disabled="!dirty || busy || conflicted" />
      <p v-if="reviewed && dirty" role="status">{{ translate('admin.settings_review_saved_values') }}</p>
      <div class="session-policy-fields">
        <AdminPolicyNumber
          id="session-policy-idle-minutes" v-model="idleMinutes" :saved="saved.idle_timeout_minutes" :label="translate('admin.session_policy_idle_minutes')"
          :min="idleMin" :max="idleMax" :busy="busy" :translate="translate"
        />
        <AdminPolicyNumber
          id="session-policy-absolute-hours" v-model="absoluteHours" :saved="saved.absolute_timeout_hours" :label="translate('admin.session_policy_absolute_hours')"
          :min="absoluteMin" :max="absoluteMax" :busy="busy" :translate="translate"
        />
      </div>
    </form>
  </section>
</template>

<style scoped>
@import '../assets/admin-access.css';

.session-policy p { margin: 0; }
.session-policy form { margin-block-start: .25rem; }
.session-policy button { justify-self: start; }

.session-policy-fields {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 14rem), 1fr));
  gap: 1rem 2rem;
}
</style>
