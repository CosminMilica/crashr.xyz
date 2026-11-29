import { describe, expect, it } from 'vitest'
import { direction, hasSkill, isPractice, PRACTICES, splitSkills } from './practices'

describe('practices', () => {
  it('splits tools from kinds of work, whatever the spelling', () => {
    const skills = ['Python', 'CI / CD', 'Kubernetes', 'testing', 'Agile', 'Terraform', 'Infrastructure as code', 'SRE', 'Site Reliability'].map(name => ({ name }))
    const { tools, practices } = splitSkills(skills)
    expect(tools.map(skill => skill.name)).toEqual(['Python', 'Kubernetes', 'Terraform'])
    expect(practices.map(skill => skill.name)).toEqual(['CI / CD', 'testing', 'Agile', 'Infrastructure as code', 'SRE', 'Site Reliability'])
    expect(PRACTICES.every(isPractice)).toBe(true)
    expect(PRACTICES).toHaveLength(33)
  })

  it('finds a skill as the deck does: under another name, or proved by a tool', () => {
    expect(hasSkill('k8s', ['Kubernetes'])).toBe(true)
    expect(hasSkill('CI/CD', ['GitHub Actions'])).toBe(true)
    expect(hasSkill('Infrastructure as Code', ['Terraform'])).toBe(true)
    expect(hasSkill('Argo CD', ['FluxCD'])).toBe(false)
    expect(hasSkill('Python', [])).toBe(false)
  })

  it('tags a 30-day change only once there is one', () => {
    expect(direction(null)).toBeNull()
    expect(direction(0)).toBeNull()
    expect(direction(0.12)).toBe('rising')
    expect(direction(-3)).toBe('falling')
  })
})
