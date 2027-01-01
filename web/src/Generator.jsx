import { useState } from 'react'
import { api, money, pad, pct } from './api'
import Rules from './Rules'
import { Balls, Card, useAction } from './ui'

export default function Generator({ user, config, stats, rules, setRules }) {
  const [result, setResult] = useState(null)
  const [contest, setContest] = useState(stats.lastNumber + 1)
  const { busy, message, run } = useAction()

  const games = user.full ? rules.games : Math.min(rules.games, config.freeGames)
  const generate = () =>
    run(async () => setResult(await api('/generate', { method: 'POST', body: { ...rules, games } })))
  const save = () =>
    run(
      () => api('/bets', { method: 'POST', body: { contest, games: result.games } }),
      `Jogos salvos no concurso ${contest}. A conferência aparece em "Meus jogos".`,
    )
  const copy = () =>
    run(
      () => navigator.clipboard.writeText(result.games.map((g, i) => `Jogo ${i + 1}: ${g.map(pad).join(' ')}`).join('\n')),
      'Jogos copiados.',
    )

  return (
    <>
      <Card title={`Gerador para o concurso ${stats.lastNumber + 1}`}>
        {user.full ? (
          <Rules rules={rules} stats={stats} onChange={setRules} />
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
        <small>{money(games * 3.5)} por concurso</small>
        {message && <p className="message">{message}</p>}
      </Card>
      {result && (
        <Card title="Seus jogos">
          {result.conflicts?.length > 0 && (
            <p className="message">Não deu para cumprir tudo. Regras em conflito: {result.conflicts.join(', ')}.</p>
          )}
          <p>
            Chance de pelo menos um fazer 11 ou mais: <strong className="big">{pct(result.p11)}</strong>
            <br />
            <small>
              12 ou mais: {pct(result.p12)} · 13 ou mais: {pct(result.p13)}
            </small>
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
