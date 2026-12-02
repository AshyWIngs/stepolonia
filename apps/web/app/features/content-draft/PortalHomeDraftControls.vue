<script setup lang="ts">
import { computed } from 'vue'
import { homeSectionOrder, homeSectionOrders, type HomeSectionOrder } from '~/utils/portal-home'
import type { DraftFields } from './DraftFields'
import { canEditHomeCuration, homeCurationSections, readHomeCurationGroup, readHomeCurationSelection } from './home-curation'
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
const groups = computed(() => homeCurationSections.map(section => readHomeCurationGroup(props.fields.localeFields.value, section))
  .filter(group => group !== undefined))
const languageActive = computed(() => props.fields.activeLanguage(props.language))

function changeOrder(order: HomeSectionOrder) {
  const field = orderField.value
  if (!field?.editable || !languageActive.value) return
  props.fields.edit(field, props.language, order === homeSectionOrders[0] && props.fields.savedValueFor(field, props.language) === undefined ? undefined : order)
}
</script>

<template>
  <PortalHomeSectionOrder
    v-if="orderField" :label="fields.description(orderField).label" :language="language"
    :value="homeSectionOrder(fields.valueFor(orderField, language))" :translate="translate"
    :disabled="!orderField.editable || !languageActive" @change="changeOrder"
  />
  <template v-for="group in groups" :key="`${language}/${group.section}`">
    <fieldset v-if="fields.homeCurationLocked(group.section, language)">
      <legend>{{ translate(group.section) }}</legend>
      <p>{{ translate('admin.content_read_only') }}</p>
    </fieldset>
    <HomeCurationControl
      v-else :section="group.section" :language="language" :revision="revision"
      :selection="readHomeCurationSelection(group, field => fields.valueFor(field, language))"
      :disabled="!languageActive || !canEditHomeCuration(group)" :translate="translate"
      @change="fields.editHomeCuration(group, language, $event)"
    />
  </template>
</template>
