<script setup lang="ts">
import AppCard from '@/features/common/components/AppCard.vue'
import { LOCALES, t, type Locale } from '@/features/common/i18n'

/** The app's languages as two cards; picking one is a radio choice. */
const model = defineModel<Locale>({ required: true })
</script>

<template>
  <div role="radiogroup" :aria-label="t.onboarding.languageGroup" class="grid grid-cols-1 gap-3 sm:grid-cols-2" data-test="language-picker">
    <AppCard
      v-for="language in LOCALES"
      :key="language"
      as="button"
      type="button"
      role="radio"
      :aria-checked="model === language"
      :lang="language"
      :selected="model === language"
      padding="lg"
      class="flex min-h-[148px] flex-col gap-3 text-left"
      @click="model = language"
    >
      <span class="flex items-center justify-between">
        <span class="flex size-11 items-center justify-center rounded-[12px] bg-accented text-[15px] font-extrabold tracking-wider uppercase">{{ language }}</span>
        <UIcon v-if="model === language" name="i-lucide-circle-check" class="size-6 text-crashr-400" />
      </span>
      <span class="text-[22px] font-extrabold text-highlighted">{{ t.common.languages[language] }}</span>
      <span class="text-[14px] leading-snug font-medium text-muted">{{ t.onboarding.languageHints[language] }}</span>
    </AppCard>
  </div>
</template>
