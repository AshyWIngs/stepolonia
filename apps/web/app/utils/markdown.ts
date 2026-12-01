import type { Token } from 'markdown-it'
import { imageDescription, markdown, tableAlignment } from './markdown-parser'
import { h, type VNodeChild } from 'vue'
import { imageUrl, isManagedImage, linkUrl } from './markdown-urls'

export function markdownTokens(source: string): Token[] {
  return markdown.parse(source, {})
}

export function markdownDescription(source: string): string {
  const text = (tokens: Token[]): string => tokens.map(token => token.children ? text(token.children) : token.content).join(' ')
  return text(markdownTokens(source)).replace(/\s+/gu, ' ').trim().slice(0, 200)
}

const allowedMarkdownTags = new Set(['p', 'blockquote', 'ul', 'ol', 'li', 'strong', 'em', 's', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'a', 'table', 'thead', 'tbody', 'tr', 'th', 'td'])

function attributes(token: Token): Record<string, string | number> {
  if (token.tag === 'a') {
    const href = linkUrl(String(token.attrGet('href') ?? ''))
    return href ? { href, rel: 'noopener noreferrer', referrerpolicy: 'no-referrer' } : {}
  }
  if (token.tag === 'th' || token.tag === 'td') {
    const alignment = tableAlignment(String(token.attrGet('style') ?? '').replace(/^text-align:\s*/u, ''))
    return { ...(alignment ? { 'data-align': alignment } : {}), ...(token.tag === 'th' ? { scope: 'col' } : {}) }
  }
  const start = String(token.attrGet('start') ?? '')
  return token.tag === 'ol' && start && /^\d+$/u.test(start) ? { start: Number(start) } : {}
}

type Frame = { tag: string, attrs: Record<string, string | number>, children: VNodeChild[] }

function renderFrame(frame: Frame): VNodeChild {
  const node = h(frame.tag, frame.attrs, frame.children)
  return frame.tag === 'table' ? h('div', { class: 'article-table-scroll' }, [node]) : node
}

export function markdownNodes(tokens: Token[], draft = false): VNodeChild[] {
  const root: Frame = { tag: 'div', attrs: {}, children: [] }
  const stack = [root]
  for (const token of tokens) {
    const current = stack.at(-1) ?? root
    if (token.hidden) continue
    if (token.nesting === 1) stack.push({ tag: allowedMarkdownTags.has(token.tag) ? token.tag : 'span', attrs: attributes(token), children: [] })
    else if (token.nesting === -1) {
      const frame = stack.pop()
      if (frame) (stack.at(-1) ?? root).children.push(renderFrame(frame))
    }
    else current.children.push(...leafNodes(token, draft))
  }
  return root.children
}

function leafNodes(token: Token, draft: boolean): VNodeChild[] {
  if (token.type === 'inline') return markdownNodes(token.children ?? [], draft)
  if (token.type === 'fence' || token.type === 'code_block') return [h('pre', [h('code', token.content)])]
  if (token.type === 'code_inline') return [h('code', token.content)]
  if (token.type === 'hardbreak') return [h('br')]
  if (token.type === 'softbreak') return ['\n']
  if (token.type === 'hr') return [h('hr')]
  if (token.type === 'image') {
    const src = imageUrl(String(token.attrGet('src') ?? ''))
    const alt = imageDescription(token)
    return src ? [h('img', { src, alt, title: token.attrGet('title') ?? undefined, loading: 'lazy', decoding: 'async', referrerpolicy: draft && isManagedImage(src) ? 'same-origin' : 'no-referrer' })] : [alt]
  }
  return [token.content]
}
