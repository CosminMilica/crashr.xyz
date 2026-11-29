<script setup lang="ts">
import { computed } from 'vue'
import ToggleChip from '@/features/common/components/ToggleChip.vue'
import { t } from '@/features/common/i18n'
import { validRange } from '../posted'
import { useJobSearchStore } from '../stores/search'

const search = useJobSearchStore()
const error = computed(() => (validRange(search.postedFrom, search.postedTo) ? undefined : t.value.jobs.search.postedRangeError))
</script>

<template>
  <div role="group" :aria-label="t.jobs.search.postedLabel" class="flex flex-wrap gap-2" data-test="posted-filter">
    <ToggleChip v-for="option in search.postedOptions" :key="option.value" :label="option.label" :pressed="option.pressed" @toggle="search.posted = option.value" />
  </div>
  <div v-if="search.posted === 'custom'" class="flex w-full basis-full flex-col gap-2 sm:flex-row sm:items-start" data-test="posted-range">
    <UFormField :label="t.jobs.search.postedFrom" :ui="{ label: 'text-xs font-bold text-muted' }" class="sm:w-48">
      <UInput v-model="search.postedFrom" type="date" :max="search.postedTo || undefined" class="w-full" />
    </UFormField>
    <UFormField :label="t.jobs.search.postedTo" :error="error" :ui="{ label: 'text-xs font-bold text-muted' }" class="sm:w-48">
      <UInput v-model="search.postedTo" type="date" :min="search.postedFrom || undefined" class="w-full" />
    </UFormField>
  </div>
</template>
