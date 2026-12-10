<script setup lang="ts">
import { computed } from 'vue'
import FeedFieldSources from './FeedFieldSources.vue'
import type { ManagedRegistryField, RegistryCollection } from '~/utils/admin-content'
import type { PresentationBlock } from './collection-presentation'
const props = defineProps<{
  block: PresentationBlock
  fields: ManagedRegistryField[]
  collections: RegistryCollection[]
  languages: { code: string, native_name: string }[]
  locale: string
  fieldLabel: (field: ManagedRegistryField) => string
  collectionLabel: (collection: RegistryCollection) => string
  translate: (key: string) => string
}>()
const emit = defineEmits<{ update: [patch: Partial<PresentationBlock>] }>()
const captionLanguage = defineModel<string>('captionLanguage', { required: true })
const textual = computed(() => props.fields.filter(field => field.kind === 'string' || field.kind === 'text'))
const blockFields = computed(() => {
  if (props.block.kind === 'heading') return textual.value
  if (props.block.kind === 'link') return props.fields.filter(field => field.kind === 'relation')
  if (props.block.kind === 'image') return props.fields.filter(field => field.kind === 'markdown' || field.kind === 'image')
  return props.fields
})
const field = computed(() => props.fields.find(value => value.field_id === props.block.field_id))
const tones = computed(() => {
  if (props.block.kind === 'link') return ['primary', 'secondary']
  if (props.block.kind !== 'field') return []
  if (field.value?.kind === 'markdown') return ['prose']
  return textual.value.some(entry => entry.field_id === field.value?.field_id) ? ['eyebrow', 'lead', 'prose'] : []
})
function changeCaption(value: string) {
  const captions = { ...props.block.captions }
  if (value.trim()) captions[captionLanguage.value] = value
  else Reflect.deleteProperty(captions, captionLanguage.value)
  emit('update', { captions })
}
</script>
<template>
  <fieldset class="builder layout-inspector">
    <legend>{{ translate('admin.layout_properties') }} · {{ translate('admin.layout_' + block.kind) }}</legend>
    <template v-if="block.kind === 'feed'">
      <label>{{ translate('admin.layout_source') }}
        <select :value="block.source_type_id ?? ''" @change="emit('update', { source_type_id: ($event.target as HTMLSelectElement).value, pin_field_ids: undefined, field_id: undefined, fill_from_feed: undefined })">
          <option value="" disabled>{{ translate('admin.layout_choose') }}</option>
          <option v-for="entry in collections.filter(option => option.enabled || option.type_id === block.source_type_id)" :key="entry.type_id" :value="entry.type_id">{{ collectionLabel(entry) }}</option>
        </select>
      </label>
      <label>{{ translate('admin.layout_limit') }}
        <input type="number" min="1" max="12" :value="block.limit" @change="emit('update', { limit: ($event.target as HTMLInputElement).valueAsNumber })">
      </label>
      <label>{{ translate('admin.layout_order') }}
        <select :value="block.order" @change="emit('update', { order: ($event.target as HTMLSelectElement).value as PresentationBlock['order'] })">
          <option value="newest">{{ translate('publication_newest') }}</option>
          <option value="oldest">{{ translate('publication_oldest') }}</option>
        </select>
      </label>
      <label>{{ translate('admin.layout_arrangement') }}
        <select :value="block.card_style ?? ''" @change="emit('update', { card_style: ($event.target as HTMLSelectElement).value as PresentationBlock['card_style'] || undefined })">
          <option value="">{{ translate('admin.layout_default') }}</option>
          <option value="grid">{{ translate('admin.layout_grid') }}</option>
          <option value="compact">{{ translate('admin.layout_compact') }}</option>
        </select>
      </label>
      <FeedFieldSources :block="block" :fields="fields" :field-label="fieldLabel" :translate="translate" @update="emit('update', $event)" />
    </template>
    <template v-else-if="block.kind !== 'results'">
      <label>{{ translate('admin.layout_source_field') }}
        <select :value="block.field_id ?? ''" @change="emit('update', { field_id: ($event.target as HTMLSelectElement).value || undefined, format: undefined, tone: undefined, captions: block.kind === 'heading' ? undefined : block.captions, source_type_id: undefined, destination_field_id: undefined })">
          <option value="" :disabled="block.kind !== 'heading'">{{ translate(block.kind === 'heading' ? 'admin.layout_caption' : 'admin.layout_choose') }}</option>
          <option v-for="entry in blockFields" :key="entry.field_id" :value="entry.field_id">{{ fieldLabel(entry) }}</option>
        </select>
      </label>
      <label v-if="block.kind === 'link'">{{ translate('admin.layout_source') }}
        <select :value="block.source_type_id ?? ''" @change="emit('update', { source_type_id: ($event.target as HTMLSelectElement).value || undefined, field_id: undefined, destination_field_id: undefined })">
          <option value="">{{ translate('admin.layout_choose') }}</option>
          <option v-for="entry in collections.filter(option => option.enabled || option.type_id === block.source_type_id)" :key="entry.type_id" :value="entry.type_id">{{ collectionLabel(entry) }}</option>
        </select>
      </label>
      <label v-if="block.kind === 'link' && fields.some(entry => entry.kind === 'enum')">{{ translate('admin.layout_destination') }}
        <select :value="block.destination_field_id ?? ''" @change="emit('update', { destination_field_id: ($event.target as HTMLSelectElement).value || undefined, source_type_id: undefined, field_id: undefined })">
          <option value="">{{ translate('admin.layout_choose') }}</option>
          <option v-for="entry in fields.filter(option => option.kind === 'enum')" :key="entry.field_id" :value="entry.field_id">{{ fieldLabel(entry) }}</option>
        </select>
      </label>
      <label v-if="tones.length">{{ translate('admin.layout_tone') }}
        <select :value="block.tone ?? ''" @change="emit('update', { tone: ($event.target as HTMLSelectElement).value as PresentationBlock['tone'] || undefined })">
          <option value="">{{ translate('admin.layout_default') }}</option>
          <option v-for="tone in tones" :key="tone" :value="tone">{{ translate('admin.layout_' + tone) }}</option>
        </select>
      </label>
      <label v-if="block.kind === 'field' && textual.some(entry => entry.field_id !== block.field_id)">{{ translate('admin.layout_omit_if') }}
        <select :value="block.omit_if_field_id ?? ''" @change="emit('update', { omit_if_field_id: ($event.target as HTMLSelectElement).value || undefined })">
          <option value="">{{ translate('admin.layout_always') }}</option>
          <option v-for="entry in textual.filter(option => option.field_id !== block.field_id)" :key="entry.field_id" :value="entry.field_id">{{ fieldLabel(entry) }}</option>
        </select>
      </label>
      <label v-if="field?.kind === 'datetime'">{{ translate('admin.layout_format') }}
        <select :value="block.format ?? ''" @change="emit('update', { format: ($event.target as HTMLSelectElement).value === 'date' ? 'date' : undefined })">
          <option value="">{{ translate('admin.layout_datetime') }}</option>
          <option value="date">{{ translate('admin.layout_date') }}</option>
        </select>
      </label>
      <label v-if="block.kind === 'image' || block.kind === 'link'">{{ translate(block.kind === 'image' ? 'admin.layout_alt' : 'admin.layout_link_label') }}
        <select :value="block.label_field_id ?? ''" @change="emit('update', { label_field_id: ($event.target as HTMLSelectElement).value || undefined, captions: undefined })">
          <option value="">{{ translate('admin.layout_caption') }}</option>
          <option v-for="entry in textual" :key="entry.field_id" :value="entry.field_id">{{ fieldLabel(entry) }}</option>
        </select>
      </label>
    </template>
    <template v-if="(block.kind === 'heading' && !block.field_id) || (['link','image'].includes(block.kind) && !block.label_field_id) || block.kind === 'feed'">
      <label>{{ translate('admin.layout_caption_language') }}
        <select v-model="captionLanguage">
          <option v-for="lang in languages" :key="lang.code" :value="lang.code" :lang="lang.code">{{ lang.native_name }}</option>
        </select>
      </label>
      <label>{{ translate('admin.layout_caption') }}
        <input :value="block.captions?.[captionLanguage] ?? ''" :lang="captionLanguage" dir="auto" maxlength="120" @input="changeCaption(($event.target as HTMLInputElement).value)">
      </label>
    </template>
  </fieldset>
</template>
