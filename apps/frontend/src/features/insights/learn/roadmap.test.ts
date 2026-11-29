import { describe, expect, it } from 'vitest'
import { roadmapOf } from './roadmap'
import type { Track } from './tracks'

const track: Track = {
  id: 'made-up',
  title: { en: 'Made up', ro: 'Inventat' },
  intro: { en: 'A track for the tests.', ro: 'Un traseu pentru teste.' },
  areas: ['DevOps'],
  topics: [
    { title: { en: 'Containers', ro: 'Containere' }, items: [{ name: 'Kubernetes' }, { name: 'Docker' }] },
    { title: { en: 'Delivery', ro: 'Livrare' }, items: [{ name: 'Argo CD' }, { name: 'Jenkins' }, { name: 'Git', habit: true }, { name: 'Code review', habit: true }] },
  ],
}

describe('roadmapOf', () => {
  it('reads each item as known, close, to learn, or a way of working missing from the profile', () => {
    const roadmap = roadmapOf(track, ['k8s', 'Docker', 'FluxCD', 'Code review'], [])
    const states = roadmap.topics.flatMap(topic => topic.nodes.map(node => [node.name, node.state, node.via.join(',')]))
    expect(states).toEqual([
      ['Kubernetes', 'known', ''], ['Docker', 'known', ''],
      ['Argo CD', 'close', 'FluxCD'], ['Jenkins', 'learn', ''], ['Git', 'profile', ''], ['Code review', 'known', ''],
    ])
    expect(roadmap.counts).toEqual({ known: 3, close: 1, learn: 1, profile: 1 })
    expect(roadmap.total).toBe(6)
    expect(roadmap.topics.map(topic => [topic.known, topic.close])).toEqual([[2, 0], [1, 1]])
  })

  it('gives each item the share of ads that name it under any of its names, and no share when none does', () => {
    const roadmap = roadmapOf(track, [], [{ name: 'k8s', share: 0.494 }, { name: 'Jenkins', share: 0.22 }, { name: 'Docker', share: 0 }])
    expect(roadmap.topics.flatMap(topic => topic.nodes.map(node => node.share))).toEqual([49, null, null, 22, null, null])
  })

  it('finds no sources for a track that has none', () => {
    expect(roadmapOf(track, [], []).topics[0]!.nodes[0]!.sources).toEqual([])
  })
})
