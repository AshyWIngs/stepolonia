import type { Mark, Node } from 'prosemirror-model'
import { NodeSelection, TextSelection, type EditorState } from 'prosemirror-state'
import type { EditorView } from 'prosemirror-view'
import { editorImageUrl, linkUrl } from '~/utils/markdown-urls'
import { schema } from './document'

export type InsertKind = 'link' | 'image'
export type InsertTarget = {
  kind: InsertKind
  from: number
  to: number
  address: string
  text: string
  existing: boolean
  title?: string
}

function linkAtCursor(state: EditorState) {
  const { $from } = state.selection
  const { parent, parentOffset } = $from
  const child = parent.childAfter(parentOffset)
  const previous = parent.childBefore(parentOffset)
  const markAt = (node: Node | null) => node && schema.marks.link!.isInSet(node.marks)
  const start = markAt(child.node) ? child : previous
  const mark = markAt(start.node)
  if (!mark || !start.node) return
  let from = start.offset
  let to = from + start.node.nodeSize
  for (let i = start.index - 1; i >= 0 && mark.isInSet(parent.child(i).marks); i--) from -= parent.child(i).nodeSize
  for (let i = start.index + 1; i < parent.childCount && mark.isInSet(parent.child(i).marks); i++) to += parent.child(i).nodeSize
  return { from: $from.start() + from, to: $from.start() + to, mark }
}

function imageTarget(state: EditorState): InsertTarget {
  const { selection } = state
  const { from, to } = selection
  const node = selection instanceof NodeSelection && selection.node.type.name === 'image' ? selection.node : undefined
  return { kind: 'image', from, to, address: node?.attrs.src ?? '', text: node?.attrs.alt ?? '', existing: !!node, title: node?.attrs.title }
}

export function insertTarget(state: EditorState, kind: InsertKind): InsertTarget | undefined {
  const selection = state.selection
  let { from, to } = selection
  if (!selection.$from.sameParent(selection.$to) || !selection.$from.parent.inlineContent || selection.$from.parent.type.spec.code) return
  if (kind === 'image') {
    return imageTarget(state)
  }
  if (selection instanceof NodeSelection) return
  let mark: Mark | undefined
  const range = linkAtCursor(state)
  if (range && to <= range.to && from >= range.from) {
    from = range.from
    to = range.to
    mark = range.mark
  }
  return { kind, from, to, text: state.doc.textBetween(from, to), address: mark?.attrs.href ?? '', existing: !!mark, title: mark?.attrs.title }
}

export function validAddress(kind: InsertKind, address: string) {
  if (/[<>]/u.test(address)) return false
  if (kind === 'image') return !!editorImageUrl(address)
  return !!linkUrl(address) && /^(?:https?:\/\/|mailto:|\/|#)/iu.test(address)
}

export function applyTarget(view: EditorView, target: InsertTarget, address: string, text: string) {
  const { from, to, title } = target
  const { state } = view
  const tr = state.tr
  let end = from + text.length
  if (target.kind === 'image') {
    tr.replaceWith(from, to, schema.nodes.image!.create({ src: editorImageUrl(address), alt: text, title }))
    end = from + 1
  }
  else {
    const mark = schema.marks.link!.create({ href: address, title })
    if (text === target.text && to > from) {
      tr.addMark(from, to, mark)
      end = to
    }
    else tr.replaceWith(from, to, schema.text(text, mark.addToSet(state.doc.resolve(from).marks())))
  }
  tr.setSelection(TextSelection.create(tr.doc, end)).removeStoredMark(schema.marks.link!)
  view.dispatch(tr.scrollIntoView())
}
