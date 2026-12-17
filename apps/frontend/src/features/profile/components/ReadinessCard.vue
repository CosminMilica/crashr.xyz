<script setup lang="ts">
import { computed } from 'vue'
import AppCard from '@/features/common/components/AppCard.vue'
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import { t } from '@/features/common/i18n'
import ProgressBar from '@/features/common/components/ProgressBar.vue'
import type { Profile } from '../api/profile.schema'
import { profileReadiness } from '../readiness'
import ProfilePhoto from './ProfilePhoto.vue'

/** The person and how ready their profile is, the actions under them; `side` fills the card's right half. */
const props = withDefaults(defineProps<{ profile: Profile, heading?: 'h1' | 'h2' }>(), { heading: 'h1' })
const readiness = computed(() => profileReadiness(props.profile))
</script>

<template>
  <AppCard class="flex flex-wrap items-center gap-x-8 gap-y-5">
    <div class="flex min-w-0 flex-[1_1_22rem] flex-col gap-3.5">
      <div class="flex flex-wrap items-center gap-x-8 gap-y-3">
        <div class="flex min-w-0 flex-[1_1_14rem] items-center gap-3.5">
          <ProfilePhoto :profile="profile" />
          <div class="flex min-w-0 flex-col gap-px">
            <component :is="heading" class="m-0 truncate text-[22px] leading-tight font-extrabold tracking-tight" data-test="profile-name">{{ profile.name.trim() || t.profile.readiness.yourProfile }}</component>
            <span class="truncate text-sm font-medium text-ink-300">{{ profile.headline || t.profile.readiness.addHeadline }}</span>
          </div>
        </div>
        <div class="flex min-w-0 flex-[1_1_14rem] flex-col gap-1.5" :class="$slots.side ? '' : 'min-[900px]:max-w-sm'">
          <div class="flex items-baseline justify-between gap-3">
            <SectionLabel as="span" tone="default">{{ t.profile.readiness.readyToTailor }}</SectionLabel>
            <span class="text-lg leading-none font-extrabold text-crashr-400" data-test="readiness-percent">{{ readiness.percent }}%</span>
          </div>
          <ProgressBar :value="readiness.percent" :label="t.profile.readiness.progress" />
          <span class="truncate text-[13px] leading-snug font-medium text-ink-300" :title="readiness.hint">{{ readiness.hint }}</span>
        </div>
      </div>
      <div v-if="$slots.actions" class="flex flex-wrap gap-2">
        <slot name="actions" />
      </div>
    </div>
    <div v-if="$slots.side" class="min-w-0 flex-[1_1_24rem] min-[1000px]:border-s min-[1000px]:border-default min-[1000px]:ps-8">
      <slot name="side" />
    </div>
  </AppCard>
</template>
