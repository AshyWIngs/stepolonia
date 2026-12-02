<script setup lang="ts">
import { useState } from '#imports'
import { ref, useId, watch } from 'vue'
import type { PublicationFilters } from '~/utils/publication-filters'

const props = defineProps<{ value: PublicationFilters, translate: (key: string) => string, disabled?: boolean }>()
const emit = defineEmits<{ apply: [value: PublicationFilters] }>()
const from = ref('')
const before = ref('')
const order = ref<PublicationFilters['publication_order']>('newest')
const errorKey = ref('')
const orderID = useId()

const zone = useState<string>('browser-time-zone')

function localMinute(value?: string) {
  if (!value || !zone.value) return ''
  const date = new Date(value)
  if (!Number.isFinite(date.getTime())) return ''
  const wallClock = new Date(date.getTime() - date.getTimezoneOffset() * 60000)
  return wallClock.toISOString().slice(0, 16)
}

function restore() {
  from.value = localMinute(props.value.published_from)
  before.value = localMinute(props.value.published_before)
  order.value = props.value.publication_order ?? 'newest'
  errorKey.value = ''
}
watch([() => props.value, zone], restore, { immediate: true })

function timestampForMinute(minute: string, previous?: string) {
  if (minute === localMinute(previous)) return previous
  if (!minute) return undefined
  const date = new Date(minute)
  if (!Number.isFinite(date.getTime()) || localMinute(date.toISOString()) !== minute) return null
  return date.toISOString()
}

function apply() {
  const start = timestampForMinute(from.value, props.value.published_from)
  const end = timestampForMinute(before.value, props.value.published_before)
  if (start === null || end === null) {
    errorKey.value = 'publication_missing_local_time'
    return
  }
  if ((start !== props.value.published_from || end !== props.value.published_before) && start && end && Date.parse(start) >= Date.parse(end)) {
    errorKey.value = 'publication_invalid'
    return
  }
  errorKey.value = ''
  emit('apply', {
    published_from: start,
    published_before: end,
    publication_order: order.value === 'oldest' ? 'oldest' : undefined,
  })
}

function reset() {
  from.value = ''
  before.value = ''
  order.value = 'newest'
  errorKey.value = ''
  emit('apply', {})
}
</script>

<template>
  <form class="publication-filter" @submit.prevent="apply">
    <fieldset :disabled="disabled || !zone">
      <legend v-if="zone">{{ zone }}</legend>
      <label>{{ translate('publication_local_from') }} <input v-model="from" type="datetime-local"></label>
      <label>{{ translate('publication_local_before') }} <input v-model="before" type="datetime-local"></label>
      <div class="publication-order-field">
        <label :for="orderID">{{ translate('publication_sort') }}</label>
        <select :id="orderID" v-model="order">
          <option value="newest">{{ translate('publication_newest') }}</option>
          <option value="oldest">{{ translate('publication_oldest') }}</option>
        </select>
      </div>
      <div class="publication-filter-actions">
        <button type="submit">{{ translate('publication_filter') }}</button>
        <button type="button" @click="reset">{{ translate('publication_reset') }}</button>
      </div>
      <p v-if="errorKey" role="alert">{{ translate(errorKey) }}</p>
    </fieldset>
  </form>
</template>

<style scoped>
.publication-filter { margin-block: .8rem; }
.publication-filter fieldset { display: flex; flex-wrap: wrap; gap: .6rem; align-items: end; }
.publication-filter label, .publication-order-field { display: grid; gap: .2rem; max-inline-size: 100%; }
.publication-filter :is(input, select) { max-inline-size: 100%; min-block-size: 44px; }
.publication-filter-actions { display: flex; flex-wrap: wrap; gap: .5rem; }
.publication-filter-actions button { min-block-size: 44px; }
.publication-filter p { margin: 0; inline-size: 100%; }
</style>
