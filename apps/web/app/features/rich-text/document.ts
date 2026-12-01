import { imageDescription, markdown } from '~/utils/markdown-parser'
import { defaultMarkdownParser, defaultMarkdownSerializer, MarkdownParser, MarkdownSerializer, schema as commonmark } from 'prosemirror-markdown'
import { Schema } from 'prosemirror-model'
import { editorImageUrl, imageUrl, isManagedImage, linkUrl } from '~/utils/markdown-urls'
import { tableSpecs, tableTokens, writeTable } from './table-format'

// Pasted quotations keep their paragraphs. Markdown blockquote markers are outside the storage contract.
const pasteNodes = commonmark.spec.nodes.update('blockquote', { ...commonmark.nodes.blockquote.spec, parseDOM: [] })
const nodes = pasteNodes.update('image', {
  ...commonmark.nodes.image.spec,
  parseDOM: [{ tag: 'img[src]', getAttrs(dom) {
    const src = editorImageUrl(dom.getAttribute('src') ?? '')
    return src ? { src, alt: dom.getAttribute('alt'), title: dom.getAttribute('title') } : false
  } }],
  toDOM(node) {
    const { src, alt, title } = node.attrs
    return imageUrl(src) ? ['img', { src, alt: alt ?? '', title, referrerpolicy: isManagedImage(src) ? 'same-origin' : 'no-referrer' }] : ['span', alt || '']
  },
})

const marks = commonmark.spec.marks.update('link', {
  ...commonmark.marks.link.spec,
  parseDOM: [{ tag: 'a[href]', getAttrs(dom) {
    const href = linkUrl(dom.getAttribute('href') ?? '')
    return href ? { href, title: dom.getAttribute('title') } : false
  } }],
  toDOM(mark) {
    return ['a', { href: linkUrl(mark.attrs.href), title: mark.attrs.title, rel: 'noopener noreferrer' }, 0]
  },
})

export const schema = new Schema({ nodes: nodes.append(tableSpecs), marks })
const parser = new MarkdownParser(schema, markdown, {
  ...defaultMarkdownParser.tokens,
  ...tableTokens,
  image: { node: 'image', getAttrs: token => ({
    src: token.attrGet('src'), alt: imageDescription(token), title: token.attrGet('title'),
  }) },
})
function markdownText(value: string) {
  return value.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')
}

const markdownNodes: MarkdownSerializer['nodes'] = {
  ...defaultMarkdownSerializer.nodes,
  text(state, node) {
    const text = markdownText(node.text!).replace(/^( {0,3}\d{1,9})\)(?=\s)/u, '$1&#41;')
    state.text(text)
  },
  image(state, node) {
    const { src, alt, title } = node.attrs
    const image = node.type.create({ src, alt: markdownText(alt ?? ''), title })
    defaultMarkdownSerializer.nodes.image!(state, image, node, 0)
  },
}
const markdownMarks: MarkdownSerializer['marks'] = {
  ...defaultMarkdownSerializer.marks,
  // An explicit destination also works when the label is the URL. The wire format excludes angle brackets.
  link: { ...defaultMarkdownSerializer.marks.link!, open: '[' },
}
const tableCellSerializer = new MarkdownSerializer(markdownNodes, markdownMarks)
export const serializer = new MarkdownSerializer({
  ...markdownNodes,
  table: (state, table) => writeTable(state, table, cell => {
    const paragraph = schema.nodes.paragraph!.create(null, cell.content)
    return tableCellSerializer.serialize(schema.topNodeType.create(null, paragraph))
  }),
}, markdownMarks, { escapeExtraCharacters: /\|/g })

export function editableDocument(source: string) {
  // Keep Markdown extensions and reference definitions intact in the source editor.
  if (/^ {0,3}\[[^\n]+\]:/mu.test(source)) return
  try {
    const doc = parser.parse(source)
    const canonical = serializer.serialize(doc)
    // Parsing may silently omit inline nodes that a particular block cannot contain.
    if (canonical === source || markdown.render(canonical) === markdown.render(source)) return doc
  }
  catch (error) {
    if (error instanceof Error && error.message.startsWith('Token type `')) return
    throw error
  }
}
