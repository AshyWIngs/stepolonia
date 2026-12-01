import type { Token } from 'markdown-it'
import type { Node, NodeSpec, DOMOutputSpec } from 'prosemirror-model'
import type { MarkdownSerializerState, ParseSpec } from 'prosemirror-markdown'
import { tableNodes } from 'prosemirror-tables'
import { tableAlignment } from '~/utils/markdown-parser'

function cellSpec(tag: 'td' | 'th', spec: NodeSpec): NodeSpec {
  return {
    ...spec,
    parseDOM: [{ tag, getAttrs: dom => ({ align: tableAlignment(dom.style.textAlign || dom.getAttribute('align')) }) }],
    toDOM: (node): DOMOutputSpec => [tag, {
      'data-align': node.attrs.align,
      ...(tag === 'th' ? { scope: 'col' } : {}),
    }, 0],
  }
}

const specs = tableNodes({
  tableGroup: 'block',
  cellContent: '(text | image)*',
  cellAttributes: { align: { default: null, validate: 'string|null' } },
})

export const tableSpecs = {
  ...specs,
  table_cell: cellSpec('td', specs.table_cell),
  table_header: cellSpec('th', specs.table_header),
}

function cellAttributes(token: Token) {
  return { align: tableAlignment(String(token.attrGet('style') ?? '').replace(/^text-align:\s*/u, '')) }
}

export const tableTokens: Record<string, ParseSpec> = {
  table: { block: 'table' },
  thead: { ignore: true },
  tbody: { ignore: true },
  tr: { block: 'table_row' },
  th: { block: 'table_header', getAttrs: cellAttributes },
  td: { block: 'table_cell', getAttrs: cellAttributes },
}

const delimiter = { left: ':---', center: ':---:', right: '---:' }

export function writeTable(state: MarkdownSerializerState, table: Node, cellMarkdown: (cell: Node) => string) {
  table.forEach((row, _, index) => {
    const cells: string[] = []
    const alignment: string[] = []
    row.forEach(cell => {
      // GFM recognizes an escaped delimiter even inside a code span or a link destination.
      cells.push(cellMarkdown(cell).replaceAll('|', String.raw`\|`))
      const align = tableAlignment(cell.attrs.align)
      alignment.push(align ? delimiter[align] : '---')
    })
    state.write('| ' + cells.join(' | ') + ' |')
    state.ensureNewLine()
    if (index === 0) {
      state.write('| ' + alignment.join(' | ') + ' |')
      state.ensureNewLine()
    }
  })
  state.closeBlock(table)
}
