import { useState } from 'react'
import { api, money, pct } from './api'
import Rules from './Rules'
import { Bar, Card, useAction } from './ui'

export default function Backtest({ stats, rules, setRules }) {
  const [last, setLast] = useState(500)
  const [result, setResult] = useState(null)
  const { busy, message, run } = useAction()
  const test = () => run(async () => setResult(await api('/backtest', { method: 'POST', body: { rules, last } })))

  return (
    <>
      <Card title="Testar suas regras no passado">
        <p>Em cada concurso as regras usam somente o que havia saído antes. Até 20 jogos por concurso.</p>
        <Rules rules={rules} stats={stats} onChange={setRules} />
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
          <Bar label="Algum 11+" value={result.with11} />
          <Bar label="Algum 12+" value={result.with12} />
          <p>
            {[11, 12, 13, 14, 15].map((h) => `${h} acertos: ${result.hits[h]}`).join(' · ')}
          </p>
          <p>
            Gasto {money(result.spent)} · prêmios {money(result.won)} · saldo {money(result.won - result.spent)}
          </p>
          <small>Acertos com 11 ou mais em jogos ao acaso: {pct(10.6)} por jogo.</small>
        </Card>
      )}
    </>
  )
}
