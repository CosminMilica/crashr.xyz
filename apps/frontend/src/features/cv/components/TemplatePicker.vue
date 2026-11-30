<script setup lang="ts">
import { t } from '@/features/common/i18n'
import { CV_TEMPLATES, type CvTemplate } from '../api/cv.schema'

const template = defineModel<CvTemplate>({ required: true })
withDefaults(defineProps<{ size?: 'sm' | 'md' }>(), { size: 'md' })
const templates = Object.keys(CV_TEMPLATES) as CvTemplate[]
</script>

<template>
  <div class="flex gap-1.5 rounded-[10px] bg-accented p-1" role="group" :aria-label="t.cv.cvPage.template">
    <UButton
      v-for="name in templates"
      :key="name"
      :label="t.cv.cvPage.templates[name]"
      :aria-pressed="template === name"
      color="neutral"
      :size="size"
      :variant="template === name ? 'soft' : 'ghost'"
      class="flex-1 justify-center"
      :class="[template === name ? 'bg-ink-700' : '', size === 'md' ? 'text-[15px]' : 'text-[13px]']"
      @click="template = name"
    />
  </div>
</template>
