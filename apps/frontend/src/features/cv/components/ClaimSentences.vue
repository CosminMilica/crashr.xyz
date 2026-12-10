<script setup lang="ts">
import AppButton from '@/features/common/components/AppButton.vue'
import { t } from '@/features/common/i18n'

/** Sentences Claude wrote for the person, each one they can refuse as something they cannot defend. */
defineProps<{ sentences: string[], busy?: boolean }>()
defineEmits<{ refuse: [sentence: string] }>()
</script>

<template>
  <ul class="m-0 flex list-none flex-col gap-1.5 p-0" data-test="claim-sentences">
    <li v-for="sentence in sentences" :key="sentence" class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5" data-test="claim-sentence">
      <span class="text-sm leading-relaxed font-medium">{{ sentence }}</span>
      <AppButton
        :label="t.cv.interview.refuse"
        :aria-label="t.cv.interview.refuseLabel(sentence)"
        kind="link"
        size="xs"
        :disabled="busy"
        @click="$emit('refuse', sentence)"
      />
    </li>
  </ul>
</template>
