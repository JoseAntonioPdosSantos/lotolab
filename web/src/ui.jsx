import { useState } from 'react'
import { pad, pct } from './api'

export function Balls({ numbers, kind = () => '', onPick }) {
  const Tag = onPick ? 'button' : 'span'
  return (
    <div className="balls">
      {numbers.map((n, i) => (
        <Tag
          key={n}
          type={onPick ? 'button' : undefined}
          className={'ball ' + kind(n)}
          style={{ animationDelay: `${i * 30}ms` }}
          onClick={onPick ? () => onPick(n) : undefined}
        >
          {pad(n)}
        </Tag>
      ))}
    </div>
  )
}

export const ALL = Array.from({ length: 25 }, (_, i) => i + 1)

export function Card({ title, children }) {
  return (
    <section className="card">
      {title && <h2>{title}</h2>}
      {children}
    </section>
  )
}

export function Bar({ label, value, note }) {
  return (
    <div className="bar">
      <span>{label}</span>
      <div className="track">
        <div className="fill" style={{ width: `${value}%` }} />
      </div>
      <span>
        {pct(value)} {note && <small>{note}</small>}
      </span>
    </div>
  )
}

// useAction executa chamadas à API mostrando andamento e erros.
export function useAction() {
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')
  const run = async (fn, done) => {
    setBusy(true)
    setMessage('')
    try {
      await fn()
      if (done) setMessage(done)
    } catch (e) {
      setMessage(e.message)
    } finally {
      setBusy(false)
    }
  }
  return { busy, message, run }
}
