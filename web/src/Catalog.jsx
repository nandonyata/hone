import { useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { ArrowDown, ArrowRight, Check, ChevronRight, Circle, Code2, Database, Layers3, Search, Terminal, X } from 'lucide-react'
import { challengeKey } from './api'

export default function Catalog({ catalog, progress }) {
  const { tracks, levels } = catalog
  const [params, setParams] = useSearchParams()
  const track = tracks.find((item) => item.id === params.get('track')) || tracks[0]
  const level = levels.includes(params.get('level')) ? params.get('level') : levels[0]
  const [search, setSearch] = useState('')
  const atLevel = track.challenges.filter((challenge) => challenge.level === level)
  const challenges = atLevel.filter(({ title, concept }) =>
    `${title} ${concept}`.toLowerCase().includes(search.trim().toLowerCase()),
  )
  const solved = (item) => item.challenges.filter((challenge) => progress[challengeKey(item.id, challenge.id)]?.solved).length
  const count = tracks.reduce((total, item) => total + item.challenges.length, 0)
  const start = track.challenges.find((challenge) => !progress[challengeKey(track.id, challenge.id)]?.solved) || track.challenges[0]

  return (
    <>
      <section className="hero">
        <div className="hero-inner">
          <p className="eyebrow"><span className="status-dot" /> THE RECALL WORKSHOP</p>
          <h1>Practice by hand.<br /><span>Keep it sharp.</span></h1>
          <p className="hero-description">Recall programming and database skills by writing real code from scratch. Manual practice by default. No AI hints.</p>
          <div className="mt-7 flex flex-wrap items-center gap-4">
            <Link className="button button-primary hero-button" to={`/practice/${track.id}/${start.id}`}>Start practicing <ArrowRight size={17} /></Link>
            <a className="hero-secondary" href="#tracks">Explore tracks <ArrowDown size={15} /></a>
          </div>
        </div>
        <div className="hero-visual" aria-hidden="true">
          <div className="hero-terminal">
            <div className="hero-terminal-head"><span><i /><i /><i /></span><Terminal size={15} /> workshop</div>
            <div className="hero-terminal-body">
              <p><span className="text-accent">$</span> hone practice</p>
              <p className="text-muted">01&nbsp;&nbsp; Read the challenge</p>
              <p className="text-muted">02&nbsp;&nbsp; Write from memory</p>
              <p className="text-muted">03&nbsp;&nbsp; Run and repeat</p>
              <p className="mt-4 text-accent">› <span className="cursor-block" /></p>
            </div>
          </div>
          <div className="hero-visual-meta"><span><span className="status-dot" /> WORKSPACE READY</span><span>MANUAL MODE</span></div>
        </div>
        <div className="hero-meta"><span>{String(tracks.length).padStart(2, '0')} TRACKS</span><span>{count} CHALLENGES</span><span>{levels.length} LEVELS</span></div>
      </section>

      <section id="tracks" className="section-space" aria-labelledby="tracks-title">
        <p className="eyebrow"><Layers3 size={14} /> LEARNING TRACKS</p>
        <h2 id="tracks-title" className="section-title">Choose a track</h2>
        <div className="mt-5 grid gap-3 sm:grid-cols-2">
          {tracks.map((item) => {
            const Icon = item.kind === 'database' ? Database : Code2
            return (
              <button type="button" className="track-card" key={item.id} aria-pressed={track.id === item.id} onClick={() => {
                setParams({ track: item.id, level })
                setSearch('')
              }}>
                <span className={`track-icon ${item.kind === 'database' ? 'track-icon-db' : ''}`}><Icon size={22} /></span>
                <span className="grid gap-1 text-left">
                  <strong>{item.title}</strong>
                  <span className="text-sm text-muted">{item.kind === 'database' ? 'Database' : 'Programming language'} · {item.challenges.length} challenges</span>
                </span>
                <span className="ml-auto hidden text-xs text-muted sm:block">{solved(item)}/{item.challenges.length} solved</span>
                <ChevronRight size={16} className="ml-auto shrink-0 text-muted sm:ml-1" />
              </button>
            )
          })}
        </div>
      </section>

      <section className="section-space mb-12" aria-labelledby="challenges-title">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <p className="eyebrow"><Terminal size={14} /> PRACTICE SET</p>
            <h2 id="challenges-title" className="section-title">{track.title} challenges</h2>
          </div>
          <div className="search-field">
            <Search size={16} className="shrink-0 text-muted" />
            <input type="search" value={search} onChange={(event) => setSearch(event.target.value)} aria-label="Search challenges" placeholder="Search challenges" />
            {search && <button className="icon-button" aria-label="Clear search" onClick={() => setSearch('')}><X size={14} /></button>}
          </div>
        </div>
        <div className="level-nav" aria-label="Filter by level">
          {levels.map((item) => (
            <button type="button" key={item} aria-pressed={level === item} onClick={() => setParams({ track: track.id, level: item })}>
              {item} <span>{track.challenges.filter((challenge) => challenge.level === item).length}</span>
            </button>
          ))}
        </div>
        {challenges.length ? (
          <ul className="challenge-list" aria-label={`${track.title} ${level} challenges`}>
            <li className="list-head" aria-hidden="true"><span>#</span><span>CHALLENGE</span><span>CONCEPT</span><span>STATUS</span><span /></li>
            {challenges.map((challenge) => {
              const index = atLevel.indexOf(challenge)
              const done = progress[challengeKey(track.id, challenge.id)]?.solved
              return (
                <li key={challenge.id}>
                  <Link className="challenge-row" to={`/practice/${track.id}/${challenge.id}`}>
                    <span className="font-mono text-xs text-muted">{String(index + 1).padStart(2, '0')}</span>
                    <span className="min-w-0 font-medium">{challenge.title}<span className="mt-1 block text-xs font-normal text-muted sm:hidden">{challenge.concept}</span></span>
                    <span className="hidden text-sm text-muted sm:block">{challenge.concept}</span>
                    <span className={`challenge-status ${done ? 'text-accent' : 'text-muted'}`}>
                      {done ? <Check size={15} /> : <Circle size={12} />}
                      <span className="sr-only sm:not-sr-only">{done ? 'Solved' : 'Unsolved'}</span>
                    </span>
                    <ChevronRight size={15} className="text-muted" />
                  </Link>
                </li>
              )
            })}
          </ul>
        ) : (
          <p className="empty">{atLevel.length ? 'No challenges match your search.' : `No ${level} challenges in this track yet.`}</p>
        )}
      </section>
    </>
  )
}
