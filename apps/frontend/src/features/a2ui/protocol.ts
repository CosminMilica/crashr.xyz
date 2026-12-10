import { z } from 'zod'

/** The A2UI version this app speaks (https://a2ui.org, v1.0); a message of any other version is dropped. */
export const A2UI_VERSION = '1.0'

/** The practice surface's catalog (docs/plans/2026-12-09-a2ui.md). */
export const PRACTICE_CATALOG = 'crashr.xyz:practice/v1'

const pathSchema = z.string().refine(value => value === '' || value.startsWith('/'), 'a JSON pointer')
const bindingSchema = z.object({ '@path': pathSchema })

/** A string, or the value at a path of the surface's data model. */
export const dynamicStringSchema = z.union([z.string(), bindingSchema])
export type DynamicString = z.infer<typeof dynamicStringSchema>
export type Binding = z.infer<typeof bindingSchema>

const contextValueSchema = z.union([z.string(), z.number(), z.boolean(), z.null(), bindingSchema])
const actionSchema = z.object({
  event: z.object({ name: z.string().min(1), context: z.record(z.string(), contextValueSchema).optional() }),
})
export type ComponentAction = z.infer<typeof actionSchema>

const id = z.string().min(1)
const children = z.array(id)
const verdictSchema = z.enum(['strong', 'solid', 'gap'])
const sentences = z.array(z.string())

export const componentSchema = z.discriminatedUnion('component', [
  z.object({ id, component: z.literal('Column'), children, justify: z.enum(['start', 'center', 'end', 'spaceBetween', 'spaceAround', 'spaceEvenly', 'stretch']).optional(), align: z.enum(['start', 'center', 'end', 'stretch']).optional() }),
  z.object({ id, component: z.literal('Row'), children, justify: z.enum(['start', 'center', 'end', 'spaceBetween', 'spaceAround', 'spaceEvenly', 'stretch']).optional(), align: z.enum(['start', 'center', 'end', 'stretch']).optional() }),
  z.object({ id, component: z.literal('Card'), child: id }),
  z.object({ id, component: z.literal('Text'), text: dynamicStringSchema, variant: z.enum(['body', 'caption']).optional() }),
  z.object({ id, component: z.literal('Divider') }),
  z.object({ id, component: z.literal('Button'), child: id, variant: z.enum(['default', 'primary', 'borderless']).optional(), action: actionSchema }),
  z.object({ id, component: z.literal('TextField'), label: dynamicStringSchema, value: bindingSchema, placeholder: dynamicStringSchema.optional(), variant: z.enum(['longText', 'shortText']).optional() }),
  z.object({ id, component: z.literal('PracticeQuestion'), number: z.number().int().min(1), total: z.number().int().min(1), text: dynamicStringSchema, why: dynamicStringSchema.optional(), source: z.enum(['ad', 'round']).optional() }),
  z.object({ id, component: z.literal('AnswerFeedback'), verdict: verdictSchema, landed: sentences, sharpen: sentences, stronger: sentences }),
  z.object({ id, component: z.literal('PracticeStatus'), state: z.enum(['thinking', 'failed']), reason: z.string().optional() }),
  z.object({ id, component: z.literal('PracticeSummary'), items: z.array(z.object({ number: z.number().int().min(1), text: z.string(), verdict: z.enum(['strong', 'solid', 'gap', 'skipped']) })) }),
])
export type SurfaceComponent = z.infer<typeof componentSchema>
export type ComponentOf<K extends SurfaceComponent['component']> = Extract<SurfaceComponent, { component: K }>

const version = z.literal(A2UI_VERSION)
const surfaceId = z.string().min(1)
const components = z.array(componentSchema).min(1)

/** The four messages a surface takes, restricted to the practice catalog. */
export const messageSchema = z.union([
  z.object({ version, createSurface: z.object({ surfaceId, catalogId: z.literal(PRACTICE_CATALOG), components: components.optional(), dataModel: z.record(z.string(), z.unknown()).optional(), sendDataModel: z.boolean().optional() }) }),
  z.object({ version, updateComponents: z.object({ surfaceId, components }) }),
  z.object({ version, updateDataModel: z.object({ surfaceId, path: pathSchema.optional(), value: z.unknown() }).refine(update => 'value' in update, 'a value, null to delete') }),
  z.object({ version, deleteSurface: z.object({ surfaceId }) }),
])
export type SurfaceMessage = z.infer<typeof messageSchema>

/** What the renderer sends back when the person taps a button. */
export const actionMessageSchema = z.object({
  version,
  action: z.object({
    name: z.string().min(1),
    surfaceId,
    sourceComponentId: id,
    timestamp: z.iso.datetime(),
    context: z.record(z.string(), z.unknown()),
  }),
})
export type ActionMessage = z.infer<typeof actionMessageSchema>
