/** Words in each language the app speaks. */
export interface Localized {
  en: string
  ro: string
}

export interface TrackItem {
  name: string
  /** A way of working (Git, Agile) rather than a technology: probably known when the profile does not list it. */
  habit?: boolean
}

export interface Track {
  id: string
  title: Localized
  intro: Localized
  /** The areas whose open jobs give the items their share of ads. */
  areas: string[]
  topics: { title: Localized, items: TrackItem[] }[]
}

/** What a source is; every one is free to read or follow in full. */
export type SourceKind = 'docs' | 'tutorial' | 'course' | 'book' | 'lectures' | 'article' | 'video' | 'practice'

export interface Source {
  label: string
  url: string
  kind: SourceKind
}

// crashr's own roadmaps, one JSON file per track, and where to learn each item.
const trackFiles = import.meta.glob<Track>('./tracks/*.json', { eager: true, import: 'default' })
const sourceFiles = import.meta.glob<Record<string, Source[]>>('./sources/*.json', { eager: true, import: 'default' })

/** The tracks in the order the page lists them. */
export const TRACK_IDS = ['devops', 'mlops', 'cyber-security', 'ai-engineer', 'machine-learning', 'data', 'backend', 'frontend', 'qa'] as const

const order = (id: string) => (TRACK_IDS as readonly string[]).indexOf(id)

export const TRACKS: Track[] = Object.values(trackFiles).filter(track => order(track.id) >= 0).sort((a, b) => order(a.id) - order(b.id))

/** The community roadmap each track links to, which roadmap.sh allows (its content is not reused here). */
export const COMMUNITY_ROADMAPS: Record<string, string> = {
  'frontend': 'https://roadmap.sh/frontend',
  'backend': 'https://roadmap.sh/backend',
  'devops': 'https://roadmap.sh/devops',
  'mlops': 'https://roadmap.sh/mlops',
  'ai-engineer': 'https://roadmap.sh/ai-engineer',
  'machine-learning': 'https://roadmap.sh/machine-learning',
  'data': 'https://roadmap.sh/data-engineer',
  'cyber-security': 'https://roadmap.sh/cyber-security',
  'qa': 'https://roadmap.sh/qa',
}

/** The track a Market trends position opens on. */
const TRACK_OF_AREA: Record<string, string> = {
  'Frontend': 'frontend', 'Full stack': 'frontend', 'Mobile': 'frontend', 'Backend': 'backend', 'DevOps': 'devops', 'Sysadmin': 'devops',
  'AI': 'ai-engineer', 'Data': 'data', 'Security': 'cyber-security', 'QA': 'qa',
}

/** The track asked for by id, else the one of the position, else the first. */
export function trackFor(id: string, area: string): Track {
  return TRACKS.find(track => track.id === id) ?? TRACKS.find(track => track.id === TRACK_OF_AREA[area]) ?? TRACKS[0]!
}

/** Where to learn an item of a track; none when the track lists no source for it. */
export function sourcesOf(trackId: string, name: string): Source[] {
  return sourceFiles[`./sources/${trackId}.json`]?.[name] ?? []
}
