<script setup lang="ts">
import { computed } from 'vue'
import type { EditorField, DraftFieldValue } from '~/utils/admin-content'

const props = defineProps<{
  field: EditorField
  label: string
  help?: string
  value?: DraftFieldValue
  relationLanguage?: string
  locked?: boolean
  uploadImage?: (file: File, signal: AbortSignal) => Promise<string>
  invalid: boolean
  translate: (key: string) => string
}>()
const emit = defineEmits<{ change: [value: DraftFieldValue | undefined], 'clear-relation': [] }>()
const id = computed(() => `material-field-${props.field.field_id}`)
const describedBy = computed(() => [
  props.help && `${id.value}-help`,
  props.invalid && `${id.value}-error`,
].filter(Boolean).join(' ') || undefined)
const inputMode = computed(() => {
  if (props.field.kind === 'integer') return 'numeric'
  if (props.field.kind === 'decimal') return 'decimal'
  return 'text'
})

function change(event: Event) {
  const control = event.currentTarget
  if (!(control instanceof HTMLInputElement || control instanceof HTMLTextAreaElement || control instanceof HTMLSelectElement)) return
  const { value } = control
  if (value === '') emit('change', undefined)
  else if (props.field.kind === 'boolean') emit('change', value === 'true')
  else emit('change', value)
}
</script>

<template>
  <div class="draft-field">
    <label :id="`${id}-label`" :for="field.kind === 'relation' && (!field.editable || !field.relation_target) ? undefined : id">
      {{ label }}
      <small v-if="field.required">({{ translate('admin.content_required') }})</small>
    </label>
    <span v-if="help" :id="`${id}-help`">{{ help }}</span>
    <span v-if="invalid" :id="`${id}-error`" class="field-error">{{ translate('admin.content_required') }}</span>
    <DraftImageField
      v-if="field.kind === 'image'" :id="id" :label="label" :value="String(value ?? '')" :disabled="!field.editable || locked"
      :upload="uploadImage" :translate="translate" :described-by="describedBy" @change="emit('change', $event)" />
    <DraftOrderedRelations
      v-else-if="field.kind === 'relations'" :id="id" :described-by="describedBy" :editable="field.editable && !locked" :target="field.relation_target"
      :value="Array.isArray(value) ? value : []" :language="relationLanguage" :translate="translate" @change="emit('change', $event)" />
    <DraftRelationControl
      v-else-if="field.kind === 'relation'" :id="id" :described-by="describedBy" :editable="field.editable"
      :target="field.relation_target" :selected-id="typeof value === 'string' ? value : undefined"
      :language="relationLanguage" :translate="translate"
      @select="emit('change', $event)" @clear="emit('clear-relation')"
    />
    <select
      v-else-if="field.kind === 'boolean' || field.kind === 'enum'" :id="id" :value="String(value ?? '')"
      :disabled="!field.editable" :aria-invalid="invalid || undefined"
      :aria-describedby="describedBy" @change="change"
    >
      <option value="">{{ translate('admin.content_empty_value') }}</option>
      <template v-if="field.kind === 'boolean'">
        <option value="true">{{ translate('common.yes') }}</option>
        <option value="false">{{ translate('common.no') }}</option>
      </template>
      <option v-for="code in field.config.codes" :key="code" :value="code">{{ code }}</option>
    </select>
    <DraftRichText
      v-else-if="field.kind === 'markdown'" :id="id" :value="String(value ?? '')"
      :editable="field.editable" :locked="!!locked" :upload-image="uploadImage" :invalid="invalid" :described-by="describedBy" :translate="translate"
      @change="emit('change', $event || undefined)"
    />
    <textarea
      v-else-if="field.kind === 'text'" :id="id" :value="String(value ?? '')" rows="3"
      :readonly="!field.editable" :aria-invalid="invalid || undefined"
      :aria-describedby="describedBy" @input="change"
    />
    <input
      v-else :id="id" type="text" :inputmode="inputMode" :value="String(value ?? '')"
      :readonly="!field.editable" :aria-invalid="invalid || undefined"
      :aria-describedby="describedBy"
      @input="change"
    >
  </div>
</template>

<style scoped>
.draft-field {
  display: grid;
  gap: .35rem;
  min-width: 0;
  overflow-wrap: anywhere;
}

textarea, input, select { inline-size: 100%; }

.field-error {
  color: var(--admin-error);
}
</style>
