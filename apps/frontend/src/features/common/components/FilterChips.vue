<script setup lang="ts" generic="T extends string | number">
import type { Choice, Size } from './kit'
import AppButton from './AppButton.vue'

/** A row of chips that filter a list, one pressed; each may show how many it keeps. */
withDefaults(defineProps<{ options: Choice<T>[], label: string, size?: Size }>(), { size: 'md' })
const model = defineModel<T>({ required: true })
</script>

<template>
  <div role="group" :aria-label="label" class="-mx-1 flex gap-1.5 overflow-x-auto px-1 pb-0.5">
    <AppButton
      v-for="option in options"
      :key="option.value"
      :kind="model === option.value ? 'inverted' : 'secondary'"
      :size="size"
      :icon="option.icon"
      :aria-pressed="model === option.value"
      class="flex-none rounded-full"
      :data-test="option.test"
      @click="model = option.value"
    >
      {{ option.label }}<span v-if="option.count !== undefined" class="opacity-60">{{ ` ${option.count}` }}</span>
    </AppButton>
  </div>
</template>
