import GoogleButton from './GoogleButton.jsx'

/**
 * "Prove it's you" before a sensitive change: the password, or a fresh Google
 * sign-in for logins that have no password. value is {password} or {credential}.
 */
export default function Proof({ hasPassword, clientId, value, onChange, label = 'Your password' }) {
  if (hasPassword !== false) {
    return (
      <label>{label}
        <input type="password" autoComplete="current-password" value={value.password || ''} onChange={e => onChange({ password: e.target.value })} required />
      </label>
    )
  }
  if (value.credential) return <p role="status">Google confirmed.</p>
  return (
    <div>
      <p className="muted">Confirm with your Google account.</p>
      {clientId && <GoogleButton clientId={clientId} text="continue_with" onCredential={credential => onChange({ credential })} />}
    </div>
  )
}

export const hasProof = v => !!(v.password || v.credential)
