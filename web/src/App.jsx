import { useCallback, useEffect, useState } from 'react'
import Admin from './Admin'
import Analysis from './Analysis'
import { api } from './api'
import Backtest from './Backtest'
import Bets from './Bets'
import Generator from './Generator'
import Logo from './Logo'
import Summary from './Summary'
import { Balls, Card, Slip, useAction } from './ui'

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
      <div className="cover">
        <Logo />
      </div>
      <Card title={signup ? 'Criar conta' : 'Entrar'}>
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
          Até {config.freeGames} jogos por concurso de cada modalidade, regras padrão, análises e conferência do último concurso.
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
  const [games, setGames] = useState(null)
  const [gameId, setGameId] = useState('lotofacil')
  const [loaded, setLoaded] = useState({}) // análises por modalidade
  const [allRules, setAllRules] = useState({})
  const [tab, setTab] = useState('Gerador')
  const [config, setConfig] = useState({})
  const [summary, setSummary] = useState([])

  useEffect(() => {
    api('/config').then(setConfig, () => {})
    api('/me').then(setUser, () => setUser(null))
  }, [])

  const reload = useCallback(async (id) => {
    const [list, data] = await Promise.all([api('/games'), api('/stats?game=' + id)])
    setGames(list)
    setLoaded((all) => ({ ...all, [id]: data }))
    setAllRules((all) => (all[id] ? all : { ...all, [id]: { ...data.defaultRules, fixed: [], excluded: [] } }))
  }, [])

  const refreshUser = useCallback(() => api('/me').then(setUser, () => setUser(null)), [])
  const loadSummary = useCallback(() => api('/summary').then(setSummary, () => {}), [])
  useEffect(() => {
    if (user) loadSummary()
  }, [user?.id, tab, loadSummary])

  useEffect(() => {
    if (user) reload(gameId)
  }, [user?.id, gameId, reload])

  const logout = async () => {
    await api('/logout', { method: 'POST' }).catch(() => {})
    setUser(null)
    setLoaded({})
    setAllRules({})
    setSummary([])
    setTab('Gerador')
  }

  if (user === undefined) return null
  if (!user) return <Login config={config} onLogin={() => api('/me').then(setUser)} />
  const game = games?.find((g) => g.id === gameId)
  const stats = loaded[gameId]
  const rules = allRules[gameId]
  const setRules = (r) => setAllRules((all) => ({ ...all, [gameId]: r }))
  const ready = game && stats && rules
  const key = gameId + (game?.lastNumber ?? '')

  const icons = { Gerador: '🎰', 'Meus jogos': '🎟️', Análises: '📊', 'Testar regra': '🧪', Plano: '⭐', Conta: '👤', Administração: '⚙️' }
  const tabs = ['Gerador', 'Meus jogos', 'Análises', 'Testar regra', 'Plano', 'Conta', ...(user.admin ? ['Administração'] : [])]
  return (
      <div className="shell">
      <aside>
        <div className="brand">
          <Logo />
        </div>
        <nav>
          {tabs.map((t) => (
            <button
              key={t}
              className={t === tab ? 'active' : ''}
              aria-current={t === tab ? 'page' : undefined}
              onClick={() => {
                setTab(t)
                api('/me').then(setUser, () => setUser(null)) // o plano pode ter mudado
              }}
            >
              <span aria-hidden="true">{icons[t]}</span>
              {t}
              {t === 'Meus jogos' && summary.some((s) => s.fresh) && <i className="dot" title="Resultado novo" />}
            </button>
          ))}
        </nav>
        {ready && (
          <div className="lastdraw">
            <p>
              {game.name} {game.lastNumber}
              <small>{game.lastDate}</small>
            </p>
            {game.n > 31 ? <Balls numbers={stats.last} /> : <Slip game={game} numbers={stats.last} />}
          </div>
        )}
      </aside>
      <div className="content">
      <header className="topbar">
        <Logo compact />
        <span>
          Olá, <b>{user.username}</b>
        </span>
        <button className="plan" onClick={() => setTab('Plano')}>
          {user.full ? '⭐ Completo' : 'Grátis: ver planos'}
        </button>
        <button className="secondary" onClick={logout}>
          Sair
        </button>
      </header>
      <main>
        {games && !['Plano', 'Conta'].includes(tab) && (
          <div className="games">
            {games.map((g) => (
              <button key={g.id} className={g.id === gameId ? 'active' : ''} onClick={() => setGameId(g.id)}>
                {g.name}
              </button>
            ))}
          </div>
        )}
        {!ready && <p>Carregando…</p>}
        {ready && tab === 'Gerador' && (
          <Generator
            key={key}
            game={game}
            user={user}
            config={config}
            stats={stats}
            rules={rules}
            setRules={setRules}
            onUser={refreshUser}
          />
        )}
        {tab === 'Meus jogos' && (
          <Summary list={summary} current={gameId} user={user} config={config} onPick={setGameId} onUser={refreshUser} />
        )}
        {ready && tab === 'Meus jogos' && <Bets key={key} game={game} onSeen={loadSummary} />}
        {ready && tab === 'Análises' && <Analysis game={game} stats={stats} />}
        {ready && tab === 'Testar regra' &&
          (user.full ? (
            <Backtest key={key} game={game} stats={stats} rules={rules} setRules={setRules} />
          ) : (
            <Plan user={user} config={config} />
          ))}
        {tab === 'Plano' && <Plan user={user} config={config} />}
        {tab === 'Conta' && <Account onLogout={logout} />}
        {ready && tab === 'Administração' && <Admin key={gameId} game={game} reload={() => reload(gameId)} />}
      </main>
      </div>
      </div>
  )
}
