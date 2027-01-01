import { useEffect, useRef, useState } from 'react'
import { Link, Route, Routes, useLocation } from 'react-router-dom'
import { BookOpen, ChevronRight, LogOut, X } from 'lucide-react'
import { api, challengeKey } from './api'
import Catalog from './Catalog'
import Workspace from './Workspace'

export default function App() {
  const [catalog, setCatalog] = useState(null)
  const [user, setUser] = useState(null)
  const [progress, setProgress] = useState({})
  const [error, setError] = useState('')
  const [authMode, setAuthMode] = useState(null)
  const [logoutBusy, setLogoutBusy] = useState(false)
  const [sessionVersion, setSessionVersion] = useState(0)
  const activeUser = useRef(null)
  const location = useLocation()

  useEffect(() => {
    api('catalog').then(setCatalog).catch((err) => setError(err.message))
    api('me').then(({ user }) => {
      activeUser.current = user
      setUser(user)
    }).catch((err) => setError(err.message))
  }, [])

  useEffect(() => {
    if (!user) return
    let active = true
    api('progress').then((entries) => {
      if (active) {
        setProgress((current) => ({
          ...Object.fromEntries(entries.map((entry) => [challengeKey(entry.track, entry.challenge), entry])),
          ...current,
        }))
      }
    }).catch((err) => {
      if (active) setError(err.message)
    })
    return () => { active = false }
  }, [user])

  useEffect(() => { window.scrollTo(0, 0) }, [location.pathname])

  function saveProgress(entry, account) {
    if (activeUser.current === account) {
      setProgress((current) => ({ ...current, [challengeKey(entry.track, entry.challenge)]: entry }))
    }
  }

  async function logout() {
    setLogoutBusy(true)
    setError('')
    try {
      await api('logout', {})
      activeUser.current = null
      setUser(null)
      setProgress({})
      setSessionVersion((version) => version + 1)
    } catch (err) {
      setError(err.message)
    } finally {
      setLogoutBusy(false)
    }
  }

  return (
    <>
      <a className="skip-link" href="#main">Skip to content</a>
      <header className="site-header">
        <div className="page-shell flex h-full items-center justify-between gap-3">
          <div className="flex items-center gap-5 sm:gap-8">
            <Link to="/" className="brand" aria-label="Hone home">
              <img src="/favicon.svg" alt="" width="30" height="30" />
              hone<span>.</span>
            </Link>
            <Link to="/" className="nav-link"><BookOpen size={15} aria-hidden="true" /> <span>Practice</span></Link>
          </div>
          <div className="flex min-w-0 items-center gap-2 sm:gap-3">
            {user ? (
              <>
                <span className="hidden max-w-44 truncate text-sm text-muted sm:block" title={user.email}>{user.email}</span>
                <button className="button button-muted" onClick={logout} disabled={logoutBusy}><LogOut size={15} /> Sign out</button>
              </>
            ) : (
              <>
                <button className="button button-plain" onClick={() => setAuthMode('login')}>Sign in</button>
                <button className="button button-primary" onClick={() => setAuthMode('register')}>Sign up <ChevronRight size={15} /></button>
              </>
            )}
          </div>
        </div>
      </header>
      {error && <div className="page-shell pt-5"><p className="notice" role="alert">{error}</p></div>}
      <main id="main" tabIndex={-1} className="page-shell">
        {catalog ? (
          <Routes>
            <Route path="/" element={<Catalog catalog={catalog} progress={progress} />} />
            <Route path="/practice/:trackId/:challengeId" element={<Workspace key={sessionVersion} catalog={catalog} user={user} progress={progress} onSave={saveProgress} onSignIn={() => setAuthMode('login')} />} />
            <Route path="*" element={<p className="empty">Page not found. <Link to="/">Back to practice</Link></p>} />
          </Routes>
        ) : !error && <p className="empty" role="status">Loading challenges…</p>}
      </main>
      <footer className="page-shell footer"><span>hone<span className="text-accent">.</span></span><span>Practice by hand.</span></footer>
      {authMode && (
        <AuthDialog mode={authMode} onChange={setAuthMode} onClose={() => setAuthMode(null)} onSuccess={(account) => {
          activeUser.current = account
          setUser(account)
          setAuthMode(null)
        }} />
      )}
    </>
  )
}

function AuthDialog({ mode, onChange, onClose, onSuccess }) {
  const dialog = useRef(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const register = mode === 'register'

  useEffect(() => { dialog.current.showModal() }, [])

  async function submit(event) {
    event.preventDefault()
    const data = new FormData(event.currentTarget)
    setBusy(true)
    setError('')
    try {
      const user = await api(mode, { email: data.get('email'), password: data.get('password') })
      onSuccess(user)
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <dialog ref={dialog} className="auth-dialog" aria-labelledby="auth-title" onCancel={(event) => {
      event.preventDefault()
      if (!busy) onClose()
    }}>
      <div className="flex items-center justify-between gap-3">
        <h2 id="auth-title">{register ? 'Create an account' : 'Sign in to Hone'}</h2>
        <button className="icon-button" aria-label="Close" onClick={onClose} disabled={busy}><X size={18} /></button>
      </div>
      <p className="mt-2 text-sm text-muted">Keep your solved challenges and submissions in one place.</p>
      <form className="mt-6 grid gap-4" onSubmit={submit}>
        <label>Email<input name="email" type="email" required maxLength={254} autoComplete="username" autoFocus /></label>
        <label>Password<input name="password" type="password" required minLength={register ? 8 : undefined} maxLength={72} autoComplete={register ? 'new-password' : 'current-password'} /></label>
        {error && <p className="notice" role="alert">{error}</p>}
        <button className="button button-primary mt-2" disabled={busy}>{busy ? 'Please wait…' : register ? 'Create account' : 'Sign in'}</button>
      </form>
      <button className="button button-plain mt-4" disabled={busy} onClick={() => {
        setError('')
        onChange(register ? 'login' : 'register')
      }}>{register ? 'Already registered? Sign in' : 'New to Hone? Create an account'}</button>
    </dialog>
  )
}
