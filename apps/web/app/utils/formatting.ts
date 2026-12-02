export function formattingLocale(language: string): string {
  try { return Intl.getCanonicalLocales(language)[0] ?? 'en' }
  catch { return 'en' }
}

export function localDate(value: string, language: string, timeStyle?: 'short' | 'medium') {
  const date = new Date(value)
  const locale = formattingLocale(language)
  const formatter = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle })
  const parts = formatter.formatToParts(date)
  // Browsers with reduced locale data may return Gregorian month codes such as M12.
  if (parts.some(part => part.type === 'month' && /^M\d{2}$/u.test(part.value))) {
    return new Intl.DateTimeFormat(locale, {
      year: 'numeric', month: '2-digit', day: '2-digit',
      hour: timeStyle && '2-digit', minute: timeStyle && '2-digit',
      second: timeStyle === 'medium' ? '2-digit' : undefined,
    }).format(date)
  }
  return parts.map(part => part.value).join('')
}
