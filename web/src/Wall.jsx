import { useEffect, useState } from 'react'
import { api } from './api'
import { Card, Slip, useAction } from './ui'

const when = (seconds) =>
  new Date(seconds * 1000).toLocaleString('pt-BR', { timeZone: 'America/Sao_Paulo', dateStyle: 'short', timeStyle: 'short' })

const reactions = [
  ['sorte', '🍀', 'Boa sorte'],
  ['parabens', '👏', 'Parabéns'],
  ['quase', '😮', 'Quase!'],
]

// Wall é o mural público dos jogos publicados. Sem user, quem vê é um visitante.
export default function Wall({ user }) {
  const [posts, setPosts] = useState(null)
  const [only, setOnly] = useState('')
  const { busy, message, run } = useAction()
  const load = async () => setPosts(await api('/wall'))
  useEffect(() => {
    run(load)
  }, [])
  const remove = (p) =>
    run(async () => {
      if (p.mine) await api(`/bets/${p.id}/private`, { method: 'POST', body: { private: true } })
      else await api('/wall/' + p.id, { method: 'DELETE' })
      await load()
    })
  const react = (p, kind) =>
    run(async () => {
      await api(`/wall/${p.id}/react`, { method: 'POST', body: { kind, on: !p.reacted.includes(kind) } })
      await load()
    })
  const names = [...new Map(posts?.map((p) => [p.game, p.name])).entries()]
  const list = posts?.filter((p) => !only || p.game === only) ?? []

  return (
    <>
      <Card title="🏆 Mural da sorte">
        <p className="trust">
          ✅ Todos estes jogos foram <b>registrados no lotolab antes do sorteio</b> e conferidos automaticamente pelo
          sistema.
        </p>
        <p>
          <small>
            Não há como garantir que foram registrados em uma lotérica: <b>acerto aqui não é prêmio recebido</b>. Mostramos
            até 3 jogos de cada pessoa por concurso.
          </small>
        </p>
        {names.length > 1 && (
          <div className="games">
            {[['', 'Todos'], ...names].map(([id, name]) => (
              <button key={id} className={id === only ? 'active' : ''} onClick={() => setOnly(id)}>
                {name}
              </button>
            ))}
          </div>
        )}
        {message && <p className="message">{message}</p>}
        {posts?.length === 0 && <p>Ninguém publicou ainda. Os jogos aparecem aqui depois do sorteio.</p>}
      </Card>
      <div className="wall">
        {list.map((p) => (
          <article className={p.won ? 'post won' : 'post'} key={p.id}>
            <header>
              {p.photo ? (
                <img className="avatar" src={`/api/wall/${p.id}/photo`} alt="" />
              ) : (
                <span className="avatar" aria-hidden="true">
                  {p.author ? p.author[0].toUpperCase() : '?'}
                </span>
              )}
              <div>
                <b>{p.author || 'Jogador anônimo'}</b>
                <small>
                  {p.name} {p.contest} · {p.date}
                </small>
              </div>
            </header>
            <strong>
              {p.hits} acertos {p.won && <em>faixa premiada</em>}
            </strong>
            <Slip game={p} numbers={p.numbers} hit={p.matched} />
            <small>✅ Registrado em {when(p.savedAt)}, antes do sorteio.</small>
            <small>
              Neste concurso: {p.checked} jogo(s) conferido(s) no lotolab, {p.prized} em faixa premiada.
            </small>
            <div className="reactions">
              {reactions.map(([kind, icon, label]) => (
                <button
                  key={kind}
                  className={p.reacted.includes(kind) ? 'reaction on' : 'reaction'}
                  aria-pressed={p.reacted.includes(kind)}
                  aria-label={`${label}: ${p.reactions[kind] ?? 0}`}
                  title={user ? label : 'Entre na sua conta para reagir'}
                  disabled={!user || p.mine || busy}
                  onClick={() => react(p, kind)}
                >
                  <span aria-hidden="true">{icon}</span> {label}
                  {p.reactions[kind] > 0 && <b key={p.reactions[kind]}>{p.reactions[kind]}</b>}
                </button>
              ))}
            </div>
            {(p.mine || user?.admin) && (
              <button className="secondary share" onClick={() => remove(p)}>
                {p.mine ? 'Tornar privado' : 'Remover do mural'}
              </button>
            )}
          </article>
        ))}
      </div>
    </>
  )
}
