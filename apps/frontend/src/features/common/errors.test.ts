import { describe, expect, it } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { getApiClient } from '@/shared/api/client'
import { setLocale } from './i18n'
import { limitMessage, refusalOf, serviceErrorMessage } from './errors'

const failure = async () => getApiClient().get('/api/test/v1/thing').json().catch((error: unknown) => error)

describe('serviceErrorMessage', () => {
  it('uses the message of the error envelope', async () => {
    server.use(http.get('*/api/test/v1/thing', () => HttpResponse.json({ message: 'name is too long', type: 'ValidationError' }, { status: 422 })))
    expect(await serviceErrorMessage(await failure())).toBe('name is too long')
  })

  it('uses the message of the services’ error envelope', async () => {
    server.use(http.get('*/api/test/v1/thing', () => HttpResponse.json({ error: { code: 'VALIDATION', message: 'title is required', context: { field: 'title' } } }, { status: 422 })))
    expect(await serviceErrorMessage(await failure())).toBe('title is required')
  })

  it('falls back to a generic message without one', async () => {
    server.use(http.get('*/api/test/v1/thing', () => HttpResponse.json({}, { status: 500 })))
    expect(await serviceErrorMessage(await failure())).toBe('Something went wrong (500). Try again in a minute.')
    expect(await serviceErrorMessage(new Error('offline'))).toBe('offline')
    server.use(http.get('*/api/test/v1/thing', () => HttpResponse.error()))
    expect(await serviceErrorMessage(await failure())).toBe('crashr could not be reached. Check your connection and try again.')
  })

  it('shows the services’ English messages only in English', async () => {
    server.use(http.get('*/api/test/v1/thing', () => HttpResponse.json({ error: { code: 'VALIDATION', message: 'title is required' } }, { status: 422 })))
    setLocale('ro')
    try {
      expect(await serviceErrorMessage(await failure())).toBe('O parte din ce ai introdus nu a fost acceptată. Verifică și încearcă din nou.')
      server.use(http.get('*/api/test/v1/thing', () => HttpResponse.json({ error: { message: 'boom' } }, { status: 503 })))
      expect(await serviceErrorMessage(await failure())).toBe('Ceva n-a mers (503). Încearcă din nou peste un minut.')
      expect(await serviceErrorMessage(new Error('boom'))).toBe('Ceva n-a mers. Încearcă din nou peste un minut.')
    } finally {
      setLocale('en')
    }
  })

  it('words the limits the services enforce, in the app’s language', async () => {
    const refuse = (context: object, status = 409, code = 'CONSTRAINT_VIOLATION') =>
      server.use(http.get('*/api/test/v1/thing', () => HttpResponse.json({ error: { code, message: 'limit', context } }, { status })))
    refuse({ reason: 'too_many_entries', limit: 30 })
    const full = await failure()
    expect(refusalOf(full)).toEqual({ reason: 'too_many_entries', limit: 30 })
    expect(await serviceErrorMessage(full)).toBe('This list holds at most 30 entries. Remove one to add another.')
    refuse({ reason: 'too_many_boards', limit: 20 })
    expect(limitMessage(await failure())).toBe('You already follow 20 companies, the most crashr allows.')
    refuse({ reason: 'cv_queue_full', limit: 2 })
    setLocale('ro')
    expect(limitMessage(await failure())).toBe('Ai deja 2 CV-uri în lucru. Așteaptă să se termine unul, apoi încearcă din nou.')

    refuse({ reason: 'profile_incomplete', percent: 40, needed: 60 })
    const incomplete = await failure()
    expect(refusalOf(incomplete)).toMatchObject({ reason: 'profile_incomplete', percent: 40 })
    expect(await serviceErrorMessage(incomplete)).toBe('Profilul tău e completat 40%. Ca să-ți punem întrebări bune și să scriem un CV care sună a tine, avem nevoie de un profil completat cel puțin 60%, cu cel puțin un rol sau un proiect și ce ai făcut acolo.')
    refuse({ reason: 'too_many_entries', limit: 30 }, 422)
    expect(refusalOf(await failure())).toBeNull()
    refuse({ reason: 'too_many_entries', limit: 30 }, 409, 'CONFLICT')
    expect(refusalOf(await failure())).toBeNull()
    refuse({}, 409)
    expect(refusalOf(await failure())).toBeNull()
    expect(refusalOf(new Error('offline'))).toBeNull()
  })
})
