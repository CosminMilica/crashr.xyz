/** The basic catalog's `justify` and `align` of a Column or a Row, as flex classes. */
export const JUSTIFY = {
  start: 'justify-start', center: 'justify-center', end: 'justify-end', spaceBetween: 'justify-between',
  spaceAround: 'justify-around', spaceEvenly: 'justify-evenly', stretch: 'justify-stretch',
} as const

export const ALIGN = { start: 'items-start', center: 'items-center', end: 'items-end', stretch: 'items-stretch' } as const
