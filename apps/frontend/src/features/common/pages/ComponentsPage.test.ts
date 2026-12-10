import { afterEach, describe, expect, it } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import { button, click, mountPage } from '@/test/crashr'
import ComponentsPage from './ComponentsPage.vue'

afterEach(() => {
  setLocale('en')
  document.body.innerHTML = ''
})

const within = (selector: string, name: string) => [...document.querySelectorAll<HTMLButtonElement>(`${selector} button`)].find(item => item.textContent?.trim() === name)!
const sections = () => [...document.querySelectorAll('[data-test^="kit-"]')].map(section => section.getAttribute('data-test')!.slice(4))

describe('ComponentsPage', () => {
  it('shows every component of the kit with the props it takes', async () => {
    await mountPage(ComponentsPage, { at: '/components' })
    expect(document.querySelector('h1')!.textContent).toBe('Components')
    expect(sections()).toEqual([
      'AppButton', 'AppBadge', 'SectionLabel', 'AppCard', 'SectionCard', 'ListCard', 'DataTable', 'PageHeader',
      'SegmentedControl', 'FilterChips', 'SkillChip', 'ScoreTile', 'StatTile', 'EmptyState', 'LoadState', 'BackButton',
    ])
    expect(document.querySelector('[data-test="kit-AppButton"] code')!.textContent).toContain('kind · size')
    expect(document.querySelectorAll('[data-test="kit-DataTable"] [role="row"]')).toHaveLength(4)
  })

  it('resizes, re-borders and re-tones the components from the controls', async () => {
    await mountPage(ComponentsPage, { at: '/components' })
    expect(button('primary').className).not.toContain('min-h-11')
    await click(within('[data-test="control-size"]', 'lg'))
    expect(button('primary').className).toContain('min-h-11')

    await click(within('[data-test="control-border"]', 'dashed'))
    expect(document.querySelector('[data-test="kit-AppButton"]')!.className).toContain('border-dashed')

    await click(within('[data-test="control-tone"]', 'accent'))
    expect(document.querySelector('[data-test="kit-SectionCard"] section')!.className).toContain('bg-crashr-950')
  })

  it('shows a loading, failed or loaded state on demand', async () => {
    await mountPage(ComponentsPage, { at: '/components' })
    const state = '[data-test="kit-LoadState"]'
    expect(document.querySelector(state)!.textContent).toContain('The content, once it is there.')
    await click(within(state, 'Error'))
    expect(document.querySelector(state)!.textContent).toContain('We could not load your saved jobs')
    await click(button('Try again'))
    expect(document.querySelector(state)!.textContent).toContain('The content, once it is there.')
  })

  it('speaks Romanian', async () => {
    setLocale('ro')
    await mountPage(ComponentsPage, { at: '/components' })
    expect(document.querySelector('h1')!.textContent).toBe('Componente')
    expect(document.body.textContent).toContain('Mărime')
    expect(document.body.textContent).toContain('Încă n-ai salvat nimic.')
  })
})
