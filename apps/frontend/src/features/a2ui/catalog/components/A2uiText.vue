<script setup lang="ts">
import type { ComponentOf } from '../../protocol'
import { useSurface } from '../../surface'

defineProps<{ node: ComponentOf<'Text'>, trail: string[] }>()
const { processor } = useSurface()
</script>

<template>
  <p class="m-0 whitespace-pre-line" :class="node.variant === 'caption' ? 'text-xs font-medium text-muted' : 'text-sm leading-relaxed font-medium'">
    {{ processor.text(node.text) }}
  </p>
</template>
