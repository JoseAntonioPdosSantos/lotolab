import { useEffect, useState } from 'react'
import { api } from './api'
import { ALL, Balls, Card, useAction } from './ui'

export default function Admin({ stats, reload }) {
  const [numbers, setNumbers] = useState([])
  const [number, setNumber] = useState(stats.lastNumber + 1)
  const [date, setDate] = useState('')
  const [prizes, setPrizes] = useState({ prize14: 0, prize15: 0 })
  const [users, setUsers] = useState([])
  const draws = useAction()
  const accounts = useAction()

  useEffect(() => {
    accounts.run(async () => setUsers(await api('/users')))
  }, [])

  const pick = (n) =>
    setNumbers((s) => (s.includes(n) ? s.filter((x) => x !== n) : s.length < 15 ? [...s, n] : s))

  const sync = () =>
    draws.run(async () => {
      const { added } = await api('/draws/sync', { method: 'POST' })
      await reload()
      if (!added) throw new Error('Nenhum concurso novo.')
    }, 'Resultados atualizados.')

  const save = () =>
    draws.run(async () => {
      const [y, m, d] = date.split('-')
      await api('/draws', {
        method: 'POST',
        body: { number, date: date ? `${d}/${m}/${y}` : '', numbers, ...prizes },
      })
      setNumbers([])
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

  const remove = (u) =>
    accounts.run(async () => {
      if (!window.confirm(`Excluir a conta ${u.username} e todos os jogos dela?`)) return
      await api('/users/' + u.id, { method: 'DELETE' })
      setUsers(await api('/users'))
    })

  return (
    <>
      <Card title="Atualizar resultados">
        <div className="row">
          <button onClick={sync} disabled={draws.busy}>
            Buscar na Caixa
          </button>
          <label>
            ou enviar a planilha <input type="file" accept=".xlsx" onChange={upload} />
          </label>
        </div>
        <h3>Ou digite o resultado</h3>
        <Balls numbers={ALL} kind={(n) => (numbers.includes(n) ? 'fixed' : '')} onPick={pick} />
        <div className="row">
          Concurso <input type="number" value={number} onChange={(e) => setNumber(Number(e.target.value))} />
          Data <input type="date" value={date} onChange={(e) => setDate(e.target.value)} />
          {['14', '15'].map((k) => (
            <span key={k}>
              Prêmio {k}{' '}
              <input
                type="number"
                value={prizes['prize' + k]}
                onChange={(e) => setPrizes({ ...prizes, ['prize' + k]: Number(e.target.value) })}
              />
            </span>
          ))}
          <button onClick={save} disabled={numbers.length !== 15 || draws.busy}>
            Gravar ({numbers.length}/15)
          </button>
        </div>
        {draws.message && <p className="message">{draws.message}</p>}
      </Card>
      <Card title="Contas">
        <form className="row" onSubmit={createUser}>
          <input name="username" placeholder="usuário" required minLength={3} />
          <input name="password" type="password" placeholder="senha (mínimo 8)" required minLength={8} />
          <button>Criar conta</button>
        </form>
        {users.map((u) => (
          <div className="row game" key={u.id}>
            <b>{u.username}</b>
            <small>
              {u.email} ·{' '}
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
