function markdownUrl(value: string) {
  if (!value || /[\s\\\p{Cc}\p{Cf}]/u.test(value) || value.startsWith('//')) return
  try {
    return new URL(value, 'https://markdown.invalid')
  }
  catch {
    return undefined
  }
}

export function linkUrl(value: string) {
  const url = markdownUrl(value)
  return url && ['https:', 'http:', 'mailto:'].includes(url.protocol) ? value : undefined
}

export function imageUrl(value: string) {
  const url = markdownUrl(value)
  if (url?.protocol !== 'https:' || url.username || url.password) return
  return value.startsWith('/') || /^https:\/\//iu.test(value) ? value : undefined
}

const managedImagePrefix = '/api/v1/content-images/'

export function editorImageUrl(value: string) {
  const source = imageUrl(value)
  if (!source) return
  const origin = globalThis.location?.origin
  if (!origin) return source
  const url = new URL(source, origin)
  if (url.origin !== origin || !url.pathname.startsWith(managedImagePrefix)) return source
  if (!url.search && !url.hash && isManagedImage(url.pathname) && url.href === origin + url.pathname) return url.pathname
}

export function isManagedImage(value: string) {
  return /^\/api\/v1\/content-images\/[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/u.test(value)
}
