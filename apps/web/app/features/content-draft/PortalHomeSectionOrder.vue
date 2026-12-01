<script setup lang="ts">
import { useId } from 'vue'
import { firstHomeSection, homeSectionOrders, type HomeSectionName, type HomeSectionOrder } from '~/utils/portal-home'

defineProps<{
  label: string
  value: HomeSectionOrder
  disabled: boolean
  translate: (key: HomeSectionName) => string
}>()
const emit = defineEmits<{ change: [order: HomeSectionOrder] }>()
const name = useId()
</script>

<template>
  <fieldset class="home-section-order" :disabled="disabled">
    <legend>{{ label }}</legend>
    <label v-for="order in homeSectionOrders" :key="order" class="home-section-choice">
      <input type="radio" :name="name" :checked="value === order" :value="order" @change="emit('change', order)">
      {{ translate(firstHomeSection(order)) }}
    </label>
  </fieldset>
</template>

<style scoped>
.home-section-order { gap: .25rem; }
.home-section-choice {
  display: flex;
  align-items: center;
  gap: .55rem;
  min-block-size: 44px;
  overflow-wrap: anywhere;
}
.home-section-choice input {
  inline-size: 1.15rem;
  min-block-size: 1.15rem;
  flex: none;
  margin: 0;
}
</style>
