<script setup lang="ts" generic="T">
import { computed } from 'vue'
import type { Column, Size } from './kit'
import AppCard from './AppCard.vue'

/**
 * Rows of the same fields under column headings, in one card. Each cell is the slot named by its column's key.
 * Narrower than 56rem the table stacks: the first column beside the rest, `narrow: 'full'` columns on a line of
 * their own, `narrow: 'hide'` columns gone. The rows share the columns (subgrid), so a column is as wide in every row.
 */
const props = withDefaults(defineProps<{
  columns: Column[]
  rows: T[]
  rowKey: (row: T) => string
  label: string
  size?: Size
  rowTest?: string
}>(), { size: 'md', rowTest: undefined })

// The empty first and last tracks give the rows their side padding out of the column gap, so the columns keep their widths.
const GAP = { sm: 'gap-x-3', md: 'gap-x-4', lg: 'gap-x-5' }
const ROW = { sm: 'py-2', md: 'py-2.5', lg: 'py-3.5' }
const tracks = computed(() => ({ '--cols': ['0px', ...props.columns.map(column => column.width), '0px'].join(' ') }))
const cell = (column: Column, index: number) => [
  'min-w-0',
  index === 0 ? 'col-start-2' : '',
  column.align === 'end' ? 'flex justify-end' : '',
  column.narrow === 'hide' ? '@max-4xl:hidden' : '',
  column.narrow === 'full' ? '@max-4xl:col-span-2 @max-4xl:col-start-2' : '',
  index > 1 && !column.narrow ? '@max-4xl:col-start-3' : '',
]
</script>

<template>
  <AppCard padding="none" class="@container overflow-hidden">
    <div role="table" :aria-label="label" class="grid grid-cols-[0_auto_minmax(0,1fr)_0] @4xl:grid-cols-(--cols)" :class="GAP[size]" :style="tracks">
      <div role="rowgroup" class="col-span-full grid grid-cols-subgrid border-b border-default @max-4xl:hidden">
        <div role="row" class="col-span-full grid grid-cols-subgrid items-center text-[11px] font-extrabold tracking-wider text-dimmed uppercase" :class="ROW[size]">
          <span v-for="(column, index) in columns" :key="column.key" role="columnheader" :class="[index === 0 ? 'col-start-2' : '', column.align === 'end' ? 'text-end' : '']">{{ column.label }}</span>
        </div>
      </div>
      <div role="rowgroup" class="col-span-full grid grid-cols-subgrid divide-y divide-default">
        <div
          v-for="row in rows"
          :key="rowKey(row)"
          role="row"
          class="col-span-full grid grid-cols-subgrid items-center gap-y-2 transition-colors hover:bg-accented/40"
          :class="ROW[size]"
          :data-test="rowTest"
        >
          <div v-for="(column, index) in columns" :key="column.key" role="cell" :class="cell(column, index)">
            <slot :name="column.key" :row="row" />
          </div>
        </div>
      </div>
    </div>
  </AppCard>
</template>
