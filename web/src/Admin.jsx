import { useEffect, useState } from 'react'
import { api } from './api'
import { Balls, Card, columns, numbersOf, useAction, PasswordInput } from './ui'

export default function Admin({ game, reload }) {
  const empty = () => Array.from({ length: game.sets }, () => [])
  const [sets, setSets] = useState(empty)
  const [number, setNumber] = useState(game.lastNumber + 1)
  const [date, setDate] = useState('')
  const [prizes, setPrizes] = useState(() => Array.from({ length: game.sets }, () => ({})))
  const [users, setUsers] = useState([])
  const draws = useAction()
  const accounts = useAction()

  useEffect(() => {
    accounts.run(async () => setUsers(await api('/users')))
  }, [])

  const pick = (i, n) =>
    setSets((all) =>
      all.map((s, j) =>
        j !== i ? s : s.includes(n) ? s.filter((x) => x !== n) : s.length < game.drawn ? [...s, n] : s,
      ),
    )
  const complete = sets.every((s) => s.length === game.drawn)
  const setPrize = (i, tier, value) =>
    setPrizes((all) => all.map((p, j) => (j === i ? { ...p, [tier]: Number(value) } : p)))

  const sync = () =>
    draws.run(async () => {
      const { added } = await api('/draws/sync?game=' + game.id, { method: 'POST' })
      await reload()
      if (!added) throw new Error('Nenhum concurso novo.')
    }, 'Resultados atualizados.')

  const save = () =>
    draws.run(async () => {
      const [y, m, d] = date.split('-')
      await api('/draws', {
        method: 'POST',
        body: { game: game.id, number, date: date ? `${d}/${m}/${y}` : '', sets, prizes },
      })
      setSets(empty())
      setNumber(number + 1)
      await reload()
    }, 'Resultado gravado. Os jogos salvos já foram conferidos.')

  const upload = (e) => {
    const file = e.target.files[0]
    if (!file) return
    draws.run(async () => {
      await api('/draws/import', { method: 'POST', raw: file })
      await reload()
    }, 'Planilha importada.')
    e.target.value = ''
  }

  const createUser = (e) => {
    e.preventDefault()
    const form = e.target
    const body = Object.fromEntries(new FormData(form))
    accounts.run(async () => {
      await api('/users', { method: 'POST', body })
      setUsers(await api('/users'))
      form.reset()
    }, 'Conta criada.')
  }

  const resetPassword = (u) => {
    const password = window.prompt(`Nova senha de ${u.username} (mínimo 8)`)
    if (password) accounts.run(() => api(`/users/${u.id}/password`, { method: 'POST', body: { password } }), 'Senha trocada.')
  }

  const setPlan = (u, days) =>
    accounts.run(async () => {
      if (!window.confirm(days ? `Liberar ${days} dias para ${u.username}?` : `Voltar ${u.username} ao grátis?`)) return
      await api(`/users/${u.id}/plan`, { method: 'POST', body: { days } })
      setUsers(await api('/users'))
    })

  const unblock = (u) =>
    accounts.run(async () => {
      await api(`/users/${u.id}/unblock`, { method: 'POST' })
      setUsers(await api('/users'))
    })

  const remove = (u) =>
    accounts.run(async () => {
      if (!window.confirm(`Excluir a conta ${u.username} e todos os jogos dela?`)) return
      await api('/users/' + u.id, { method: 'DELETE' })
      setUsers(await api('/users'))
    })

  return (
    <>
      <Card title={`Atualizar resultados: ${game.name}`}>
        <div className="row">
          <button onClick={sync} disabled={draws.busy}>
            Buscar na Caixa
          </button>
          {game.id === 'lotofacil' && (
            <label>
              ou enviar a planilha <input type="file" accept=".xlsx" onChange={upload} />
            </label>
          )}
        </div>
        <h3>Ou digite o resultado</h3>
        {sets.map((s, i) => (
          <div key={i}>
            <b>
              {game.sets > 1 && `${i + 1}º sorteio: `}
              {s.length}/{game.drawn} dezenas
            </b>
            <Balls numbers={numbersOf(game)} kind={(n) => (s.includes(n) ? 'fixed' : '')} onPick={(n) => pick(i, n)} className="volante" cols={columns(game.n)} />
            <div className="row">
              {game.tiers.map((t) => (
                <label key={t}>
                  Prêmio {t}{' '}
                  <input type="number" min="0" value={prizes[i][t] ?? ''} onChange={(e) => setPrize(i, t, e.target.value)} />
                </label>
              ))}
            </div>
          </div>
        ))}
        <div className="row">
          Concurso <input type="number" value={number} onChange={(e) => setNumber(Number(e.target.value))} />
          Data <input type="date" value={date} onChange={(e) => setDate(e.target.value)} />
          <button onClick={save} disabled={!complete || draws.busy}>
            Gravar
          </button>
        </div>
        {draws.message && <p className="message">{draws.message}</p>}
      </Card>
      <Card title="Contas">
        <form className="row" onSubmit={createUser}>
          <input name="username" placeholder="usuário" required minLength={3} />
          <PasswordInput name="password" placeholder="senha (mínimo 8)" autoComplete="new-password" required minLength={8} />
          <button>Criar conta</button>
        </form>
        {users.map((u) => (
          <div className="row game" key={u.id}>
            <b>{u.username}</b>
            <small>
              {u.email} ·{' '}
              {u.blocked && 'BLOQUEADA (idade) · '}
              {u.admin
                ? 'administrador'
                : u.full
                  ? 'completo até ' + new Date(u.paidUntil * 1000).toLocaleDateString('pt-BR')
                  : 'grátis'}
            </small>
            {!u.admin && (
              <>
                <button onClick={() => setPlan(u, 30)}>+30 dias</button>
                {u.full && (
                  <button className="secondary" onClick={() => setPlan(u, 0)}>
                    Voltar ao grátis
                  </button>
                )}
                {u.blocked && (
                  <button className="secondary" onClick={() => unblock(u)}>
                    Desbloquear
                  </button>
                )}
                <button className="secondary" onClick={() => remove(u)}>
                  Excluir
                </button>
              </>
            )}
            <button className="secondary" onClick={() => resetPassword(u)}>
              Trocar senha
            </button>
          </div>
        ))}
        {accounts.message && <p className="message">{accounts.message}</p>}
      </Card>
    </>
  )
}
