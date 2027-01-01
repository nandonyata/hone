import { lazy, Suspense, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, ArrowRight, Check, ChevronRight, CircleAlert, Code2, LoaderCircle, Play, Send, Terminal, X } from 'lucide-react'
import { api, challengeKey } from './api'

const Editor = lazy(() => import('./Editor'))
const goAssistKey = 'hone.goAssist'

function readGoAssist() {
  try {
    return localStorage.getItem(goAssistKey) === 'true'
  } catch {
    return false
  }
}

export default function Workspace({ catalog, user, progress, onSave, onSignIn }) {
  const { trackId, challengeId } = useParams()
  const track = catalog.tracks.find((item) => item.id === trackId)
  const index = track?.challenges.findIndex((item) => item.id === challengeId)
  if (!track || index < 0) {
    return <p className="empty">Challenge not found. <Link to="/">Back to practice</Link></p>
  }
  const key = challengeKey(trackId, challengeId)
  return <Challenge key={key} track={track} index={index} user={user} progress={progress[key]} onSave={onSave} onSignIn={onSignIn} />
}

function Challenge({ track, index, user, progress, onSave, onSignIn }) {
  const challenge = track.challenges[index]
  const next = track.challenges[index + 1]
  const filename = challenge.filename || track.filename
  const [draft, setDraft] = useState(null)
  const [working, setWorking] = useState(null)
  const [result, setResult] = useState(null)
  const [error, setError] = useState('')
  const [goAssist, setGoAssist] = useState(readGoAssist)
  const savedSource = progress?.source ?? challenge.starter
  const source = draft ?? savedSource
  const isGo = track.language === 'go'

  function changeGoAssist(event) {
    const enabled = event.target.checked
    setGoAssist(enabled)
    try {
      localStorage.setItem(goAssistKey, String(enabled))
    } catch {
      // The toggle still works for the current editor when storage is unavailable.
    }
  }

  async function grade(action) {
    if (action === 'submit' && !user) {
      onSignIn()
      return
    }
    setWorking(action)
    setResult(null)
    setError('')
    try {
      const data = await api(action, { track: track.id, challenge: challenge.id, source })
      setResult({ ...data, action })
      if (data.progress) onSave(data.progress, user)
    } catch (err) {
      setError(err.message)
      if (err.status === 401) onSignIn()
    } finally {
      setWorking(null)
    }
  }

  return (
    <div className="workspace">
      <div className="workspace-nav">
        <Link className="button button-plain" to={`/?track=${track.id}&level=${challenge.level}`}><ArrowLeft size={16} /> Challenges</Link>
        <span className="hidden items-center gap-2 text-sm text-muted sm:flex">{track.title} <ChevronRight size={14} /> {challenge.title}</span>
        <span className="ml-auto font-mono text-xs text-muted">{index + 1} / {track.challenges.length}</span>
      </div>
      <div className="workspace-grid">
        <section className="workspace-panel instructions" aria-labelledby="challenge-title">
          <p className="eyebrow"><Code2 size={14} /> {track.title} / {challenge.concept}</p>
          <h1 id="challenge-title">{challenge.title}</h1>
          <div className="mt-4 flex flex-wrap gap-2">
            <span className="tag">{challenge.level}</span>
            {progress?.solved && <span className="tag text-accent"><Check size={14} /> Solved</span>}
          </div>
          <p className="instructions-text">{challenge.description}</p>
          {challenge.examples.map((sample, i) => (
            <div className="example" key={i}>
              <h2>Example {challenge.examples.length > 1 ? i + 1 : ''}</h2>
              <p>{track.kind === 'database' ? 'Given' : 'Input'}</p>
              <pre>{sample.given}</pre>
              <p>Expected</p>
              <pre>{sample.want}</pre>
            </div>
          ))}
          {next && <Link className="button button-muted mt-6" to={`/practice/${track.id}/${next.id}`}>Next challenge <ArrowRight size={15} /></Link>}
        </section>
        <div className="workspace-panel workbench">
          <div className="editor-head">
            <span className="file-tab"><Code2 size={15} className="text-accent" /> {filename}</span>
            {isGo ? (
              <label className="flex shrink-0 cursor-pointer items-center gap-2 text-xs text-muted" title="Standard-library suggestions and automatic imports">
                <input type="checkbox" className="size-4 accent-accent" checked={goAssist} onChange={changeGoAssist} />
                Go Assist
              </label>
            ) : <span className="hidden text-xs text-muted sm:inline">Manual mode</span>}
          </div>
          <Suspense fallback={<div className="editor-host p-5 text-muted" role="status">Loading editor…</div>}>
            <Editor source={savedSource} language={track.language} filename={filename} onChange={setDraft} goAssist={isGo && goAssist} />
          </Suspense>
          <div className="editor-actions">
            <span className="hidden text-xs text-muted sm:inline">{user ? 'Submit to save progress' : 'Sign in to save progress'}</span>
            <div className="ml-auto flex gap-2">
              <button className="button button-muted" disabled={!!working} onClick={() => grade('run')}>
                {working === 'run' ? <LoaderCircle size={16} className="animate-spin" /> : <Play size={16} />} Run
              </button>
              <button className="button button-primary" disabled={!!working} onClick={() => grade('submit')}>
                {working === 'submit' ? <LoaderCircle size={16} className="animate-spin" /> : <Send size={16} />} Submit
              </button>
            </div>
          </div>
          <section className="output" aria-labelledby="output-title">
            <div className="output-head">
              <h2 id="output-title"><Terminal size={16} /> Output</h2>
              <button className="button button-plain" disabled={!error && !result} onClick={() => { setResult(null); setError('') }}>
                <X size={14} /> Clear
              </button>
            </div>
            <div className="output-body" aria-live="polite">
              {working && <p className="text-muted">Running {working === 'submit' ? 'submission checks' : 'examples'}…</p>}
              {error && <p className="notice">{error}</p>}
              {!working && !error && !result && <p className="text-muted">Select Run to check your solution against the examples.</p>}
              {result && (
                <>
                  <p className={`flex items-center gap-2 font-semibold ${result.passed ? 'text-accent' : 'text-danger'}`}>
                    {result.passed ? <Check size={16} /> : <CircleAlert size={16} />}
                    {result.passed ? (result.action === 'submit' ? 'Challenge solved' : 'Examples passed') : 'Some checks did not pass'}
                  </p>
                  <ul className="mt-3 grid gap-2">
                    {result.checks.map((check) => (
                      <li className="result-check" key={check.label}>
                        <p className="break-words"><strong>{check.label}:</strong> {check.message}</p>
                        {'want' in check && !check.passed && <pre>Expected: {check.want}</pre>}
                        {'output' in check && <pre>{check.output}</pre>}
                      </li>
                    ))}
                  </ul>
                </>
              )}
            </div>
          </section>
        </div>
      </div>
    </div>
  )
}
