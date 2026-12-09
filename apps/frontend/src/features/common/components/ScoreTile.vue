<script setup lang="ts">
import { t } from '@/features/common/i18n'
import { formatFit } from '@/features/jobs/fit'

/** The fit score, 1.0 to 5.0; a tilde marks a rough guess. */
withDefaults(defineProps<{ fit: number, size?: 'sm' | 'md' | 'lg', label?: boolean, rough?: boolean }>(), { size: 'md', label: false, rough: false })
</script>

<template>
  <span
    class="flex shrink-0 flex-col items-center justify-center rounded-xl bg-crashr-900 font-extrabold text-crashr-200"
    :class="{ 'size-12 text-[15px]': size === 'sm', 'size-14 text-lg': size === 'md', 'size-16 text-lg': size === 'lg' }"
    :aria-label="t.jobs.fit.aria(formatFit(fit), rough)"
    data-test="fit"
  >
    <span aria-hidden="true" class="leading-none">{{ rough ? '~' : '' }}{{ formatFit(fit) }}</span>
    <span v-if="label" aria-hidden="true" class="mt-0.5 text-[10px] tracking-wider uppercase">{{ t.jobs.fit.label }}</span>
  </span>
</template>
