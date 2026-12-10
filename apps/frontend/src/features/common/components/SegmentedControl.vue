<script setup lang="ts" generic="T extends string | number">
import type { Choice, Size } from './kit'

/**
 * Two to five options side by side, one picked. `tabs` switches what the page shows below it (tabs and a
 * selected one); `toggle` changes how it shows it (buttons, one pressed).
 */
const props = withDefaults(defineProps<{
  options: Choice<T>[]
  label: string
  mode?: 'tabs' | 'toggle'
  size?: Size
  block?: boolean
}>(), { mode: 'toggle', size: 'md', block: false })
const model = defineModel<T>({ required: true })

const SIZE = { sm: 'min-h-8 px-3 text-[13px]', md: 'min-h-9 px-3.5 text-sm', lg: 'min-h-11 px-4 text-[15px]' }
const on = (option: Choice<T>) => option.value === model.value
const state = (option: Choice<T>) => (props.mode === 'tabs' ? { 'role': 'tab', 'aria-selected': on(option) } : { 'aria-pressed': on(option) })
</script>

<template>
  <div
    :role="mode === 'tabs' ? 'tablist' : 'group'"
    :aria-label="label"
    class="flex flex-wrap gap-1 rounded-[10px] bg-accented p-1"
    :class="block ? 'w-full' : 'self-start'"
  >
    <button
      v-for="option in options"
      :key="option.value"
      type="button"
      v-bind="state(option)"
      class="flex items-center justify-center gap-1.5 rounded-lg font-extrabold whitespace-nowrap transition-colors"
      :class="[SIZE[size], block ? 'flex-1' : '', on(option) ? 'bg-ink-700 text-highlighted' : 'text-toned hover:text-highlighted']"
      :aria-label="option.iconOnly ? option.label : undefined"
      :title="option.iconOnly ? option.label : undefined"
      :data-test="option.test"
      @click="model = option.value"
    >
      <UIcon v-if="option.icon" :name="option.icon" class="size-4 shrink-0" />{{ option.iconOnly ? '' : option.label }}<span v-if="option.count !== undefined" class="font-bold text-dimmed">{{ option.count }}</span>
    </button>
  </div>
</template>
