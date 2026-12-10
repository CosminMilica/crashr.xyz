<script setup lang="ts">
import AppCard from '@/features/common/components/AppCard.vue'
import { computed } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import { t } from '@/features/common/i18n'
import ProgressBar from '@/features/common/components/ProgressBar.vue'
import SkillChip from '@/features/common/components/SkillChip.vue'
import type { ReadyCv } from '../api/cv.schema'

const props = defineProps<{ ats: ReadyCv['ats'] }>()
/** Checks that only inform: they always pass, so they stay out of the score. */
const INFO = new Set(['keywords_missing'])
/** The checks in the app's language: the service names each by its id. */
const checks = computed(() => props.ats.checks.map(check => ({
  ...check,
  ...t.value.cv.ats.check(check),
  key: check.id || check.label,
  info: INFO.has(check.id),
  itemsLabel: t.value.cv.ats.items[check.id] ?? '',
})))
const informing = computed(() => props.ats.checks.filter(check => INFO.has(check.id)))
const passed = computed(() => props.ats.passed - informing.value.filter(check => check.ok).length)
const total = computed(() => Math.max(1, props.ats.total - informing.value.length))
defineEmits<{ improve: [] }>()
</script>

<template>
  <AppCard as="section" tone="accented" padding="sm" class="flex flex-col gap-2.5" aria-labelledby="ats-title">
    <div class="flex items-baseline justify-between">
      <SectionLabel id="ats-title" tone="default">{{ t.cv.ats.title }}</SectionLabel>
      <span class="text-xl font-extrabold">{{ t.cv.ats.score(passed, total) }}</span>
    </div>
    <ProgressBar :value="Math.round((passed / total) * 100)" :label="t.cv.ats.title" />
    <ul class="flex flex-col gap-2.5">
      <li v-for="check in checks" :key="check.key" class="flex items-start gap-2.5" :data-check="check.key">
        <span
          class="mt-px flex size-5 shrink-0 items-center justify-center rounded-full text-xs font-extrabold"
          :class="check.info ? 'bg-elevated text-toned' : check.ok ? 'bg-crashr-600 text-white' : 'bg-ember-500 text-ink-950'"
        >
          <span aria-hidden="true">{{ check.info ? 'i' : check.ok ? '✓' : '!' }}</span>
          <span class="sr-only">{{ check.info ? t.cv.ats.info : check.ok ? t.cv.ats.passed : t.cv.ats.toFix }}</span>
        </span>
        <span class="flex flex-col gap-1">
          <span class="text-[13px] leading-snug font-bold">{{ check.label }}</span>
          <span v-if="check.items.length" class="flex flex-wrap items-center gap-1">
            <span v-if="check.itemsLabel" class="text-xs font-medium text-toned">{{ check.itemsLabel }}</span>
            <SkillChip
              v-for="item in check.items"
              :key="item"
              :skill="item"
              :kind="check.info ? 'missing' : 'plain'"
              size="sm"
            />
          </span>
          <span v-if="check.hint && (check.info ? check.items.length > 0 : !check.ok)" class="text-xs leading-snug font-medium text-toned">{{ check.hint }}</span>
        </span>
      </li>
    </ul>
    <AppButton :label="t.cv.ats.improve" block class="bg-elevated" @click="$emit('improve')" />
  </AppCard>
</template>
