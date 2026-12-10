<script setup lang="ts">
import { computed } from 'vue'
import AppBadge from '@/features/common/components/AppBadge.vue'
import AppButton from '@/features/common/components/AppButton.vue'
import { useApplicationMutations, useKeptJobs } from '@/features/applications/composables/useApplications'
import { t } from '@/features/common/i18n'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { DEFAULT_THRESHOLD, formatFit, suggestSkip } from '../fit'

/** The fit's reasons, and under the person's bar a skip suggestion they can overrule with Keep anyway. */
const props = defineProps<{ jobId: string, fit: number, reasons: string[] }>()
const profile = useProfileQuery()
const keptJobs = useKeptJobs()
const { keep, unkeep } = useApplicationMutations()

const threshold = computed(() => profile.data.value?.fit_threshold ?? DEFAULT_THRESHOLD)
const kept = computed(() => keptJobs.value.has(props.jobId))
const skip = computed(() => suggestSkip(props.fit, threshold.value, kept.value))
const why = computed(() => t.value.jobs.fit.skipWhy(formatFit(props.fit), formatFit(threshold.value)))
</script>

<template>
  <div class="flex flex-col gap-1">
    <span v-if="reasons.length" class="text-xs font-bold text-toned" data-test="fit-reasons">{{ reasons.join(' · ') }}</span>
    <div v-if="skip" class="flex flex-wrap items-center gap-2">
      <AppBadge tone="warning" variant="subtle" :label="t.jobs.fit.skip" :title="why" data-test="skip-badge" />
      <span class="sr-only">{{ why }}</span>
      <AppButton :label="t.jobs.fit.keep" kind="link" size="xs" data-test="keep" @click="keep.mutate({ jobId, fit })" />
    </div>
    <div v-else-if="kept && fit < threshold" class="flex flex-wrap items-center gap-2">
      <span class="text-xs font-semibold text-muted" data-test="kept">{{ t.jobs.fit.kept }}</span>
      <AppButton :label="t.jobs.fit.undoKeep" kind="link" size="xs" data-test="unkeep" @click="unkeep.mutate(jobId)" />
    </div>
    <span v-if="keep.isError.value" role="alert" class="text-xs font-semibold text-error">{{ t.jobs.fit.keepFailed }}</span>
  </div>
</template>
