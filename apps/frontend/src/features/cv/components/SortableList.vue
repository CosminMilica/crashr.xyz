<script setup lang="ts" generic="T">
import { ref } from 'vue'
import { useSortable } from '@vueuse/integrations/useSortable'
import { t } from '@/features/common/i18n'

const items = defineModel<T[]>({ required: true })
const props = withDefaults(defineProps<{
  itemKey: (item: T) => string | number
  label: (item: T) => string
  variant?: 'section' | 'entry' | 'bullet'
}>(), { variant: 'section' })
const list = ref<HTMLElement | null>(null)

useSortable(list, items, { handle: '[data-drag-handle]', draggable: '[data-sortable-item]', animation: 150, ghostClass: 'sortable-ghost' })

const LIST = { section: 'gap-1', entry: 'gap-4', bullet: 'gap-0.5' }
const ITEM = {
  section: 'gap-2 rounded-xl py-3.5 pr-1.5 pl-4 transition-colors hover:bg-elevated/40',
  entry: 'gap-2',
  bullet: 'group gap-1 rounded-lg py-0.5 pr-0.5 pl-1 transition-colors hover:bg-elevated/60 focus-within:bg-elevated',
}
const HANDLE = { section: 'w-7 self-stretch', entry: 'size-7', bullet: 'mt-0.5 size-7' }

/** Moves the item at `at` one place up (-1) or down (1), for the keyboard. */
function move(at: number, by: -1 | 1) {
  const to = at + by
  if (to < 0 || to >= items.value.length) return
  const moved = items.value.splice(at, 1)[0]!
  items.value.splice(to, 0, moved)
}
</script>

<template>
  <div ref="list" class="flex flex-col" :class="LIST[variant]">
    <div
      v-for="(item, at) in items"
      :key="props.itemKey(item)"
      class="flex items-start"
      :class="ITEM[variant]"
      data-sortable-item
    >
      <div class="min-w-0 flex-1">
        <slot :item="item" :index="at" />
      </div>
      <button
        type="button"
        data-drag-handle
        class="flex shrink-0 cursor-grab touch-none items-center justify-center rounded-lg text-dimmed transition-colors hover:bg-accented hover:text-default focus-visible:bg-accented focus-visible:text-default active:cursor-grabbing"
        :class="HANDLE[variant]"
        :aria-label="t.cv.editor.move(props.label(item))"
        :title="t.cv.editor.moveHint"
        @keydown.up.prevent="move(at, -1)"
        @keydown.down.prevent="move(at, 1)"
      >
        <UIcon name="i-lucide-grip-vertical" :class="variant === 'section' ? 'size-4' : 'size-3.5'" />
      </button>
    </div>
  </div>
</template>

<style>
[data-sortable-item].sortable-ghost {
  opacity: 0.5;
  outline: 1px dashed var(--ui-primary);
  outline-offset: -1px;
}
</style>
