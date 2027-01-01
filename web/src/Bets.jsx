import { useEffect, useState } from 'react'
import { api, money } from './api'
import { Balls, Card, useAction } from './ui'

export default function Bets() {
  const [bets, setBets] = useState([])
  const { message, run } = useAction()
  const load = () => run(async () => setBets(await api('/bets')))
  useEffect(() => {
    load()
  }, [])

  const remove = (id) =>
    run(async () => {
      await api('/bets/' + id, { method: 'DELETE' })
      setBets(await api('/bets'))
    })

  const drawn = bets.filter((b) => b.drawn)
  const spent = drawn.length * 3.5
  const won = drawn.reduce((t, b) => t + b.prize, 0)
  const contests = [...new Set(bets.map((b) => b.contest))]

  return (
    <>
      <Card title="Seu painel">
        <div className="tiles">
          <div>
            <b>{drawn.length}</b>jogos conferidos
          </div>
          <div>
            <b>{drawn.filter((b) => b.hits >= 11).length}</b>com 11 ou mais
          </div>
          <div>
            <b>{drawn.reduce((m, b) => Math.max(m, b.hits), 0)}</b>melhor resultado
          </div>
          <div>
            <b>{money(spent)}</b>gasto
          </div>
          <div>
            <b>{money(won)}</b>prêmios
          </div>
          <div>
            <b>{money(won - spent)}</b>saldo
          </div>
        </div>
        <small>Valores estimados: R$ 3,50 por jogo; 11, 12 e 13 acertos pagam R$ 7, 14 e 35.</small>
        {message && <p className="message">{message}</p>}
      </Card>
      {bets.length === 0 && <Card>Você ainda não salvou jogos.</Card>}
      {contests.map((c) => (
        <Card key={c} title={`Concurso ${c}`}>
          {bets
            .filter((b) => b.contest === c)
            .map((b) => (
              <div className="game" key={b.id}>
                {b.drawn ? (
                  <b>
                    {b.hits} acertos {b.hits >= 11 && '🎉 ' + money(b.prize)}
                  </b>
                ) : (
                  <span className="row">
                    Aguardando sorteio
                    <button className="secondary" onClick={() => remove(b.id)}>
                      Apagar
                    </button>
                  </span>
                )}
                <Balls numbers={b.numbers} kind={(n) => (b.matched.includes(n) ? 'fixed' : '')} />
              </div>
            ))}
        </Card>
      ))}
    </>
  )
}
