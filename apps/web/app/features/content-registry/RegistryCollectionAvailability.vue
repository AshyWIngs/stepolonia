<script setup lang="ts">
import { ref } from 'vue'
defineProps<{ enabled: boolean, blocked: boolean, translate: (key: string) => string }>()
const emit = defineEmits<{ change: [] }>()
const availabilityDialog = ref<HTMLDialogElement>()

function confirm() {
  availabilityDialog.value?.close()
  emit('change')
}
</script>

<template>
  <h2 id="registry-availability-heading" tabindex="-1">{{ translate('admin.registry_availability') }}</h2>
  <p>{{ translate(enabled ? 'admin.registry_disable_effect' : 'admin.registry_enable_effect') }}</p>
  <button type="button" :class="{ 'admin-danger': enabled }" :disabled="blocked" @click="availabilityDialog?.showModal()">
    {{ translate(enabled ? 'admin.registry_disable' : 'admin.registry_enable') }}
  </button>
  <dialog ref="availabilityDialog" class="admin-dialog" aria-labelledby="registry-availability-confirm-heading">
    <div class="builder">
      <h2 id="registry-availability-confirm-heading">{{ translate(enabled ? 'admin.registry_disable' : 'admin.registry_enable') }}</h2>
      <p>{{ translate(enabled ? 'admin.registry_disable_effect' : 'admin.registry_enable_effect') }}</p>
      <div class="admin-actions">
        <button type="button" class="admin-secondary" autofocus @click="availabilityDialog?.close()">{{ translate('admin.cancel') }}</button>
        <button type="button" :class="enabled ? 'admin-danger-confirm' : 'admin-primary'" @click="confirm">
          {{ translate(enabled ? 'admin.registry_disable' : 'admin.registry_enable') }}
        </button>
      </div>
    </div>
  </dialog>
</template>
