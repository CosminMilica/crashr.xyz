/** Work that runs one at a time, in the order it was asked for; a failure does not stop the work after it. */
export interface Serial {
  <T>(work: () => Promise<T>): Promise<T>
  /** How many works are waiting or running. */
  readonly pending: number
  /** Resolves once every work asked for so far, and any asked for meanwhile, has finished. */
  idle: () => Promise<void>
}

export function createSerial(): Serial {
  let tail: Promise<unknown> = Promise.resolve()
  let pending = 0
  const run = <T>(work: () => Promise<T>): Promise<T> => {
    pending += 1
    const next = tail.then(work).finally(() => { pending -= 1 })
    tail = next.catch(() => undefined)
    return next
  }
  async function idle() {
    while (pending > 0) await tail
  }
  return Object.defineProperties(run, {
    pending: { get: () => pending },
    idle: { value: idle },
  }) as Serial
}

/** One serial queue per key: work on the same key runs in order, work on other keys does not wait for it. */
export function createKeyedSerial() {
  const queues = new Map<string, Serial>()
  return <T>(key: string, work: () => Promise<T>): Promise<T> => {
    const queue = queues.get(key) ?? createSerial()
    queues.set(key, queue)
    return queue(work).finally(() => {
      if (queue.pending === 0) queues.delete(key)
    })
  }
}
