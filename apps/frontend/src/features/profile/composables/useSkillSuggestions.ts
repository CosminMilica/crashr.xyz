import { computed, ref, toValue, type MaybeRefOrGetter } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { jobsApi } from '@/features/jobs/api/jobsApi'
import { matchJob } from '@/features/jobs/match'
import type { Profile } from '../api/profile.schema'
import { bulletLine, matchingSkills } from '../skills'

const DISMISSED = 'crashr.skillSuggestions.dismissed'
const MAX_TEXTS = 400
const MAX_TEXT = 4000

/** The person's own words: their summary, the highlights and notes of each role and project, and their notes. */
export function profileTexts(profile: Profile): string[] {
  const entries = [...profile.experience, ...profile.projects]
  return [
    profile.about,
    ...entries.flatMap(entry => [...entry.bullets.map(bulletLine), ...(entry.notes ?? []).map(note => note.text)]),
    ...(profile.notes ?? []).map(note => note.text),
  ].map(text => text.trim().slice(0, MAX_TEXT)).filter(Boolean).slice(0, MAX_TEXTS)
}

function readDismissed(): string[] {
  try {
    const kept = JSON.parse(localStorage.getItem(DISMISSED) ?? '[]')
    return Array.isArray(kept) ? kept.filter(item => typeof item === 'string') : []
  }
  catch {
    return []
  }
}

/**
 * The skills the person's own texts name that their skills do not show yet, for them to add or set aside. Nothing is
 * added without them: a sentence can name a tool the person only mentioned.
 */
export function useSkillSuggestions(profile: MaybeRefOrGetter<Profile>) {
  const texts = computed(() => profileTexts(toValue(profile)))
  const found = useQuery({
    queryKey: computed(() => ['skill-mentions', texts.value]),
    queryFn: () => jobsApi.findSkills(texts.value),
    enabled: computed(() => texts.value.length > 0),
    staleTime: Infinity,
  })
  const dismissed = ref(readDismissed())
  const suggestions = computed(() => {
    const skills = matchingSkills(toValue(profile))
    const aside = new Set(dismissed.value.map(item => item.toLowerCase()))
    return (found.data.value?.mentions ?? []).filter(mention =>
      !aside.has(mention.skill.toLowerCase())
      && matchJob({ must_have: [mention.skill], nice_to_have: [] }, skills).matched.length === 0)
  })
  function dismiss(skill: string) {
    dismissed.value = [...dismissed.value, skill]
    try {
      localStorage.setItem(DISMISSED, JSON.stringify(dismissed.value))
    }
    catch {
      // Without storage the choice lasts until the page reloads.
    }
  }
  return { suggestions, dismiss }
}
