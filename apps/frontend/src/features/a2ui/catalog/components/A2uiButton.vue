<script setup lang="ts">
import { computed } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import type { ComponentOf } from '../../protocol'
import { useSurface } from '../../surface'

const props = defineProps<{ node: ComponentOf<'Button'>, trail: string[] }>()
const { processor, busy, act } = useSurface()

const KIND = { default: 'secondary', primary: 'primary', borderless: 'ghost' } as const
const label = computed(() => {
  const child = processor.state.components[props.node.child]
  return child?.component === 'Text' ? processor.text(child.text) : ''
})
/** A button whose context reads a field waits until the field holds something. */
const empty = computed(() => Object.values(props.node.action.event.context ?? {}).some(value =>
  typeof value === 'object' && value !== null && !String(processor.read(value['@path']) ?? '').trim()))
</script>

<template>
  <AppButton :label="label" :kind="KIND[node.variant ?? 'default']" :disabled="busy || empty" @click="act(node.id, node.action)" />
</template>
