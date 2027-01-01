import { useState } from 'react'
import { api, money } from './api'
import Rules from './Rules'
import { Bar, Card, useAction } from './ui'

export default function Backtest({ game, stats, rules, setRules }) {
  const [last, setLast] = useState(500)
  const [result, setResult] = useState(null)
  const { busy, message, run } = useAction()
  const test = () => run(async () => setResult(await api('/backtest', { method: 'POST', body: { game: game.id, rules, last } })))

  return (
    <>
      <Card title={`Testar regras no passado: ${game.name}`}>
        <p>Em cada concurso as regras usam somente o que havia saído antes. Até 20 jogos por concurso.</p>
        <Rules game={game} rules={rules} stats={stats} onChange={setRules} />
        <div className="row">
          Últimos <input type="number" value={last} onChange={(e) => setLast(Number(e.target.value))} /> concursos
          <button onClick={test} disabled={busy}>
            {busy ? 'Calculando…' : 'Testar'}
          </button>
        </div>
        {message && <p className="message">{message}</p>}
      </Card>
      {result && (
        <Card title={`${result.contests} concursos, ${result.games} jogos`}>
          <Bar label="Com prêmio" value={result.withPrize} />
          <p>{game.tiers.map((h) => `${h} acertos: ${result.hits[h] ?? 0}`).join(' · ')}</p>
          <p>
            Gasto {money(result.spent)} · prêmios {money(result.won)} · saldo {money(result.won - result.spent)}
          </p>
        </Card>
      )}
    </>
  )
}
