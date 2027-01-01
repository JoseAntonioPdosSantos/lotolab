import { useState } from 'react'
import { api, money, pad, pct } from './api'
import Rules from './Rules'
import { Balls, Card, useAction } from './ui'

const chance = (v) => (v > 0 && v < 0.1 ? 'menos de 0,1%' : pct(v))

export default function Generator({ game, user, config, stats, rules, setRules }) {
  const [result, setResult] = useState(null)
  const [contest, setContest] = useState(game.lastNumber + 1)
  const { busy, message, run } = useAction()

  const games = user.full ? rules.games : Math.min(rules.games, config.freeGames)
  const generate = () =>
    run(async () => setResult(await api('/generate', { method: 'POST', body: { game: game.id, rules: { ...rules, games } } })))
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

  return (
    <>
      <Card title={`${game.name}: concurso ${game.lastNumber + 1}`}>
        {user.full ? (
          <Rules game={game} rules={rules} stats={stats} onChange={setRules} />
        ) : (
          <div className="row">
            Quantos jogos
            <input
              type="number"
              min="1"
              max={config.freeGames}
              value={games}
              onChange={(e) => setRules({ ...rules, games: Number(e.target.value) })}
            />
            <small>
              Plano grátis: até {config.freeGames} jogos com as regras padrão. As demais opções estão no plano completo.
            </small>
          </div>
        )}
        <button onClick={generate} disabled={busy}>
          🎲 Gerar jogos
        </button>{' '}
        <small>{money(games * game.price)} por concurso</small>
        {message && <p className="message">{message}</p>}
      </Card>
      {result && (
        <Card title="Seus jogos">
          {result.conflicts?.length > 0 && (
            <p className="message">Não deu para cumprir tudo. Regras em conflito: {result.conflicts.join(', ')}.</p>
          )}
          <p>
            Chance de pelo menos um jogo {result.chances[0].label}:{' '}
            <strong className="big">{chance(result.chances[0].pct)}</strong>
            <br />
            <small>
              {result.chances
                .slice(1)
                .map((c) => `${c.label}: ${chance(c.pct)}`)
                .join(' · ')}
            </small>
            {game.note && <small> {game.note}</small>}
          </p>
          {result.games.map((g, i) => (
            <div className="game" key={g.join()}>
              <b>Jogo {i + 1}</b>
              <Balls numbers={g} />
            </div>
          ))}
          <div className="row">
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
    </>
  )
}
