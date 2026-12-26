import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { api } from '../api'
import { KinkitLogo } from '../icons.jsx'

function Shell({ title, children }) {
  return (
    <main className="auth-single">
      <div className="card login-card">
        <KinkitLogo className="login-hero-logo" aria-hidden="true" />
        <h1 className="login-title">{title}</h1>
        {children}
        <Link to="/login">Back to Log in</Link>
      </div>
    </main>
  )
}

/** /reset-password?token= (the link in the password reset email). */
export default function ResetPassword() {
  const [params] = useSearchParams()
  const token = params.get('token')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [done, setDone] = useState(false)
  const [busy, setBusy] = useState(false)

  async function submit(e) {
    e.preventDefault()
    setError('')
    setBusy(true)
    try {
      await api.confirmPasswordReset(token, password)
      setDone(true)
    } catch (err) { setError(err.message) } finally { setBusy(false) }
  }

  if (!token) return <Shell title="Reset your password"><p>This link is incomplete. Open the link from your email again.</p></Shell>
  if (done) return <Shell title="Password changed"><p>Log in with your new password. Your other devices were signed out.</p></Shell>
  return (
    <Shell title="Choose a new password">
      <form className="family-form" onSubmit={submit}>
        {error && <div className="error-box" role="alert">{error}</div>}
        <label>New password
          <input type="password" autoComplete="new-password" minLength={8} value={password} onChange={e => setPassword(e.target.value)} required autoFocus />
          <span className="muted">At least 8 characters.</span>
        </label>
        <button type="submit" disabled={busy}>{busy ? 'Saving...' : 'Change password'}</button>
      </form>
    </Shell>
  )
}

/** /verify-email?token= (the link in the sign-up email). */
export function VerifyEmail() {
  const [params] = useSearchParams()
  const token = params.get('token') || ''
  const [state, setState] = useState({ busy: true, error: '' })

  useEffect(() => {
    // the in-flight guard in api.js does not cover GETs; a one-time token must be sent once
    let cancelled = false
    const timer = setTimeout(() => {
      api.verifyEmail(token).then(
        () => { if (!cancelled) setState({ busy: false, error: '' }) },
        err => { if (!cancelled) setState({ busy: false, error: err.message }) },
      )
    }, 0)
    return () => { cancelled = true; clearTimeout(timer) }
  }, [token])

  return (
    <Shell title="Confirm your email">
      {state.busy ? <p role="status">Checking your link...</p>
        : state.error ? <div className="error-box" role="alert">This link did not work: {state.error}. It may have been used already.</div>
          : <p role="status">Your email address is confirmed.</p>}
    </Shell>
  )
}
