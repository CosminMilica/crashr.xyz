<script setup lang="ts">
import { computed } from 'vue'
import type { DropdownMenuItem, NavigationMenuItem } from '@nuxt/ui'
import { dropdownMenu, useApplicationMenu } from '@/shared/application/menus'
import { t } from '@/features/common/i18n'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { initialsOf, profileReadiness } from '@/features/profile/readiness'
import { translated } from '../menu'

/**
 * `header`: the phone header's avatar. `side`: the side menu's account row, with the name and how complete the
 * profile is beside the avatar. `rail`: the folded side menu's avatar alone.
 */
const props = withDefaults(defineProps<{ variant?: 'header' | 'side' | 'rail' }>(), { variant: 'header' })

/**
 * The avatar in the header's corner: who you are, how complete the profile is, and the account menu's links in the
 * app's language, with Preferences after the configuration's first section.
 */
const account = useApplicationMenu('app', 'account')
const preferences = computed<NavigationMenuItem>(() => ({ label: t.value.shell.menu.preferences, icon: 'i-lucide-settings-2', to: { name: 'crashr-preferences' }, value: 'preferences' }))
const items = computed(() => dropdownMenu(account.value.map((section, index) => [...section.map(translated), ...(index === 0 ? [preferences.value] : [])])))

const profile = useProfileQuery()
const person = computed(() => profile.data.value)
const initials = computed(() => (person.value ? initialsOf(person.value.name) : ''))
const readiness = computed(() => (person.value ? profileReadiness(person.value).percent : 0))
const role = computed(() => [person.value?.headline, person.value?.city].filter(Boolean).join(' · '))
const menu = computed<DropdownMenuItem[][]>(() => [...(person.value ? [[{ type: 'label' as const, slot: 'person' as const }]] : []), ...items.value])
</script>

<template>
  <UDropdownMenu :items="menu" :content="props.variant === 'header' ? { align: 'end' } : { align: 'start', side: props.variant === 'rail' ? 'right' : 'bottom' }" :ui="{ content: 'w-72', item: 'min-h-11 text-[15px] font-bold' }">
    <button
      type="button"
      :aria-label="t.shell.account"
      class="flex min-h-11 items-center gap-2 text-toned"
      :class="{
        'rounded-full border border-default py-[3px] pr-2.5 pl-[3px] hover:border-accented': props.variant === 'header',
        'rounded-[10px] p-1.5 text-start hover:bg-elevated': props.variant === 'side',
        'justify-center rounded-full': props.variant === 'rail',
      }"
      data-test="account"
    >
      <span class="flex size-9 shrink-0 items-center justify-center rounded-full border-2 border-crashr-500 bg-crashr-900 text-sm font-extrabold text-crashr-200" data-test="account-avatar">
        <template v-if="initials">{{ initials }}</template>
        <UIcon v-else name="i-lucide-user" class="size-4" />
      </span>
      <span v-if="props.variant === 'side'" class="flex min-w-0 flex-1 flex-col">
        <span class="truncate text-[15px] font-extrabold text-highlighted">{{ person?.name || t.shell.yourProfile }}</span>
        <span class="truncate text-xs font-semibold text-muted">{{ t.shell.percentComplete(readiness) }}</span>
      </span>
      <UIcon v-if="props.variant !== 'rail'" name="i-lucide-chevron-down" class="size-4 shrink-0" />
    </button>
    <template #person>
      <span class="flex w-full flex-col gap-3 py-1 text-default">
        <span class="flex flex-col gap-0.5">
          <span class="text-[15px] font-extrabold text-highlighted">{{ person?.name || t.shell.yourProfile }}</span>
          <span v-if="role" class="text-[13px] font-semibold text-muted">{{ role }}</span>
        </span>
        <span class="flex flex-col gap-1.5">
          <span class="flex justify-between text-xs font-bold text-muted">
            <span>{{ t.shell.profileComplete }}</span>
            <span class="text-crashr-200" data-test="account-readiness">{{ readiness }}%</span>
          </span>
          <span class="h-1.5 rounded-full bg-accented">
            <span class="block h-1.5 rounded-full bg-crashr-500" :style="{ width: `${readiness}%` }" />
          </span>
        </span>
      </span>
    </template>
  </UDropdownMenu>
</template>
