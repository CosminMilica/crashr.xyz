import { watch } from 'vue'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { jobsApi } from '../api/jobsApi'
import type { Batch } from '../api/jobs.schema'

/** How often the batch is read again while its links are being read. */
export const BATCH_POLL_MS = 2000

export const batchKey = ['jobs', 'batch'] as const

/** The person's batch of links, read again while it runs; starting one replaces it, clearing removes it. */
export function useLinkBatch() {
  const client = useQueryClient()
  const batch = useQuery({
    queryKey: batchKey,
    queryFn: jobsApi.batch,
    refetchInterval: query => (query.state.data?.status === 'running' ? BATCH_POLL_MS : false),
  })
  // A job the batch adds joins the lists the next time they are shown; the batch's own list asks for it by id already.
  watch(() => (batch.data.value?.counts.added ?? 0), (added, before) => {
    if (added > (before ?? 0)) client.invalidateQueries({ queryKey: ['jobs', 'list'], refetchType: 'none' })
  })
  return {
    batch,
    start: useMutation({ mutationFn: jobsApi.startBatch, onError: () => {}, onSuccess: (started: Batch) => client.setQueryData(batchKey, started) }),
    clear: useMutation({ mutationFn: jobsApi.clearBatch, onError: () => {}, onSuccess: () => client.setQueryData(batchKey, null) }),
  }
}
