<script setup lang="ts">
import type { Size } from './kit'

/**
 * One skill: one the person `have`s, one they are `missing`, one `close` to what they know, or a `plain` one.
 * `hint` is read by screen readers after the name (and shown on hover); `count` sits beside it. With a `removeLabel`
 * it is a button that removes the skill.
 */
withDefaults(defineProps<{
  skill: string
  kind?: 'have' | 'missing' | 'close' | 'plain'
  size?: Size
  icon?: boolean
  count?: string
  prefix?: string
  hint?: string
  as?: string
  dashed?: boolean
  removeLabel?: string
}>(), { kind: 'plain', size: 'md', icon: false, as: 'span', dashed: false, count: undefined, prefix: undefined, hint: undefined, removeLabel: undefined })
defineEmits<{ remove: [] }>()

const KIND = {
  have: 'border-transparent bg-crashr-900 text-crashr-300',
  missing: 'border-error/30 bg-error/10 text-error',
  close: 'border-dashed border-crashr-700 text-crashr-300',
  plain: 'border-default bg-elevated text-toned',
}
const ICON = { have: 'i-lucide-check', missing: 'i-lucide-x', close: 'i-lucide-git-compare-arrows', plain: '' }
const SIZE = { sm: 'gap-1 px-2 py-0.5 text-xs', md: 'gap-1 px-2.5 py-1 text-[13px]', lg: 'gap-1.5 px-3 py-1.5 text-sm' }
</script>

<template>
  <button
    v-if="removeLabel"
    type="button"
    class="inline-flex items-center rounded-full border-[1.5px] font-bold whitespace-nowrap"
    :class="[KIND[kind], SIZE[size], dashed ? 'border-dashed' : '']"
    :aria-label="removeLabel"
    @click="$emit('remove')"
  >
    {{ skill }}<span aria-hidden="true" class="opacity-60">×</span>
  </button>
  <component :is="as" v-else class="inline-flex items-center rounded-full border-[1.5px] font-bold whitespace-nowrap" :class="[KIND[kind], SIZE[size], dashed ? 'border-dashed' : '']" :title="hint">
    <UIcon v-if="icon && ICON[kind]" :name="ICON[kind]" class="size-3.5 shrink-0" />
    <span v-if="prefix" class="sr-only">{{ prefix }}</span>{{ skill }}<span v-if="hint" class="sr-only">{{ ` (${hint})` }}</span>
    <span v-if="count" class="opacity-70">{{ count }}</span>
  </component>
</template>
