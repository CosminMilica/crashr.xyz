<script setup lang="ts">
import { t } from '@/features/common/i18n'
import { formatFit } from '@/features/jobs/fit'

/**
 * The fit score, 1.0 to 5.0; a tilde marks a rough guess, a dash a job not scored. `above` and `below` colour it
 * against the person's bar.
 */
withDefaults(defineProps<{
  fit: number | null
  size?: 'xs' | 'sm' | 'md' | 'lg'
  tone?: 'default' | 'above' | 'below'
  label?: boolean
  rough?: boolean
}>(), { size: 'md', tone: 'default', label: false, rough: false })

const SIZE = { xs: 'h-9 w-12 rounded-[10px] text-sm', sm: 'size-12 rounded-xl text-[15px]', md: 'size-14 rounded-xl text-lg', lg: 'size-16 rounded-xl text-lg' }
const TONE = { default: 'bg-crashr-900 text-crashr-200', above: 'bg-crashr-600 text-white', below: 'bg-accented text-toned' }
</script>

<template>
  <span
    class="flex shrink-0 flex-col items-center justify-center font-extrabold"
    :class="[SIZE[size], TONE[tone]]"
    :aria-label="fit === null ? t.jobs.fit.notScoredAria : t.jobs.fit.aria(formatFit(fit), rough)"
    :title="fit === null ? t.jobs.fit.notScored : undefined"
    data-test="fit"
  >
    <span aria-hidden="true" class="leading-none">{{ fit === null ? '—' : `${rough ? '~' : ''}${formatFit(fit)}` }}</span>
    <span v-if="label" aria-hidden="true" class="mt-0.5 text-[10px] tracking-wider uppercase">{{ t.jobs.fit.label }}</span>
  </span>
</template>
