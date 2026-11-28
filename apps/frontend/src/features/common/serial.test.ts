import { describe, expect, it } from 'vitest'
import { createKeyedSerial, createSerial } from './serial'

const later = <T>(value: T, ms: number) => new Promise<T>(resolve => setTimeout(() => resolve(value), ms))

describe('createSerial', () => {
  it('runs work one at a time, in order, past a failure, and says when all of it is done', async () => {
    const serial = createSerial()
    const done: string[] = []
    const first = serial(async () => { await later(null, 20); done.push('first') })
    const failing = serial(async () => { throw new Error('no') })
    const third = serial(async () => { done.push('third'); return 3 })
    failing.catch(() => undefined)
    expect(serial.pending).toBe(3)
    await serial.idle()
    expect(serial.pending).toBe(0)
    await first
    await expect(failing).rejects.toThrow('no')
    expect(await third).toBe(3)
    expect(done).toEqual(['first', 'third'])
  })

  it('waits for work asked for while it waits', async () => {
    const serial = createSerial()
    const done: string[] = []
    void serial(async () => {
      await later(null, 10)
      done.push('one')
      void serial(async () => { await later(null, 10); done.push('two') })
    })
    await serial.idle()
    expect(done).toEqual(['one', 'two'])
  })
})

describe('createKeyedSerial', () => {
  it('keeps the order within a key and lets other keys go ahead', async () => {
    const serial = createKeyedSerial()
    const done: string[] = []
    await Promise.all([
      serial('a', async () => { await later(null, 20); done.push('a1') }),
      serial('a', async () => { done.push('a2') }),
      serial('b', async () => { done.push('b1') }),
    ])
    expect(done).toEqual(['b1', 'a1', 'a2'])
  })
})
