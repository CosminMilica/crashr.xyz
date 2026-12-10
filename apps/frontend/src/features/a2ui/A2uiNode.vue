<script setup lang="ts">
import { computed } from 'vue'
import { MAX_DEPTH, useSurface } from './surface'

/** One component of the surface by id, drawn by its catalog entry; an unknown id or a cycle draws nothing. */
const props = withDefaults(defineProps<{ id: string, trail?: string[] }>(), { trail: () => [] })
const { processor, catalog } = useSurface()

const node = computed(() => (props.trail.includes(props.id) || props.trail.length >= MAX_DEPTH ? undefined : processor.state.components[props.id]))
const drawn = computed(() => (node.value ? catalog[node.value.component] : undefined))
const path = computed(() => [...props.trail, props.id])
</script>

<template>
  <component :is="drawn" v-if="node && drawn" :node="node" :trail="path" :data-a2ui="node.id" />
</template>
