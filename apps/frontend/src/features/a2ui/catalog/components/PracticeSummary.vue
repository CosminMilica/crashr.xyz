<script setup lang="ts">
import AppBadge from '@/features/common/components/AppBadge.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import { t } from '@/features/common/i18n'
import type { ComponentOf } from '../../protocol'
import { VERDICT_TONE } from './verdicts'

defineProps<{ node: ComponentOf<'PracticeSummary'>, trail: string[] }>()
</script>

<template>
  <AppCard padding="md" class="flex flex-col gap-3" data-test="practice-summary">
    <h2 class="m-0 text-base font-extrabold">{{ t.cv.practice.summary }}</h2>
    <ol class="m-0 flex list-none flex-col gap-2 p-0">
      <li v-for="item in node.items" :key="item.number" class="flex items-start justify-between gap-3" data-test="practice-summary-item">
        <span class="text-sm font-medium"><span class="font-bold text-muted">{{ item.number }}.</span> {{ item.text }}</span>
        <AppBadge :label="t.cv.practice.verdicts[item.verdict]" :tone="VERDICT_TONE[item.verdict]" variant="subtle" class="shrink-0" />
      </li>
    </ol>
  </AppCard>
</template>
