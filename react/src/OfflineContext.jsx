import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react'
import { api, isRetryableError, notifySpendingChanged } from './api'
import { useAuth } from './AuthContext.jsx'

const OfflineContext = createContext(null)
const QUEUE_KEY = 'kinkit_offline_queue'
const FAILED_KEY = 'kinkit_offline_failed'
const LEGACY_QUEUE_KEY = 'accountamily_offline_queue' // pre-rename key, migrated once below

function readList(key) {
  try { return JSON.parse(localStorage.getItem(key) || '[]') } catch { return [] }
}
function writeList(key, list) {
  try { localStorage.setItem(key, JSON.stringify(list)) } catch { /* storage full/blocked */ }
}
const loadQueue = () => readList(QUEUE_KEY)
const saveQueue = q => writeList(QUEUE_KEY, q)

// One-time migration: move anything still sitting under the old app name.
;(function migrateLegacyQueue() {
  try {
    const legacy = localStorage.getItem(LEGACY_QUEUE_KEY)
    if (legacy === null) return
    const old = JSON.parse(legacy || '[]')
    const current = loadQueue()
    const seen = new Set(current.map(q => q.client_id))
    saveQueue([...current, ...(Array.isArray(old) ? old : []).filter(q => !seen.has(q.client_id))])
    localStorage.removeItem(LEGACY_QUEUE_KEY)
  } catch { /* corrupt legacy data - leave it alone */ }
})()

// Ask the service worker for a Background Sync ("kinkit-sync") so queued
// entries replay as soon as connectivity returns, even if this tab is in the
// background. Where unsupported, the 15s poll + "online" event cover it.
function requestBackgroundSync() {
  try {
    navigator.serviceWorker?.ready
      .then(reg => reg.sync?.register('kinkit-sync'))
      .catch(() => { /* not supported / denied */ })
  } catch { /* no service worker */ }
}

function uuid() {
  return crypto.randomUUID ? crypto.randomUUID() : `${Date.now()}-${Math.random().toString(16).slice(2)}`
}

// Entries belong to whoever typed them; untagged ones predate tagging.
const isMine = (item, owner) => !item._owner || item._owner === owner

export function OfflineProvider({ children }) {
  const { user } = useAuth()
  const owner = user?.username || ''
  const ownerRef = useRef(owner)
  ownerRef.current = owner
  const [serverOnline, setServerOnline] = useState(true)
  const [queued, setQueued] = useState(loadQueue)
  const [failedItems, setFailedItems] = useState(() => readList(FAILED_KEY))
  const syncing = useRef(false)

  async function checkServer() {
    if (!navigator.onLine) { setServerOnline(false); return false }
    try {
      await api.ping()
      setServerOnline(true)
      return true
    } catch {
      setServerOnline(false)
      return false
    }
  }

  // Replays queued items in order. A 4xx (server rejected the data itself)
  // moves the item to the "failed" list and continues - retrying would never
  // succeed and would block everything behind it. Network errors / 5xx stop
  // the flush; it resumes on the next tick.
  async function flushQueue() {
    if (syncing.current || !ownerRef.current) return
    syncing.current = true
    let synced = 0
    try {
      const me = ownerRef.current
      for (const item of loadQueue().filter(q => isMine(q, me))) {
        if (ownerRef.current !== me) break
        const { _owner, ...payload } = item
        try {
          await api.addSpending(payload)
          synced++
        } catch (err) {
          // expired session or rate limit: keep it and try again later
          if (isRetryableError(err) || err.status === 401 || err.status === 429) break
          const failed = [...readList(FAILED_KEY), { ...item, error: err.message, failed_at: new Date().toISOString() }]
          writeList(FAILED_KEY, failed)
          setFailedItems(failed)
        }
        const rest = loadQueue().filter(q => q.client_id !== item.client_id)
        saveQueue(rest)
        setQueued(rest)
      }
    } finally {
      syncing.current = false
      if (synced > 0) notifySpendingChanged()
    }
  }

  useEffect(() => {
    let mounted = true
    async function tick() {
      const online = await checkServer()
      if (online && mounted) await flushQueue()
    }
    const onOffline = () => setServerOnline(false)
    // The queue persists in localStorage, so it survives reloads / app
    // restarts; replay it on start, on reconnect, when the app comes back to
    // the foreground and when the service worker's Background Sync fires.
    const onVisible = () => { if (document.visibilityState === 'visible' && loadQueue().length) tick() }
    const onSwMessage = e => { if (e.data?.type === 'kinkit-sync') tick() }
    tick()
    const interval = setInterval(tick, 15000)
    window.addEventListener('online', tick)
    window.addEventListener('offline', onOffline)
    document.addEventListener('visibilitychange', onVisible)
    navigator.serviceWorker?.addEventListener('message', onSwMessage)
    return () => {
      mounted = false
      clearInterval(interval)
      window.removeEventListener('online', tick)
      window.removeEventListener('offline', onOffline)
      document.removeEventListener('visibilitychange', onVisible)
      navigator.serviceWorker?.removeEventListener('message', onSwMessage)
    }
  }, [])

  // Sync right away when someone signs in on this device.
  useEffect(() => { if (owner && loadQueue().length) flushQueue() }, [owner])

  // Try live; queue locally only when the server is unreachable or erroring
  // (network failure / 5xx). A 4xx is a real validation error - throw it so
  // the form can show it instead of queueing something that will never sync.
  async function addSpendingResilient(payload) {
    const withId = { ...payload, client_id: payload.client_id || uuid() }
    if (serverOnline) {
      try {
        return await api.addSpending(withId)
      } catch (err) {
        if (!isRetryableError(err)) throw err
        setServerOnline(false)
      }
    }
    const queue = loadQueue()
    queue.push({ ...withId, _owner: ownerRef.current })
    saveQueue(queue)
    setQueued(queue)
    requestBackgroundSync()
    return { ok: true, queued: true }
  }

  // dismissFailed(client_id) drops one; dismissFailed() clears them all.
  const dismissFailed = useCallback((clientId) => {
    const next = readList(FAILED_KEY).filter(f => (clientId ? f.client_id !== clientId : !isMine(f, ownerRef.current)))
    writeList(FAILED_KEY, next)
    setFailedItems(next)
  }, [])

  return (
    <OfflineContext.Provider value={{
      serverOnline,
      queueSize: queued.filter(q => isMine(q, owner)).length,
      addSpendingResilient,
      failedItems: failedItems.filter(f => isMine(f, owner)),
      dismissFailed,
    }}>
      {children}
    </OfflineContext.Provider>
  )
}

export function useOffline() {
  return useContext(OfflineContext)
}
