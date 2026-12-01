import { baseKeymap, setBlockType, toggleMark } from 'prosemirror-commands'
import { history, redo, undo } from 'prosemirror-history'
import { keymap } from 'prosemirror-keymap'
import { isInTable } from 'prosemirror-tables'
import { liftListItem, sinkListItem, splitListItem, wrapInList } from 'prosemirror-schema-list'
import type { Command, EditorState } from 'prosemirror-state'
import { schema } from './document'
import { insertTable, nextCell, previousCell, tablePlugins } from './tables'

export const buttons = ['heading', 'bold', 'italic', 'bullets', 'numbers', 'link', 'image', 'table', 'undo', 'redo'] as const
export type Button = typeof buttons[number]

function listCommand(kind: 'bullet_list' | 'ordered_list'): Command {
  return (state, dispatch) => {
    const { $from } = state.selection
    for (let depth = $from.depth; depth > 0; depth--) {
      const parent = $from.node(depth)
      if (!['ordered_list', 'bullet_list'].includes(parent.type.name)) continue
      if (parent.type.name === kind) return liftListItem(schema.nodes.list_item!)(state, dispatch)
      dispatch?.(state.tr.setNodeMarkup($from.before(depth), schema.nodes[kind]).scrollIntoView())
      return true
    }
    return wrapInList(schema.nodes[kind]!, { tight: true })(state, dispatch)
  }
}

const markForButton: Partial<Record<Button, string>> = { bold: 'strong', italic: 'em', link: 'link' }
const nodeForButton: Partial<Record<Button, string>> = { heading: 'heading', bullets: 'bullet_list', numbers: 'ordered_list' }

export function active(state: EditorState, button: Button) {
  const { from, to, $from, empty } = state.selection
  const markName = markForButton[button]
  const mark = markName && schema.marks[markName]
  if (mark) return empty ? !!mark.isInSet(state.storedMarks ?? $from.marks()) : state.doc.rangeHasMark(from, to, mark)
  const nodeName = nodeForButton[button]
  for (let depth = $from.depth; depth > 0; depth--) {
    if ($from.node(depth).type.name === nodeName) return true
  }
  return false
}

const heading: Command = (state, dispatch) => {
  const command = active(state, 'heading') ? setBlockType(schema.nodes.paragraph!) : setBlockType(schema.nodes.heading!, { level: 2 })
  return command(state, dispatch)
}

export const commands = {
  heading, bold: toggleMark(schema.marks.strong!), italic: toggleMark(schema.marks.em!),
  bullets: listCommand('bullet_list'), numbers: listCommand('ordered_list'), table: insertTable, undo, redo,
}

export function editorPlugins(openLink: () => boolean) {
  const item = schema.nodes.list_item!
  return [history(), keymap({
    'Tab': nextCell, 'Shift-Tab': previousCell,
    'Mod-b': commands.bold, 'Mod-i': commands.italic, 'Mod-k': openLink,
    'Mod-z': undo, 'Mod-Shift-z': redo, 'Mod-y': redo,
    'Enter': (state, dispatch) => {
      if (!isInTable(state)) return splitListItem(item)(state, dispatch)
      nextCell(state, dispatch)
      return true
    },
    'Mod-[': liftListItem(item), 'Mod-]': sinkListItem(item),
    'Mod-Alt-0': setBlockType(schema.nodes.paragraph!), 'Mod-Alt-2': setBlockType(schema.nodes.heading!, { level: 2 }),
    'Shift-Enter': (state, dispatch) => {
      if (isInTable(state)) return true
      if (!state.selection.$from.parent.canReplaceWith(state.selection.$from.index(), state.selection.$from.index(), schema.nodes.hard_break!)) return false
      dispatch?.(state.tr.replaceSelectionWith(schema.nodes.hard_break!.create()).scrollIntoView())
      return true
    },
  }), keymap(baseKeymap), ...tablePlugins()]
}
