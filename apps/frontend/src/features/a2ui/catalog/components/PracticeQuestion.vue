<script setup lang="ts">
import { computed } from 'vue'
import AppBadge from '@/features/common/components/AppBadge.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import { t } from '@/features/common/i18n'
import type { ComponentOf } from '../../protocol'
import { useSurface } from '../../surface'

const props = defineProps<{ node: ComponentOf<'PracticeQuestion'>, trail: string[] }>()
const { processor } = useSurface()
const why = computed(() => processor.text(props.node.why))
</script>

<template>
  <AppCard padding="md" class="flex flex-col gap-2" data-test="practice-question">
    <div class="flex flex-wrap items-center gap-2">
      <SectionLabel as="p">{{ t.cv.practice.questionOf(node.number, node.total) }}</SectionLabel>
      <AppBadge v-if="node.source" :label="t.cv.interview.sourceLabels[node.source]" :tone="node.source === 'ad' ? 'accent' : 'neutral'" />
    </div>
    <h2 class="m-0 text-lg leading-snug font-extrabold">{{ processor.text(node.text) }}</h2>
    <p v-if="why" class="m-0 text-[13px] font-medium text-muted">
      <span class="font-bold">{{ t.cv.practice.why }}</span> {{ why }}
    </p>
  </AppCard>
</template>
