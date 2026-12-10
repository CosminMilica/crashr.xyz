<script setup lang="ts">
import { computed } from 'vue'
import AppButton from '@/features/common/components/AppButton.vue'
import { t } from '@/features/common/i18n'
import type { RoadmapNode } from '../learn/roadmap'

const props = defineProps<{ node: RoadmapNode, open: boolean, side: 'left' | 'right' }>()
const emit = defineEmits<{ toggle: [] }>()

const chip: Record<RoadmapNode['state'], string> = {
  known: 'border-teal-400 bg-teal-950 text-teal-50 font-extrabold',
  close: 'border-amber-500 bg-amber-950 text-amber-100',
  learn: 'border-crashr-700 bg-elevated text-toned',
  profile: 'border-dashed border-neutral-400 bg-transparent text-highlighted',
}
const share: Record<RoadmapNode['state'], string> = { known: 'text-teal-200', close: 'text-amber-300', learn: 'text-crashr-300', profile: 'text-muted' }
const icon: Record<RoadmapNode['state'], { name: string, color: string }> = {
  known: { name: 'i-lucide-check', color: 'text-teal-300' },
  close: { name: 'i-lucide-waves', color: 'text-amber-400' },
  learn: { name: 'i-lucide-circle', color: 'text-crashr-400' },
  profile: { name: 'i-lucide-plus', color: 'text-toned' },
}
const id = computed(() => `learn-${props.node.name.toLowerCase().replace(/[^a-z0-9]+/g, '-')}`)
const hint = computed(() => {
  if (props.node.state === 'close') return t.value.insights.closeVia(props.node.via.join(', '))
  return props.node.state === 'profile' ? t.value.insights.addToProfile : ''
})
const summary = computed(() => [t.value.insights.stateShort[props.node.state], props.node.share ? t.value.insights.inAds(props.node.share) : ''].filter(Boolean).join(' · '))
</script>

<template>
  <li class="relative">
    <button
      type="button"
      class="inline-flex min-h-10 cursor-pointer items-center gap-1.5 rounded-[10px] border-2 px-3 py-1.5 text-sm font-bold"
      :class="chip[node.state]"
      :aria-expanded="open"
      :aria-controls="id"
      data-test="roadmap-node"
      @click="emit('toggle')"
    >
      <UIcon :name="icon[node.state].name" class="size-3.5 shrink-0" :class="icon[node.state].color" />
      {{ node.name }}
      <span v-if="node.share" class="text-xs font-bold" :class="share[node.state]">{{ node.share }}%</span>
    </button>
    <div
      v-if="open"
      :id="id"
      role="region"
      :aria-label="t.insights.whereToLearn(node.name)"
      class="fixed inset-x-4 bottom-4 z-30 flex flex-col gap-2 rounded-xl border border-default bg-elevated p-2.5 pl-3 text-left shadow-xl min-[900px]:absolute min-[900px]:inset-x-auto min-[900px]:top-[calc(100%+8px)] min-[900px]:bottom-auto min-[900px]:z-20 min-[900px]:w-[280px]"
      :class="side === 'left' ? 'min-[900px]:left-0' : 'min-[900px]:right-0'"
      data-test="roadmap-card"
    >
      <div class="flex items-center justify-between gap-2">
        <span class="text-[13px] font-bold text-toned">{{ summary }}</span>
        <AppButton kind="ghost" icon="i-lucide-x" :aria-label="t.insights.closeCard" size="sm" @click="emit('toggle')" />
      </div>
      <span v-if="hint" class="text-[13px] leading-snug font-semibold text-amber-300">{{ hint }}</span>
      <ul v-if="node.sources.length" class="m-0 flex list-none flex-col gap-1 p-0">
        <li v-for="source in node.sources" :key="source.url">
          <a :href="source.url" target="_blank" rel="noopener noreferrer" class="flex min-h-10 items-center justify-between gap-2.5 rounded-lg bg-accented px-2.5 py-1.5 no-underline">
            <span class="text-sm leading-snug font-bold text-crashr-200">{{ source.label }}</span>
            <span class="shrink-0 text-[11px] font-extrabold text-muted">{{ t.insights.sourceKinds[source.kind] }}</span>
          </a>
        </li>
      </ul>
      <span v-else class="text-[13px] text-muted">{{ t.insights.noSources }}</span>
    </div>
  </li>
</template>
