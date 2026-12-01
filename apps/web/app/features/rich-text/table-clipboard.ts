const maxPastedSpanCells = 512

function flattenCell(cell: HTMLTableCellElement) {
  // A Markdown cell holds inline content. Keep words and marks from pasted block wrappers.
  const blocks = cell.querySelectorAll('p,div,h1,h2,h3,h4,h5,h6,blockquote,ul,ol,li,pre,br,table,tr,td,th,thead,tbody,tfoot,hr')
  for (const block of Array.from(blocks).reverse()) block.replaceWith(' ', ...block.childNodes, ' ')
}

function reserveSpannedCells(grid: Set<number>[], row: number, column: number, cell: HTMLTableCellElement, budget: number) {
  const height = Math.min(grid.length - row, cell.rowSpan || grid.length - row)
  const extent = height * cell.colSpan
  // Keep every source cell's text if a large span cannot fit in the expansion budget.
  if (extent <= 1 || extent > budget) return budget
  for (let index = row; index < row + height; index++) {
    for (let offset = 0; offset < cell.colSpan; offset++) grid[index]!.add(column + offset)
  }
  return budget - extent
}

function flattenTable(table: HTMLTableElement, budget: number) {
  const rows = Array.from(table.rows)
  const reserved = rows.map(() => new Set<number>())
  rows.forEach((row, index) => {
    let column = 0
    for (const cell of Array.from(row.cells)) {
      while (reserved[index]!.has(column)) {
        // GFM stores an ordinary empty cell in each covered slot of a merged cell.
        row.insertBefore(table.ownerDocument.createElement('td'), cell)
        column++
      }
      budget = reserveSpannedCells(reserved, index, column, cell, budget)
      cell.removeAttribute('rowspan')
      cell.removeAttribute('colspan')
      flattenCell(cell)
      column++
    }
    if (reserved[index]!.size === 0) return
    const width = Array.from(reserved[index]!).reduce((last, reservedIndex) => Math.max(last, reservedIndex + 1), column)
    for (; column < width; column++) row.insertCell()
  })
  return budget
}

export function normalizePastedTableHtml(html: string) {
  if (!/<table[\s>]/iu.test(html)) return html
  const fragment = document.createElement('template')
  fragment.innerHTML = html
  let budget = maxPastedSpanCells
  for (const table of Array.from(fragment.content.querySelectorAll('table')).reverse()) {
    budget = flattenTable(table, budget)
  }
  return fragment.innerHTML
}
