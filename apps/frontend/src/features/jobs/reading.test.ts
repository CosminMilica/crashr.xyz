import { describe, expect, it } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import { isLink, linksIn, readFromLine, sameLink, siteName, unreadableMessage } from './reading'

describe('reading an ad', () => {
  it('finds the links in pasted text, in order and each once, without the punctuation around them', () => {
    const pasted = [
      'See https://jobs.example.org/a, and (https://jobs.example.org/b).',
      '<https://jobs.example.org/c?ref=mail#apply> "https://jobs.example.org/d"',
      'again: https://jobs.example.org/a/ and https://jobs.example.org/c?ref=mail',
      'not these: jobs.example.org/e, ftp://jobs.example.org/f, https://localhost/g, HTTP://JOBS.EXAMPLE.ORG/H!',
    ].join('\n')
    expect(linksIn(pasted)).toEqual([
      'https://jobs.example.org/a', 'https://jobs.example.org/b', 'https://jobs.example.org/c?ref=mail#apply', 'https://jobs.example.org/d',
      'HTTP://JOBS.EXAMPLE.ORG/H',
    ])
    expect(linksIn('')).toEqual([])
    expect(sameLink('https://jobs.example.org/a/#top')).toBe('https://jobs.example.org/a')
  })

  it('names known sites and accepts only full links', () => {
    expect(siteName('https://www.linkedin.com/jobs/view/1')).toBe('LinkedIn')
    expect(siteName('https://ro.glassdoor.com/job')).toBe('Glassdoor')
    expect(siteName('https://jobs.example.org/a')).toBe('jobs.example.org')
    expect(siteName('')).toBe('This site')
    expect(isLink('https://jobs.example.org/a')).toBe(true)
    expect(isLink('jobs.example.org/a')).toBe(false)
    expect(isLink('https://localhost')).toBe(false)
  })

  it('explains each reason a page could not be read', () => {
    const url = 'https://www.linkedin.com/jobs/view/1'
    expect(unreadableMessage('login_required', url)).toBe('LinkedIn shows job pages only to signed-in members, so we cannot read this one. Copy the ad from LinkedIn and paste its text; we keep the link with it.')
    expect(unreadableMessage('no_job_data', url)).toMatch(/^We found no job ad on this page/)
    expect(unreadableMessage('fetch_failed', url)).toMatch(/^The page did not answer/)
    expect(unreadableMessage('too_large', url)).toMatch(/^The page is too big/)
    expect(unreadableMessage('blocked_address', url)).toMatch(/private or local address/)
    expect(unreadableMessage('unknown', url)).toMatch(/^Something on this page stopped us/)
  })

  it('says where a draft was read from', () => {
    expect(readFromLine({ source: 'link', read_from: 'json_ld', host: 'jobs.lever.co', url: '' })).toBe('Read from the job data on jobs.lever.co')
    expect(readFromLine({ source: 'link', read_from: 'page_text', host: '', url: 'https://acme.ro/careers/1' })).toBe('Read from the page on acme.ro')
    expect(readFromLine({ source: 'link', read_from: 'ats_api', host: 'boards.greenhouse.io', url: '' })).toBe('Read from the job board\'s data on boards.greenhouse.io')
    expect(readFromLine({ source: 'link', read_from: 'something_new', host: 'a.example', url: '' })).toBe('Read from the page on a.example')
    expect(readFromLine({ source: 'text', read_from: 'text', host: '', url: '' })).toBe('Read from the text you pasted')
  })

  it('explains it in Romanian', () => {
    setLocale('ro')
    expect(siteName('')).toBe('Acest site')
    expect(unreadableMessage('login_required', 'https://www.linkedin.com/jobs/view/1')).toMatch(/^LinkedIn arată anunțurile doar membrilor autentificați/)
    expect(['no_job_data', 'fetch_failed', 'too_large', 'blocked_address', 'unknown'].map(reason => unreadableMessage(reason as 'unknown', 'https://a.example').split(' ').slice(0, 3).join(' ')))
      .toEqual(['Nu am găsit', 'Pagina nu a', 'Pagina e prea', 'Linkul duce la', 'Ceva de pe'])
    expect(readFromLine({ source: 'link', read_from: 'json_ld', host: 'jobs.lever.co', url: '' })).toBe('Citit din datele jobului de pe jobs.lever.co')
    expect(readFromLine({ source: 'link', read_from: 'ats_api', host: 'boards.greenhouse.io', url: '' })).toBe('Citit din datele platformei de joburi de pe boards.greenhouse.io')
    expect(readFromLine({ source: 'link', read_from: 'page_text', host: 'acme.ro', url: '' })).toBe('Citit din pagina de pe acme.ro')
    expect(readFromLine({ source: 'text', read_from: 'text', host: '', url: '' })).toBe('Citit din textul pe care l-ai lipit')
  })
})
