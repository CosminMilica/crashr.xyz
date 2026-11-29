import { matchJob, skillKey } from '@/features/jobs/match'
import type { SkillInsight } from './api/insights.schema'

/** Kinds of work rather than tools, as the cv service names them; keep in step with its list. */
export const PRACTICES = [
  'CI/CD', 'Containers', 'Infrastructure as Code', 'Container orchestration', 'GitOps', 'Monitoring', 'Observability', 'Logging',
  'Alerting', 'Cloud', 'Scripting', 'Relational databases', 'Message queues', 'Secrets management', 'Load balancing',
  'Package management', 'Testing', 'Security', 'Incident management', 'Microservices', 'Networking', 'Automation', 'DevOps', 'Backup',
  'Virtualization', 'Algorithms', 'Distributed systems', 'Agile', 'Compliance', 'Scrum', 'SRE', 'Site reliability',
  'Site Reliability Engineering',
] as const

const practiceKeys = new Set(PRACTICES.map(skillKey))

export const isPractice = (name: string) => practiceKeys.has(skillKey(name))

/** The skills split into tools and technologies, and kinds of work, each in the order they came. */
export function splitSkills<T extends Pick<SkillInsight, 'name'>>(skills: T[]): { tools: T[], practices: T[] } {
  return { tools: skills.filter(skill => !isPractice(skill.name)), practices: skills.filter(skill => isPractice(skill.name)) }
}

/** Whether the skills cover a requirement the way the deck matches it: under any name, or through a tool that proves it. */
export function hasSkill(name: string, skills: string[]): boolean {
  return matchJob({ must_have: [name], nice_to_have: [] }, skills).matched.length > 0
}

/** Rising or falling over 30 days; nothing before the service can tell, or when it did not move. */
export function direction(change: number | null): 'rising' | 'falling' | null {
  if (change === null || change === 0) return null
  return change > 0 ? 'rising' : 'falling'
}
