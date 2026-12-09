import type { InterviewPrep } from '@/features/cv/api/cv.schema'
import type { Job } from '@/features/jobs/api/jobs.schema'
import type { Profile } from '@/features/profile/api/profile.schema'
import { bulletLine, matchingSkills } from '@/features/profile/skills'

type Content = Pick<InterviewPrep, 'questions' | 'stories' | 'ask' | 'missing' | 'sources'>

const WORDS = {
  en: {
    role: (title: string) => `What draws you to the ${title} role?`,
    technical: (skill: string) => `How have you used ${skill} in your work?`,
    gap: (skill: string) => `Have you worked with ${skill}?`,
    behavioral: 'Tell us about a time something broke in production. What did you do?',
    asks: (skill: string) => `The ad asks for ${skill}.`,
    lacks: 'The ad asks for it, and your profile does not show it.',
    common: 'Most interviews ask about a hard moment at work.',
    hint: 'A time you fixed an outage or a failed release: what happened, what you did, how it ended.',
    ask: 'What would the first three months in this role look like?',
  },
  ro: {
    role: (title: string) => `Ce te atrage la rolul de ${title}?`,
    technical: (skill: string) => `Cum ai folosit ${skill} în munca ta?`,
    gap: (skill: string) => `Ai lucrat cu ${skill}?`,
    behavioral: 'Povestește-ne despre o dată când ceva s-a stricat în producție. Ce ai făcut?',
    asks: (skill: string) => `Anunțul cere ${skill}.`,
    lacks: 'Anunțul o cere, iar profilul tău nu o arată.',
    common: 'Majoritatea interviurilor întreabă despre un moment greu la muncă.',
    hint: 'O dată când ai rezolvat o pană sau o lansare eșuată: ce s-a întâmplat, ce ai făcut, cum s-a terminat.',
    ask: 'Cum ar arăta primele trei luni în acest rol?',
  },
}

/**
 * The interview prep the in-memory cv service writes in place of Claude: built only from the profile's first role
 * and the job's requirements, with the same shape and the same missing-fact rule as the service.
 */
export function interviewPrep(job: Pick<Job, 'title' | 'company' | 'about' | 'must_have'>, profile: Profile, language: 'en' | 'ro'): Content {
  const words = WORDS[language]
  const known = matchingSkills(profile).map(skill => skill.toLowerCase())
  const had = job.must_have.find(skill => known.includes(skill.toLowerCase()))
  const lacking = job.must_have.find(skill => !known.includes(skill.toLowerCase()))
  const role = profile.experience[0]
  const bullet = role?.bullets[0]
  const sources: Record<string, string> = { J1: [job.title, job.company].filter(Boolean).join(' at ') }
  const about = job.about.split(/(?<=[.!?])\s/)[0]?.slice(0, 300) ?? ''
  if (about) sources.J2 = about
  const stories: Content['stories'] = []
  if (role && bullet) {
    sources.E1 = [role.role, role.company].filter(Boolean).join(' at ')
    sources['E1.B1'] = bulletLine(bullet)
    stories.push({
      id: 's1', title: bullet.text, from: sources.E1, about: `experience:${role.id}`,
      situation: sources.E1, task: bullet.text, action: bullet.text, result: bullet.result || bullet.text, facts: ['E1', 'E1.B1'],
    })
  }
  const story = stories[0]?.id ?? null
  const questions: Content['questions'] = [
    { id: 'q1', kind: 'role', text: words.role(job.title), why: about, story, facts: about ? ['J2'] : ['J1'] },
    ...(had ? [{ id: 'q2', kind: 'technical' as const, text: words.technical(had), why: words.asks(had), story, facts: ['J1'] }] : []),
    ...(lacking ? [{ id: 'q3', kind: 'gap' as const, text: words.gap(lacking), why: words.lacks, story: null, facts: ['J1'] }] : []),
    { id: 'q4', kind: 'behavioral', text: words.behavioral, why: words.common, story: null, facts: [] },
  ]
  const missing = questions.filter(question => !question.story)
    .map(question => ({ question: question.text, about: question.kind === 'behavioral' && role ? `experience:${role.id}` : '', hint: question.kind === 'behavioral' ? words.hint : '' }))
  return { questions, stories, ask: [words.ask], missing, sources }
}
