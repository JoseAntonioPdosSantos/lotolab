import { useCallback, useEffect, useState } from 'react'
import Admin from './Admin'
import Analysis from './Analysis'
import { api } from './api'
import Backtest from './Backtest'
import Bets from './Bets'
import Generator from './Generator'
import { Card, useAction } from './ui'

function Login({ onLogin }) {
  const { busy, message, run } = useAction()
  const submit = (e) => {
    e.preventDefault()
    const body = Object.fromEntries(new FormData(e.target))
    run(async () => onLogin(await api('/login', { method: 'POST', body })))
  }
  return (
    <main className="login">
      <Card title="🍀 lotolab">
        <form onSubmit={submit}>
          <input name="username" placeholder="usuário" autoComplete="username" required />
          <input name="password" type="password" placeholder="senha" autoComplete="current-password" required />
          <button disabled={busy}>Entrar</button>
        </form>
        {message && <p className="message">{message}</p>}
      </Card>
    </main>
  )
}

function Account({ onLogout }) {
  const { message, run } = useAction()
  const submit = (e) => {
    e.preventDefault()
    const body = Object.fromEntries(new FormData(e.target))
    run(async () => {
      await api('/password', { method: 'POST', body })
      onLogout()
    })
  }
  return (
    <Card title="Trocar senha">
      <form className="row" onSubmit={submit}>
        <input name="current" type="password" placeholder="senha atual" required />
        <input name="password" type="password" placeholder="nova senha" required minLength={8} />
        <button>Trocar e entrar de novo</button>
      </form>
      {message && <p className="message">{message}</p>}
    </Card>
  )
}

export default function App() {
  const [user, setUser] = useState(undefined)
  const [stats, setStats] = useState(null)
  const [rules, setRules] = useState(null)
  const [tab, setTab] = useState('Gerador')

  useEffect(() => {
    api('/me').then(setUser, () => setUser(null))
  }, [])

  const reload = useCallback(async () => {
    const data = await api('/stats')
    setStats(data)
    setRules((r) => r ?? { ...data.defaultRules, fixed: [], excluded: [] })
  }, [])

  useEffect(() => {
    if (user) reload()
  }, [user, reload])

  const logout = async () => {
    await api('/logout', { method: 'POST' }).catch(() => {})
    setUser(null)
    setStats(null)
    setRules(null)
    setTab('Gerador')
  }

  if (user === undefined) return null
  if (!user) return <Login onLogin={setUser} />
  if (!stats || !rules) return <main>Carregando…</main>

  const tabs = ['Gerador', 'Meus jogos', 'Análises', 'Testar regra', 'Conta', ...(user.admin ? ['Administração'] : [])]
  return (
    <>
      <nav>
        {tabs.map((t) => (
          <button key={t} className={t === tab ? 'active' : ''} onClick={() => setTab(t)}>
            {t}
          </button>
        ))}
        <button onClick={logout}>Sair ({user.username})</button>
      </nav>
      <main>
        {tab === 'Gerador' && <Generator key={stats.lastNumber} stats={stats} rules={rules} setRules={setRules} />}
        {tab === 'Meus jogos' && <Bets />}
        {tab === 'Análises' && <Analysis stats={stats} />}
        {tab === 'Testar regra' && <Backtest stats={stats} rules={rules} setRules={setRules} />}
        {tab === 'Conta' && <Account onLogout={logout} />}
        {tab === 'Administração' && <Admin stats={stats} reload={reload} />}
      </main>
    </>
  )
}
