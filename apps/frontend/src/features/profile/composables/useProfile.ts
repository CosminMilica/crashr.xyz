import { computed, toValue, type MaybeRefOrGetter } from 'vue'
import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/vue-query'
import { createSerial } from '@/features/common/serial'
import { profileApi } from '../api/profileApi'
import type { Profile, ProfilePatch } from '../api/profile.schema'

export const profileKeys = { me: ['profile', 'me'] as const, photo: ['profile', 'photo'] as const }

export function useProfileQuery() {
  return useQuery({ queryKey: profileKeys.me, queryFn: profileApi.get })
}

/** The person's photo as a URL to show, null without one; the URL is revoked when the photo changes. */
export function useProfilePhoto(hasPhoto: MaybeRefOrGetter<boolean>) {
  let shown = ''
  const query = useQuery({
    queryKey: profileKeys.photo,
    queryFn: async () => {
      const photo = await profileApi.photo()
      if (shown) URL.revokeObjectURL(shown)
      shown = photo ? URL.createObjectURL(photo) : ''
      return shown || null
    },
    enabled: computed(() => toValue(hasPhoto)),
    staleTime: Infinity,
  })
  return computed(() => (toValue(hasPhoto) ? query.data.value ?? null : null))
}

// Every write to the profile goes to the service one at a time, so the service applies them in the order they were made.
const writes = createSerial()
/** Clients whose cached profile may differ from the service's after an answer was left out or a write failed. */
const unsure = new WeakSet<QueryClient>()

/** Resolves once every profile write made so far, and any made meanwhile, has been answered. */
export const profileWritesSettled = () => writes.idle()

type ListKey = 'experience' | 'projects' | 'education' | 'certifications' | 'languages'
type Entry<K extends ListKey> = Profile[K][number]
type Snapshot = { previous?: Profile }

/**
 * The profile's mutations. Each changes the cached profile at once, so the next change builds on it; the service's
 * answer replaces it only when no later write is waiting, and the profile is asked for again once the last write
 * settles after an answer was left out or a write failed.
 */
export function useProfileMutations() {
  const client = useQueryClient()
  const update = (change: (profile: Profile) => Profile) =>
    client.setQueryData<Profile>(profileKeys.me, current => (current ? change(current) : current))

  async function optimistic(change?: (profile: Profile) => Profile): Promise<Snapshot> {
    await client.cancelQueries({ queryKey: profileKeys.me })
    const previous = client.getQueryData<Profile>(profileKeys.me)
    if (change) update(change)
    return { previous }
  }
  /** Writes an answer unless a later write is waiting, whose answer will be newer. */
  function answered(apply: () => void) {
    if (writes.pending > 0) unsure.add(client)
    else apply()
  }
  function failed(snapshot: Snapshot | undefined) {
    if (writes.pending > 0) unsure.add(client)
    else if (snapshot?.previous) client.setQueryData(profileKeys.me, snapshot.previous)
  }
  /** Undoes a failed write, then shows the failure as every other mutation does. */
  function failedAloud(error: Error, snapshot: Snapshot | undefined) {
    failed(snapshot)
    const show = client.getDefaultOptions().mutations?.onError as ((error: Error) => unknown) | undefined
    return show?.(error)
  }
  function settled() {
    if (writes.pending > 0 || !unsure.has(client)) return
    unsure.delete(client)
    return client.invalidateQueries({ queryKey: profileKeys.me })
  }
  const serially = <V, R>(api: (variables: V) => Promise<R>) => (variables: V) => writes(() => api(variables))

  // The entry forms show the service's refusal next to their fields, not as a toast.
  const inline = { onError: () => {} }

  /** Add, update and remove for one list; new entries go first or last as the service orders them. */
  function list<K extends ListKey, Input>(
    key: K,
    api: { add: (body: Input) => Promise<Entry<K>>, update: (id: string, body: Input) => Promise<Entry<K>>, remove: (id: string) => Promise<void> },
    newest: 'first' | 'last',
  ) {
    const set = (change: (items: Entry<K>[]) => Entry<K>[]) => (p: Profile) => ({ ...p, [key]: change(p[key] as Entry<K>[]) })
    const withEntry = (id: string, body: Input) => set(items => items.map(item => (item.id === id ? { ...item, ...body, id } : item)))
    return {
      add: useMutation({
        ...inline,
        mutationFn: serially(api.add),
        // A new entry is in no other write's change: it joins the list whatever is still waiting.
        onSuccess: (added: Entry<K>) => update(set(items => (newest === 'first' ? [added, ...items] : [...items, added]))),
        onSettled: settled,
      }),
      update: useMutation<Entry<K>, Error, { id: string, body: Input }, Snapshot>({
        mutationFn: serially(({ id, body }: { id: string, body: Input }) => api.update(id, body)),
        onMutate: ({ id, body }) => optimistic(withEntry(id, body)),
        onSuccess: (saved: Entry<K>) => answered(() => update(set(items => items.map(item => (item.id === saved.id ? saved : item))))),
        onError: (_error, _variables, snapshot) => failed(snapshot),
        onSettled: settled,
      }),
      remove: useMutation({
        mutationFn: serially(api.remove),
        onMutate: (id: string) => optimistic(set(items => items.filter(item => item.id !== id))),
        onError: (error, _id, snapshot) => failedAloud(error, snapshot),
        onSettled: settled,
      }),
    }
  }
  const whole = <V>(api: (variables: V) => Promise<Profile>, change: (variables: V) => (profile: Profile) => Profile) => ({
    mutationFn: serially(api),
    onMutate: (variables: V) => optimistic(change(variables)),
    onSuccess: (profile: Profile) => answered(() => client.setQueryData(profileKeys.me, profile)),
    onError: (error: Error, _variables: V, snapshot: Snapshot | undefined) => failedAloud(error, snapshot),
    onSettled: settled,
  })

  /** A photo write, after which the photo is read again. */
  const withPhoto = <T extends { onSettled: () => void }>(options: T) => ({
    ...options,
    onSettled: () => {
      options.onSettled()
      void client.invalidateQueries({ queryKey: profileKeys.photo })
    },
  })

  return {
    patch: useMutation(whole(profileApi.patch, (body: ProfilePatch) => p => ({ ...p, ...body }) as Profile)),
    setSkills: useMutation(whole(profileApi.putSkills, (skills: string[]) => p => ({ ...p, skills }))),
    setPhoto: useMutation(withPhoto(whole(profileApi.putPhoto, () => p => p))),
    removePhoto: useMutation(withPhoto(whole(() => profileApi.deletePhoto(), () => p => ({ ...p, has_photo: false })))),
    experience: list('experience', profileApi.experience, 'first'),
    projects: list('projects', profileApi.projects, 'first'),
    education: list('education', profileApi.education, 'last'),
    certifications: list('certifications', profileApi.certifications, 'last'),
    languages: {
      add: useMutation({
        mutationFn: serially(profileApi.languages.add),
        onError: () => {},
        onSuccess: (added: Profile['languages'][number]) => update(p => ({ ...p, languages: [...p.languages, added] })),
        onSettled: settled,
      }),
      remove: useMutation({
        mutationFn: serially(profileApi.languages.remove),
        onMutate: (id: string) => optimistic(p => ({ ...p, languages: p.languages.filter(item => item.id !== id) })),
        onError: (error, _id, snapshot) => failedAloud(error, snapshot),
        onSettled: settled,
      }),
    },
  }
}
