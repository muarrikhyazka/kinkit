import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { api } from '../api'
import { useApi } from '../useApi'
import { useAuth } from '../AuthContext.jsx'
import { useToast } from '../Toast.jsx'
import Modal from '../Modal.jsx'
import GoogleButton from '../GoogleButton.jsx'
import Proof, { hasProof } from '../Proof.jsx'

function useSubmit() {
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  async function run(fn) {
    setError('')
    setBusy(true)
    try { await fn() } catch (e) { setError(e.message) } finally { setBusy(false) }
  }
  return { error, busy, run }
}

const ErrorBox = ({ error }) => (error ? <div className="error-box" role="alert">{error}</div> : null)

function TwoStepSetup({ clientId, onClose }) {
  const { user, refreshUser } = useAuth()
  const [proof, setProof] = useState({})
  const [setup, setSetup] = useState(null)
  const [qr, setQr] = useState('')
  const [code, setCode] = useState('')
  const [codes, setCodes] = useState(null)
  const { error, busy, run } = useSubmit()

  const start = e => {
    e.preventDefault()
    run(async () => {
      const d = await api.setup2FA(proof)
      setSetup(d)
      // loaded only when someone turns two-step sign-in on
      const QR = await import('qrcode')
      setQr(await QR.toDataURL(d.otpauth_url, { margin: 1, width: 200 }))
    })
  }
  const enable = e => {
    e.preventDefault()
    run(async () => {
      const d = await api.enable2FA(code.trim())
      setCodes(d.recovery_codes)
      await refreshUser()
    })
  }

  return (
    <Modal title="Turn on two-step sign-in" onClose={onClose}>
      <ErrorBox error={error} />
      {codes ? (
        <div>
          <p><strong>Save these recovery codes now.</strong> Each works once if you lose your phone. They are not shown again.</p>
          <ul className="recovery-codes">{codes.map(c => <li key={c}><code>{c}</code></li>)}</ul>
          <div className="family-form-actions">
            <button className="secondary" onClick={() => navigator.clipboard?.writeText(codes.join('\n'))}>Copy codes</button>
            <button onClick={onClose}>I saved them</button>
          </div>
        </div>
      ) : setup ? (
        <form className="family-form" onSubmit={enable}>
          <p>Scan this with an authenticator app (Google Authenticator, Aegis, 1Password), or type the key in by hand.</p>
          {qr && <img className="totp-qr" src={qr} alt="QR code for your authenticator app" width={200} height={200} />}
          <p className="totp-secret"><code>{setup.secret}</code></p>
          <a href={setup.otpauth_url}>Open in an authenticator app on this device</a>
          <label>6-digit code from the app
            <input inputMode="numeric" autoComplete="one-time-code" value={code} onChange={e => setCode(e.target.value)} required />
          </label>
          <button type="submit" disabled={busy}>{busy ? 'Checking...' : 'Turn on'}</button>
        </form>
      ) : (
        <form className="family-form" onSubmit={start}>
          <p className="muted">Signing in will ask for a code from your phone as well as your password. Your other devices are signed out.</p>
          <Proof hasPassword={user.has_password} clientId={clientId} value={proof} onChange={setProof} />
          <button type="submit" disabled={busy || !hasProof(proof)}>Continue</button>
        </form>
      )}
    </Modal>
  )
}

function TwoStepDisable({ clientId, onClose }) {
  const { user, refreshUser } = useAuth()
  const toast = useToast()
  const [proof, setProof] = useState({})
  const [code, setCode] = useState('')
  const { error, busy, run } = useSubmit()
  const submit = e => {
    e.preventDefault()
    run(async () => {
      await api.disable2FA({ ...proof, code: code.trim() })
      await refreshUser()
      toast.success('Two-step sign-in is off')
      onClose()
    })
  }
  return (
    <Modal title="Turn off two-step sign-in" onClose={onClose}>
      <form className="family-form" onSubmit={submit}>
        <ErrorBox error={error} />
        <Proof hasPassword={user.has_password} clientId={clientId} value={proof} onChange={setProof} />
        <label>Code from your app, or a recovery code
          <input autoComplete="one-time-code" value={code} onChange={e => setCode(e.target.value)} required />
        </label>
        <button type="submit" className="danger" disabled={busy || !hasProof(proof)}>Turn off</button>
      </form>
    </Modal>
  )
}

function GoogleConnect({ clientId }) {
  const { user, refreshUser } = useAuth()
  const toast = useToast()
  const [password, setPassword] = useState('')
  const { error, busy, run } = useSubmit()

  if (user.google_linked) {
    return (
      <div className="family-form">
        <ErrorBox error={error} />
        <p>Google sign-in is connected.</p>
        <div><button className="secondary" disabled={busy} onClick={() => run(async () => { await api.googleDisconnect(); await refreshUser(); toast.success('Google disconnected') })}>Disconnect Google</button></div>
      </div>
    )
  }
  if (!clientId) return null
  return (
    <div className="family-form">
      <ErrorBox error={error} />
      <label>Your password, then choose your Google account
        <input type="password" autoComplete="current-password" value={password} onChange={e => setPassword(e.target.value)} />
      </label>
      {password && (
        <GoogleButton clientId={clientId} text="continue_with"
          onCredential={credential => run(async () => { await api.googleConnect(credential, password); setPassword(''); await refreshUser(); toast.success('Google connected') })} />
      )}
    </div>
  )
}

function TransferAdmin({ clientId }) {
  const { user, refreshUser } = useAuth()
  const toast = useToast()
  const family = useApi(() => api.family(), [])
  const [memberId, setMemberId] = useState('')
  const [proof, setProof] = useState({})
  const { error, busy, run } = useSubmit()
  const others = (family.data?.members || []).filter(m => !m.is_me)
  if (!others.length) return null

  const submit = e => {
    e.preventDefault()
    const who = others.find(m => String(m.id) === memberId)
    if (!who || !window.confirm(`Make ${who.display_name || who.email} the family admin? You become a parent.`)) return
    run(async () => {
      await api.transferAdmin({ member_id: who.id, ...proof })
      await refreshUser()
      toast.success(`${who.display_name || who.email} is now the family admin`)
    })
  }

  return (
    <div className="card">
      <h2>Hand over family admin</h2>
      <form className="family-form" onSubmit={submit}>
        <ErrorBox error={error} />
        <label>New family admin
          <select value={memberId} onChange={e => setMemberId(e.target.value)} required>
            <option value="">Choose a member</option>
            {others.map(m => <option key={m.id} value={m.id}>{m.display_name || m.email}</option>)}
          </select>
        </label>
        <Proof hasPassword={user.has_password} clientId={clientId} value={proof} onChange={setProof} />
        <div className="family-form-actions"><button type="submit" className="secondary" disabled={busy || !memberId || !hasProof(proof)}>Hand over</button></div>
      </form>
    </div>
  )
}

function DeleteAccount({ clientId }) {
  const { user, forgetSession } = useAuth()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [proof, setProof] = useState({})
  const [sure, setSure] = useState(false)
  const { error, busy, run } = useSubmit()
  const owner = !user.role || user.role === 'owner'
  const title = owner ? 'Delete the household' : 'Delete my login'

  const submit = e => {
    e.preventDefault()
    run(async () => {
      await api.deleteMe(proof)
      forgetSession()
      navigate('/login')
    })
  }

  return (
    <div className="card">
      <h2>{title}</h2>
      <p className="muted">
        {owner
          ? 'Removes the household for everyone: all members, money records, lists, chores, photos and settings. This cannot be undone. Download a backup first under Settings › Data & devices.'
          : 'Removes your login from this household. Things you added stay with the family.'}
      </p>
      <button className="danger" onClick={() => { setProof({}); setSure(false); setOpen(true) }}>{title}</button>
      {open && (
        <Modal title={title} onClose={() => setOpen(false)}>
          <form className="family-form" onSubmit={submit}>
            <ErrorBox error={error} />
            <Proof hasPassword={user.has_password} clientId={clientId} value={proof} onChange={setProof} />
            <label className="checkbox-label">
              <input type="checkbox" checked={sure} onChange={e => setSure(e.target.checked)} /> I understand this cannot be undone
            </label>
            <div className="family-form-actions">
              <button type="button" className="secondary" onClick={() => setOpen(false)}>Cancel</button>
              <button type="submit" className="danger" disabled={busy || !sure || !hasProof(proof)}>{busy ? 'Deleting...' : title}</button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  )
}

/** The security half of Settings › Your account. */
export default function AccountSecurity() {
  const { user } = useAuth()
  const toast = useToast()
  const config = useApi(() => api.authConfig(), [])
  const clientId = config.data?.google_client_id
  const [modal, setModal] = useState(null)

  async function signOutEverywhere() {
    try {
      await api.signOutEverywhere()
      toast.success('Signed out on your other devices')
    } catch (e) { toast.error(e.message) }
  }

  return (
    <>
      <div className="card">
        <h2>Two-step sign-in</h2>
        <p className="muted">{user.totp_enabled ? 'On. Signing in asks for a code from your authenticator app.' : 'Off. Add a code from your phone as a second lock on your login.'}</p>
        <button className={user.totp_enabled ? 'secondary' : ''} onClick={() => setModal(user.totp_enabled ? 'off' : 'on')}>
          {user.totp_enabled ? 'Turn off' : 'Turn on'}
        </button>
        {modal === 'on' && <TwoStepSetup clientId={clientId} onClose={() => setModal(null)} />}
        {modal === 'off' && <TwoStepDisable clientId={clientId} onClose={() => setModal(null)} />}
      </div>
      {(clientId || user.google_linked) && (
        <div className="card">
          <h2>Google sign-in</h2>
          <GoogleConnect clientId={clientId} />
        </div>
      )}
      <div className="card">
        <h2>Signed-in devices</h2>
        <p className="muted">Sign out every other phone and browser that uses your login. TV links keep working.</p>
        <button className="secondary" onClick={signOutEverywhere}>Sign out everywhere else</button>
      </div>
      {user.role === 'owner' && <TransferAdmin clientId={clientId} />}
      {!user.is_admin && <DeleteAccount clientId={clientId} />}
    </>
  )
}
