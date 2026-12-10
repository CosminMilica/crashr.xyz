<script setup lang="ts">
import { computed, useSlots } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import type { Size } from './kit'

export type ButtonKind = 'primary' | 'accent' | 'accent-ghost' | 'inverted' | 'secondary' | 'soft' | 'ghost' | 'link' | 'success' | 'warning' | 'danger' | 'danger-solid' | 'danger-ghost'

const props = withDefaults(defineProps<{
  label?: string
  kind?: ButtonKind
  size?: 'xs' | Size
  icon?: string
  trailingIcon?: string
  to?: RouteLocationRaw
  block?: boolean
  loading?: boolean
  disabled?: boolean
  type?: 'button' | 'submit'
}>(), { kind: 'secondary', size: 'md', block: false, loading: false, disabled: false, type: 'button', label: undefined, icon: undefined, trailingIcon: undefined, to: undefined })

const LOOK = {
  'primary': { color: 'primary', variant: 'solid' },
  'accent': { color: 'primary', variant: 'outline' },
  'accent-ghost': { color: 'primary', variant: 'ghost' },
  'inverted': { color: 'neutral', variant: 'solid' },
  'secondary': { color: 'neutral', variant: 'outline' },
  'soft': { color: 'neutral', variant: 'soft' },
  'ghost': { color: 'neutral', variant: 'ghost' },
  'link': { color: 'neutral', variant: 'link' },
  'success': { color: 'success', variant: 'outline' },
  'warning': { color: 'warning', variant: 'outline' },
  'danger': { color: 'error', variant: 'soft' },
  'danger-solid': { color: 'error', variant: 'solid' },
  'danger-ghost': { color: 'error', variant: 'ghost' },
} as const

const slots = useSlots()
const iconOnly = computed(() => !props.label && !slots.default && Boolean(props.icon))
const classes = computed(() => [
  props.block || iconOnly.value ? 'justify-center' : '',
  props.kind === 'link' ? ['px-1 text-muted underline hover:text-highlighted', props.size === 'lg' ? '' : 'text-[13px]'] : '',
])
</script>

<template>
  <UButton
    :label="label"
    :color="LOOK[kind].color"
    :variant="LOOK[kind].variant"
    :size="size"
    :icon="icon"
    :trailing-icon="trailingIcon"
    :to="to"
    :block="block"
    :square="iconOnly"
    :loading="loading"
    :disabled="disabled"
    :type="to ? undefined : type"
    :class="classes"
  >
    <template v-for="(_, name) in $slots" #[name]="scope">
      <slot :name="name" v-bind="scope ?? {}" />
    </template>
  </UButton>
</template>
