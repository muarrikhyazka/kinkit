import { useState } from 'react'
import { api } from '../api'
import { useAuth } from '../AuthContext.jsx'
import { useToast } from '../Toast.jsx'
import PageHeader from '../PageHeader.jsx'
import { MODULES, moduleOn } from '../modules.js'

/** Settings > Features: which parts of Kinkit this family uses (owners/parents). */
export default function Features() {
  const { user, refreshUser } = useAuth()
  const toast = useToast()
  const [busy, setBusy] = useState(false)

  async function toggle(key, on) {
    setBusy(true)
    const disabled = MODULES.map(m => m.key).filter(k => (k === key ? !on : !moduleOn(user, k)))
    try {
      await api.setModules(disabled)
      await refreshUser()
    } catch (err) { toast.error(err.message) } finally { setBusy(false) }
  }

  return (
    <div>
      <PageHeader title="Features" subtitle="Turn off what your family does not use. This applies to everyone. Nothing is deleted, so you can turn it back on any time." />
      <div className="card">
        <div className="theme-options">
          {MODULES.map(m => (
            <label key={m.key} className={`theme-option feature-option ${moduleOn(user, m.key) ? 'active' : ''}`}>
              <span className="theme-option-label">
                <input type="checkbox" checked={moduleOn(user, m.key)} disabled={busy} onChange={e => toggle(m.key, e.target.checked)} /> {m.label}
              </span>
              <span className="muted">{m.hint}</span>
            </label>
          ))}
        </div>
      </div>
    </div>
  )
}
