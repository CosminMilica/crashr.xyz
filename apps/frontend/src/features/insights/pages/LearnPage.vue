<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import AppButton from '@/features/common/components/AppButton.vue'
import AppCard from '@/features/common/components/AppCard.vue'
import PageHeader from '@/features/common/components/PageHeader.vue'
import { areaLabel, locale, t } from '@/features/common/i18n'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { matchingSkills } from '@/features/profile/skills'
import RoadmapNode from '../components/RoadmapNode.vue'
import { useInsightsQuery } from '../composables/useInsights'
import { roadmapOf } from '../learn/roadmap'
import { TRACKS, trackFor } from '../learn/tracks'

const route = useRoute()
/** The position the person came from, so the way back opens on it. */
const area = computed(() => (typeof route.query.area === 'string' ? route.query.area : ''))
const track = computed(() => trackFor(typeof route.query.track === 'string' ? route.query.track : '', area.value))
const title = (words: { en: string, ro: string }) => words[locale.value]

const profile = useProfileQuery()
const skills = computed(() => (profile.data.value ? matchingSkills(profile.data.value) : []))
const insights = useInsightsQuery(() => track.value.areas)
const roadmap = computed(() => roadmapOf(track.value, skills.value, insights.data.value?.skills ?? []))
const counts = computed(() => roadmap.value.counts)
const footnote = computed(() => {
  const from = insights.data.value ? t.value.insights.roadmapFrom(insights.data.value.open, track.value.areas.map(areaLabel).join(', ')) : ''
  return [from, `% = ${t.value.insights.shareOfAds}.`, t.value.insights.freeSources].filter(Boolean).join(' ')
})

/** The one item whose card is open, by name; picking it again closes it. */
const openItem = ref('')
watch(track, () => {
  openItem.value = ''
})
const toggle = (name: string) => {
  openItem.value = openItem.value === name ? '' : name
}
</script>

<template>
  <div class="flex w-full flex-col gap-5">
    <div class="flex flex-col gap-1">
      <AppButton v-if="area" kind="link" :to="{ name: 'crashr-trends', query: { area } }" icon="i-lucide-arrow-left" :label="t.insights.backToTrends" class="self-start px-0" />
      <PageHeader :title="t.insights.learnTitle">
        <template #subtitle>
          <span class="font-bold text-toned">{{ `${t.insights.roadmapTitle(title(track.title))} · ` }}</span>{{ title(track.intro) }}
        </template>
      </PageHeader>
    </div>

    <nav :aria-label="t.insights.roadmaps" class="flex flex-wrap gap-1.5" data-test="tracks">
      <RouterLink
        v-for="item in TRACKS"
        :key="item.id"
        :to="{ name: 'crashr-learn', query: { ...(area ? { area } : {}), track: item.id } }"
        :aria-current="item.id === track.id ? 'page' : undefined"
        class="inline-flex min-h-10 items-center rounded-[10px] border px-3.5 text-sm font-bold no-underline"
        :class="item.id === track.id ? 'border-crashr-400 bg-crashr-400 text-crashr-950' : 'border-default bg-elevated text-toned hover:text-highlighted'"
      >
        {{ title(item.title) }}
      </RouterLink>
    </nav>

    <AppCard as="section" class="flex flex-col gap-3" data-test="roadmap-summary">
      <div class="flex flex-wrap items-baseline gap-2.5">
        <span class="text-3xl font-extrabold">{{ t.insights.roadmapKnown(counts.known, roadmap.total) }}</span>
        <span class="text-[15px] font-semibold text-toned">{{ t.insights.roadmapKnownText }}</span>
      </div>
      <div role="img" :aria-label="t.insights.roadmapCounts(counts.known, counts.close, counts.learn, counts.profile)" class="flex h-3 overflow-hidden rounded-full bg-accented">
        <span class="bg-teal-400" :style="{ flex: `${counts.known} 1 0` }" />
        <span class="bg-amber-500" :style="{ flex: `${counts.close} 1 0` }" />
        <span class="bg-crashr-700" :style="{ flex: `${counts.learn} 1 0` }" />
        <span class="bg-neutral-500" :style="{ flex: `${counts.profile} 1 0` }" />
      </div>
      <ul class="m-0 flex list-none flex-wrap gap-x-4 gap-y-1.5 p-0 text-[13px] font-bold text-toned">
        <li class="flex items-center gap-1.5"><span class="size-3 rounded bg-teal-400" />{{ counts.known }} · {{ t.insights.states.known }}</li>
        <li class="flex items-center gap-1.5"><span class="size-3 rounded bg-amber-500" />{{ counts.close }} · {{ t.insights.states.close }}</li>
        <li class="flex items-center gap-1.5"><span class="size-3 rounded bg-crashr-700" />{{ counts.learn }} · {{ t.insights.states.learn }}</li>
        <li class="flex items-center gap-1.5"><span class="size-3 rounded border border-dashed border-neutral-400" />{{ counts.profile }} · {{ t.insights.states.profile }}</li>
      </ul>
      <p class="m-0 text-[13px] font-medium text-muted">{{ footnote }}</p>
    </AppCard>

    <ol class="m-0 flex list-none flex-col p-0" data-test="roadmap">
      <li v-for="(topic, index) in roadmap.topics" :key="topic.title.en" class="flex flex-wrap items-stretch">
        <div class="order-2 flex min-w-0 flex-[1_1_18rem] items-center py-2.5" :class="index % 2 ? 'min-[900px]:order-1 min-[900px]:justify-end' : 'min-[900px]:order-3'">
          <ul class="m-0 flex list-none flex-wrap gap-2 p-0" :class="index % 2 ? 'min-[900px]:justify-end' : ''">
            <RoadmapNode v-for="node in topic.nodes" :key="node.name" :node="node" :open="openItem === node.name" :side="index % 2 ? 'left' : 'right'" @toggle="toggle(node.name)" />
          </ul>
        </div>
        <div class="order-1 flex flex-[0_0_100%] flex-col items-center min-[900px]:order-2 min-[900px]:flex-[0_0_15.5rem]">
          <span aria-hidden="true" class="w-1 flex-[1_1_10px]" :class="index ? 'bg-neutral-700' : ''" />
          <div
            class="flex w-full flex-col gap-1.5 rounded-xl border-2 px-3.5 py-3 min-[900px]:w-[15.5rem]"
            :class="topic.known === topic.nodes.length ? 'border-teal-400 bg-teal-950' : 'border-crashr-400 bg-crashr-950'"
          >
            <div class="flex items-center justify-between gap-2">
              <h2 class="m-0 text-base font-extrabold">{{ title(topic.title) }}</h2>
              <UIcon v-if="topic.known === topic.nodes.length" name="i-lucide-check" class="size-4 text-teal-300" />
            </div>
            <div v-if="topic.known < topic.nodes.length" aria-hidden="true" class="flex h-1.5 overflow-hidden rounded-full bg-crashr-900">
              <span class="bg-teal-400" :style="{ width: `${(topic.known / topic.nodes.length) * 100}%` }" />
              <span class="bg-amber-500" :style="{ width: `${(topic.close / topic.nodes.length) * 100}%` }" />
            </div>
            <span class="text-[13px] font-bold text-toned">
              {{ topic.known === topic.nodes.length ? t.insights.allKnown(topic.nodes.length) : t.insights.knownOfTopic(topic.known, topic.nodes.length) }}
            </span>
          </div>
          <span aria-hidden="true" class="w-1 flex-[1_1_10px]" :class="index < roadmap.topics.length - 1 ? 'bg-neutral-700' : ''" />
        </div>
        <div v-if="index % 2" class="hidden min-[900px]:order-3 min-[900px]:block min-[900px]:flex-[1_1_18rem]" />
        <div v-else class="hidden min-[900px]:order-1 min-[900px]:block min-[900px]:flex-[1_1_18rem]" />
      </li>
    </ol>
  </div>
</template>
