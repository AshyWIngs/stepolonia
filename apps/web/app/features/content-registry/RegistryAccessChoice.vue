<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'

const props = defineProps<{ existing: boolean, available: boolean, busy: boolean, translate: (key: string) => string }>()
const initialize = defineModel<boolean>({ required: true })
const emit = defineEmits<{ proceed: [] }>()
const confirmation = ref(false)
const choice = ref<HTMLInputElement>()
let opener: HTMLElement | undefined
watch(() => props.available, available => { if (!available) initialize.value = false })

function confirm() {
  opener = document.activeElement instanceof HTMLElement ? document.activeElement : undefined
  confirmation.value = true
}

async function cancel() {
  confirmation.value = false
  await nextTick()
  const target = choice.value ?? opener
  target?.focus()
}

function proceed() {
  confirmation.value = false
  emit('proceed')
}

defineExpose({ confirm })
</script>

<template>
  <fieldset class="builder" :disabled="busy">
    <legend>{{ translate('admin.registry_editor_access') }}</legend>
    <label v-if="available" class="builder-check">
      <input ref="choice" v-model="initialize" type="checkbox" aria-describedby="registry-access-help">
      {{ translate(existing ? 'admin.registry_new_field_access' : 'admin.registry_initial_access') }}
    </label>
    <p id="registry-access-help" class="builder-hint">
      {{ translate(initialize ? 'admin.registry_optional_grant_help' : existing ? 'admin.registry_field_access_needed' : 'admin.registry_collection_access_needed') }}
    </p>
  </fieldset>
  <AdminConfirmationDialog
    v-if="confirmation" :title="translate('admin.registry_confirm_without_access')" :busy="busy"
    :cancel-label="translate('admin.stay_editing')" :confirm-label="translate('admin.registry_save_structure_only')"
    @cancel="cancel" @confirm="proceed"
  >
    <p>{{ translate(existing ? 'admin.registry_field_access_needed' : 'admin.registry_collection_access_needed') }}</p>
  </AdminConfirmationDialog>
</template>
