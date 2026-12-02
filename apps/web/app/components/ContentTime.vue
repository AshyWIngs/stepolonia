<script setup lang="ts">
import { computed } from 'vue'
import { useState } from '#imports'
import { localDate } from '~/utils/formatting'

const props = defineProps<{ datetime: string, language: string, label?: string, withTime?: boolean }>()
const clockReady = useState<boolean>('browser-clock-ready')
const formatted = computed(() => {
  if (!clockReady.value) return ''
  return localDate(props.datetime, props.language, props.withTime ? 'medium' : undefined)
})
</script>

<template>
  <span :lang="language">
    <template v-if="label && formatted">{{ label }} · </template><time :datetime="datetime">{{ formatted }}</time>
    <noscript>{{ label ? label + ' · ' : '' }}{{ datetime }}</noscript>
  </span>
</template>
