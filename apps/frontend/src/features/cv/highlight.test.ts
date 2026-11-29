import { describe, expect, it } from 'vitest'
import { countKeywordHits, splitKeywords } from './highlight'

describe('splitKeywords', () => {
  it('marks every keyword, ignoring case', () => {
    expect(splitKeywords('Ran sql and CI/CD jobs', ['SQL', 'CI/CD'])).toEqual([
      { text: 'Ran ', hit: false }, { text: 'sql', hit: true }, { text: ' and ', hit: false }, { text: 'CI/CD', hit: true }, { text: ' jobs', hit: false },
    ])
    expect(splitKeywords('plain', [])).toEqual([{ text: 'plain', hit: false }])
    expect(splitKeywords('', [])).toEqual([])
    expect(countKeywordHits('Git, git and GitHub', ['Git'])).toBe(2)
  })

  it('marks whole words only, the longest keyword first', () => {
    expect(splitKeywords('PostgreSQL, SQL and SQL Server', ['SQL', 'SQL Server']).filter(part => part.hit).map(part => part.text))
      .toEqual(['SQL', 'SQL Server'])
    expect(splitKeywords('Ran C++ and C# on .NET', ['C', 'C++', 'C#', '.NET']).filter(part => part.hit).map(part => part.text))
      .toEqual(['C++', 'C#', '.NET'])
  })
})
