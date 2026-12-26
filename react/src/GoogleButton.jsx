import { useEffect, useRef, useState } from 'react'

let loading = null
function loadGoogle() {
  if (window.google?.accounts?.id) return Promise.resolve()
  if (!loading) {
    loading = new Promise((resolve, reject) => {
      const s = document.createElement('script')
      s.src = 'https://accounts.google.com/gsi/client'
      s.async = true
      s.onload = resolve
      s.onerror = () => { loading = null; s.remove(); reject(new Error('load failed')) }
      document.head.appendChild(s)
    })
  }
  return loading
}

/** Google's own sign-in button. onCredential receives a fresh ID token. */
export default function GoogleButton({ clientId, onCredential, text = 'signin_with' }) {
  const ref = useRef(null)
  const cb = useRef(onCredential)
  cb.current = onCredential
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    let alive = true
    loadGoogle().then(() => {
      if (!alive || !ref.current) return
      window.google.accounts.id.initialize({ client_id: clientId, callback: r => cb.current(r.credential) })
      window.google.accounts.id.renderButton(ref.current, { theme: 'outline', size: 'large', text })
    }).catch(() => alive && setFailed(true))
    return () => { alive = false }
  }, [clientId, text])

  if (failed) return <p className="muted">Google sign-in could not load. Check your connection.</p>
  return <div ref={ref} className="google-button" />
}
