<script setup lang="ts">
import A2uiNode from '../../A2uiNode.vue'
import type { ComponentOf } from '../../protocol'
import { ALIGN, JUSTIFY } from './layout'

defineProps<{ node: ComponentOf<'Column'>, trail: string[] }>()
</script>

<template>
  <div class="flex flex-col gap-3" :class="[JUSTIFY[node.justify ?? 'start'], ALIGN[node.align ?? 'stretch']]">
    <A2uiNode v-for="child in node.children" :id="child" :key="child" :trail="trail" />
  </div>
</template>
