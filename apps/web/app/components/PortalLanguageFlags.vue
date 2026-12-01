<script setup lang="ts">
import { computed, ref } from 'vue'
import { useSvgImagePreview } from '~/composables/useSvgImagePreview'

const props = defineProps<{
  language: string
  flags: Record<string, string>
  translate: (key: string) => string
  invalid?: boolean
}>()
const updates = defineModel<Record<string, string>>({ required: true })
const sourceInput = ref<HTMLTextAreaElement>()

const saved = computed(() => props.flags[props.language] ?? '')
const source = computed({
  get: () => updates.value[props.language] ?? saved.value,
  set(value: string) {
    updates.value = value === saved.value
      ? Object.fromEntries(Object.entries(updates.value).filter(([code]) => code !== props.language))
      : { ...updates.value, [props.language]: value }
  },
})
const pending = computed(() => Object.hasOwn(updates.value, props.language))
const { svg: preview, unavailable: previewUnavailable } = useSvgImagePreview(source, saved)

function focusInvalid() {
  sourceInput.value?.focus()
}

defineExpose({ focusInvalid })
</script>

<template>
  <div class="flag-fields">
    <p class="flag-preview" data-testid="language-flag-preview">
      <LanguageFlag v-if="!previewUnavailable" :svg="preview" />
      {{ translate(previewUnavailable ? 'admin.svg_preview_unavailable' : 'admin.registry_icon_preview') }}
    </p>
    <label for="portal-language-flag-svg">{{ translate('admin.language_flag_svg') }}</label>
    <textarea
      id="portal-language-flag-svg" ref="sourceInput" v-model="source" dir="ltr" spellcheck="false"
      rows="3" maxlength="4096" :aria-describedby="invalid && pending ? 'portal-flag-help scoped-settings-error' : 'portal-flag-help'"
      :aria-invalid="invalid && pending || undefined"
    />
    <p id="portal-flag-help" class="settings-hint">
      {{ translate('admin.language_flag_help') }}
      <code>viewBox="0 0 30 20"</code> · 24 × 16 px
    </p>
    <button v-if="source.trim()" type="button" class="flag-reset" @click="source = ''">
      {{ translate('admin.language_flag_reset') }}
    </button>
  </div>
</template>

<style scoped>
.flag-fields {
  display: grid;
  align-items: start;
  gap: .5rem;
  min-inline-size: 0;
}

.flag-preview {
  display: flex;
  align-items: center;
  gap: .5rem;
  margin: 0;
}

.flag-fields textarea { font-family: monospace; resize: vertical; }
.flag-fields p { margin: 0; }
.flag-reset { justify-self: start; }

</style>
