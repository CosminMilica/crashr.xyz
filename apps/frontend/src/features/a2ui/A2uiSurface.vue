<script setup lang="ts">
import { toRef } from 'vue'
import AppAlert from '@/features/common/components/AppAlert.vue'
import { t } from '@/features/common/i18n'
import A2uiNode from './A2uiNode.vue'
import type { Processor } from './processor'
import type { ActionMessage } from './protocol'
import { provideSurface, type Catalog } from './surface'

/** An A2UI surface drawn from `root` with the components of `catalog`; a tap on a button comes out as `action`. */
const props = withDefaults(defineProps<{ processor: Processor, catalog: Catalog, busy?: boolean }>(), { busy: false })
const emit = defineEmits<{ action: [message: ActionMessage] }>()

provideSurface({
  processor: props.processor,
  catalog: props.catalog,
  busy: toRef(props, 'busy'),
  act: (componentId, action) => {
    const message = props.processor.action(componentId, action)
    if (message) emit('action', message)
  },
})
</script>

<template>
  <div class="flex flex-col gap-3" data-test="a2ui-surface">
    <A2uiNode v-if="processor.state.surfaceId" id="root" />
    <AppAlert v-if="processor.state.errors.length" :title="t.common.a2ui.dropped" tone="warning" data-test="a2ui-error" />
  </div>
</template>
