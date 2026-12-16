<script setup lang="ts">
import { computed } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import EmptyState from '@/features/common/components/EmptyState.vue'
import LoadState from '@/features/common/components/LoadState.vue'
import PageHeader from '@/features/common/components/PageHeader.vue'
import { t } from '@/features/common/i18n'
import { askedLine, skillGaps } from '../gaps'
import { useMarketGaps } from '../composables/useMarketGaps'
import { useTrackedJobs } from '../composables/useTrackedJobs'

const { tracked, skills, loading, error } = useTrackedJobs()
const market = useMarketGaps()
const total = computed(() => tracked.value.length)
const gaps = computed(() => skillGaps(tracked.value.map(entry => entry.job), skills.value))
const sections = computed(() => [
  { id: 'missing', title: t.value.applications.skillGapsPage.missing, items: gaps.value.missing },
  { id: 'close', title: t.value.applications.skillGapsPage.close, items: gaps.value.close },
].filter(section => section.items.length))
</script>

<template>
  <div class="flex w-full flex-col gap-3.5">
    <div class="flex flex-col gap-1">
      <AppButton kind="link" :to="{ name: 'crashr-saved' }" icon="i-lucide-arrow-left" :label="t.applications.skillGapsPage.back" class="self-start px-0" />
      <PageHeader :title="t.applications.skillGapsPage.title" :subtitle="t.applications.skillGapsPage.subtitle" />
    </div>

    <LoadState :loading="loading" :error="Boolean(error)" :error-title="t.applications.skillGapsPage.loadError" :error-description="t.applications.tryLater">
      <EmptyState v-if="!total" :message="t.applications.skillGapsPage.noJobs">
        <template #action>
          <AppButton kind="primary" :to="{ name: 'crashr-job-add', query: { from: 'saved' } }" icon="i-lucide-plus" :label="t.applications.addJob" size="lg" block />
        </template>
      </EmptyState>
      <EmptyState v-else-if="!sections.length" :message="t.applications.skillGapsPage.allCovered" />
      <template v-else>
        <section v-for="section in sections" :key="section.id" class="flex flex-col gap-2.5" :data-test="`gaps-${section.id}`">
          <h2 class="m-0 text-lg font-extrabold">{{ section.title }} <span class="text-muted">{{ section.items.length }}</span></h2>
          <ul class="grid grid-cols-1 gap-3 sm:grid-cols-2 min-[900px]:grid-cols-3">
            <AppCard v-for="gap in section.items" :key="gap.skill" as="li" padding="sm" class="flex flex-col gap-1.5">
              <h3 class="m-0 text-[17px] leading-tight font-extrabold">{{ gap.skill }}</h3>
              <p v-if="gap.via.length" class="m-0 text-sm font-medium text-toned">{{ t.applications.skillGapsPage.youKnow(gap.via.join(', '), gap.category) }}</p>
              <p class="m-0 text-[13px] font-medium text-muted">{{ askedLine(gap, total) }}</p>
              <ul class="m-0 flex flex-col gap-0.5 p-0">
                <li v-for="job in gap.jobs" :key="job.id" class="list-none text-[13px]">
                  <RouterLink :to="{ name: 'crashr-job', params: { id: job.id } }" class="font-semibold text-crashr-400 underline-offset-2 hover:underline">
                    {{ [job.title, job.company].filter(Boolean).join(' · ') }}
                  </RouterLink>
                </li>
              </ul>
            </AppCard>
          </ul>
        </section>
        <p class="m-0 text-sm font-medium text-muted">
          {{ t.applications.skillGapsPage.learnedBefore }}<RouterLink :to="{ name: 'crashr-profile-details' }" class="font-semibold text-crashr-400 underline">{{ t.applications.skillGapsPage.learnedLink }}</RouterLink>{{ t.applications.skillGapsPage.learnedAfter }}
        </p>
      </template>
    </LoadState>

    <section class="mt-2 flex flex-col gap-2.5" data-test="gaps-market">
      <div class="flex flex-col gap-1">
        <h2 class="m-0 text-lg font-extrabold">{{ t.applications.skillGapsPage.market }}</h2>
        <p class="m-0 text-sm font-medium text-muted">
          {{ t.applications.skillGapsPage.marketScope(market.summary.value) }}
          <RouterLink :to="{ name: 'crashr-jobs' }" class="font-semibold text-crashr-400 underline">{{ t.applications.skillGapsPage.changeFilters }}</RouterLink>
        </p>
      </div>
      <LoadState :loading="market.loading.value" :error="Boolean(market.error.value)" :error-title="t.applications.skillGapsPage.marketLoadError" :error-description="t.applications.tryLater" size="sm">
        <EmptyState v-if="!market.unlocks.value.length" :message="market.total.value ? t.applications.skillGapsPage.marketCovered : t.applications.skillGapsPage.marketNoJobs" />
        <ol v-else class="m-0 grid grid-cols-1 gap-3 p-0 sm:grid-cols-2 min-[900px]:grid-cols-3">
          <AppCard v-for="gap in market.unlocks.value" :key="gap.skill" as="li" padding="sm" class="flex list-none flex-col gap-1.5" data-test="unlock">
            <h3 class="m-0 text-[17px] leading-tight font-extrabold">{{ gap.skill }}</h3>
            <p class="m-0 text-sm font-semibold text-toned">{{ t.applications.skillGapsPage.mustIn(gap.must, market.total.value) }}</p>
            <p v-if="gap.unlocks" class="m-0 text-[13px] font-semibold text-crashr-400">{{ t.applications.skillGapsPage.unlocks(gap.unlocks) }}</p>
            <ul class="m-0 flex flex-col gap-0.5 p-0">
              <li v-for="job in gap.jobs" :key="job.id" class="list-none text-[13px]">
                <RouterLink :to="{ name: 'crashr-job', params: { id: job.id } }" class="font-semibold text-crashr-400 underline-offset-2 hover:underline">
                  {{ [job.title, job.company].filter(Boolean).join(' · ') }}
                </RouterLink>
              </li>
            </ul>
          </AppCard>
        </ol>
      </LoadState>
    </section>
  </div>
</template>
