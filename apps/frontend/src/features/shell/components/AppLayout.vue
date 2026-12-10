<script setup lang="ts">
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useLocalStorage } from '@vueuse/core'
import AppButton from '@/features/common/components/AppButton.vue'
import HeaderSidebarShell from '@/shared/layouts/HeaderSidebarShell.vue'
import { provideMenuBadges } from '@/shared/application/menus'
import { locale, setLocale, t } from '@/features/common/i18n'
import { useApplicationsQuery } from '@/features/applications/composables/useApplications'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { useNavTabs } from '../tabs'
import AccountMenu from './AccountMenu.vue'
import AppFooter from './AppFooter.vue'
import BottomTabBar from './BottomTabBar.vue'
import CrashrLogo from './CrashrLogo.vue'
import SideNav from './SideNav.vue'

/**
 * The `app` layout: forge's header-sidebar shell with the menu in the shell's side panel, docked on the left in place
 * of the shell's own sidebar. From 900px the panel holds the menu and the header is hidden; below that the header
 * keeps the logo, Add a job and the avatar, and the menu is a bottom tab bar. Every page shares one width.
 */
const WIDE = '(min-width: 900px)'
const NEVER = 'not all'
const applications = useApplicationsQuery()
provideMenuBadges(computed(() => {
  const all = applications.data.value ?? []
  const saved = all.filter(application => application.status === 'saved').length
  return { saved: saved || undefined, applications: all.length - saved || undefined }
}))
const tabs = useNavTabs()

// The app speaks the person's language, and the browser tab's title follows a switch.
const profile = useProfileQuery()
watch(() => profile.data.value?.app_language, language => setLocale(language), { immediate: true })
const route = useRoute()
watch(locale, () => {
  const titled = [...route.matched].reverse().find(record => typeof record.meta.title === 'string' && record.meta.title)
  if (titled) document.title = titled.meta.title as string
})
// Folded, the menu keeps its icons: the layout sets the panel's width and leaves the shell's own fold (no width) unused.
const folded = useLocalStorage('crashr-menu-folded', false)
const aside = computed(() => ({
  defaultSize: 16,
  minSize: 16,
  maxSize: 16,
  resizable: false,
  ui: { root: ['order-0 border-s-0 border-e transition-[width] duration-200', folded.value ? 'w-[4.5rem]' : 'w-64'] },
}))
const addJob = computed(() => ({ name: 'crashr-job-add', query: tabs.value.some(tab => tab.active && tab.value === 'saved') ? { from: 'saved' } : {} }))
</script>

<template>
  <UTheme :ui="{ dashboardSidebarToggle: { base: 'hidden!' } }">
    <HeaderSidebarShell
      layout="app"
      :breakpoints="{ sidebar: NEVER, header: NEVER, aside: WIDE }"
      :header="{ spacing: 'gap-6 px-4 sm:px-8 min-[900px]:hidden', actions: 'gap-3' }"
      :aside="aside"
      :aside-button="false"
      :page="{
        main: 'flex-1 px-4 pt-4 pb-10 sm:px-8 min-[900px]:px-12 min-[900px]:pt-8 min-[900px]:pb-12',
        footer: 'border-t border-default px-4 pt-8 pb-28 sm:px-8 min-[900px]:px-12 min-[900px]:pb-8',
      }"
    >
      <template #logo>
        <CrashrLogo />
      </template>
      <div class="mx-auto w-full max-w-[1200px]">
        <RouterView />
      </div>
      <template #footer="{ footerClass }">
        <AppFooter :footer-class="footerClass" />
      </template>
      <template #actions>
        <AppButton kind="ghost" :to="addJob" icon="i-lucide-plus" :aria-label="t.shell.addJob" size="lg" />
        <AccountMenu />
      </template>
      <template #aside>
        <SideNav :add-job="addJob" :folded="folded" @fold="folded = !folded" />
      </template>
      <!-- An empty slot would bring back the shell's own toggle. -->
      <template #aside-toggle>
        <span class="hidden" />
      </template>
    </HeaderSidebarShell>
    <BottomTabBar class="min-[900px]:hidden" />
  </UTheme>
</template>
