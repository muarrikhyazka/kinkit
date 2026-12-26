import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useAuth } from '../AuthContext.jsx'
import { KinkitLogo, IconBudget, IconChores, IconCalendar, IconWidgets, IconTrophy } from '../icons.jsx'
import Mascot from '../Mascot.jsx'
import GoogleButton from '../GoogleButton.jsx'
import { api } from '../api'
import './login.css'

const FEATURES = [
  { Icon: IconBudget, text: 'Money & budgets' },
  { Icon: IconChores, text: 'Chores, lists & meals' },
  { Icon: IconCalendar, text: 'Shared calendar & reminders' },
  { Icon: IconWidgets, text: 'Widget screens for phone, TV & car' },
  { Icon: IconTrophy, text: 'Points, levels & badges' },
]

const PAUSE_KEY = 'kinkit_login_scene_paused'
function readPaused() {
  try { return localStorage.getItem(PAUSE_KEY) === '1' } catch { return false }
}

/**
 * Animated isometric household scene (three.js). The flat hero and the text
 * render immediately; the three.js chunk is loaded lazily and the canvas fades
 * in once ready. Without WebGL the canvas is simply never shown. The loop runs
 * longer than 5 seconds, so it gets a pause button (remembered per browser).
 */
function HeroScene() {
  const canvasRef = useRef(null)
  const handleRef = useRef(null)
  const [ready, setReady] = useState(false)
  const [paused, setPaused] = useState(readPaused)
  const [reduced] = useState(() => !!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches)
  useEffect(() => {
    let cancelled = false
    import('../LoginScene.js')
      .then(m => {
        if (cancelled || !canvasRef.current) return
        const handle = m.createLoginScene(canvasRef.current, { reducedMotion: reduced })
        if (!handle) return
        handleRef.current = handle
        handle.setPaused(readPaused())
        setReady(true)
      })
      .catch(() => { /* keep the flat hero */ })
    return () => { cancelled = true; handleRef.current?.dispose(); handleRef.current = null }
  }, [reduced])
  function toggle() {
    const next = !paused
    setPaused(next)
    handleRef.current?.setPaused(next)
    try { localStorage.setItem(PAUSE_KEY, next ? '1' : '0') } catch { /* storage blocked */ }
  }
  return (
    <>
      <canvas ref={canvasRef} className={`login-canvas ${ready ? 'ready' : ''}`} aria-hidden="true" />
      {ready && !reduced && (
        <button type="button" className="login-pause" onClick={toggle} aria-pressed={paused}
          aria-label="Pause animation" title={paused ? 'Play animation' : 'Pause animation'}>
          <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
            {paused ? <path d="M8 5v14l11-7z" /> : <path d="M7 5h4v14H7zM13 5h4v14h-4z" />}
          </svg>
        </button>
      )}
    </>
  )
}

export default function Login() {
  const { login, googleLogin, signup } = useAuth()
  const navigate = useNavigate()
  const [mode, setMode] = useState('login') // 'login' | 'signup' | 'forgot'
  const [config, setConfig] = useState({ google_client_id: null, signup_enabled: true })
  // set when the server asks for a two-step code; credential is kept for Google
  const [twoStep, setTwoStep] = useState(null)
  const [code, setCode] = useState('')
  const [sent, setSent] = useState(false)
  useEffect(() => { api.authConfig().then(setConfig, () => {}) }, [])
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function attempt(fn) {
    setError('')
    setBusy(true)
    try {
      await fn()
    } catch (err) {
      setError(err.message || (mode === 'signup' ? 'Could not sign up' : 'Could not log in'))
      throw err
    } finally {
      setBusy(false)
    }
  }

  function signInWithGoogle(credential, secondCode) {
    attempt(async () => { await googleLogin(credential, secondCode); navigate('/') })
      .catch(err => {
        if (err.data?.two_factor_required) {
          setTwoStep({ credential })
          if (!secondCode) setError('')
        }
      })
  }

  function handleSubmit(e) {
    e.preventDefault()
    if (twoStep?.credential) return signInWithGoogle(twoStep.credential, code.trim())
    attempt(async () => {
      if (mode === 'forgot') {
        await api.requestPasswordReset(username)
        setSent(true)
        return
      }
      if (mode === 'signup') await signup(username, password, displayName)
      else await login(username, password, code.trim())
      navigate('/')
    }).catch(err => {
      if (err.data?.two_factor_required) {
        setTwoStep({})
        if (!twoStep) setError('')
      }
    })
  }

  function switchMode(next) {
    setMode(next)
    setError('')
    setTwoStep(null)
    setCode('')
    setSent(false)
  }

  const title = twoStep ? 'Enter your code' : mode === 'login' ? 'Log in' : mode === 'signup' ? 'Create your household' : 'Forgot your password?'
  const lead = twoStep ? 'Open your authenticator app and type the 6-digit code. A recovery code works too.'
    : mode === 'login' ? 'Welcome back to your household.'
      : mode === 'signup' ? 'Create a household and invite your family.' : 'We email you a link to choose a new one.'

  return (
    <div className="login-split">
      <section className="login-hero" aria-label="About Kinkit">
        <HeroScene />
        <div className="login-hero-top">
          <div className="login-hero-brand"><KinkitLogo className="login-hero-logo" aria-hidden="true" /><span>Kinkit</span></div>
          <p className="login-hero-title">Run your whole household, <em>not just its budget.</em></p>
        </div>
        <ul className="login-chips">
          {FEATURES.map(({ Icon, text }) => (
            <li key={text}><Icon width={16} height={16} aria-hidden="true" />{text}</li>
          ))}
        </ul>
      </section>

      <div className="login-side">
      <form className="card login-card" onSubmit={handleSubmit}>
        <div className="login-mascot"><Mascot pose={error ? 'think' : 'idle'} size={112} wave /></div>
        <h1 className="login-title">{title}</h1>
        <p className="muted">{lead}</p>
        {error && <div className="error-box" role="alert">{error}</div>}
        {sent && <div className="notice-box" role="status">If that email has a login, a reset link is on its way. Check your spam folder too.</div>}

        {twoStep ? (
          <label>
            Code
            <input name="code" autoComplete="one-time-code" value={code} onChange={e => setCode(e.target.value)} required autoFocus />
          </label>
        ) : (
          <>
            <label>
              Email
              <input type="email" name="email" autoComplete="username" inputMode="email" value={username} onChange={e => setUsername(e.target.value)} required autoFocus />
            </label>
            {mode === 'signup' && (
              <label>
                Name
                <input name="name" autoComplete="name" value={displayName} onChange={e => setDisplayName(e.target.value)} placeholder="optional" />
              </label>
            )}
            {mode !== 'forgot' && (
              <label>
                Password
                <input type="password" name="password" autoComplete={mode === 'signup' ? 'new-password' : 'current-password'} value={password} onChange={e => setPassword(e.target.value)} required minLength={mode === 'signup' ? 8 : undefined} />
                {mode === 'signup' && <span className="muted login-field-hint">At least 8 characters.</span>}
              </label>
            )}
          </>
        )}
        <button type="submit" disabled={busy}>
          {busy ? 'Please wait...' : twoStep ? 'Verify' : mode === 'signup' ? 'Create household' : mode === 'forgot' ? 'Email me a link' : 'Log in'}
        </button>
        {!twoStep && mode !== 'forgot' && config.google_client_id && (
          <GoogleButton clientId={config.google_client_id} onCredential={c => signInWithGoogle(c)} />
        )}
        {!twoStep && mode === 'login' && <button type="button" className="link-btn" onClick={() => switchMode('forgot')}>Forgot your password?</button>}
        {twoStep || mode === 'forgot' ? (
          <button type="button" className="link-btn" onClick={() => switchMode('login')}>Back to Log in</button>
        ) : (mode === 'signup' || config.signup_enabled) && (
          <button type="button" className="link-btn" onClick={() => switchMode(mode === 'login' ? 'signup' : 'login')}>
            {mode === 'login' ? "Don't have an account? Sign up" : 'Already have an account? Log in'}
          </button>
        )}
        {!twoStep && mode !== 'forgot' && (
          <p className="muted login-hint">
            {mode === 'login'
              ? 'Family members log in here too, with the email and temporary password the family admin or a parent set up for them.'
              : 'Signing up creates a new household with you as its family admin. Joining an existing family? Ask the family admin to add you under Settings › Members instead.'}
          </p>
        )}
      </form>
      </div>
    </div>
  )
}
