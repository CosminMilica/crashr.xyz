<script setup lang="ts">
import { computed } from 'vue'
import SegmentedControl from '@/features/common/components/SegmentedControl.vue'
import { t } from '@/features/common/i18n'
import { CV_TEMPLATES, type CvTemplate } from '../api/cv.schema'

const template = defineModel<CvTemplate>({ required: true })
withDefaults(defineProps<{ size?: 'sm' | 'md' }>(), { size: 'md' })
const options = computed(() => (Object.keys(CV_TEMPLATES) as CvTemplate[]).map(name => ({ value: name, label: t.value.cv.cvPage.templates[name] })))
</script>

<template>
  <SegmentedControl v-model="template" :options="options" :label="t.cv.cvPage.template" :size="size" block />
</template>
