<script setup lang="ts">
import { computed } from 'vue'
import { useState } from '#imports'

const props = defineProps<{ datetime: string, language: string, timeStyle?: 'long' }>()
const zone = useState<string>('browser-time-zone')
const label = computed(() => new Intl.DateTimeFormat(props.language, {
  dateStyle: 'medium', timeStyle: props.timeStyle, timeZone: zone.value || 'UTC',
}).format(new Date(props.datetime)))
</script>

<template>
  <time :datetime="datetime">{{ label }}</time>
</template>
