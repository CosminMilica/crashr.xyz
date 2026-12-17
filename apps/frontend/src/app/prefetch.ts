import type { QueryClient } from '@tanstack/vue-query'
import type { AuthContract } from '@/shared/application/contracts'
import { applicationsApi } from '@/features/applications/api/applicationsApi'
import { applicationKeys } from '@/features/applications/composables/useApplications'
import { profileApi } from '@/features/profile/api/profileApi'
import { profileKeys } from '@/features/profile/composables/useProfile'

/**
 * Once the session is known, and only when it is signed in, starts reading the profile and the applications, which
 * the guards and nearly every page wait for, alongside the routing and the page's code.
 */
export async function prefetchSignedIn(started: Promise<unknown> | undefined, auth: Pick<AuthContract, 'isAuthenticated'>, client: QueryClient) {
  await started
  if (!auth.isAuthenticated.value) return
  void client.prefetchQuery({ queryKey: profileKeys.me, queryFn: profileApi.get })
  void client.prefetchQuery({ queryKey: applicationKeys.list, queryFn: applicationsApi.list })
}
