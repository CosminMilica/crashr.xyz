export interface Mark {
  text: string
  skill: boolean
}

const wordChar = /[\p{L}\p{N}]/u

function standsAlone(text: string, at: number, end: number): boolean {
  return !(at > 0 && wordChar.test(text[at - 1]!)) && !(end < text.length && wordChar.test(text[end]!))
}

/** The text cut into the skills it names, whole words only, and the rest; a name of two letters or less must match its case. */
export function skillMarks(text: string, skills: readonly string[]): Mark[] {
  const lower = text.toLowerCase()
  if (lower.length !== text.length) return [{ text, skill: false }]
  const spans: Array<[number, number]> = []
  const names = [...new Set(skills.map(skill => skill.trim()).filter(Boolean))].sort((a, b) => b.length - a.length)
  for (const name of names) {
    const haystack = name.length <= 2 ? text : lower
    const needle = name.length <= 2 ? name : name.toLowerCase()
    for (let at = haystack.indexOf(needle); at >= 0; at = haystack.indexOf(needle, at + 1)) {
      const end = at + needle.length
      if (standsAlone(text, at, end) && !spans.some(([start, stop]) => at < stop && end > start)) spans.push([at, end])
    }
  }
  spans.sort((a, b) => a[0] - b[0])
  const marks: Mark[] = []
  let from = 0
  for (const [start, stop] of spans) {
    if (start > from) marks.push({ text: text.slice(from, start), skill: false })
    marks.push({ text: text.slice(start, stop), skill: true })
    from = stop
  }
  if (from < text.length) marks.push({ text: text.slice(from), skill: false })
  return marks
}

/** Whether the text names one of the skills. */
export function namesSkill(text: string, skills: readonly string[]): boolean {
  return skillMarks(text, skills).some(mark => mark.skill)
}
