<script setup lang="ts">
import { t } from '@/features/common/i18n'
import { FIT_CAP, formatFit, type Fit } from '../fit'

/** Every part of the fit with its weight and value; the match part is the percentage Find jobs used to show. */
defineProps<{ fit: Fit, score: number }>()
const percent = (value: number) => `${Math.round(value * 100)}%`
</script>

<template>
  <details class="text-xs" data-test="fit-breakdown">
    <summary class="cursor-pointer font-bold text-muted">{{ t.jobs.fit.breakdown }}</summary>
    <ul class="mt-2 flex flex-col gap-1.5">
      <li v-for="part in fit.parts" :key="part.key" class="flex items-baseline justify-between gap-3" :data-test="`fit-part-${part.key}`">
        <span class="font-semibold">{{ t.jobs.fit.parts[part.key] }} <span class="text-muted">· {{ t.jobs.fit.weight(part.weight) }}</span></span>
        <span class="shrink-0 font-bold">{{ part.value === null ? '–' : part.key === 'match' ? `${score}%` : percent(part.value) }}</span>
      </li>
    </ul>
    <p v-if="fit.parts.some(part => part.value === null)" class="m-0 mt-1.5 text-muted">– {{ t.jobs.fit.notCounted }}</p>
    <p v-if="fit.fit === null" class="m-0 mt-1.5 font-semibold text-muted" data-test="fit-not-scored">{{ t.jobs.fit.notScored }}</p>
    <p v-else-if="fit.capped" class="m-0 mt-1.5 font-semibold text-warning" data-test="fit-capped">{{ t.jobs.fit.capped(formatFit(FIT_CAP)) }}</p>
  </details>
</template>
