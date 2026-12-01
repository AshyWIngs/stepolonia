import assert from 'node:assert/strict'

async function pasteGrid(cell, type, value) {
  await cell.click()
  await cell.evaluate((element, { type, value }) => {
    const transfer = new DataTransfer()
    transfer.setData(type, value)
    element.dispatchEvent(new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData: transfer }))
  }, { type, value })
}

export async function addArticleTable(page, field) {
  const tools = page.getByRole('toolbar', { name: 'Text formatting', exact: true })
  await tools.getByRole('button', { name: 'Insert table', exact: true }).click()
  await page.keyboard.insertText('Session')
  await page.keyboard.press('Tab')
  await page.keyboard.insertText('Room')
  await page.keyboard.press('Tab')
  await page.keyboard.insertText('Workshop')
  await page.keyboard.press('Tab')
  await page.keyboard.insertText('Studio | East')
  const actions = page.getByText('Edit table', { exact: true })
  await actions.click()
  await page.getByRole('button', { name: 'Add row below', exact: true }).click()
  await page.getByRole('button', { name: 'Add column after', exact: true }).click()
  const table = field.getByRole('table')
  assert.equal(await table.getByRole('row').count(), 3)
  assert.equal(await table.getByRole('columnheader').count(), 3)
  await table.getByRole('row').last().getByRole('cell').first().click()
  await page.getByRole('button', { name: 'Delete row', exact: true }).click()
  await table.getByRole('row').first().getByRole('columnheader').last().click()
  const deleteColumn = page.getByRole('button', { name: 'Delete column', exact: true })
  if (!await deleteColumn.isVisible()) await actions.click()
  await deleteColumn.click()
  await assertArticleTable(field)
  await verifyGridPaste(table)
}

async function verifyGridPaste(table) {
  const firstHeader = table.getByRole('columnheader').first()
  await pasteGrid(firstHeader, 'text/plain', 'Activity\tVenue\nWorkshop\tStudio')
  assert.deepEqual(await table.getByRole('columnheader').allTextContents(), ['Activity', 'Venue'])
  await pasteGrid(firstHeader, 'text/html', '<table><tr><th>Session</th><th>Room</th></tr><tr><td>Workshop</td><td><p>Studio |</p><p>East</p></td></tr></table>')
  await assertGrid(table)
}

export async function assertArticleTable(container) {
  await assertGrid(container.getByRole('table'))
}

async function assertGrid(table) {
  await table.waitFor()
  assert.deepEqual(await table.getByRole('columnheader').allTextContents(), ['Session', 'Room'])
  assert.deepEqual(await table.getByRole('cell').allTextContents(), ['Workshop', 'Studio | East'])
}
