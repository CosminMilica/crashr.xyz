<script setup lang="ts">
import AppButton from '@/features/common/components/AppButton.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import { t } from '@/features/common/i18n'

/** filtersLabel names the first way out: changing the filters (the default), or resetting them where the filters are in view. */
defineProps<{ filtersLabel?: string }>()
const emit = defineEmits<{ changeFilters: [], resetSkipped: [] }>()
</script>

<template>
  <AppCard padding="lg" class="mt-1 flex flex-col gap-2.5 py-7">
    <h2 class="m-0 text-2xl leading-tight font-extrabold tracking-tight">{{ t.jobs.caughtUp.title }}</h2>
    <p class="m-0 text-[15px] leading-normal font-medium text-muted">{{ t.jobs.caughtUp.text }}</p>
    <AppButton :label="filtersLabel ?? t.jobs.caughtUp.changeFilters" kind="primary" size="lg" block class="mt-1.5" @click="emit('changeFilters')" />
    <AppButton :label="t.jobs.caughtUp.bringBack" size="lg" block @click="emit('resetSkipped')" />
    <AppButton :to="{ name: 'crashr-saved' }" :label="t.jobs.caughtUp.seeSaved" kind="link" class="justify-center" />
  </AppCard>
</template>
