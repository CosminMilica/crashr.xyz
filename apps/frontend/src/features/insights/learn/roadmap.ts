import { matchJob, skillKey } from '@/features/jobs/match'
import type { SkillInsight } from '../api/insights.schema'
import { sourcesOf, type Source, type Track } from './tracks'

/**
 * Where the person stands on an item: in their profile, close (a tool of the same kind, as the match score counts
 * it), to learn, or, for a way of working the profile does not list, probably known but missing from the profile.
 */
export type NodeState = 'known' | 'close' | 'learn' | 'profile'

export interface RoadmapNode {
  name: string
  state: NodeState
  /** The person's tools that stand in for an item they do not have. */
  via: string[]
  /** The share of the track's open jobs that ask for it, in percent; null when no ad names it. */
  share: number | null
  sources: Source[]
}

export interface RoadmapTopic {
  title: Track['topics'][number]['title']
  nodes: RoadmapNode[]
  known: number
  close: number
}

export interface Roadmap {
  topics: RoadmapTopic[]
  counts: Record<NodeState, number>
  total: number
}

/** A track read against the person's skills and the market's shares of its areas. */
export function roadmapOf(track: Track, skills: string[], market: Pick<SkillInsight, 'name' | 'share'>[]): Roadmap {
  const shares = new Map(market.map(skill => [skillKey(skill.name), Math.round(skill.share * 100)]))
  const counts: Record<NodeState, number> = { known: 0, close: 0, learn: 0, profile: 0 }
  const topics = track.topics.map((topic) => {
    const nodes = topic.items.map((item): RoadmapNode => {
      const match = matchJob({ must_have: [item.name], nice_to_have: [] }, skills)
      const via = match.related[0]?.via ?? []
      const state: NodeState = match.matched.length ? 'known' : via.length ? 'close' : item.habit ? 'profile' : 'learn'
      counts[state] += 1
      return { name: item.name, state, via, share: shares.get(skillKey(item.name)) || null, sources: sourcesOf(track.id, item.name) }
    })
    return { title: topic.title, nodes, known: nodes.filter(node => node.state === 'known').length, close: nodes.filter(node => node.state === 'close').length }
  })
  return { topics, counts, total: topics.reduce((sum, topic) => sum + topic.nodes.length, 0) }
}
