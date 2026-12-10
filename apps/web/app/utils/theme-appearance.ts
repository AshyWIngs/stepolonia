import type { components } from '@stepolonia/sdk'

export type ThemeConfiguration = components['schemas']['ThemeConfiguration']
export type BrandField = 'light_logo' | 'dark_logo' | 'favicon'
export type EditableTheme = ThemeConfiguration & Partial<Record<`${BrandField}_svg`, string>>

export function draftBrandImage(theme: EditableTheme | undefined, slot: BrandField) {
  const image = theme?.[`${slot}_svg`]
  return image ? 'data:image/svg+xml,' + encodeURIComponent(image) : themeImageURL(theme?.[slot])
}

export const paletteTokens = ['background', 'surface', 'text', 'muted', 'border', 'link'] as const
export const hexColor = /^#[0-9a-f]{6}$/iu

export function themeImageURL(value?: string) {
  if (value && /^\/api\/v1\/site\/brand\/(?:light|dark|favicon)(?:\?v=[a-f0-9]{64})?$/u.test(value)) return value
}

export function themeVariables(theme: ThemeConfiguration | undefined) {
  if (!theme) return undefined
  const variables: Record<string, string> = {}
  for (const token of paletteTokens) {
    const light = theme.light[token]
    const dark = theme.dark[token]
    if (hexColor.test(light) && hexColor.test(dark)) variables[`--theme-${token}`] = `light-dark(${light}, ${dark})`
  }
  if (hexColor.test(theme.dark.background) && hexColor.test(theme.dark.text)) {
    variables['--theme-toolbar-background'] = theme.dark.background
    variables['--theme-toolbar-text'] = theme.dark.text
  }
  return variables
}
