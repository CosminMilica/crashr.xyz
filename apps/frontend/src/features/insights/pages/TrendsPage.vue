<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppBadge from '@/features/common/components/AppBadge.vue'
import AppButton from '@/features/common/components/AppButton.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import EmptyState from '@/features/common/components/EmptyState.vue'
import LoadState from '@/features/common/components/LoadState.vue'
import PageHeader from '@/features/common/components/PageHeader.vue'
import SectionCard from '@/features/common/components/SectionCard.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import StatTile from '@/features/common/components/StatTile.vue'
import { areaLabel, languageTag, t } from '@/features/common/i18n'
import { DOMAIN_AREAS } from '@/features/jobs/api/jobs.schema'
import { useJobSearchStore } from '@/features/jobs/stores/search'
import type { Domain } from '@/features/profile/api/profile.schema'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { matchingSkills } from '@/features/profile/skills'
import { levelSegments, modeSegments } from '../breakdown'
import ShareBar from '../components/ShareBar.vue'
import StackBar from '../components/StackBar.vue'
import JobTrends from '../components/JobTrends.vue'
import { useInsightsQuery } from '../composables/useInsights'
import { percent } from '../format'
import { defaultArea, domainOf, fieldAreas, learnNext, withCounts } from '../positions'
import { hasSkill, splitSkills } from '../practices'

const TOP_TOOLS = 15
/** The position that stands for the whole market. */
const ALL = 'all'

const route = useRoute()
const router = useRouter()
const search = useJobSearchStore()
const profile = useProfileQuery()
const market = useInsightsQuery([])
const skills = computed(() => (profile.data.value ? matchingSkills(profile.data.value) : []))
const domains = computed(() => profile.data.value?.domains ?? [])
const fields = computed(() => fieldAreas(domains.value))

const query = computed(() => [route.query.area].flat().find((area): area is string => typeof area === 'string' && Boolean(area)) ?? '')
const area = computed(() => (market.data.value && !profile.isPending.value
  ? defaultArea({ query: query.value, searchAreas: search.areas, fields: fields.value, areas: market.data.value.areas })
  : ''))
const isAll = computed(() => area.value === ALL)
const days = ref(90)
const position = useInsightsQuery(() => (isAll.value ? [] : [area.value]), { enabled: () => Boolean(area.value), days })
const name = computed(() => (isAll.value ? t.value.insights.allPositions : areaLabel(area.value)))

const showAllPicked = ref(false)
/** Every field's areas, when the person asks or the position is in a field they did not pick. */
const showAll = computed(() => showAllPicked.value || Boolean(area.value && !isAll.value && !fields.value.includes(area.value)))
const narrowed = computed(() => fields.value.length < fieldAreas([]).length)
const option = (item: { name: string, open: number }) => ({ label: `${areaLabel(item.name)} · ${item.open}`, value: item.name })
const options = computed(() => {
  const areas = market.data.value?.areas ?? []
  const all = [{ label: `${t.value.insights.allPositions} · ${number(total.value)}`, value: ALL, icon: 'i-lucide-globe' }]
  if (!showAll.value) return [all, withCounts(fields.value, areas).map(option)]
  return [all, ...(Object.keys(DOMAIN_AREAS) as Domain[]).map(domain => [
    { type: 'label' as const, label: t.value.common.domains[domain] },
    ...withCounts(DOMAIN_AREAS[domain], areas).map(option),
  ])]
})

const data = computed(() => position.data.value)
const number = (value: number) => value.toLocaleString(languageTag())
const total = computed(() => market.data.value?.open ?? 0)
const kpis = computed(() => (data.value
  ? [
      { id: 'open', label: t.value.insights.kpis.open, value: number(data.value.open), hint: '' },
      { id: 'new', label: t.value.insights.kpis.new, value: number(data.value.new_7d), hint: '' },
      { id: 'closed', label: t.value.insights.kpis.closed, value: number(data.value.closed_7d), hint: '' },
      isAll.value
        ? { id: 'positions', label: t.value.insights.positionsKpi, value: number(openPositions.value), hint: t.value.insights.positionsOf(openFields.value) }
        : { id: 'share', label: t.value.insights.kpis.share, value: `${percent(data.value.open / Math.max(1, total.value))}%`, hint: t.value.insights.shareOf(number(data.value.open), number(total.value)) },
    ]
  : []))
const openPositions = computed(() => (market.data.value?.areas ?? []).filter(item => item.open > 0).length)
const openFields = computed(() => (Object.keys(DOMAIN_AREAS) as Domain[])
  .filter(domain => withCounts(DOMAIN_AREAS[domain], market.data.value?.areas ?? []).some(item => item.open > 0)).length)
const split = computed(() => splitSkills(data.value?.skills ?? []))
const tools = computed(() => split.value.tools.slice(0, TOP_TOOLS).map(skill => ({ ...skill, have: hasSkill(skill.name, skills.value) })))
const have = computed(() => tools.value.filter(skill => skill.have).length)
const next = computed(() => learnNext(split.value.tools, skills.value))
const practices = computed(() => split.value.practices.map(skill => ({ ...skill, have: hasSkill(skill.name, skills.value) })))
/** The position's role families, then the jobs in none of them. */
const families = computed(() => {
  const roles = (data.value?.roles ?? []).map(role => ({ ...role, label: role.name, other: false }))
  const other = data.value?.roles_other ?? 0
  return roles.length && other ? [...roles, { name: '', label: t.value.insights.otherTitles, open: other, other: true }] : roles
})
const titles = computed(() => (families.value.length ? (data.value?.titles ?? []).slice(0, 5) : data.value?.titles ?? []))
const levels = computed(() => levelSegments(data.value?.levels ?? []))
const modes = computed(() => modeSegments(data.value?.work_modes ?? []))
const cities = computed(() => data.value?.cities ?? [])

const loading = computed(() => market.isPending.value || profile.isPending.value || (Boolean(area.value) && position.isPending.value))
const error = computed(() => market.isError.value || position.isError.value)
const empty = computed(() => Boolean(market.data.value && !market.data.value.open && !market.data.value.areas.some(item => item.open)))

function pick(next: string) {
  router.replace({ query: { ...route.query, area: next } })
}

/** Find jobs, filtered to this position. */
function findJobs() {
  if (isAll.value) {
    search.pickDomain('')
    search.areas = []
    search.stage = 'deck'
    router.push({ name: 'crashr-jobs' })
    return
  }
  search.pickDomain(domainOf(area.value))
  search.areas = [area.value]
  search.stage = 'deck'
  router.push({ name: 'crashr-jobs' })
}
</script>

<template>
  <div class="flex w-full flex-col gap-4">
    <PageHeader :title="t.insights.title" :subtitle="t.insights.subtitle" />

    <LoadState :loading="loading" :error="Boolean(error)" :error-title="t.insights.loadError" :error-description="t.insights.tryLater">
      <EmptyState v-if="empty || !area" :message="t.insights.empty" data-test="trends-empty" />
      <template v-else-if="data">
        <div class="flex flex-col gap-2 sm:flex-row sm:items-center sm:gap-4">
          <USelect
            :model-value="area"
            :items="options"
            :aria-label="t.insights.position"
            size="lg"
            class="w-full sm:w-80"
            data-test="position"
            @update:model-value="value => pick(String(value))"
          />
          <USwitch v-if="narrowed" :model-value="showAll" :disabled="showAll && !showAllPicked" :label="t.insights.showAllFields" @update:model-value="value => showAllPicked = Boolean(value)" />
        </div>

        <p v-if="isAll" class="-mt-2 m-0 text-sm font-medium text-muted" data-test="all-hint">{{ t.insights.allPositionsHint }}</p>

        <SectionCard :title="`${t.insights.jobTrends} · ${name}`" data-test="trend">
          <JobTrends v-model:days="days" :trend="data.trend" :postings="data.postings" />
        </SectionCard>

        <dl class="m-0 grid grid-cols-2 gap-2 sm:grid-cols-4 sm:gap-3" data-test="kpis">
          <StatTile v-for="kpi in kpis" :key="kpi.id" :value="kpi.value" :label="kpi.label" :hint="kpi.hint || undefined" :data-test="`kpi-${kpi.id}`" />
        </dl>

        <EmptyState v-if="!data.open" :message="t.insights.noJobs" size="md" data-test="position-empty" />
        <template v-else>
          <div class="flex flex-col gap-4 md:grid md:grid-cols-[minmax(0,1fr)_20rem] md:items-stretch">
            <div class="contents md:flex md:flex-col md:gap-4">
              <AppCard as="section" class="order-1 flex max-h-[30rem] flex-col gap-3 md:h-[27rem] md:max-h-none" data-test="skills-tools">
                <div class="flex shrink-0 flex-col gap-1">
                  <h2 class="m-0 text-lg font-extrabold">{{ isAll ? t.insights.skillsForAll : t.insights.skillsFor(name) }}</h2>
                  <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 text-xs font-semibold text-muted">
                    <span class="text-sm font-bold text-toned" data-test="have-of">{{ t.insights.haveOf(have, tools.length) }}</span>
                    <span class="flex items-center gap-3">
                      <span class="flex items-center gap-1.5"><span class="size-2.5 rounded-full bg-crashr-500" />{{ t.insights.mustHave }}</span>
                      <span class="flex items-center gap-1.5"><span class="size-2.5 rounded-full bg-crashr-300" />{{ t.insights.niceToHave }}</span>
                      <span class="font-semibold text-crashr-400">{{ t.insights.newLegend }}</span>
                    </span>
                  </div>
                </div>
                <ul class="m-0 -mr-2 flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto p-0 pr-2" tabindex="0" :aria-label="isAll ? t.insights.skillsForAll : t.insights.skillsFor(name)" data-test="skills-scroll">
                  <li
                    v-for="skill in tools"
                    :key="skill.name"
                    class="grid list-none grid-cols-[minmax(0,1fr)_4.5rem_6.5rem] items-center gap-x-3 sm:grid-cols-[minmax(0,11rem)_1fr_7rem]"
                    :title="t.insights.askedIn(skill.open, data.open)"
                    data-test="skill"
                  >
                    <span class="flex min-w-0 items-baseline gap-1.5">
                      <span class="max-w-full shrink-0 truncate text-sm font-bold">{{ skill.name }}</span>
                      <span class="shrink-0 text-xs font-semibold text-muted tabular-nums">{{ percent(skill.share) }}%</span>
                      <span v-if="skill.new_7d" class="min-w-0 truncate text-xs font-semibold whitespace-nowrap text-crashr-400 tabular-nums" data-test="new">+{{ number(skill.new_7d) }}</span>
                    </span>
                    <ShareBar :skill="skill" />
                    <span v-if="skill.have" class="flex items-center justify-end gap-1 text-xs font-bold text-success" data-test="have">
                      <UIcon name="i-lucide-circle-check" class="size-4 shrink-0" />{{ t.insights.youHaveIt }}
                    </span>
                    <span v-else class="flex items-center justify-end gap-1 text-xs font-semibold text-dimmed" data-test="missing">
                      <UIcon name="i-lucide-circle-dashed" class="size-4 shrink-0" />{{ t.insights.missing }}
                    </span>
                  </li>
                </ul>
              </AppCard>

              <SectionCard v-if="levels.length || modes.length || cities.length" :title="t.insights.levelLocation" class="order-3 md:flex-1" data-test="level-location">
                <div v-if="levels.length" class="flex flex-col gap-1.5" data-test="levels">
                  <SectionLabel as="h3">{{ t.insights.seniority }}</SectionLabel>
                  <StackBar :segments="levels" :label="t.insights.seniority" />
                </div>
                <div v-if="modes.length" class="flex flex-col gap-1.5" data-test="work-modes">
                  <SectionLabel as="h3">{{ t.insights.workMode }}</SectionLabel>
                  <StackBar :segments="modes" :label="t.insights.workMode" />
                </div>
                <div v-if="cities.length" class="flex flex-col gap-1.5" data-test="cities">
                  <SectionLabel as="h3">{{ t.insights.topCities }}</SectionLabel>
                  <ol class="m-0 grid grid-cols-1 gap-x-6 gap-y-1 p-0 sm:grid-cols-2">
                    <li v-for="city in cities" :key="city.name" class="flex list-none items-baseline justify-between gap-3 text-sm">
                      <span class="min-w-0 truncate font-semibold">{{ city.name }}</span>
                      <span class="font-bold text-toned tabular-nums">{{ number(city.open) }}</span>
                    </li>
                  </ol>
                </div>
              </SectionCard>
            </div>
            <div class="contents md:flex md:flex-col md:gap-4">
              <SectionCard :title="t.insights.learnNext" icon="i-lucide-sparkles" tone="accent" class="order-2" data-test="learn-next">
                <template v-if="next.length">
                  <p class="m-0 text-sm font-medium text-toned">{{ isAll ? t.insights.learnNextIntroAll : t.insights.learnNextIntro(name) }}</p>
                  <ol class="m-0 flex flex-col gap-1.5 p-0">
                    <li v-for="skill in next" :key="skill.name" class="flex list-none items-baseline justify-between gap-3">
                      <span class="text-[15px] font-extrabold">{{ skill.name }}</span>
                      <span class="text-xs font-semibold text-muted">{{ t.insights.askedIn(skill.open, data.open) }}</span>
                    </li>
                  </ol>
                </template>
                <p v-else class="m-0 text-sm font-medium text-toned">{{ isAll ? t.insights.allToolsAll : t.insights.allTools(name) }}</p>
                <AppButton v-if="!isAll" kind="primary" :to="{ name: 'crashr-learn', query: { area } }" :label="t.insights.learnCta" icon="i-lucide-graduation-cap" block data-test="learn" />
                <AppButton kind="link" :label="isAll ? t.insights.seeAllJobs : t.insights.seeJobs(name)" icon="i-lucide-search" class="self-center" data-test="see-jobs" @click="findJobs" />
              </SectionCard>

              <SectionCard v-if="data.roles.length || data.titles.length" :title="isAll ? t.insights.titlesAll : t.insights.rolesIn(name)" class="order-4 md:flex-1" data-test="roles">
                <div class="flex flex-1 flex-col gap-2.5" data-test="roles-list">
                  <ol v-if="families.length" class="m-0 flex flex-col gap-1.5 p-0" data-test="families">
                    <li v-for="role in families" :key="role.name" class="grid list-none grid-cols-[minmax(0,1fr)_4.5rem_2.5rem] items-center gap-3 text-sm">
                      <span class="min-w-0 truncate font-semibold" :class="role.other ? 'text-muted' : ''">{{ role.label }}</span>
                      <ShareBar :skill="{ share: role.open / Math.max(1, data.open), must: role.open, nice: 0, open: role.open }" />
                      <span class="text-right font-bold text-toned tabular-nums">{{ number(role.open) }}</span>
                    </li>
                  </ol>
                  <SectionLabel v-if="families.length && data.titles.length" as="h3" class="mt-1">{{ t.insights.commonTitles }}</SectionLabel>
                  <ol class="m-0 flex flex-col gap-1 p-0" data-test="titles">
                    <li v-for="role in titles" :key="role.name" class="flex list-none items-baseline justify-between gap-3" :class="families.length ? 'text-[13px] text-muted' : 'text-sm'">
                      <span class="min-w-0 truncate font-semibold">{{ role.name }}</span>
                      <span class="font-bold tabular-nums" :class="families.length ? '' : 'text-toned'">{{ number(role.open) }}</span>
                    </li>
                  </ol>
                </div>
              </SectionCard>
            </div>
          </div>

          <AppCard v-if="practices.length" as="section" class="flex flex-col gap-2.5" data-test="kinds-of-work">
            <SectionLabel>{{ t.insights.kindsOfWork }}</SectionLabel>
            <ul class="m-0 flex flex-wrap gap-1.5 p-0">
              <li v-for="skill in practices" :key="skill.name" class="list-none">
                <AppBadge
                  :label="`${skill.name} ${percent(skill.share)}%`"
                  :icon="skill.have ? 'i-lucide-check' : undefined"
                  :tone="skill.have ? 'success' : 'neutral'"
                  variant="outline"
                  size="md"
                />
              </li>
            </ul>
          </AppCard>
        </template>
      </template>
    </LoadState>
  </div>
</template>
