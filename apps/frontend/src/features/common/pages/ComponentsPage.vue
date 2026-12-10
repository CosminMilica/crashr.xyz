<script setup lang="ts">
import { computed, ref } from 'vue'
import AppBadge from '../components/AppBadge.vue'
import AppButton, { type ButtonKind } from '../components/AppButton.vue'
import AppCard from '../components/AppCard.vue'
import BackButton from '../components/BackButton.vue'
import DataTable from '../components/DataTable.vue'
import EmptyState from '../components/EmptyState.vue'
import FilterChips from '../components/FilterChips.vue'
import KeywordChips from '../components/KeywordChips.vue'
import ListCard from '../components/ListCard.vue'
import LoadState from '../components/LoadState.vue'
import PageHeader from '../components/PageHeader.vue'
import ProgressBar from '../components/ProgressBar.vue'
import ScoreTile from '../components/ScoreTile.vue'
import SectionCard from '../components/SectionCard.vue'
import SectionLabel from '../components/SectionLabel.vue'
import SegmentedControl from '../components/SegmentedControl.vue'
import SkillChip from '../components/SkillChip.vue'
import StatTile from '../components/StatTile.vue'
import ToggleChip from '../components/ToggleChip.vue'
import type { Border, Size, Tone } from '../components/kit'
import { t } from '../i18n'

const SIZES: Size[] = ['sm', 'md', 'lg']
const BORDERS: Border[] = ['solid', 'dashed', 'none']
const TONES: Tone[] = ['default', 'accent', 'success', 'warning', 'danger']
const KINDS: ButtonKind[] = ['primary', 'accent', 'inverted', 'secondary', 'soft', 'ghost', 'link', 'warning', 'danger', 'danger-ghost']
const STATES = ['loading', 'error', 'loaded'] as const

const size = ref<Size>('md')
const border = ref<Border>('solid')
const tone = ref<Tone>('default')
const state = ref<(typeof STATES)[number]>('loaded')
const view = ref<'next' | 'all'>('next')
const stage = ref<'active' | 'applied' | 'closed'>('active')
const pressed = ref([true, false, false])

const words = computed(() => t.value.common.kit)
const sample = computed(() => words.value.sample)
const plain = <T extends string>(values: T[]) => values.map(value => ({ value, label: value }))
const badgeTone = computed(() => (tone.value === 'default' ? 'neutral' : tone.value))
const rows = computed(() => sample.value.rows.map((row, index) => ({ id: String(index), title: row, fit: [4.6, 3.8, 2.9][index] })))
const columns = computed(() => [
  { key: 'fit', label: t.value.applications.savedPage.columns.fit, width: '3rem' },
  { key: 'job', label: t.value.applications.savedPage.columns.job, width: 'minmax(0,1fr)' },
  { key: 'actions', label: '', width: 'auto', narrow: 'full' as const, align: 'end' as const },
])

/** Each component, the props it takes. */
const PROPS: Record<string, string> = {
  AppButton: 'label · kind · size · icon · trailing-icon · to · block · loading · disabled',
  AppBadge: 'label · tone · variant · size · icon',
  AppCard: 'as · to · padding · border · tone',
  SectionCard: 'title · icon · size · border · tone · #actions',
  ListCard: 'as · size',
  DataTable: 'columns · rows · row-key · label · size · row-test · #<column>',
  PageHeader: 'title · subtitle · back · size · #actions',
  SectionLabel: 'as · count · tone · size',
  SegmentedControl: 'v-model · options · label · mode · size · block',
  FilterChips: 'v-model · options · label · size',
  ToggleChip: 'label · pressed · size · @toggle',
  SkillChip: 'skill · kind · size · icon · count · prefix · hint',
  KeywordChips: 'matched · related · missing · size',
  ScoreTile: 'fit · size · tone · rough · label',
  StatTile: 'value · label · hint · layout · size · tone',
  ProgressBar: 'value · label · size · tone',
  EmptyState: 'message · title · icon · size · border · #action',
  LoadState: 'loading · error · error-title · error-description · retry-label · size',
  BackButton: 'fallback · label',
}
</script>

<template>
  <div class="flex w-full flex-col gap-5" data-test="components-page">
    <PageHeader :title="words.title" :subtitle="words.subtitle" />

    <AppCard as="section" padding="sm" class="sticky top-2 z-10 flex flex-wrap items-center gap-x-5 gap-y-2 px-4 shadow-lg" :aria-label="words.controls">
      <span class="flex items-center gap-2"><SectionLabel as="span">{{ words.size }}</SectionLabel><SegmentedControl v-model="size" :options="plain(SIZES)" :label="words.size" size="sm" data-test="control-size" /></span>
      <span class="flex items-center gap-2"><SectionLabel as="span">{{ words.border }}</SectionLabel><SegmentedControl v-model="border" :options="plain(BORDERS)" :label="words.border" size="sm" data-test="control-border" /></span>
      <span class="flex items-center gap-2"><SectionLabel as="span">{{ words.tone }}</SectionLabel><SegmentedControl v-model="tone" :options="plain(TONES)" :label="words.tone" size="sm" data-test="control-tone" /></span>
    </AppCard>

    <div class="grid grid-cols-1 gap-4 min-[1000px]:grid-cols-2">
      <SectionCard title="AppButton" :border="border" class="min-[1000px]:col-span-2" data-test="kit-AppButton">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.AppButton }}</code></template>
        <div class="flex flex-wrap items-center gap-2">
          <AppButton v-for="kind in KINDS" :key="kind" :label="kind" :kind="kind" :size="size" />
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <AppButton :label="sample.add" kind="primary" icon="i-lucide-plus" :size="size" />
          <AppButton :label="sample.more" trailing-icon="i-lucide-arrow-right" :size="size" />
          <AppButton icon="i-lucide-trash-2" :aria-label="t.common.actions.remove" kind="ghost" :size="size" />
          <AppButton :label="sample.saving" kind="primary" loading :size="size" />
          <AppButton :label="sample.action" disabled :size="size" />
        </div>
        <AppButton :label="sample.action" kind="primary" :size="size" block />
      </SectionCard>

      <SectionCard title="AppBadge" :border="border" data-test="kit-AppBadge">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.AppBadge }}</code></template>
        <div class="flex flex-wrap items-center gap-2">
          <AppBadge v-for="badge in ['neutral', 'accent', 'success', 'warning', 'danger'] as const" :key="badge" :label="badge" :tone="badge" :size="size" />
          <AppBadge :label="sample.badge" :tone="badgeTone" variant="outline" icon="i-lucide-archive" :size="size" />
        </div>
      </SectionCard>

      <SectionCard title="SectionLabel" :border="border" data-test="kit-SectionLabel">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.SectionLabel }}</code></template>
        <SectionLabel v-for="label in TONES" :key="label" as="span" :tone="label" :size="size" :count="label === 'default' ? 3 : undefined">{{ sample.label }} · {{ label }}</SectionLabel>
      </SectionCard>

      <SectionCard title="AppCard" :border="border" class="min-[1000px]:col-span-2" data-test="kit-AppCard">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.AppCard }}</code></template>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 min-[1000px]:grid-cols-3">
          <AppCard v-for="card in [...TONES, 'muted' as const]" :key="card" :tone="card" :border="border" :padding="size">
            <SectionLabel as="span">{{ card }}</SectionLabel>
            <p class="m-0 mt-1 text-sm font-medium text-toned">{{ sample.cardText }}</p>
          </AppCard>
        </div>
        <AppCard :to="{ name: 'crashr-components' }" :border="border" :padding="size" class="block">
          <p class="m-0 text-sm font-bold">{{ sample.linkCard }}</p>
        </AppCard>
      </SectionCard>

      <SectionCard title="SectionCard" :border="border" data-test="kit-SectionCard">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.SectionCard }}</code></template>
        <SectionCard :title="sample.cardTitle" icon="i-lucide-sparkles" :size="size" :border="border" :tone="tone">
          <template #actions><AppButton :label="sample.more" kind="link" size="sm" /></template>
          <p class="m-0 text-sm font-medium text-toned">{{ sample.cardText }}</p>
        </SectionCard>
      </SectionCard>

      <SectionCard title="ListCard" :border="border" data-test="kit-ListCard">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.ListCard }}</code></template>
        <ListCard :size="size">
          <li v-for="row in sample.rows" :key="row" class="flex items-center justify-between gap-3 text-sm font-semibold">
            {{ row }}<AppButton :label="sample.more" kind="ghost" size="sm" />
          </li>
        </ListCard>
      </SectionCard>

      <SectionCard title="DataTable" :border="border" class="min-[1000px]:col-span-2" data-test="kit-DataTable">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.DataTable }}</code></template>
        <DataTable :columns="columns" :rows="rows" :row-key="row => row.id" :label="sample.pageTitle" :size="size">
          <template #fit="{ row }"><ScoreTile :fit="row.fit" size="xs" :tone="row.fit >= 4 ? 'above' : 'below'" /></template>
          <template #job="{ row }"><span class="truncate text-sm font-extrabold">{{ row.title }}</span></template>
          <template #actions><AppButton :label="sample.action" size="sm" kind="primary" /></template>
        </DataTable>
      </SectionCard>

      <SectionCard title="PageHeader" :border="border" class="min-[1000px]:col-span-2" data-test="kit-PageHeader">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.PageHeader }}</code></template>
        <PageHeader :title="sample.pageTitle" :subtitle="sample.pageSubtitle" :size="size" :back="{ name: 'crashr-components' }" :back-label="t.common.actions.back">
          <template #actions><AppButton :label="sample.add" kind="primary" icon="i-lucide-plus" :size="size" /></template>
        </PageHeader>
      </SectionCard>

      <SectionCard title="SegmentedControl" :border="border" data-test="kit-SegmentedControl">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.SegmentedControl }}</code></template>
        <SegmentedControl v-model="view" mode="tabs" :options="[{ value: 'next', label: sample.views.next, count: 4 }, { value: 'all', label: sample.views.all, count: 12 }]" :label="sample.label" :size="size" />
        <SegmentedControl v-model="view" :options="[{ value: 'next', label: sample.views.next, icon: 'i-lucide-clock' }, { value: 'all', label: sample.views.all, icon: 'i-lucide-list' }]" :label="sample.label" :size="size" block />
      </SectionCard>

      <SectionCard title="FilterChips · ToggleChip" :border="border" data-test="kit-FilterChips">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.FilterChips }}</code></template>
        <FilterChips v-model="stage" :options="(['active', 'applied', 'closed'] as const).map((value, index) => ({ value, label: sample.stages[value], count: [7, 3, 2][index] }))" :label="sample.label" :size="size" />
        <div class="flex flex-wrap gap-2">
          <ToggleChip v-for="(chip, index) in sample.chips" :key="chip" :label="chip" :pressed="pressed[index]" :size="size" @toggle="pressed[index] = !pressed[index]" />
        </div>
      </SectionCard>

      <SectionCard title="SkillChip · KeywordChips" :border="border" data-test="kit-SkillChip">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.SkillChip }}</code></template>
        <div class="flex flex-wrap items-center gap-1.5">
          <SkillChip skill="Terraform" kind="have" icon :size="size" />
          <SkillChip skill="Kubernetes" kind="close" icon :size="size" :hint="sample.close" />
          <SkillChip skill="Snowflake" kind="missing" icon :size="size" :prefix="sample.missing" />
          <SkillChip skill="GraphQL" kind="missing" :size="size" count="3" />
          <SkillChip skill="Linux" :size="size" />
        </div>
        <KeywordChips :matched="['Docker', 'AWS']" :related="[{ skill: 'Argo CD', category: 'GitOps', via: ['Flux'] }]" :missing="['Go']" :size="size" />
      </SectionCard>

      <SectionCard title="ScoreTile · ProgressBar" :border="border" data-test="kit-ScoreTile">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.ScoreTile }}</code></template>
        <div class="flex flex-wrap items-center gap-3">
          <ScoreTile v-for="tile in ['xs', 'sm', 'md', 'lg'] as const" :key="tile" :fit="4.2" :size="tile" :label="tile !== 'xs'" />
          <ScoreTile :fit="4.6" size="xs" tone="above" />
          <ScoreTile :fit="2.9" size="xs" tone="below" rough />
          <ScoreTile :fit="null" size="xs" tone="below" />
        </div>
        <div class="flex flex-col gap-2">
          <ProgressBar v-for="bar in ['xs', 'sm', 'md'] as const" :key="bar" :value="72" :label="sample.progress" :size="bar" />
          <ProgressBar :value="40" :label="sample.progress" tone="muted" />
        </div>
      </SectionCard>

      <SectionCard title="StatTile" :border="border" data-test="kit-StatTile">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.StatTile }}</code></template>
        <dl class="m-0 grid grid-cols-2 gap-3">
          <StatTile :value="12" :label="sample.stat" :hint="sample.statHint" :size="size" :tone="tone" />
          <StatTile :value="5" :label="sample.stat" layout="row" :size="size" :tone="tone" />
        </dl>
      </SectionCard>

      <SectionCard title="EmptyState" :border="border" data-test="kit-EmptyState">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.EmptyState }}</code></template>
        <EmptyState :message="sample.empty" icon="i-lucide-bookmark" :size="size" :border="border">
          <template #action><AppButton :label="sample.add" icon="i-lucide-plus" kind="primary" :size="size" block /></template>
        </EmptyState>
      </SectionCard>

      <SectionCard title="LoadState" :border="border" data-test="kit-LoadState">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.LoadState }}</code></template>
        <SegmentedControl v-model="state" :options="STATES.map(value => ({ value, label: words.states[value] }))" :label="words.state" size="sm" />
        <LoadState :loading="state === 'loading'" :error="state === 'error'" :error-title="sample.errorTitle" :error-description="sample.errorDescription" :retry-label="t.common.actions.retry" :size="size" @retry="state = 'loaded'">
          <p class="m-0 text-sm font-medium text-toned">{{ sample.loaded }}</p>
        </LoadState>
      </SectionCard>

      <SectionCard title="BackButton" :border="border" data-test="kit-BackButton">
        <template #actions><code class="text-xs text-dimmed">{{ PROPS.BackButton }}</code></template>
        <BackButton :fallback="{ name: 'crashr-components' }" :label="t.common.actions.back" />
      </SectionCard>
    </div>
  </div>
</template>
