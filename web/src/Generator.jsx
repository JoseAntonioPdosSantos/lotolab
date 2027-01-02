import { useEffect, useRef, useState } from 'react'
import { api, money, pad, pct } from './api'
import Machine, { reelsFor } from './Machine'
import Rules from './Rules'
import { Appearance } from './Theme'
import { Card, Modal, Slip, useAction } from './ui'
import { Explain, Warning } from './Notices'

const chance = (v) => (v > 0 && v < 0.1 ? 'menos de 0,1%' : pct(v))

export default function Generator({ game, user, config, stats, rules, setRules, onUser, theme, onTheme }) {
  const [result, setResult] = useState(null)
  // Com o próximo concurso fechado, o plano completo já começa no seguinte.
  const [contest, setContest] = useState(game.lastNumber + (game.nextClosed && user.full ? 2 : 1))
  const [dialog, setDialog] = useState('') // 'aviso' ou 'chance'
  const { busy, message, run } = useAction()

  const games = user.full ? rules.games : Math.min(rules.games, config.freeGames)
  const [spinning, setSpinning] = useState(false)
  const [stopped, setStopped] = useState(0)
  const [shown, setShown] = useState(0)

  const max = user.full ? 50 : config.freeGames
  const setGames = (n) => setRules({ ...rules, games: Math.min(Math.max(n, 1), max) })

  const generate = () =>
    run(async () => {
      const still = matchMedia('(prefers-reduced-motion: reduce)').matches
      const wait = (ms) => new Promise((resolve) => setTimeout(resolve, still ? 0 : ms))
      setSpinning(true)
      setStopped(0)
      try {
        const [next] = await Promise.all([api('/generate', { method: 'POST', body: { game: game.id, rules: { ...rules, games } } }), wait(900)])
        setResult(next)
        setShown(0)
        const cols = reelsFor(game.pick)
        for (let col = 1; col <= cols; col++) {
          setStopped(col)
          await wait(1300 / cols)
        }
        if (!user.hideWarning) setDialog('aviso')
      } finally {
        setSpinning(false)
      }
    })
  const ready = result && !spinning
  // As setas aparecem enquanto os jogos ainda estão abaixo da tela.
  const list = useRef(null)
  const [below, setBelow] = useState(false)
  // Com as regras fechadas o botão flutua no meio da tela, mas nunca em cima do Girar.
  // Abertas, ele fica parado abaixo dos painéis, para não cobrir as regras nem a barra de salvar.
  const spin = useRef(null)
  const more = useRef(null)
  const [covering, setCovering] = useState(false)
  // Só visual: diz se o painel de regras está aberto. Quem abre e fecha é o próprio <details>.
  const [open, setOpen] = useState(false)
  useEffect(() => {
    if (!ready) return setBelow(false)
    const check = () => {
      setBelow(list.current?.getBoundingClientRect().top > innerHeight - 160)
      const button = more.current
      if (!button) return
      const girar = spin.current.getBoundingClientRect()
      // A folga existe porque o Girar e o botão pulsam, e a medida muda um pouco a cada instante.
      setCovering(!open && girar.bottom > button.offsetTop - 8 && girar.top < button.offsetTop + button.offsetHeight + 8)
    }
    check()
    addEventListener('scroll', check, { passive: true })
    addEventListener('resize', check)
    return () => {
      removeEventListener('scroll', check)
      removeEventListener('resize', check)
    }
  }, [ready, result, below, open])
  // Depois de cada giro (e do aviso fechado), sobe a tela o bastante para o Girar ficar acima do botão.
  const lifted = useRef(null)
  useEffect(() => {
    if (!ready || open || dialog || !below || lifted.current === result || !more.current) return
    lifted.current = result
    const hidden = spin.current.getBoundingClientRect().bottom + 16 - more.current.offsetTop
    if (hidden > 0) scrollBy({ top: hidden, behavior: 'smooth' })
  }, [ready, open, dialog, below, result])
  const toggled = (e) => {
    const panel = e.currentTarget
    setOpen(panel.open)
    // Mexer no painel não pode disparar a rolagem automática do giro.
    if (ready) lifted.current = result
    // Ao fechar, o botão que reabre (e segue com o foco) continua à vista.
    if (!panel.open) panel.querySelector('summary').scrollIntoView({ block: 'nearest' })
  }
  const step = (d) => setShown((i) => (i + d + result.games.length) % result.games.length)
  const save = () =>
    run(
      () => api('/bets', { method: 'POST', body: { game: game.id, contest, games: result.games } }),
      `Jogos salvos no concurso ${contest}. A conferência aparece em "Meus jogos".`,
    )
  const copy = () =>
    run(
      () => navigator.clipboard.writeText(result.games.map((g, i) => `Jogo ${i + 1}: ${g.map(pad).join(' ')}`).join('\n')),
      'Jogos copiados.',
    )

  const current = result?.games[shown]
  const caption = current ? `Jogo ${shown + 1} de ${result.games.length}` : `Último sorteio, concurso ${game.lastNumber}`

  return (
    <div className={open ? 'generator rules-open' : 'generator'}>
      <section className="cabinet">
        <h2>
          {game.name} {game.lastNumber + 1}
        </h2>
        <div className="display" aria-live="polite">
          {ready ? (
            <>
              <strong className="big">{chance(result.chances[0].pct)}</strong>
              <span>
                de chance de pelo menos um jogo {result.chances[0].label}{'\u00a0'}
                <button className="info" onClick={() => setDialog('chance')} aria-label="De onde vem essa porcentagem?">
                  i
                </button>
              </span>
            </>
          ) : (
            <span>{spinning ? 'Girando os rolos…' : 'Toque em girar para gerar seus jogos'}</span>
          )}
        </div>
        <Machine game={game} numbers={current ?? stats.last} spinning={spinning} stopped={stopped} caption={caption} />
        <div className="pager">
          {ready && (
            <button className="chip arrow" onClick={() => step(-1)} aria-label="Jogo anterior">
              ‹
            </button>
          )}
          {ready ? (
            <span className="marquee" aria-label={caption}>
              <small>Jogo</small>
              <b key={shown}>{shown + 1}</b>
              <small>de {result.games.length}</small>
            </span>
          ) : (
            <span>{spinning ? '\u00a0' : caption}</span>
          )}
          {ready && (
            <button className="chip arrow next" onClick={() => step(1)} aria-label="Próximo jogo">
              ›
            </button>
          )}
        </div>
        <div className="controls">
          <div className="stepper">
            <small>Jogos</small>
            <div>
              <button className="chip" onClick={() => setGames(games - 1)} disabled={games <= 1} aria-label="Menos um jogo">
                −
              </button>
              <b className="window" key={games}>
                {games}
              </b>
              <button className="chip" onClick={() => setGames(games + 1)} disabled={games >= max} aria-label="Mais um jogo">
                +
              </button>
            </div>
          </div>
          <button ref={spin} className="spin" onClick={generate} disabled={busy} aria-label="Gerar jogos">
            Girar
          </button>
          <div className="stepper">
            <small>Custo</small>
            <b className="window cost" key={games}>
              {money(games * game.price)}
            </b>
          </div>
        </div>
        {!result && message && <p className="message">{message}</p>}
      </section>
      {/* Abaixo da máquina, para não empurrar o Girar para trás do menu no celular. */}
      <div className="appearance-slot">
        <Appearance theme={theme} onChange={onTheme} />
      </div>
      {user.full ? (
        <details className="card setup" onToggle={toggled}>
          <summary aria-expanded={open} aria-controls="regras">
            <span className="setup-title">Ajustar regras</span>
            <span className="setup-hide">Ocultar regras</span>
          </summary>
          <div id="regras" className="setup-body">
            <Rules game={game} rules={rules} stats={stats} onChange={setRules} />
          </div>
        </details>
      ) : (
        <p className="card">
          Plano grátis: até {config.freeGames} jogos com as regras padrão. As demais opções estão no plano completo.
        </p>
      )}
      {(below || (open && ready)) && (
        <button ref={more} className={open ? 'more inline' : covering ? 'more covering' : 'more'} onClick={() => list.current.scrollIntoView({ behavior: 'smooth' })}>
          Ver seus jogos
          <span aria-hidden="true" />
          <span aria-hidden="true" />
        </button>
      )}
      <div ref={list} className="anchor" />
      {ready && (
        <Card className="result" title="Seus jogos">
          {result.conflicts?.length > 0 && (
            <p className="message">Não deu para cumprir tudo. Regras em conflito: {result.conflicts.join(', ')}.</p>
          )}
          <p>
            {result.chances
              .slice(1)
              .map((c) => `${c.label}: ${chance(c.pct)}`)
              .join(' · ')}
            {game.note && <small> {game.note}</small>}
          </p>
          <div className={game.n > 25 ? 'slips wide' : 'slips'}>
            {result.games.map((g, i) => (
              <figure key={g.join()}>
                <figcaption>Jogo {i + 1}</figcaption>
                <Slip game={game} numbers={g} />
              </figure>
            ))}
          </div>
          {game.nextClosed && (
            <p className="message">
              O concurso {game.lastNumber + 1} (sorteio em {game.nextDate}) já não aceita jogos.
              {!user.full && ' Volte depois do resultado para salvar no próximo.'}
            </p>
          )}
          <div className="row savebar">
            Concurso <input type="number" value={contest} onChange={(e) => setContest(Number(e.target.value))} />
            <button onClick={save} disabled={busy}>
              Salvar jogos
            </button>
            <button className="secondary" onClick={copy}>
              Copiar
            </button>
          </div>
          {message && <p className="message">{message}</p>}
        </Card>
      )}
      {dialog === 'chance' && result && (
        <Modal title="De onde vem essa porcentagem?" onClose={() => setDialog('')}>
          <Explain game={game} games={result.games.length} chance={chance(result.chances[0].pct)} />
        </Modal>
      )}
      {dialog === 'aviso' && <Warning onClose={() => setDialog('')} onHidden={onUser} />}
    </div>
  )
}
