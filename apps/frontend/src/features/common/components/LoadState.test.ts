import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { button, click, mountPage, settle } from '@/test/crashr'
import LoadState from './LoadState.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

describe('LoadState', () => {
  it('shows a placeholder while loading, the error when it fails, then the content', async () => {
    const state = ref<'loading' | 'error' | 'loaded'>('loading')
    await mountPage(defineComponent(() => () => h(LoadState, {
      loading: state.value === 'loading',
      error: state.value === 'error',
      errorTitle: 'We could not load your saved jobs',
      errorDescription: 'Try again later.',
      retryLabel: 'Try again',
      size: 'lg',
      onRetry: () => { state.value = 'loaded' },
    }, () => h('p', 'Loaded'))))
    expect(document.querySelector('.h-64')).toBeTruthy()
    expect(document.body.textContent).not.toContain('Loaded')

    state.value = 'error'
    await settle()
    expect(document.body.textContent).toContain('We could not load your saved jobs')
    expect(document.body.textContent).toContain('Try again later.')
    await click(button('Try again'))
    expect(document.body.textContent).toBe('Loaded')
  })
})
