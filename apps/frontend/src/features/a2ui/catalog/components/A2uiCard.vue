<script setup lang="ts">
import AppCard from '@/features/common/components/AppCard.vue'
import A2uiNode from '../../A2uiNode.vue'
import type { ComponentOf } from '../../protocol'

defineProps<{ node: ComponentOf<'Card'>, trail: string[] }>()
</script>

<template>
  <AppCard padding="md">
    <A2uiNode :id="node.child" :trail="trail" />
  </AppCard>
</template>
