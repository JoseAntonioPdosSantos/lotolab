import { useCallback, useEffect, useState } from 'react'
import Admin from './Admin'
import Analysis from './Analysis'
import { api } from './api'
import Backtest from './Backtest'
import Bets from './Bets'
import Generator from './Generator'
import Logo from './Logo'
import Profile, { Avatar } from './Profile'
import Summary from './Summary'
import { useTheme } from './Theme'
import Wall from './Wall'
import { Balls, Card, Slip, useAction, PasswordInput } from './ui'

function Login({ config, onLogin }) {
  const [step, setStep] = useState('login') // 'login', 'idade' ou 'cadastro'
  const signup = step === 'cadastro'
  const [refused, setRefused] = useState(false)
  // O endereço /#mural abre o mural direto, para poder compartilhar.
  const [wall, setWall] = useState(() => location.hash === '#mural')
  const { busy, message, run } = useAction()
  const submit = (e) => {
    e.preventDefault()
    const body = Object.fromEntries(new FormData(e.target))
    if (signup) Object.assign(body, { accept: body.accept === 'on', adult: true })
    run(async () => {
      await api(signup ? '/signup' : '/login', { method: 'POST', body })
      await onLogin(signup)
    })
  }
  // O Enter envia mesmo quando o navegador ou o teclado do celular não envia sozinho.
  const enter = (e) => {
    if (e.key !== 'Enter' || e.nativeEvent.isComposing || e.target.tagName !== 'INPUT' || e.target.type === 'checkbox') return
    e.preventDefault()
    if (!busy && !e.repeat) e.currentTarget.requestSubmit()
  }
  const showWall = (open) => {
    history.replaceState(null, '', open ? '#mural' : location.pathname)
    setWall(open)
  }
  if (wall)
    return (
      <main className="visitor">
        <header>
          <Logo />
          <button onClick={() => showWall(false)}>Entrar ou criar conta</button>
        </header>
        <Wall />
      </main>
    )
  return (
    <main className="login">
      <div className="cover">
        <Logo />
      </div>
      {step === 'idade' ? (
        <Card title="Antes de começar">
          <p>
            <b>Você tem 18 anos ou mais?</b>
          </p>
          <div className="row">
            <button onClick={() => setStep('cadastro')}>Sim, tenho 18 anos ou mais</button>
            <button
              className="secondary"
              onClick={() => {
                setRefused(true)
                setStep('login')
              }}
            >
              Não tenho
            </button>
          </div>
        </Card>
      ) : (
      <Card title={signup ? 'Criar conta' : 'Entrar'}>
        {refused && (
          <p className="message" role="alert">
            O lotolab é só para maiores de 18 anos, como tudo o que envolve loteria. Volte quando completar a idade. 💛
          </p>
        )}
        <form onSubmit={submit} onKeyDown={enter} key={String(signup)}>
          <input
            name="username"
            placeholder={signup ? 'usuário' : 'usuário ou e-mail'}
            autoComplete="username"
            autoCapitalize="none"
            enterKeyHint="go"
            required
            minLength={signup ? 3 : undefined}
          />
          {signup && <input name="email" type="email" placeholder="e-mail" autoComplete="email" required />}
          <PasswordInput
            name="password"
            enterKeyHint="go"
            placeholder={signup ? 'senha (mínimo 8)' : 'senha'}
            autoComplete={signup ? 'new-password' : 'current-password'}
            required
            minLength={signup ? 8 : undefined}
          />
          {signup && (
            <label className="terms">
              <input name="accept" type="checkbox" required /> Aceito que meu usuário, e-mail e jogos e os dados de perfil que eu
              informar sejam guardados para usar a plataforma. O lotolab não tem vínculo com a Caixa, não recebe apostas e não promete prêmios.
            </label>
          )}
          <button disabled={busy}>{signup ? 'Criar conta grátis' : 'Entrar'}</button>
        </form>
        {config.signup && (
          <button
            className="secondary link"
            onClick={() => {
              setRefused(false)
              setStep(signup ? 'login' : 'idade')
            }}
          >
            {signup ? 'Já tenho conta' : 'Criar conta'}
          </button>
        )}
        <button className="secondary link" onClick={() => showWall(true)}>
          🏆 Ver o mural da sorte
        </button>
        {message && <p className="message">{message}</p>}
      </Card>
      )}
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
        <PasswordInput name="current" placeholder="senha atual" autoComplete="current-password" required />
        <PasswordInput name="password" placeholder="nova senha" autoComplete="new-password" required minLength={8} />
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
  const [welcome, setWelcome] = useState(false) // acabou de criar a conta
  const [theme, setTheme] = useTheme() // fica aqui porque o Gerador é remontado ao trocar de aba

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
    setWelcome(false)
    setTab('Gerador')
  }

  if (user === undefined) return null
  if (!user) {
    const enter = async (isNew) => {
      const me = await api('/me')
      setWelcome(isNew)
      if (isNew) setTab('Perfil')
      setUser(me)
    }
    return <Login config={config} onLogin={enter} />
  }
  const game = games?.find((g) => g.id === gameId)
  const stats = loaded[gameId]
  const rules = allRules[gameId]
  const setRules = (r) => setAllRules((all) => ({ ...all, [gameId]: r }))
  const ready = game && stats && rules
  const key = gameId + (game?.lastNumber ?? '')

  const icons = { Gerador: '🎰', 'Meus jogos': '🎟️', Análises: '📊', 'Testar regra': '🧪', Plano: '⭐', Mural: '🏆', Perfil: '👤', Administração: '⚙️' }
  const tabs = ['Gerador', 'Meus jogos', 'Mural', 'Análises', 'Testar regra', 'Plano', 'Perfil', ...(user.admin ? ['Administração'] : [])]
  return (
      <div className={tab !== 'Gerador' ? 'shell' : theme === 'neon' ? 'shell shell-gerador tema-neon' : 'shell shell-gerador'}>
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
        <button className="who" onClick={() => setTab('Perfil')} title="Meu perfil">
          <Avatar user={user} />
          <span>
            Olá, <b>{user.username}</b>
          </span>
        </button>
        <button className="plan" onClick={() => setTab('Plano')}>
          {user.full ? '⭐ Completo' : 'Grátis: ver planos'}
        </button>
        <button className="secondary" onClick={logout}>
          Sair
        </button>
      </header>
      <main>
        {games && !['Mural', 'Plano', 'Perfil'].includes(tab) && (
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
            theme={theme}
            onTheme={setTheme}
          />
        )}
        {tab === 'Meus jogos' && (
          <Summary list={summary} current={gameId} user={user} config={config} onPick={setGameId} onUser={refreshUser} />
        )}
        {ready && tab === 'Meus jogos' && <Bets key={key} game={game} user={user} onSeen={loadSummary} />}
        {tab === 'Mural' && <Wall user={user} />}
        {ready && tab === 'Análises' && <Analysis game={game} stats={stats} />}
        {ready && tab === 'Testar regra' &&
          (user.full ? (
            <Backtest key={key} game={game} stats={stats} rules={rules} setRules={setRules} />
          ) : (
            <Plan user={user} config={config} />
          ))}
        {tab === 'Plano' && <Plan user={user} config={config} />}
        {tab === 'Perfil' && (
          <>
            <Profile
              user={user}
              welcome={welcome}
              onUser={refreshUser}
              onSkip={() => {
                setWelcome(false)
                setTab('Gerador')
              }}
            />
            <Account onLogout={logout} />
          </>
        )}
        {ready && tab === 'Administração' && <Admin key={gameId} game={game} reload={() => reload(gameId)} />}
      </main>
      </div>
      </div>
  )
}
