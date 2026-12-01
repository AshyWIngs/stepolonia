import type { Node, Schema } from 'prosemirror-model'
import { Slice } from 'prosemirror-model'
import { Plugin, Selection, type Command, type EditorState } from 'prosemirror-state'
import {
  addColumnAfter, addRowAfter, deleteColumn, deleteRow, deleteTable,
  goToNextCell, handlePaste as handleTablePaste, isInTable, TableView, tableEditing,
} from 'prosemirror-tables'
import { normalizePastedTableHtml } from './table-clipboard'

function createTable(schema: Schema, rows: string[][]) {
  const width = Math.max(...rows.map(row => row.length))
  return schema.nodes.table!.createChecked(null, rows.map((row, index) => {
    const cell = index === 0 ? schema.nodes.table_header! : schema.nodes.table_cell!
    const cells = Array.from({ length: width }, (_, column) => {
      const value = row[column]
      return cell.create(null, value ? schema.text(value) : undefined)
    })
    return schema.nodes.table_row!.createChecked(null, cells)
  }))
}

export const insertTable: Command = (state, dispatch) => {
  const { selection, schema } = state
  if (isInTable(state) || !selection.$from.sameParent(selection.$to)
    || !selection.$from.parent.isTextblock || selection.$from.parent.type.spec.code) return false
  if (!dispatch) return true

  const table = createTable(schema, [['', ''], ['', '']])
  const tr = state.tr.replaceSelectionWith(table, false)
  let first: Selection | null = null
  tr.doc.descendants((node, pos) => {
    if (node !== table) return first === null
    first = Selection.findFrom(tr.doc.resolve(pos + 1), 1, true)
    return false
  })
  if (first) dispatch(tr.setSelection(first).scrollIntoView())
  return first !== null
}

export const tableActions = {
  table_add_row: addRowAfter, table_add_column: addColumnAfter,
  table_delete_row: deleteRow, table_delete_column: deleteColumn, table_delete: deleteTable,
}

function rectangularGrid(text: string) {
  const rows = text.replace(/\r\n?/gu, '\n').replace(/\n$/u, '').split('\n').map(line => line.split('\t'))
  if (rows.length === 0 || rows[0]!.length < 2 || rows.some(row => row.length !== rows[0]!.length)) return
  return rows
}

function normalizeHeaderAndAlignment(state: EditorState) {
  const tr = state.tr
  const header = state.schema.nodes.table_header!
  const body = state.schema.nodes.table_cell!
  state.doc.descendants((node, pos) => {
    if (node.type !== state.schema.nodes.table) return
    node.forEach((row, rowOffset, rowIndex) => {
      const type = rowIndex === 0 ? header : body
      row.forEach((cell, colOffset, colIndex) => {
        const align = node.firstChild?.maybeChild(colIndex)?.attrs.align ?? null
        if (cell.type !== type || cell.attrs.align !== align) {
          tr.setNodeMarkup(pos + rowOffset + colOffset + 2, type, { ...cell.attrs, align })
        }
      })
    })
    return false
  })
  return tr.docChanged ? tr : null
}

function tableNodeView(node: Node) {
  return new TableView(node, 96)
}

export const nextCell = goToNextCell(1)
export const previousCell = goToNextCell(-1)

export function tablePlugins() {
  return [new Plugin({
    props: {
      nodeViews: { table: tableNodeView },
      transformPastedHTML: normalizePastedTableHtml,
      handlePaste(view, event) {
        const clipboard = event.clipboardData
        const { selection, schema } = view.state
        if (!clipboard || clipboard.getData('text/html') || selection.$from.parent.type.spec.code) return false
        const text = clipboard.getData('text/plain')
        const rows = text.includes('\t') && rectangularGrid(text)
        if (!rows) return false
        const table = createTable(schema, rows)
        const slice = new Slice(schema.topNodeType.create(null, table).content, 0, 0)
        if (!handleTablePaste(view, event, slice)) {
          view.dispatch(view.state.tr.replaceSelection(slice).scrollIntoView())
        }
        return true
      },
    },
    appendTransaction(transactions, _, state) {
      return transactions.some(transaction => transaction.docChanged) ? normalizeHeaderAndAlignment(state) : null
    },
  }), tableEditing()]
}
