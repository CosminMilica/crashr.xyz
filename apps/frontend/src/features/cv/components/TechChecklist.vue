<script setup lang="ts">
import { computed } from 'vue'
import EmptyState from '@/features/common/components/EmptyState.vue'
import SectionCard from '@/features/common/components/SectionCard.vue'
import SkillChip from '@/features/common/components/SkillChip.vue'
import { t } from '@/features/common/i18n'
import type { Job } from '@/features/jobs/api/jobs.schema'
import type { Profile } from '@/features/profile/api/profile.schema'
import { matchingSkills } from '@/features/profile/skills'
import { techTopics } from '../interviewCard'

/** The ad's requirements to revise before a technical round, the missing ones first, each with the line of the ad that names it. */
const props = defineProps<{ job: Job, profile: Profile }>()
const topics = computed(() => techTopics(props.job, matchingSkills(props.profile)))
</script>

<template>
  <SectionCard :title="t.cv.tech.title" icon="i-lucide-list-checks" data-test="tech-checklist">
    <p class="m-0 text-sm font-medium text-muted">{{ t.cv.tech.intro }}</p>
    <ol v-if="topics.length" class="m-0 flex list-none flex-col gap-2.5 p-0">
      <li v-for="topic in topics" :key="topic.skill" class="flex flex-col gap-1" data-test="tech-topic">
        <SkillChip :skill="topic.skill" :kind="topic.kind" :hint="t.cv.tech.kinds[topic.kind]" icon size="sm" class="self-start" />
        <p class="m-0 text-[13px] font-medium" :class="topic.line ? 'text-toned' : 'text-dimmed'">{{ topic.line || t.cv.tech.noLine }}</p>
      </li>
    </ol>
    <EmptyState v-else :message="t.cv.tech.empty" size="sm" border="dashed" />
  </SectionCard>
</template>
