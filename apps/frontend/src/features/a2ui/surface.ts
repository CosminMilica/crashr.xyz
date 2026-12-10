import { inject, provide, type Component, type InjectionKey, type Ref } from 'vue'
import type { Processor } from './processor'
import type { ComponentAction, SurfaceComponent } from './protocol'

/** Each component name of a catalog and the Vue component that draws it; it gets the definition as `node`. */
export type Catalog = Partial<Record<SurfaceComponent['component'], Component>>

export interface SurfaceContext {
  processor: Processor
  catalog: Catalog
  /** True while an action is on its way or the agent is answering: buttons wait. */
  busy: Ref<boolean>
  act: (componentId: string, action: ComponentAction) => void
}

const key: InjectionKey<SurfaceContext> = Symbol('a2ui-surface')

export const provideSurface = (context: SurfaceContext) => provide(key, context)

export function useSurface(): SurfaceContext {
  const context = inject(key)
  if (!context) throw new Error('an A2UI component is drawn outside its surface')
  return context
}

/** How deep a tree may nest before the rest is not drawn: a guard against a cycle of ids. */
export const MAX_DEPTH = 24
