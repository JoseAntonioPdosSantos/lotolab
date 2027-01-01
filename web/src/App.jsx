import { useCallback, useEffect, useState } from 'react'
import Admin from './Admin'
import Analysis from './Analysis'
import { api } from './api'
import Backtest from './Backtest'
import Bets from './Bets'
import Generator from './Generator'
import { Card, useAction } from './ui'

function Login({ config, onLogin }) {
  const [signup, setSignup] = useState(false)
  const { busy, message, run } = useAction()
  const submit = (e) => {
    e.preventDefault()
    const body = Object.fromEntries(new FormData(e.target))
    if (signup) body.accept = body.accept === 'on'
    run(async () => onLogin(await api(signup ? '/signup' : '/login', { method: 'POST', body })))
  }
  return (
    <main className="login">
      <Card title="🍀 lotolab">
        <form onSubmit={submit} key={String(signup)}>
          <input
            name="username"
            placeholder={signup ? 'usuário' : 'usuário ou e-mail'}
            autoComplete="username"
            required
            minLength={signup ? 3 : undefined}
          />
          {signup && <input name="email" type="email" placeholder="e-mail" autoComplete="email" required />}
          <input
            name="password"
            type="password"
            placeholder={signup ? 'senha (mínimo 8)' : 'senha'}
            autoComplete={signup ? 'new-password' : 'current-password'}
            required
            minLength={signup ? 8 : undefined}
          />
          {signup && (
            <label className="terms">
              <input name="accept" type="checkbox" required /> Aceito que meu usuário, e-mail e jogos sejam guardados para
              usar a plataforma. O lotolab não tem vínculo com a Caixa, não recebe apostas e não promete prêmios.
            </label>
          )}
          <button disabled={busy}>{signup ? 'Criar conta grátis' : 'Entrar'}</button>
        </form>
        {config.signup && (
          <button className="secondary link" onClick={() => setSignup(!signup)}>
            {signup ? 'Já tenho conta' : 'Criar conta'}
          </button>
        )}
        {message && <p className="message">{message}</p>}
      </Card>
    </main>
  )
}

function Plan({ user, config }) {
  return (
    <Card title="Planos">
      <p>
        Seu plano:{' '}
        <b>{user.full ? 'Completo' : 'Grátis'}</b>
        {!user.admin && user.full && ` até ${new Date(user.paidUntil * 1000).toLocaleDateString('pt-BR')}`}
      </p>
      <div className="tiles">
        <div>
          <b>Grátis</b>
          Até {config.freeGames} jogos por concurso, regras padrão, análises e conferência do último concurso.
        </div>
        <div>
          <b>Completo: {config.price} por 30 dias</b>
          Todas as regras, até 50 jogos, teste no histórico e todo o seu histórico de jogos.
        </div>
      </div>
      {!user.full && (
        <>
          <h3>Como assinar</h3>
          {config.pixKey ? (
            <p>
              Faça um Pix de {config.price} para <b>{config.pixKey}</b> e envie o comprovante com o seu usuário (
              <b>{user.username}</b>){config.contact && ` para ${config.contact}`}. A liberação é manual.
            </p>
          ) : (
            <p>Fale com o administrador{config.contact && ` (${config.contact})`} para liberar o plano completo.</p>
          )}
        </>
      )}
    </Card>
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
  const [config, setConfig] = useState({})

  useEffect(() => {
    api('/config').then(setConfig, () => {})
    api('/me').then(setUser, () => setUser(null))
  }, [])

  const reload = useCallback(async () => {
    const data = await api('/stats')
    setStats(data)
    setRules((r) => r ?? { ...data.defaultRules, fixed: [], excluded: [] })
  }, [])

  useEffect(() => {
    if (user) reload()
  }, [user?.id, reload])

  const logout = async () => {
    await api('/logout', { method: 'POST' }).catch(() => {})
    setUser(null)
    setStats(null)
    setRules(null)
    setTab('Gerador')
  }

  if (user === undefined) return null
  if (!user) return <Login config={config} onLogin={() => api('/me').then(setUser)} />
  if (!stats || !rules) return <main>Carregando…</main>

  const tabs = ['Gerador', 'Meus jogos', 'Análises', 'Testar regra', 'Plano', 'Conta', ...(user.admin ? ['Administração'] : [])]
  return (
    <>
      <nav>
        {tabs.map((t) => (
          <button key={t} className={t === tab ? 'active' : ''} onClick={() => {
            setTab(t)
            api('/me').then(setUser, () => setUser(null)) // o plano pode ter mudado
          }}>
            {t}
          </button>
        ))}
        <button onClick={logout}>Sair ({user.username})</button>
      </nav>
      <main>
        {tab === 'Gerador' && <Generator key={stats.lastNumber} user={user} config={config} stats={stats} rules={rules} setRules={setRules} />}
        {tab === 'Meus jogos' && <Bets />}
        {tab === 'Análises' && <Analysis stats={stats} />}
        {tab === 'Testar regra' &&
          (user.full ? <Backtest stats={stats} rules={rules} setRules={setRules} /> : <Plan user={user} config={config} />)}
        {tab === 'Plano' && <Plan user={user} config={config} />}
        {tab === 'Conta' && <Account onLogout={logout} />}
        {tab === 'Administração' && <Admin stats={stats} reload={reload} />}
      </main>
    </>
  )
}
