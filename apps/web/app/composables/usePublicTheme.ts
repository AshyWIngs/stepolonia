import { computed, onMounted } from 'vue'
import { useCookie, useRequestURL, useState } from '#imports'

export const themeModes = ['system', 'light', 'dark'] as const
export type ThemeMode = typeof themeModes[number]

export function usePublicTheme(restoreAdminMode = false) {
  const preference = useCookie<string | null>('sp_public_theme', {
    path: '/',
    sameSite: 'lax',
    secure: useRequestURL().protocol === 'https:',
    maxAge: 31536000,
  })
  const theme = useState('public-theme', () => themeModes.find(value => value === preference.value) ?? 'system')
  const mode = computed({
    get: () => theme.value,
    set: value => {
      theme.value = value
      preference.value = value
    },
  })
  if (restoreAdminMode) onMounted(() => {
    if (preference.value !== null && preference.value !== undefined) return
    try {
      const legacy = localStorage.getItem('admin-theme')
      const saved = themeModes.find(value => value === legacy)
      if (saved) mode.value = saved
    }
    catch { /* Browser storage is optional. */ }
  })
  return mode
}
