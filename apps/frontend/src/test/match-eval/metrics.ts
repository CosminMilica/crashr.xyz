/** A job's score next to the owner's rating of it, 1 (wrong for me) to 5 (apply today); null while unrated. */
export interface Rated {
  id: string
  score: number
  requirements: number
  rating: number | null
}

/** Each value's rank from 1, ties sharing their average rank. */
export function ranks(values: number[]): number[] {
  const order = values.map((value, index) => ({ value, index })).sort((a, b) => a.value - b.value)
  const result = new Array<number>(values.length)
  for (let start = 0; start < order.length;) {
    let end = start
    while (end + 1 < order.length && order[end + 1]!.value === order[start]!.value) end++
    for (let i = start; i <= end; i++) result[order[i]!.index] = (start + end) / 2 + 1
    start = end + 1
  }
  return result
}

/** Spearman's rank correlation: Pearson's on the ranks, so ties count fairly; 0 when either side is constant. */
export function spearman(xs: number[], ys: number[]): number {
  const rx = ranks(xs)
  const ry = ranks(ys)
  const mean = (values: number[]) => values.reduce((sum, value) => sum + value, 0) / values.length
  const mx = mean(rx)
  const my = mean(ry)
  let cov = 0
  let vx = 0
  let vy = 0
  for (let i = 0; i < rx.length; i++) {
    cov += (rx[i]! - mx) * (ry[i]! - my)
    vx += (rx[i]! - mx) ** 2
    vy += (ry[i]! - my) ** 2
  }
  return vx && vy ? cov / Math.sqrt(vx * vy) : 0
}

export interface Report {
  rated: number
  spearman: number
  /** Of the 10 highest scores, how many the owner rated 4 or 5. */
  topTen: number
  /** Jobs with fewer than 6 requirements that score 85% or more, rated or not. */
  thinHigh: number
  /** The average score of the jobs at each rating, 1 to 5; null for a rating no job has. */
  meanByRating: (number | null)[]
}

export function report(jobs: Rated[]): Report {
  const rated = jobs.filter((job): job is Rated & { rating: number } => job.rating !== null)
  const top = [...rated].sort((a, b) => b.score - a.score).slice(0, 10)
  const meanByRating = [1, 2, 3, 4, 5].map((rating) => {
    const scores = rated.filter(job => job.rating === rating).map(job => job.score)
    return scores.length ? Math.round(scores.reduce((sum, score) => sum + score, 0) / scores.length) : null
  })
  return {
    rated: rated.length,
    spearman: Math.round(spearman(rated.map(job => job.score), rated.map(job => job.rating)) * 100) / 100,
    topTen: top.filter(job => job.rating >= 4).length,
    thinHigh: jobs.filter(job => job.requirements < 6 && job.score >= 85).length,
    meanByRating,
  }
}

/** A save or a skip as the applications service keeps it, with the score the person saw (docs/api/applications.md). */
export interface Decision {
  job_id: string
  decision: 'saved' | 'skipped'
  score: number | null
  score_version: number | null
}

/** The score bands the verdicts use: light, partial, good, strong. */
const BANDS: [string, number, number][] = [['0-39', 0, 39], ['40-59', 40, 59], ['60-79', 60, 79], ['80-100', 80, 100]]

export interface Band {
  band: string
  saved: number
  skipped: number
  /** The share of the band's decisions that were saves; null for a band with none. */
  share: number | null
}

/** How often the person saved a job at each score band, counting only the scores of one version of the formula. */
export function savedByBand(decisions: Decision[], version: number): Band[] {
  const counted = decisions.filter(item => item.score !== null && item.score_version === version)
  return BANDS.map(([band, low, high]) => {
    const inBand = counted.filter(item => item.score! >= low && item.score! <= high)
    const saved = inBand.filter(item => item.decision === 'saved').length
    return { band, saved, skipped: inBand.length - saved, share: inBand.length ? Math.round((saved / inBand.length) * 100) / 100 : null }
  })
}
