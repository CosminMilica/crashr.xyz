<script setup lang="ts">
import A2uiNode from '../../A2uiNode.vue'
import type { ComponentOf } from '../../protocol'
import { ALIGN, JUSTIFY } from './layout'

defineProps<{ node: ComponentOf<'Row'>, trail: string[] }>()
</script>

<template>
  <div class="flex flex-wrap gap-2" :class="[JUSTIFY[node.justify ?? 'start'], ALIGN[node.align ?? 'center']]">
    <A2uiNode v-for="child in node.children" :id="child" :key="child" :trail="trail" />
  </div>
</template>
