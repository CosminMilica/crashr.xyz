export interface TextPart {
  text: string
  hit: boolean
}

const escape = (value: string) => value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

/**
 * Splits text into the parts that are one of the keywords (case-insensitive, whole words only, the longest
 * keyword first so "SQL Server" wins over "SQL") and the rest.
 */
export function splitKeywords(text: string, keywords: string[]): TextPart[] {
  if (!keywords.length) return text ? [{ text, hit: false }] : []
  const longestFirst = [...keywords].sort((a, b) => b.length - a.length).map(escape).join('|')
  const pattern = new RegExp(`(?<![\\p{L}\\p{N}_+#])(${longestFirst})(?![\\p{L}\\p{N}_+#])`, 'giu')
  return text
    .split(pattern)
    .map((part, index) => ({ text: part, hit: index % 2 === 1 }))
    .filter(part => part.text !== '')
}

export function countKeywordHits(text: string, keywords: string[]): number {
  return splitKeywords(text, keywords).filter(part => part.hit).length
}
