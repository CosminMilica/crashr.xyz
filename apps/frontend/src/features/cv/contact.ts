/** A CV's contact lines and links as the fields the editor shows. */
export interface CvContact {
  email: string
  phone: string
  place: string
  github: string
  linkedin: string
  website: string
}

const PHONE = /^\+?[\d\s().-]{6,}$/

/** Reads a CV's contact lines (email, phone, place) and links into fields; a line that fits none is left out. */
export function contactOf(contact: string[], links: string[]): CvContact {
  const rest = [...contact]
  const take = (test: (line: string) => boolean) => {
    const at = rest.findIndex(test)
    return at < 0 ? '' : rest.splice(at, 1)[0]!
  }
  const email = take(line => line.includes('@'))
  const phone = take(line => PHONE.test(line))
  const others = [...links]
  const link = (test: (line: string) => boolean) => {
    const at = others.findIndex(test)
    return at < 0 ? '' : others.splice(at, 1)[0]!
  }
  const github = link(line => /github\./i.test(line))
  const linkedin = link(line => /linkedin\./i.test(line))
  return { email, phone, place: rest[0] ?? '', github, linkedin, website: others[0] ?? '' }
}

/** The fields back as the CV's contact lines and links, in the order the CV prints them. */
export function linesOf(fields: CvContact) {
  const kept = (values: string[]) => values.map(value => value.trim()).filter(Boolean)
  return { contact: kept([fields.email, fields.phone, fields.place]), links: kept([fields.github, fields.linkedin, fields.website]) }
}
