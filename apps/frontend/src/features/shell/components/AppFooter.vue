<script setup lang="ts">
import SectionLabel from '@/features/common/components/SectionLabel.vue'
import { computed } from 'vue'
import { t } from '@/features/common/i18n'
import CrashrLogo from './CrashrLogo.vue'

defineProps<{ footerClass: string }>()

const groups = computed(() => [
  {
    id: 'jobs',
    title: t.value.shell.footer.jobs,
    links: [
      { name: 'crashr-jobs', label: t.value.shell.menu.jobs },
      { name: 'crashr-saved', label: t.value.shell.menu.saved },
      { name: 'crashr-applications', label: t.value.shell.menu.applications },
    ],
  },
  {
    id: 'grow',
    title: t.value.shell.footer.grow,
    links: [
      { name: 'crashr-skills', label: t.value.shell.menu.skills },
      { name: 'crashr-trends', label: t.value.shell.menu.trends },
      { name: 'crashr-learn', label: t.value.shell.menu.learn },
    ],
  },
  {
    id: 'you',
    title: t.value.shell.footer.you,
    links: [
      { name: 'crashr-profile', label: t.value.shell.menu.profile },
      { name: 'crashr-preferences', label: t.value.shell.menu.preferences },
    ],
  },
])
const year = new Date().getFullYear()
</script>

<template>
  <footer :class="footerClass" data-test="app-footer">
    <div class="mx-auto flex w-full max-w-[1200px] flex-col gap-8">
      <div class="flex flex-wrap justify-between gap-x-12 gap-y-8">
        <div class="flex max-w-xs flex-col gap-2">
          <CrashrLogo />
          <p class="m-0 text-sm leading-relaxed font-medium text-muted">{{ t.shell.footer.about }}</p>
        </div>
        <nav :aria-label="t.shell.footer.label" class="grid grid-cols-2 gap-x-12 gap-y-6 sm:grid-cols-3">
          <div v-for="group in groups" :key="group.id" class="flex flex-col gap-2.5">
            <SectionLabel tone="dimmed">{{ group.title }}</SectionLabel>
            <ul class="m-0 flex list-none flex-col gap-2 p-0">
              <li v-for="link in group.links" :key="link.name">
                <RouterLink :to="{ name: link.name }" class="text-sm font-semibold text-muted hover:text-highlighted">{{ link.label }}</RouterLink>
              </li>
            </ul>
          </div>
        </nav>
      </div>
      <div class="flex flex-wrap items-center justify-between gap-2 border-t border-default pt-5 text-xs font-semibold text-dimmed">
        <span>© {{ year }} crashr.xyz</span>
        <span>{{ t.shell.footer.private }}</span>
      </div>
    </div>
  </footer>
</template>
