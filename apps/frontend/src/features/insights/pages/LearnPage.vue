<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { areaLabel, t } from '@/features/common/i18n'

const route = useRoute()
/** The position the person came from, so the way back opens on it. */
const area = computed(() => (typeof route.query.area === 'string' ? route.query.area : ''))
</script>

<template>
  <div class="mx-auto flex w-full max-w-[1080px] flex-col gap-3.5">
    <div class="flex flex-col gap-1">
      <UButton :to="{ name: 'crashr-trends', query: area ? { area } : {} }" icon="i-lucide-arrow-left" :label="t.insights.backToTrends" variant="link" color="neutral" class="self-start px-0" />
      <h1 class="m-0 text-[28px] leading-tight font-extrabold tracking-tight">{{ t.insights.learnTitle }}</h1>
      <p class="m-0 text-[15px] leading-snug font-medium text-muted">
        <span v-if="area" class="font-bold text-toned">{{ `${areaLabel(area)} · ` }}</span>{{ t.insights.learnIntro }}
      </p>
    </div>
    <div class="flex flex-col items-center gap-2.5 rounded-[14px] border border-default bg-elevated px-[22px] py-10 text-center" data-test="coming-soon">
      <UIcon name="i-lucide-graduation-cap" class="size-9 text-crashr-400" />
      <h2 class="m-0 text-lg font-extrabold">{{ t.insights.comingSoon }}</h2>
      <p class="m-0 max-w-md text-[15px] leading-normal font-medium text-muted">{{ t.insights.comingSoonText }}</p>
    </div>
  </div>
</template>
