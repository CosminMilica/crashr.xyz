<script setup lang="ts">
import AppCard from '@/features/common/components/AppCard.vue'
import { computed } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import { t } from '@/features/common/i18n'
import ProgressBar from '@/features/common/components/ProgressBar.vue'
import type { ReadyCv } from '../api/cv.schema'

const props = defineProps<{ ats: ReadyCv['ats'] }>()
/** The checks in the app's language: the service names each by its id. */
const checks = computed(() => props.ats.checks.map(check => ({ ...check, ...t.value.cv.ats.check(check), key: check.id || check.label })))
defineEmits<{ improve: [] }>()
</script>

<template>
  <AppCard as="section" tone="accented" padding="sm" class="flex flex-col gap-2.5" aria-labelledby="ats-title">
    <div class="flex items-baseline justify-between">
      <SectionLabel id="ats-title" tone="default">{{ t.cv.ats.title }}</SectionLabel>
      <span class="text-xl font-extrabold">{{ t.cv.ats.score(ats.passed, ats.total) }}</span>
    </div>
    <ProgressBar :value="Math.round((ats.passed / ats.total) * 100)" :label="t.cv.ats.title" />
    <ul class="flex flex-col gap-2.5">
      <li v-for="check in checks" :key="check.key" class="flex items-start gap-2.5">
        <span
          class="mt-px flex size-5 shrink-0 items-center justify-center rounded-full text-xs font-extrabold"
          :class="check.ok ? 'bg-crashr-600 text-white' : 'bg-ember-500 text-ink-950'"
        >
          <span aria-hidden="true">{{ check.ok ? '✓' : '!' }}</span>
          <span class="sr-only">{{ check.ok ? t.cv.ats.passed : t.cv.ats.toFix }}</span>
        </span>
        <span class="flex flex-col gap-px">
          <span class="text-[13px] leading-snug font-bold">{{ check.label }}</span>
          <span v-if="!check.ok && check.hint" class="text-xs leading-snug font-medium text-toned">{{ check.hint }}</span>
        </span>
      </li>
    </ul>
    <AppButton :label="t.cv.ats.improve" block class="bg-elevated" @click="$emit('improve')" />
  </AppCard>
</template>
