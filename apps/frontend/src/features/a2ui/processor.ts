import { reactive } from 'vue'
import { A2UI_VERSION, messageSchema, type ActionMessage, type ComponentAction, type DynamicString, type SurfaceComponent } from './protocol'

/** The path the renderer fills from the app's own words; the server never writes under it. */
export const LABELS_PATH = '/labels'

type Model = Record<string, unknown>

export interface SurfaceState {
  surfaceId: string | null
  components: Record<string, SurfaceComponent>
  data: Model
  /** Why each dropped message was dropped, in order. */
  errors: string[]
  lastSeq: number
}

const isObject = (value: unknown): value is Model => typeof value === 'object' && value !== null && !Array.isArray(value)

/** A JSON pointer (RFC 6901) as its keys; '' and '/' both name the whole model. */
export function pointer(path: string): string[] {
  if (path === '' || path === '/') return []
  return path.slice(1).split('/').map(key => key.replaceAll('~1', '/').replaceAll('~0', '~'))
}

export function readAt(model: unknown, path: string): unknown {
  let at: unknown = model
  for (const key of pointer(path)) {
    if (Array.isArray(at)) at = at[Number(key)]
    else if (isObject(at)) at = at[key]
    else return undefined
  }
  return at
}

/** Sets the value at `path`, making the objects on the way; null deletes the key. False when the path cannot hold it. */
export function writeAt(model: Model, path: string, value: unknown): boolean {
  const keys = pointer(path)
  const last = keys.pop()
  if (last === undefined) return false
  let at: Model = model
  for (const key of keys) {
    if (!isObject(at[key])) at[key] = {}
    at = at[key] as Model
  }
  if (value === null) delete at[last]
  else at[last] = value
  return true
}

const underLabels = (path: string) => path === LABELS_PATH || path.startsWith(`${LABELS_PATH}/`)

/**
 * One A2UI surface: the messages applied in order, the components by id, the data model and the messages dropped.
 * `labels` are the app's words for the server's `/labels/...` bindings, read live so they follow the app's language.
 */
export function createProcessor(labels: () => Record<string, string>) {
  const state = reactive<SurfaceState>({ surfaceId: null, components: {}, data: {}, errors: [], lastSeq: 0 })

  const drop = (reason: string) => {
    state.errors.push(reason)
    return false
  }

  function read(path: string): unknown {
    return underLabels(path) ? readAt({ labels: labels() }, path) : readAt(state.data, path)
  }

  /** The person's own change, such as typing in a field; `/labels` stays the app's. */
  function write(path: string, value: unknown) {
    if (!underLabels(path)) writeAt(state.data, path, value)
  }

  function text(value: DynamicString | undefined): string {
    if (value === undefined) return ''
    if (typeof value === 'string') return value
    const found = read(value['@path'])
    return typeof found === 'string' || typeof found === 'number' ? String(found) : ''
  }

  function apply(raw: unknown): boolean {
    const parsed = messageSchema.safeParse(raw)
    if (!parsed.success) {
      const version = isObject(raw) ? raw.version : undefined
      return drop(version !== A2UI_VERSION ? `version ${String(version)}` : parsed.error.issues[0]?.message ?? 'invalid')
    }
    const message = parsed.data
    if ('createSurface' in message) {
      const created = message.createSurface
      state.surfaceId = created.surfaceId
      state.components = {}
      state.data = structuredClone(created.dataModel ?? {})
      delete state.data.labels
      created.components?.forEach((component) => { state.components[component.id] = component })
      return true
    }
    const target = 'updateComponents' in message ? message.updateComponents.surfaceId
      : 'updateDataModel' in message ? message.updateDataModel.surfaceId : message.deleteSurface.surfaceId
    if (target !== state.surfaceId) return drop(`surface ${target}`)
    if ('updateComponents' in message) {
      message.updateComponents.components.forEach((component) => { state.components[component.id] = component })
      return true
    }
    if ('deleteSurface' in message) {
      state.surfaceId = null
      state.components = {}
      state.data = {}
      return true
    }
    const { path = '/', value } = message.updateDataModel
    if (underLabels(path)) return drop(`path ${path}`)
    if (pointer(path).length === 0) {
      if (!isObject(value)) return drop('a data model is an object')
      state.data = structuredClone(value)
      delete state.data.labels
      return true
    }
    return writeAt(state.data, path, structuredClone(value))
  }

  /** Applies the messages after the last one applied, in their order. */
  function applyAll(list: { seq: number, message: unknown }[]) {
    ;[...list].sort((a, b) => a.seq - b.seq).forEach(({ seq, message }) => {
      if (seq <= state.lastSeq) return
      apply(message)
      state.lastSeq = seq
    })
  }

  /** The message a tap on `componentId` sends, its context read from the data model now. */
  function action(componentId: string, { event }: ComponentAction, now = new Date()): ActionMessage | null {
    if (!state.surfaceId) return null
    const context = Object.fromEntries(Object.entries(event.context ?? {}).map(([key, value]) =>
      [key, isObject(value) && '@path' in value ? read(String(value['@path'])) ?? null : value]))
    return { version: A2UI_VERSION, action: { name: event.name, surfaceId: state.surfaceId, sourceComponentId: componentId, timestamp: now.toISOString(), context } }
  }

  return { state, apply, applyAll, read, write, text, action }
}

export type Processor = ReturnType<typeof createProcessor>
