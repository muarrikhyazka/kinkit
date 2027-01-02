import { useEffect, useId } from 'react'
import { api, onSpendingChanged } from './api'
import { useApi } from './useApi'

/** Names of events already in use, refreshed after a save. */
export function useEventNames() {
  const { data, reload } = useApi(() => api.reportEvents(), [])
  useEffect(() => onSpendingChanged(reload), [reload])
  return { names: (data?.events || []).map(e => e.name), reload }
}

/** Free-text event field that suggests existing names. */
export default function EventInput({ names, ...props }) {
  const id = useId()
  return (
    <>
      <input list={id} maxLength={60} aria-label="Event (optional)" placeholder="Event (optional)" {...props} />
      <datalist id={id}>{names.map(n => <option key={n} value={n} />)}</datalist>
    </>
  )
}
