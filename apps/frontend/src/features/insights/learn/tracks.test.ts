import { describe, expect, it } from 'vitest'
import { COMMUNITY_ROADMAPS, sourcesOf, TRACK_IDS, TRACKS, trackFor } from './tracks'

describe('the roadmap tracks', () => {
  it('has every track, in the order the page lists them', () => {
    expect(TRACKS.map(track => track.id)).toEqual([...TRACK_IDS])
    expect(Object.keys(COMMUNITY_ROADMAPS).sort()).toEqual([...TRACK_IDS].sort())
  })

  it.each([...TRACK_IDS])('keeps %s whole: titles in both languages, areas, topics of unique items, each with a source', (id) => {
    const track = TRACKS.find(item => item.id === id)!
    const items = track.topics.flatMap(topic => topic.items)
    expect(track.title.en && track.title.ro && track.intro.en && track.intro.ro).toBeTruthy()
    expect(track.areas.length).toBeGreaterThan(0)
    expect(track.topics.length).toBeGreaterThanOrEqual(10)
    expect(items.length).toBeGreaterThanOrEqual(50)
    expect(track.topics.every(topic => topic.title.en && topic.title.ro && topic.items.length)).toBe(true)
    expect(new Set(items.map(item => item.name)).size).toBe(items.length)
    for (const item of items) {
      const sources = sourcesOf(id, item.name)
      expect([item.name, sources.length > 0 && sources.length <= 5]).toEqual([item.name, true])
      expect([item.name, new Set(sources.map(source => source.url)).size]).toEqual([item.name, sources.length])
      for (const source of sources) {
        expect(source.url).toMatch(/^https:\/\//)
        expect(['docs', 'tutorial', 'course', 'book', 'lectures', 'article', 'video', 'practice']).toContain(source.kind)
        expect(source.label).not.toMatch(/\(free(?! account\))/i)
        expect(source.url).not.toMatch(/roadmap\.sh/)
      }
    }
  })

  it('opens the track asked for, else the position\'s, else the first', () => {
    expect(trackFor('mlops', 'Backend').id).toBe('mlops')
    expect(trackFor('', 'DevOps').id).toBe('devops')
    expect(trackFor('nope', 'Security').id).toBe('cyber-security')
    expect(trackFor('', '').id).toBe(TRACK_IDS[0])
    expect(sourcesOf('nope', 'Docker')).toEqual([])
  })
})
