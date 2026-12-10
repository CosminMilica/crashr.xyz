/** The sizes and tones every component of the kit takes, so pages pick from one scale. */
export type Size = 'sm' | 'md' | 'lg'
export type Border = 'solid' | 'dashed' | 'none'
export type Tone = 'default' | 'accent' | 'success' | 'warning' | 'danger'

/** One option of a segmented control or a row of filter chips. */
export interface Choice<T extends string | number = string> {
  value: T
  label: string
  count?: number | string
  icon?: string
  /** Shows only the icon; the label is its accessible name. */
  iconOnly?: boolean
  /** Its `data-test`, for the page's tests. */
  test?: string
}

/** One column of a DataTable: `width` is a grid track; on a narrow table `narrow` hides it or gives it the full row. */
export interface Column {
  key: string
  label: string
  width: string
  narrow?: 'hide' | 'full'
  align?: 'start' | 'end'
}
