<script setup lang="ts">
import { t } from '@/features/common/i18n'
import type { Profile } from '../api/profile.schema'
import { cleanList } from '../api/profile.schema'
import { useProfileMutations } from '../composables/useProfile'
import { useSkillSuggestions } from '../composables/useSkillSuggestions'

const props = defineProps<{ profile: Profile }>()
const { setSkills } = useProfileMutations()
const { suggestions, dismiss } = useSkillSuggestions(() => props.profile)

function add(skill: string) {
  setSkills.mutate(cleanList([...props.profile.skills, skill]))
}
</script>

<template>
  <section v-if="suggestions.length" class="mt-4 flex flex-col gap-2" :aria-label="t.profile.skills.found.title">
    <h3 class="text-sm font-extrabold text-highlighted">
      {{ t.profile.skills.found.title }}
    </h3>
    <p class="text-sm text-muted">
      {{ t.profile.skills.found.intro }}
    </p>
    <ul class="flex flex-col gap-2">
      <li v-for="mention in suggestions" :key="mention.skill" class="flex flex-col gap-1 rounded-lg border border-default p-3">
        <span class="text-sm font-extrabold text-highlighted">{{ mention.skill }}</span>
        <q class="text-sm text-muted">{{ mention.text }}</q>
        <div class="flex gap-2">
          <UButton size="sm" :aria-label="t.profile.skills.found.add(mention.skill)" @click="add(mention.skill)">
            {{ t.profile.skills.found.addShort }}
          </UButton>
          <UButton size="sm" color="neutral" variant="ghost" :aria-label="t.profile.skills.found.dismiss(mention.skill)" @click="dismiss(mention.skill)">
            {{ t.profile.skills.found.notMine }}
          </UButton>
        </div>
      </li>
    </ul>
  </section>
</template>
