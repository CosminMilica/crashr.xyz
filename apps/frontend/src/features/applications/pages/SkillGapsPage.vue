<script setup lang="ts">
import { computed } from 'vue'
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
  <div class="mx-auto flex w-full max-w-[1080px] flex-col gap-3.5">
    <div class="flex flex-col gap-1">
      <UButton :to="{ name: 'crashr-saved' }" icon="i-lucide-arrow-left" :label="t.applications.skillGapsPage.back" variant="link" color="neutral" class="self-start px-0" />
      <h1 class="m-0 text-[28px] leading-tight font-extrabold tracking-tight">{{ t.applications.skillGapsPage.title }}</h1>
      <p class="m-0 text-[15px] leading-snug font-medium text-muted">{{ t.applications.skillGapsPage.subtitle }}</p>
    </div>

    <USkeleton v-if="loading" class="h-40 w-full rounded-[14px]" />
    <UAlert v-else-if="error" color="error" variant="subtle" :title="t.applications.skillGapsPage.loadError" :description="t.applications.tryLater" />
    <div v-else-if="!total" class="flex flex-col gap-2.5 rounded-[14px] border border-default bg-elevated p-[22px]">
      <p class="m-0 text-[15px] leading-normal font-medium text-muted">{{ t.applications.skillGapsPage.noJobs }}</p>
      <UButton :to="{ name: 'crashr-job-add', query: { from: 'saved' } }" icon="i-lucide-plus" :label="t.applications.addJob" size="lg" block class="justify-center" />
    </div>
    <p v-else-if="!sections.length" class="m-0 rounded-[14px] border border-default bg-elevated p-[22px] text-[15px] font-medium text-muted">
      {{ t.applications.skillGapsPage.allCovered }}
    </p>
    <template v-else>
      <section v-for="section in sections" :key="section.id" class="flex flex-col gap-2.5" :data-test="`gaps-${section.id}`">
        <h2 class="m-0 text-lg font-extrabold">{{ section.title }} <span class="text-muted">{{ section.items.length }}</span></h2>
        <ul class="grid grid-cols-1 gap-3 sm:grid-cols-2 min-[900px]:grid-cols-3">
          <li v-for="gap in section.items" :key="gap.skill" class="flex flex-col gap-1.5 rounded-[14px] border border-default bg-elevated p-3.5">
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
          </li>
        </ul>
      </section>
      <p class="m-0 text-sm font-medium text-muted">
        {{ t.applications.skillGapsPage.learnedBefore }}<RouterLink :to="{ name: 'crashr-profile' }" class="font-semibold text-crashr-400 underline">{{ t.applications.skillGapsPage.learnedLink }}</RouterLink>{{ t.applications.skillGapsPage.learnedAfter }}
      </p>
    </template>

    <section class="mt-2 flex flex-col gap-2.5" data-test="gaps-market">
      <div class="flex flex-col gap-1">
        <h2 class="m-0 text-lg font-extrabold">{{ t.applications.skillGapsPage.market }}</h2>
        <p class="m-0 text-sm font-medium text-muted">
          {{ t.applications.skillGapsPage.marketScope(market.summary.value) }}
          <RouterLink :to="{ name: 'crashr-jobs' }" class="font-semibold text-crashr-400 underline">{{ t.applications.skillGapsPage.changeFilters }}</RouterLink>
        </p>
      </div>
      <USkeleton v-if="market.loading.value" class="h-32 w-full rounded-[14px]" />
      <UAlert v-else-if="market.error.value" color="error" variant="subtle" :title="t.applications.skillGapsPage.marketLoadError" :description="t.applications.tryLater" />
      <p v-else-if="!market.unlocks.value.length" class="m-0 rounded-[14px] border border-default bg-elevated p-[22px] text-[15px] font-medium text-muted">
        {{ market.total.value ? t.applications.skillGapsPage.marketCovered : t.applications.skillGapsPage.marketNoJobs }}
      </p>
      <ol v-else class="m-0 grid grid-cols-1 gap-3 p-0 sm:grid-cols-2 min-[900px]:grid-cols-3">
        <li v-for="gap in market.unlocks.value" :key="gap.skill" class="flex list-none flex-col gap-1.5 rounded-[14px] border border-default bg-elevated p-3.5" data-test="unlock">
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
        </li>
      </ol>
    </section>
  </div>
</template>
