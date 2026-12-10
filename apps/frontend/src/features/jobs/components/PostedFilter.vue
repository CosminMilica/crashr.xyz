<script setup lang="ts">
import { ref, shallowRef, watch } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import { t } from '@/features/common/i18n'
import { POSTED_WINDOWS, type PostedWindow } from '../posted'
import { useJobSearchStore } from '../stores/search'

withDefaults(defineProps<{ size?: 'md' | 'lg' }>(), { size: 'md' })
const search = useJobSearchStore()
const open = ref(false)

/** The calendar's own value; the store keeps the days as YYYY-MM-DD. */
type Day = { toString: () => string }
const range = shallowRef<{ start?: Day, end?: Day } | null>(null)
watch(() => [search.postedFrom, search.postedTo], ([from, to]) => {
  if (!from && !to) range.value = null
})

function choose(window: PostedWindow) {
  search.posted = window
  if (window === 'custom') return
  search.postedFrom = ''
  search.postedTo = ''
  open.value = false
}

function pick(value: { start?: Day, end?: Day } | null) {
  range.value = value
  search.postedFrom = value?.start?.toString() ?? ''
  search.postedTo = value?.end?.toString() ?? ''
  if (value?.start && value.end) open.value = false
}
</script>

<template>
  <UPopover v-model:open="open" :content="{ align: 'end' }">
    <AppButton
      :size="size"
      icon="i-lucide-calendar"
      trailing-icon="i-lucide-chevron-down"
      :label="search.postedText"
      :aria-label="t.jobs.search.postedLabel"
      class="w-full justify-between font-medium"
      :ui="{ trailingIcon: 'ms-auto' }"
      data-test="posted-filter"
    />
    <template #content>
      <div class="flex flex-col gap-2 p-1.5 sm:flex-row" data-test="posted-popup">
        <ul role="listbox" :aria-label="t.jobs.search.postedLabel" class="m-0 flex min-w-44 flex-col p-0">
          <li v-for="window in POSTED_WINDOWS" :key="window" class="list-none">
            <button
              type="button"
              role="option"
              :aria-selected="search.posted === window"
              class="flex w-full cursor-pointer items-center justify-between gap-3 rounded-md px-2.5 py-1.5 text-start text-sm hover:bg-elevated"
              @click="choose(window)"
            >
              {{ t.jobs.search.posted[window] }}
              <UIcon v-if="search.posted === window" name="i-lucide-check" class="size-4" />
            </button>
          </li>
        </ul>
        <div v-if="search.posted === 'custom'" class="flex flex-col gap-1 border-t border-default pt-2 sm:border-s sm:border-t-0 sm:ps-2 sm:pt-0" data-test="posted-range">
          <UCalendar :model-value="range as never" range :aria-label="t.jobs.search.postedLabel" @update:model-value="(value: unknown) => pick(value as never)" />
          <AppButton :label="t.jobs.search.clearDates" kind="link" size="xs" class="self-end" @click="pick(null)" />
        </div>
      </div>
    </template>
  </UPopover>
</template>
