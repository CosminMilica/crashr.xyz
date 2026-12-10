<script setup lang="ts">
import type { ComponentOf } from '../../protocol'

defineProps<{ node: ComponentOf<'Divider'>, trail: string[] }>()
</script>

<template>
  <USeparator />
</template>
