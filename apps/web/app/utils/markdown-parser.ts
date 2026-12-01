import MarkdownIt, { type Token } from 'markdown-it'

export const markdown = new MarkdownIt({ html: false, linkify: false, typographer: false })

export function imageDescription(token: Token) {
  return markdown.renderer.renderInlineAsText(token.children ?? [], markdown.options, {})
}

export function tableAlignment(value: string | null) {
  if (value === 'left' || value === 'center' || value === 'right') return value
  return null
}
