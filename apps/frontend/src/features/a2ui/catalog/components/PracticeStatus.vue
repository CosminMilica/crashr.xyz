<script setup lang="ts">
import { computed } from 'vue'
import AppAlert from '@/features/common/components/AppAlert.vue'
import { t } from '@/features/common/i18n'
import type { ComponentOf } from '../../protocol'

const props = defineProps<{ node: ComponentOf<'PracticeStatus'>, trail: string[] }>()
const reason = computed(() => {
  if (props.node.reason === 'off') return t.value.cv.practice.off
  const reasons = t.value.cv.authorship.reasons
  return reasons[props.node.reason as keyof typeof reasons] ?? reasons.claude_failed
})
</script>

<template>
  <div v-if="node.state === 'thinking'" role="status" aria-live="polite" class="flex flex-col gap-2" data-test="practice-thinking">
    <p class="m-0 text-sm font-semibold">{{ t.cv.practice.thinking }}</p>
    <USkeleton class="h-3 w-full" />
    <USkeleton class="h-3 w-11/12" />
    <USkeleton class="h-3 w-4/5" />
  </div>
  <AppAlert v-else :title="t.cv.practice.failed" :description="reason" tone="warning" data-test="practice-failed" />
</template>
