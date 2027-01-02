import { useEffect, useState } from 'react'
import { api, money } from './api'
import { Balls, Card, Slip, useAction } from './ui'

export default function Bets({ game, user, onSeen }) {
  const [bets, setBets] = useState([])
  const { message, run } = useAction()
  const load = () =>
    run(async () => {
      const list = await api('/bets?game=' + game.id)
      setBets(list)
      const latest = list.find((b) => b.drawn) // a lista vem do concurso mais novo
      if (!latest) return
      await api('/seen', { method: 'POST', body: { game: game.id, contest: latest.contest } })
      onSeen()
    })
  useEffect(() => {
    load()
  }, [])

  const remove = (id) =>
    run(async () => {
      await api('/bets/' + id, { method: 'DELETE' })
      setBets(await api('/bets?game=' + game.id))
    })

  const setPrivate = (b) =>
    run(async () => {
      await api(`/bets/${b.id}/private`, { method: 'POST', body: { private: !b.private } })
      setBets(await api('/bets?game=' + game.id))
    })

  const drawn = bets.filter((b) => b.drawn)
  const spent = drawn.length * game.price
  const won = drawn.reduce((t, b) => t + b.prize, 0)
  const contests = [...new Set(bets.map((b) => b.contest))]

  return (
    <>
      <Card title={`Seu painel: ${game.name}`}>
        <div className="tiles">
          <div>
            <b>{drawn.length}</b>jogos conferidos
          </div>
          <div>
            <b>{drawn.filter((b) => b.won).length}</b>jogos premiados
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
        <small>
          Valores estimados: {money(game.price)} por jogo e prêmios informados pela Caixa em cada concurso. {game.note}
        </small>
        {message && <p className="message">{message}</p>}
      </Card>
      {bets.length === 0 && <Card>Você ainda não salvou jogos.</Card>}
      {bets.length > 0 && (
        <p className="card">
          {user.wall === 'off' ? (
            <>Seus jogos não aparecem no mural. Para publicar, escolha como em <b>Perfil</b>.</>
          ) : (
            <>
              Depois do sorteio, seus jogos aparecem no mural{' '}
              <b>{user.wall === 'nick' ? `com o apelido ${user.nickname}` : 'como anônimo'}</b>. Marque como privado o que
              não quiser mostrar.
            </>
          )}
        </p>
      )}
      {contests.map((c) => (
        <Card key={c} title={`Concurso ${c}`}>
          <Drawing bet={bets.find((b) => b.contest === c)} />
          <div className={game.n > 25 ? 'slips wide' : 'slips'}>
          {bets
            .filter((b) => b.contest === c)
            .map((b) => (
              <div className="game" key={b.id}>
                {b.drawn ? (
                  <b className={b.won ? 'win' : undefined}>
                    {b.hits} acertos {b.won && '🎉 ' + money(b.prize)}
                  </b>
                ) : (
                  <span className="row">
                    Aguardando sorteio
                    <button className="secondary" onClick={() => remove(b.id)}>
                      Apagar
                    </button>
                  </span>
                )}
                <Slip game={game} numbers={b.numbers} hit={b.matched} />
                <button className="secondary share" onClick={() => setPrivate(b)} aria-pressed={b.private}>
                  {b.private ? '🔒 Privado: liberar' : 'Marcar como privado'}
                </button>
              </div>
            ))}
          </div>
        </Card>
      ))}
    </>
  )
}

// Drawing mostra o que saiu no concurso.
function Drawing({ bet }) {
  if (!bet.drawn) return null
  return bet.draw.map((numbers, i) => (
    <div className="drawing" key={i}>
      <small>
        {bet.draw.length > 1 ? `${i + 1}º sorteio` : 'Sorteadas'}
        {bet.date && ` em ${bet.date}`}
      </small>
      <Balls numbers={numbers} />
    </div>
  ))
}
