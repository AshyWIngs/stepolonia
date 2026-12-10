<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { changeCollectionFieldVisibility, retireCollectionField, type ManagedCollection } from '~/utils/admin-content'

const props = defineProps<{
  collection: ManagedCollection
  title: string
  fieldKey: string
  csrf: string
  disabled: boolean
  allowRetirement: boolean
  translate: (key: string) => string
}>()
const emit = defineEmits<{ saved: [collection: ManagedCollection], pending: [busy: boolean], failed: [error: unknown] }>()
const field = computed(() => props.collection.fields.find(item => item.key === props.fieldKey))
type Action = 'hide' | 'show' | 'retire'
const confirmation = ref<Action | null>(null)
const retiring = computed(() => confirmation.value === 'retire')
const visibilityAction = computed(() => field.value?.public_hidden ? 'show' : 'hide')
const labels = {
  hide: { action: 'admin.registry_hide_field_on_site', prompt: 'admin.registry_confirm_hide_field', effect: 'admin.registry_hide_field_effect' },
  show: { action: 'admin.registry_show_field_on_site', prompt: 'admin.registry_confirm_show_field', effect: 'admin.registry_show_field_effect' },
  retire: { action: 'admin.registry_retire_field', prompt: 'admin.registry_confirm_retire_field', effect: 'admin.registry_retire_field_effect' },
}
const toggle = ref<HTMLButtonElement>()
const retireButton = ref<HTMLButtonElement>()
const result = ref<HTMLOutputElement>()
const feedback = ref('')

async function cancel() {
  const opener = retiring.value ? retireButton.value : toggle.value
  confirmation.value = null
  await nextTick()
  opener?.focus()
}

async function apply() {
  const action = confirmation.value
  if (!action || props.disabled) return
  if (action === 'retire' ? !props.allowRetirement || !field.value?.retirement_editable : !field.value?.public_visibility_editable) return
  emit('pending', true)
  try {
    const updated = action === 'retire'
      ? await retireCollectionField(props.collection, props.fieldKey, props.csrf)
      : await changeCollectionFieldVisibility(props.collection, props.fieldKey, action === 'hide', props.csrf)
    confirmation.value = null
    emit('saved', updated)
    if (action === 'retire') return
    feedback.value = action === 'hide' ? 'admin.registry_field_hidden_notice' : 'admin.registry_field_shown_notice'
    await nextTick()
    result.value?.focus()
  }
  catch (error: unknown) {
    confirmation.value = null
    emit('failed', error)
  }
  finally {
    emit('pending', false)
  }
}
</script>

<template>
  <fieldset v-if="field?.public_visibility_editable || field?.retirement_editable" class="builder-field-controls">
    <legend>{{ translate('admin.registry_field_lifecycle') }}</legend>
    <output v-if="feedback" ref="result" tabindex="-1">{{ translate(feedback) }}</output>
    <p v-else-if="field.public_visibility_editable">{{ translate(field.public_hidden ? 'admin.registry_field_hidden_notice' : 'admin.registry_field_showing_notice') }}</p>
    <AdminDomainHeader :more-label="translate('admin.object_actions')">
      <template #other-actions>
        <button
          v-if="field.public_visibility_editable" ref="toggle" type="button" class="admin-secondary" :disabled="disabled"
          @click="confirmation = visibilityAction"
        >
          {{ translate(labels[visibilityAction].action) }}
        </button>
        <button
          v-if="field.retirement_editable" ref="retireButton" type="button" class="admin-danger" :disabled="disabled || !allowRetirement"
          :aria-describedby="allowRetirement ? undefined : 'registry-retirement-save'" @click="confirmation = 'retire'"
        >{{ translate(labels.retire.action) }}</button>
      </template>
    </AdminDomainHeader>
    <p v-if="field.retirement_editable && !allowRetirement" id="registry-retirement-save">{{ translate('admin.registry_retire_after_save') }}</p>
    <AdminConfirmationDialog
      v-if="confirmation" :title="translate(labels[confirmation].prompt)" :confirm-label="translate(labels[confirmation].action)"
      :cancel-label="translate('admin.cancel')" :busy="disabled"
      @cancel="cancel" @confirm="apply"
    >
      <p><strong dir="auto">{{ title }}</strong></p>
      <p>{{ translate(labels[confirmation].effect) }}</p>
    </AdminConfirmationDialog>
  </fieldset>
</template>
