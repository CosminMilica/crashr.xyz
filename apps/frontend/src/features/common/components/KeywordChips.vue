<script setup lang="ts">
import type { RelatedSkill } from '@/features/jobs/match'
import type { Size } from './kit'
import SkillChip from './SkillChip.vue'

withDefaults(defineProps<{ matched?: string[], related?: RelatedSkill[], missing?: string[], size?: Size }>(), {
  matched: () => [],
  related: () => [],
  missing: () => [],
  size: 'md',
})
</script>

<template>
  <ul class="m-0 flex flex-wrap gap-1.5 p-0">
    <SkillChip v-for="keyword in matched" :key="`m-${keyword}`" as="li" :skill="keyword" kind="have" :size="size" />
    <SkillChip
      v-for="item in related"
      :key="`r-${item.skill}`"
      as="li"
      :skill="item.skill"
      kind="close"
      :size="size"
      :hint="`${item.category}: you use ${item.via.join(', ')}`"
    />
    <SkillChip v-for="keyword in missing" :key="`x-${keyword}`" as="li" :skill="keyword" kind="missing" prefix="Missing: " :size="size" />
  </ul>
</template>
