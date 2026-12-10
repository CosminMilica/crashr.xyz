import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { mountPage } from '@/test/crashr'
import DataTable from './DataTable.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

const columns = [
  { key: 'fit', label: 'Fit', width: '3rem' },
  { key: 'job', label: 'Job', width: 'minmax(0,1fr)' },
  { key: 'where', label: 'Where', width: '8rem', narrow: 'hide' },
  { key: 'actions', label: '', width: 'auto', narrow: 'full', align: 'end' },
]
const rows = [{ id: 'a', fit: 4.2, title: 'Platform Engineer' }, { id: 'b', fit: 3.1, title: 'Cloud Engineer' }]

describe('DataTable', () => {
  it('puts each row under the column headings, one slot per column', async () => {
    await mountPage(defineComponent(() => () => h(DataTable, { columns, rows, rowKey: (row: { id: string }) => row.id, label: 'Saved jobs', rowTest: 'row' }, {
      fit: ({ row }: { row: (typeof rows)[number] }) => String(row.fit),
      job: ({ row }: { row: (typeof rows)[number] }) => row.title,
      where: () => 'Iași',
      actions: () => h('button', 'Open'),
    })))
    const table = document.querySelector('[role="table"]')!
    expect(table.getAttribute('aria-label')).toBe('Saved jobs')
    expect([...table.querySelectorAll('[role="columnheader"]')].map(cell => cell.textContent)).toEqual(['Fit', 'Job', 'Where', ''])
    expect([...table.querySelectorAll('[data-test="row"]')].map(row => [...row.querySelectorAll('[role="cell"]')].map(cell => cell.textContent)))
      .toEqual([['4.2', 'Platform Engineer', 'Iași', 'Open'], ['3.1', 'Cloud Engineer', 'Iași', 'Open']])
    expect((table as HTMLElement).style.getPropertyValue('--cols')).toBe('0px 3rem minmax(0,1fr) 8rem auto 0px')
  })

  it('stacks on a narrow table: the first column beside the rest, some columns on their own line, some gone', async () => {
    await mountPage(defineComponent(() => () => h(DataTable, { columns, rows: rows.slice(0, 1), rowKey: (row: { id: string }) => row.id, label: 'Saved jobs', size: 'sm' })))
    const cells = [...document.querySelectorAll('[role="cell"]')].map(cell => cell.className)
    expect(cells[0]).toContain('col-start-2')
    expect(cells[2]).toContain('@max-4xl:hidden')
    expect(cells[3]).toContain('@max-4xl:col-span-2')
    expect(cells[3]).toContain('justify-end')
  })
})
