<script setup lang="ts">
import { computed } from 'vue'
import AppBadge from '@/features/common/components/AppBadge.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import { t } from '@/features/common/i18n'
import type { ComponentOf } from '../../protocol'
import { VERDICT_TONE } from './verdicts'

const props = defineProps<{ node: ComponentOf<'AnswerFeedback'>, trail: string[] }>()
const lists = computed(() => (['landed', 'sharpen'] as const).filter(part => props.node[part].length))
</script>

<template>
  <AppCard padding="md" class="flex flex-col gap-3" data-test="practice-feedback">
    <div class="flex flex-wrap items-center gap-2">
      <SectionLabel as="h3">{{ t.cv.practice.feedback }}</SectionLabel>
      <AppBadge :label="t.cv.practice.verdicts[node.verdict]" :tone="VERDICT_TONE[node.verdict]" variant="subtle" data-test="practice-verdict" />
    </div>
    <section v-for="part in lists" :key="part" class="flex flex-col gap-1" :data-test="`practice-${part}`">
      <SectionLabel as="h4" size="sm" tone="dimmed">{{ t.cv.practice.parts[part] }}</SectionLabel>
      <ul class="m-0 flex flex-col gap-1 ps-5">
        <li v-for="sentence in node[part]" :key="sentence" class="text-sm leading-relaxed font-medium">{{ sentence }}</li>
      </ul>
    </section>
    <section v-if="node.stronger.length" class="flex flex-col gap-1" data-test="practice-stronger">
      <SectionLabel as="h4" size="sm" tone="dimmed">{{ t.cv.practice.parts.stronger }}</SectionLabel>
      <p class="m-0 text-sm leading-relaxed font-medium">{{ node.stronger.join(' ') }}</p>
    </section>
  </AppCard>
</template>
