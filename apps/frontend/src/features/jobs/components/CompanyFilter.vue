<script setup lang="ts">
import { t } from '@/features/common/i18n'
import type { CompanyOption } from '../companies'
import { useJobSearchStore } from '../stores/search'

withDefaults(defineProps<{ options: CompanyOption[], size?: 'md' | 'lg' }>(), { size: 'md' })
const search = useJobSearchStore()
</script>

<template>
  <USelectMenu
    v-model="search.companies"
    :items="options"
    value-key="value"
    multiple
    :size="size"
    icon="i-lucide-building-2"
    :placeholder="t.jobs.search.anyCompany"
    :search-input="{ placeholder: t.jobs.search.searchCompanies }"
    :aria-label="t.jobs.search.company"
    data-test="company-filter"
  >
    <template #empty>{{ t.jobs.search.noCompany }}</template>
  </USelectMenu>
</template>
