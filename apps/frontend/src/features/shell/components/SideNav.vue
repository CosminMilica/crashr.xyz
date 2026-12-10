<script setup lang="ts">
import { computed } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { t } from '@/features/common/i18n'
import { useNavTabs } from '../tabs'
import AccountMenu from './AccountMenu.vue'
import CrashrLogo from './CrashrLogo.vue'

/**
 * The wide screen's navigation, docked on the left: the account and Add a job on top, the job search's pages under
 * them, the market's pages and the logo at the foot. Folded, it keeps the icons, with the names in tooltips.
 */
const props = defineProps<{ addJob: RouteLocationRaw, folded: boolean }>()
const emit = defineEmits<{ fold: [] }>()
const MARKET = ['trends', 'learn']
const tabs = useNavTabs()
const groups = computed(() => [
  { id: 'search', class: '', tabs: tabs.value.filter(tab => !MARKET.includes(String(tab.value))) },
  { id: 'market', class: 'mt-auto', tabs: tabs.value.filter(tab => MARKET.includes(String(tab.value))) },
])
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col gap-4 overflow-x-hidden overflow-y-auto px-3 pt-4 pb-5" data-shell="side-nav" :data-folded="props.folded">
    <div class="flex items-center gap-1" :class="props.folded ? 'flex-col-reverse gap-3' : ''">
      <AccountMenu :variant="props.folded ? 'rail' : 'side'" class="min-w-0" :class="props.folded ? '' : 'flex-1'" />
      <UTooltip :text="props.folded ? t.shell.showMenu : t.shell.hideMenu" :content="{ side: 'right' }">
        <UButton
          :icon="props.folded ? 'i-lucide-panel-left-open' : 'i-lucide-panel-left-close'"
          :aria-label="props.folded ? t.shell.showMenu : t.shell.hideMenu"
          :aria-expanded="!props.folded"
          color="neutral"
          variant="ghost"
          size="lg"
          data-shell="menu-toggle"
          @click="emit('fold')"
        />
      </UTooltip>
    </div>
    <UTooltip :text="t.shell.addJob" :disabled="!props.folded" :content="{ side: 'right' }">
      <UButton
        :to="addJob"
        icon="i-lucide-plus"
        :label="props.folded ? undefined : t.shell.addJob"
        :aria-label="props.folded ? t.shell.addJob : undefined"
        color="neutral"
        variant="outline"
        size="lg"
        block
      />
    </UTooltip>
    <nav :aria-label="t.shell.mainMenu" class="flex flex-1 flex-col">
      <div v-for="group in groups" :key="group.id" class="flex flex-col gap-1" :class="group.class">
        <UTooltip v-for="tab in group.tabs" :key="String(tab.value)" :text="String(tab.label)" :disabled="!props.folded" :content="{ side: 'right' }">
          <RouterLink
            :to="tab.to"
            :aria-current="tab.active ? 'page' : undefined"
            class="flex min-h-11 items-center gap-3 rounded-[10px] text-[15px] whitespace-nowrap"
            :class="[
              tab.active ? 'bg-accented font-extrabold text-highlighted' : 'font-bold text-muted hover:text-highlighted',
              props.folded ? 'justify-center px-0' : 'px-3.5',
            ]"
          >
            <span class="relative flex">
              <UIcon v-if="tab.icon" :name="tab.icon" class="size-[18px]" :class="tab.active ? 'text-crashr-400' : ''" />
              <span
                v-if="props.folded && tab.badge !== undefined"
                class="absolute -top-2 -right-3 flex h-4 min-w-4 items-center justify-center rounded-full px-1 text-[11px] font-extrabold"
                :class="tab.value === 'saved' ? 'bg-crashr-600 text-white' : 'bg-ink-700 text-ink-50'"
              >
                {{ tab.badge }}<span class="sr-only">{{ ` ${String(tab.label).toLowerCase()} ` }}</span>
              </span>
            </span>
            <span :class="props.folded ? 'sr-only' : 'flex-1'">{{ `${tab.label} ` }}</span>
            <span
              v-if="!props.folded && tab.badge !== undefined"
              class="flex h-5 min-w-5 items-center justify-center rounded-full px-1.5 text-xs font-extrabold"
              :class="tab.value === 'saved' ? 'bg-crashr-600 text-white' : 'bg-ink-700 text-ink-50'"
            >
              {{ tab.badge }}<span class="sr-only">{{ ` ${String(tab.label).toLowerCase()}` }}</span>
            </span>
          </RouterLink>
        </UTooltip>
      </div>
    </nav>
    <div :class="props.folded ? 'flex justify-center' : 'px-2'">
      <CrashrLogo :mark="props.folded" />
    </div>
  </div>
</template>
