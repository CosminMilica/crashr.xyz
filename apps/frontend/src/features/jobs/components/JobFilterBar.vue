<script setup lang="ts">
import { computed } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import ToggleChip from '@/features/common/components/ToggleChip.vue'
import { t } from '@/features/common/i18n'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { useLocationDraft } from '../composables/useLocationDraft'
import { marketNote } from '../match'
import { useJobSearchStore } from '../stores/search'
import type { CompanyOption } from '../companies'
import CompanyFilter from './CompanyFilter.vue'
import DomainFilter from './DomainFilter.vue'
import PostedFilter from './PostedFilter.vue'

defineProps<{ companies: CompanyOption[] }>()

/** The filters above the grid: every change shows its jobs at once. */
const search = useJobSearchStore()
const profile = useProfileQuery()
const location = useLocationDraft()
const note = computed(() => (profile.data.value ? marketNote(profile.data.value) : ''))
</script>

<template>
  <AppCard as="section" padding="sm" :aria-label="t.jobs.search.filters" class="flex flex-col gap-2.5" data-test="filter-bar">
    <div class="flex flex-col gap-2 md:flex-row">
      <UInput v-model="search.query" icon="i-lucide-search" :placeholder="t.jobs.search.whatPlaceholder" :aria-label="t.jobs.search.what" class="flex-1" />
      <UInput :model-value="location.draft.value" icon="i-lucide-map-pin" :placeholder="t.jobs.search.wherePlaceholder" :aria-label="t.jobs.search.where" class="md:w-56" @update:model-value="location.type" />
      <CompanyFilter :options="companies" class="w-full md:w-64" />
      <PostedFilter class="w-full md:w-52" />
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <div role="group" :aria-label="t.jobs.search.city" class="flex flex-wrap gap-2">
        <ToggleChip v-for="city in search.cityOptions" :key="city.label" :label="city.label" :pressed="city.pressed" @toggle="search.location = city.value" />
        <ToggleChip v-if="search.location.trim()" :label="t.jobs.search.includeRemote" :pressed="search.includeRemote" @toggle="search.includeRemote = !search.includeRemote" />
      </div>
      <span aria-hidden="true" class="mx-1 hidden h-5 w-px bg-(--ui-border) sm:block" />
      <div role="group" :aria-label="t.jobs.search.level" class="flex flex-wrap gap-2">
        <ToggleChip v-for="level in search.levelOptions" :key="level.value" :label="level.label" :pressed="level.pressed" @toggle="search.level = level.value" />
      </div>
      <span aria-hidden="true" class="mx-1 hidden h-5 w-px bg-(--ui-border) sm:block" />
      <ToggleChip :label="t.jobs.search.romanian" :pressed="search.romanian" data-test="romanian" @toggle="search.romanian = !search.romanian" />
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <div role="group" :aria-label="t.jobs.fit.filter" class="flex flex-wrap gap-2" data-test="fit-filter">
        <ToggleChip v-for="option in search.fitOptions" :key="option.value" :label="option.label" :pressed="option.pressed" @toggle="search.fitFloor = option.value" />
      </div>
      <span aria-hidden="true" class="mx-1 hidden h-5 w-px bg-(--ui-border) sm:block" />
      <div role="group" :aria-label="t.jobs.fit.sort" class="flex flex-wrap gap-2" data-test="fit-sort">
        <ToggleChip v-for="option in search.sortOptions" :key="option.value" :label="option.label" :pressed="option.pressed" @toggle="search.sort = option.value" />
      </div>
    </div>
    <DomainFilter />
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span v-if="note" class="text-xs font-semibold text-muted" data-test="market-note">
        {{ note }} <RouterLink :to="{ name: 'crashr-profile-details' }" class="underline">{{ t.jobs.search.changeInProfile }}</RouterLink>
      </span>
      <AppButton :label="t.jobs.search.reset" kind="link" size="sm" class="ms-auto" @click="search.reset()" />
    </div>
  </AppCard>
</template>
