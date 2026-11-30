/** The languages a CV is written in (cvdoc.English, cvdoc.Romanian). */
export const CV_LANGUAGES = [{ id: 'en', label: 'English' }, { id: 'ro', label: 'Română' }] as const
export type CvLanguage = (typeof CV_LANGUAGES)[number]['id']

/** A CV's section titles in its language (cvdoc.HeadingsFor). */
export const HEADINGS: Record<CvLanguage, Record<'summary' | 'skills' | 'experience' | 'projects' | 'education' | 'certifications' | 'languages' | 'additional', string>> = {
  en: { summary: 'Summary', skills: 'Skills', experience: 'Experience', projects: 'Projects', education: 'Education', certifications: 'Certifications', languages: 'Languages', additional: 'Additional information' },
  ro: { summary: 'Profil', skills: 'Competențe', experience: 'Experiență profesională', projects: 'Proiecte', education: 'Educație', certifications: 'Certificări', languages: 'Limbi străine', additional: 'Informații suplimentare' },
}

const ROMANIAN = /[ăâîșțşţ]|\b(?:și|si|pentru|cu|în|din|care|experiență|experienta|cerințe|cerinte|responsabilități|oferim|ani|lucru)\b/gi
const ENGLISH = /\b(?:the|and|with|for|you|we|our|will|experience|requirements|responsibilities|years)\b/gi

/** The language an ad is written in, by which language's words it has more of; `undecided` when neither wins. */
export function adLanguage(text: string, undecided: CvLanguage = 'en'): CvLanguage {
  const romanian = text.match(ROMANIAN)?.length ?? 0
  const english = text.match(ENGLISH)?.length ?? 0
  return romanian === english ? undecided : romanian > english ? 'ro' : 'en'
}

/** A CV's sections in their usual order (cvdoc.Sections). */
export const SECTIONS = ['summary', 'skills', 'experience', 'projects', 'education', 'certifications', 'languages', 'additional'] as const
export type CvSection = typeof SECTIONS[number]

/** The order a CV's sections show in: the person's order of the known ones, each once, then the rest in their usual place (cvdoc.SectionOrder). */
export function sectionOrder(sections: readonly string[]): CvSection[] {
  const order: CvSection[] = []
  for (const name of [...sections, ...SECTIONS]) {
    if ((SECTIONS as readonly string[]).includes(name) && !order.includes(name as CvSection)) order.push(name as CvSection)
  }
  return order
}
