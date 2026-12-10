import type { Round } from '@/features/applications/api/applications.schema'
import type { InterviewPrep, Story } from '@/features/cv/api/cv.schema'
import type { Job } from '@/features/jobs/api/jobs.schema'
import type { Profile } from '@/features/profile/api/profile.schema'
import { bulletLine, matchingSkills } from '@/features/profile/skills'

type Content = Pick<InterviewPrep, 'pitch' | 'questions' | 'stories' | 'ask' | 'missing' | 'sources'>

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
    point: (role: string, company: string) => `As ${role} at ${company}, this is work I do every week.`,
    pitch: (role: string, company: string) => `I work as ${role} at ${company}.`,
    reflection: 'I would write down the steps earlier next time, so others can repeat them.',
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
    point: (role: string, company: string) => `Ca ${role} la ${company}, fac asta în fiecare săptămână.`,
    pitch: (role: string, company: string) => `Lucrez ca ${role} la ${company}.`,
    reflection: 'Data viitoare aș nota pașii mai devreme, ca alții să-i poată repeta.',
  },
}

/** A sentence as the service compares refused claims: lowercased, spaces and punctuation folded. */
export const claimKey = (text: string) => text.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, ' ').trim()

/** The story bank the in-memory cv service writes in place of Claude: one story from the first bullet of each role. */
export function storyBank(profile: Profile, language: 'en' | 'ro'): Story[] {
  return profile.experience.flatMap((role, index) => {
    const bullet = role.bullets[0]
    if (!bullet) return []
    const from = [role.role, role.company].filter(Boolean).join(' at ')
    return [{
      id: `st${index + 1}`, title: bullet.text, from, about: `experience:${role.id}`,
      situation: from, task: bullet.text, action: bullet.text, result: bullet.result || bullet.text, reflection: WORDS[language].reflection,
      topics: bullet.skills, facts: [`E${index + 1}`, `E${index + 1}.B1`], status: 'ok' as const, edited_at: null,
    }]
  })
}

/**
 * The prep the in-memory cv service writes for a round in place of Claude: built from the profile's first role, the
 * job's requirements and the person's story bank, with the same shape and rules as the service: a pitch only for the
 * hr and final rounds, no fit without a story, and no sentence the person refused.
 */
export function interviewPrep(
  job: Pick<Job, 'title' | 'company' | 'about' | 'must_have'>, profile: Profile, language: 'en' | 'ro', round: Round, stories: Story[], refused: Set<string>,
): Content {
  const words = WORDS[language]
  const known = matchingSkills(profile).map(skill => skill.toLowerCase())
  const had = job.must_have.find(skill => known.includes(skill.toLowerCase()))
  const lacking = job.must_have.find(skill => !known.includes(skill.toLowerCase()))
  const role = profile.experience[0]
  const bullet = role?.bullets[0]
  const sources: Record<string, string> = { J1: [job.title, job.company].filter(Boolean).join(' at ') }
  const about = job.about.split(/(?<=[.!?])\s/)[0]?.slice(0, 300) ?? ''
  if (about) sources.J2 = about
  if (role && bullet) {
    sources.E1 = [role.role, role.company].filter(Boolean).join(' at ')
    sources['E1.B1'] = bulletLine(bullet)
  }
  const kept = (sentences: string[]) => sentences.filter(sentence => !refused.has(claimKey(sentence)))
  const story = stories.find(item => item.status === 'ok')?.id ?? null
  const answer = role && bullet ? kept([words.point(role.role, role.company), bulletLine(bullet)]) : []
  const questions: Content['questions'] = [
    { id: 'q1', kind: 'role', source: 'ad', text: words.role(job.title), why: about, answer, story, fit: story ? 'strong' : 'none', facts: about ? ['J2'] : ['J1'] },
    ...(had ? [{ id: 'q2', kind: 'technical' as const, source: 'ad' as const, text: words.technical(had), why: words.asks(had), answer, story, fit: story ? 'partial' as const : 'none' as const, facts: ['J1'] }] : []),
    ...(lacking ? [{ id: 'q3', kind: 'gap' as const, source: 'ad' as const, text: words.gap(lacking), why: words.lacks, answer: [], story: null, fit: 'none' as const, facts: ['J1'] }] : []),
    { id: 'q4', kind: 'behavioral', source: 'round', text: words.behavioral, why: words.common, answer: [], story: null, fit: 'none', facts: [] },
  ]
  const missing = questions.filter(question => !question.story)
    .map(question => ({ question: question.text, about: question.kind === 'behavioral' && role ? `experience:${role.id}` : '', hint: question.kind === 'behavioral' ? words.hint : '' }))
  const pitch = (round === 'hr' || round === 'final') && role && bullet ? kept([words.pitch(role.role, role.company), bulletLine(bullet)]) : []
  return { pitch, questions, stories: [], ask: [words.ask], missing, sources }
}
