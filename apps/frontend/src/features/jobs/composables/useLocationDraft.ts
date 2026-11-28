import { onScopeDispose, ref, watch } from 'vue'
import { useJobSearchStore } from '../stores/search'
import { SEARCH_DELAY_MS } from './useDeck'

/**
 * The location box: what the person types shows at once and reaches the search once the typing pauses, like the
 * search text; a city chip, the profile's city or a reset reach it at once.
 */
export function useLocationDraft() {
  const search = useJobSearchStore()
  const draft = ref(search.location)
  let timer: ReturnType<typeof setTimeout> | undefined

  const commit = () => {
    if (timer === undefined) return
    clearTimeout(timer)
    timer = undefined
    search.location = draft.value
  }
  watch(() => search.location, (value) => {
    clearTimeout(timer)
    timer = undefined
    draft.value = value
  })
  function type(value: string | number) {
    draft.value = String(value ?? '')
    clearTimeout(timer)
    timer = setTimeout(commit, SEARCH_DELAY_MS)
  }
  // Typing just before the box goes away still searches.
  onScopeDispose(commit)
  return { draft, type }
}
