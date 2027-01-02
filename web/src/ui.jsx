import { useEffect, useRef, useState } from 'react'
import { pad, pct } from './api'

export function Balls({ numbers, kind = () => '', onPick, className = '', cols, label }) {
  const Tag = onPick ? 'button' : 'span'
  return (
    <div
      className={['balls', numbers.length > 30 ? 'small' : '', className].join(' ')}
      style={cols && { '--cols': cols }}
      role={label ? 'img' : undefined}
      aria-label={label}
    >
      {numbers.map((n, i) => (
        <Tag
          key={n}
          type={onPick ? 'button' : undefined}
          className={'ball ' + kind(n)}
          style={{ animationDelay: `${cols ? (i % cols) * (700 / cols) : Math.min(i * 30, 900)}ms` }} // por coluna, como um rolo
          aria-pressed={onPick ? kind(n) !== '' : undefined}
          onClick={onPick ? () => onPick(n) : undefined}
        >
          {pad(n)}
        </Tag>
      ))}
    </div>
  )
}

export const numbersOf = (game) => Array.from({ length: game.n }, (_, i) => game.min + i)

// columns é a largura do volante conforme o total de dezenas da modalidade.
export const columns = (n) => (n <= 25 ? 5 : n <= 31 ? 7 : 10)

// Slip desenha um jogo como no volante: todas as casas, com as dezenas jogadas marcadas.
export function Slip({ game, numbers, hit = [] }) {
  const kind = (n) => (hit.includes(n) ? 'on hit' : numbers.includes(n) ? 'on' : 'off')
  const label = 'Dezenas ' + numbers.map(pad).join(', ') + (hit.length ? '. Acertos: ' + hit.map(pad).join(', ') : '')
  return <Balls numbers={numbersOf(game)} kind={kind} className="volante slip" cols={columns(game.n)} label={label} />
}

export function Card({ title, children, className = '' }) {
  return (
    <section className={'card ' + className}>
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

// Modal é uma janela por cima da tela. Fecha no botão, no Esc ou clicando fora.
export function Modal({ title, onClose, children }) {
  const ref = useRef(null)
  useEffect(() => {
    ref.current.showModal()
  }, [])
  return (
    <dialog ref={ref} className="modal" onClose={onClose} onClick={(e) => e.target === ref.current && ref.current.close()}>
      <div>
        <h2>{title}</h2>
        {children}
        <form method="dialog">
          <button>Entendi</button>
        </form>
      </div>
    </dialog>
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
