import { describe, expect, it } from 'vitest'
import { namesSkill, skillMarks } from './marks'

describe('skillMarks', () => {
  it('cuts out the skills a line names, whole words only, the longest name first', () => {
    expect(skillMarks('Relational databases, SQL and PostgreSQL; MySQL is a plus', ['SQL', 'PostgreSQL'])).toEqual([
      { text: 'Relational databases, ', skill: false },
      { text: 'SQL', skill: true },
      { text: ' and ', skill: false },
      { text: 'PostgreSQL', skill: true },
      { text: '; MySQL is a plus', skill: false },
    ])
    expect(skillMarks('Node.js and node.js services', ['Node.js'])).toEqual([
      { text: 'Node.js', skill: true },
      { text: ' and ', skill: false },
      { text: 'node.js', skill: true },
      { text: ' services', skill: false },
    ])
  })

  it('matches a short name only in its own case, and leaves a line without skills whole', () => {
    expect(skillMarks('Go services; go above and beyond', ['Go'])).toEqual([
      { text: 'Go', skill: true },
      { text: ' services; go above and beyond', skill: false },
    ])
    expect(skillMarks('Work with stakeholders', ['SQL', ' ', ''])).toEqual([{ text: 'Work with stakeholders', skill: false }])
    expect(namesSkill('Cunostinte de ETL;', ['ETL'])).toBe(true)
    expect(namesSkill('Retelling stories', ['ETL'])).toBe(false)
  })
})
