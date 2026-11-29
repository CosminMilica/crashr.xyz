<script setup lang="ts">
import { computed } from 'vue'
import type { SkillInsight } from '../api/insights.schema'

const props = defineProps<{ skill: Pick<SkillInsight, 'share' | 'must' | 'nice' | 'open'> }>()

// Drawn in SVG geometry: the app's content-security policy refuses inline styles.
const must = computed(() => props.skill.share * 100 * (props.skill.must / Math.max(1, props.skill.open)))
const nice = computed(() => props.skill.share * 100 * (props.skill.nice / Math.max(1, props.skill.open)))
</script>

<template>
  <svg class="block h-2 w-full overflow-hidden rounded-full" viewBox="0 0 100 4" preserveAspectRatio="none" aria-hidden="true">
    <rect width="100" height="4" class="fill-(--ui-bg-accented)" />
    <rect v-if="must" :width="must" height="4" class="fill-crashr-500" />
    <rect v-if="nice" :x="must ? must + 1 : 0" :width="nice" height="4" class="fill-crashr-300" />
  </svg>
</template>
