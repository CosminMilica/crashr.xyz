<script setup lang="ts" generic="T">
import { ref } from 'vue'
import { useSortable } from '@vueuse/integrations/useSortable'
import { t } from '@/features/common/i18n'

const items = defineModel<T[]>({ required: true })
const props = defineProps<{ itemKey: (item: T) => string | number, label: (item: T) => string }>()
const list = ref<HTMLElement | null>(null)

useSortable(list, items, { handle: '[data-drag-handle]', draggable: '[data-sortable-item]', animation: 150, ghostClass: 'opacity-40' })

/** Moves the item at `at` one place up (-1) or down (1), for the keyboard. */
function move(at: number, by: -1 | 1) {
  const to = at + by
  if (to < 0 || to >= items.value.length) return
  const moved = items.value.splice(at, 1)[0]!
  items.value.splice(to, 0, moved)
}
</script>

<template>
  <div ref="list" class="flex flex-col gap-2">
    <div
      v-for="(item, at) in items"
      :key="props.itemKey(item)"
      class="flex items-stretch rounded-xl border border-default bg-default"
      data-sortable-item
    >
      <div class="min-w-0 flex-1 p-3">
        <slot :item="item" :index="at" />
      </div>
      <button
        type="button"
        data-drag-handle
        class="flex w-9 shrink-0 cursor-grab touch-none items-center justify-center rounded-r-xl border-l border-default text-muted hover:bg-accented focus-visible:bg-accented active:cursor-grabbing"
        :aria-label="t.cv.editor.move(props.label(item))"
        :title="t.cv.editor.moveHint"
        @keydown.up.prevent="move(at, -1)"
        @keydown.down.prevent="move(at, 1)"
      >
        <UIcon name="i-lucide-grip-vertical" class="size-4" />
      </button>
    </div>
  </div>
</template>
