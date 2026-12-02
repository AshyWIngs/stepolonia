<script setup lang="ts">
import { computed } from 'vue'
import { defaultHomeCardCount, maxHomeCardCount, homeSectionOrder, homeSectionOrders, type HomeSectionOrder } from '~/utils/portal-home'
import type { EditorField } from '~/utils/admin-content'
import type { DraftFields } from './DraftFields'
import { canEditHomeCuration, homeCardCount, homeCardCountField, homeCurationSections, readHomeCurationGroup, readHomeCurationSelection } from './home-curation'
import { portalHomeOrderField } from './portal-home-draft'
import HomeCurationControl from './HomeCurationControl.vue'
import PortalHomeSectionOrder from './PortalHomeSectionOrder.vue'

const props = defineProps<{
  fields: DraftFields
  language: string
  revision: string
  translate: (key: string) => string
}>()
const orderField = computed(() => portalHomeOrderField(props.fields.localeFields.value))
const sections = computed(() => homeCurationSections.map(spec => ({
  section: spec.section,
  pins: readHomeCurationGroup(props.fields.localeFields.value, spec),
  count: homeCardCountField(props.fields.localeFields.value, spec),
})).filter(section => section.pins || section.count))
const languageActive = computed(() => props.fields.activeLanguage(props.language))

function changeOrder(order: HomeSectionOrder) {
  const field = orderField.value
  if (!field?.editable || !languageActive.value) return
  props.fields.edit(field, props.language, order === homeSectionOrders[0] && props.fields.savedValueFor(field, props.language) === undefined ? undefined : order)
}

function changeCount(field: EditorField, event: Event) {
  if (!field.editable || !languageActive.value) return
  const value = (event.target as HTMLSelectElement).value
  props.fields.edit(field, props.language, value === String(defaultHomeCardCount) && props.fields.savedValueFor(field, props.language) === undefined ? undefined : value)
}
</script>

<template>
  <PortalHomeSectionOrder
    v-if="orderField" :label="fields.description(orderField).label" :language="language"
    :value="homeSectionOrder(fields.valueFor(orderField, language))" :translate="translate"
    :disabled="!orderField.editable || !languageActive" @change="changeOrder"
  />
  <fieldset v-for="{ section, pins, count } in sections" :key="`${language}/${section}`" class="home-section-controls">
    <legend>{{ translate(section) }}</legend>
    <label v-if="count">
      {{ translate('admin.home_card_count') }}
      <select :value="homeCardCount(fields.valueFor(count, language))" :disabled="!count.editable || !languageActive" @change="changeCount(count, $event)">
        <option v-for="n in maxHomeCardCount" :key="n" :value="n">{{ n }}</option>
      </select>
    </label>
    <p v-if="pins && fields.homeCurationLocked(section, language)">{{ translate('admin.content_read_only') }}</p>
    <HomeCurationControl
      v-else-if="pins" :section="section" :language="language" :revision="revision"
      :selection="readHomeCurationSelection(pins, field => fields.valueFor(field, language))"
      :disabled="!languageActive || !canEditHomeCuration(pins)" :translate="translate"
      @change="fields.editHomeCuration(pins, language, $event)"
    />
  </fieldset>
</template>

<style scoped>
.home-section-controls { display: grid; gap: .75rem; min-inline-size: 0; }
</style>
