import { createContext, useContext, useEffect, useState } from 'react'
import { api, setCurrency, fetchFxRates, isRetryableError, SESSION_EXPIRED } from './api'
import { clearSetupCache } from './useApi'
import { useToast } from './Toast.jsx'

// Personal data kept in this browser. The offline queue stays: it is tagged by owner and still has to sync.
const PERSONAL_KEYS = ['kinkit_desc_category', 'kinkit_recent_descriptions', 'kinkit_custom_widgets', 'kinkit_custom_widgets_migrated', 'kinkit_onboarding_dismissed', 'kinkit:lists:last']
function forgetCachedData() {
  try { PERSONAL_KEYS.forEach(k => localStorage.removeItem(k)) } catch { /* storage blocked */ }
  navigator.serviceWorker?.controller?.postMessage({ type: 'clear-api-cache' })
}

const AuthCtx = createContext(null)

export function AuthProvider({ children }) {
  const [user, setUser] = useState(undefined) // undefined=loading, null=anon, obj=logged in
  const toast = useToast()

  useEffect(() => {
    const onExpired = () => {
      navigator.serviceWorker?.controller?.postMessage({ type: 'clear-api-cache' })
      clearSetupCache()
      setUser(u => (u ? null : u))
    }
    window.addEventListener(SESSION_EXPIRED, onExpired)
    return () => window.removeEventListener(SESSION_EXPIRED, onExpired)
  }, [])

  useEffect(() => {
    fetchFxRates() // once per app load; formatRupiah() uses whatever lands here
    api.me().then(d => {
      if (d.authenticated) setCurrency(d.currency, d.fx_rate)
      setUser(d.authenticated ? d : null)
    }).catch(() => setUser(null))
  }, [])

  // /me is the source of truth for who's logged in: household member, role
  // (owner | parent | kid | viewer), household name, currency.
  async function loadMe(fallback) {
    const me = await api.me().catch(() => null)
    const u = me?.authenticated ? me : { authenticated: true, currency: 'IDR', is_admin: false, ...fallback }
    setCurrency(u.currency, u.fx_rate)
    setUser(u)
    return u
  }

  async function login(username, password, code) {
    const d = await api.login(username, password, code)
    clearSetupCache()
    await loadMe({ username, display_name: d.display_name, role: d.role })
  }

  async function googleLogin(credential, code) {
    const d = await api.googleLogin(credential, code)
    clearSetupCache()
    await loadMe({ display_name: d.display_name, role: d.role })
  }

  // after the server has removed this login: drop everything kept in the browser
  function forgetSession() {
    forgetCachedData()
    clearSetupCache()
    setUser(null)
  }

  async function signup(email, password, displayName) {
    const d = await api.signup(email, password, displayName)
    clearSetupCache()
    await loadMe({ username: email, display_name: d.display_name, role: d.role || 'owner' })
  }

  // re-read /me after profile/household changes (name, household name, role)
  async function refreshUser() {
    const me = await api.me().catch(() => null)
    if (me?.authenticated) { setCurrency(me.currency, me.fx_rate); setUser(me) }
  }

  async function logout() {
    await toast.flush() // deletes still waiting on Undo must run while signed in
    try {
      await api.logout()
    } catch (err) {
      // the session cookie would survive, so don't pretend we logged out
      if (isRetryableError(err)) { toast.error("Couldn't log out: the server is unreachable. Try again when you're online."); return }
    }
    forgetCachedData()
    clearSetupCache()
    setUser(null)
  }

  return <AuthCtx.Provider value={{ user, login, googleLogin, signup, logout, forgetSession, refreshUser }}>{children}</AuthCtx.Provider>
}

export const useAuth = () => useContext(AuthCtx)

// Role helpers (mirrors backend family.go): owners/parents run the
// household; kids may log spending; viewers are read-only.
export const canManage = user => !user?.role || user.role === 'owner' || user.role === 'parent'
export const canLogSpending = user => canManage(user) || user?.role === 'kid'
export const ROLE_LABELS = { owner: 'Family admin', parent: 'Parent', kid: 'Kid', viewer: 'Viewer' }
