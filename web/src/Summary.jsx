import { api, money } from './api'
import { Card, useAction } from './ui'

// Summary mostra de uma vez o último resultado de cada modalidade jogada.
export default function Summary({ list, current, user, config, onPick, onUser }) {
  const { busy, message, run } = useAction()
  const notify = (enabled) =>
    run(async () => {
      await api('/notify', { method: 'POST', body: { enabled } })
      await onUser()
    })
  if (list.length === 0) return null
  return (
    <Card title="Seus resultados">
      <div className="summary">
        {list.map((s) => (
          <button
            key={s.game}
            className={[s.won > 0 ? 'won' : '', s.game === current ? 'current' : ''].join(' ')}
            onClick={() => onPick(s.game)}
          >
            <b>
              {s.name} {s.fresh && <em>novo</em>}
            </b>
            {s.contest > 0 ? (
              <span>
                Concurso {s.contest}
                {s.date && ` · ${s.date}`}
                <br />
                {s.won > 0 ? `🎉 ${s.won} premiado(s): ${money(s.prize)}` : `Melhor jogo: ${s.best} acertos`}
              </span>
            ) : (
              <span>Nenhum concurso conferido ainda</span>
            )}
            {s.pending > 0 && <small>{s.pending} jogo(s) aguardando sorteio</small>}
          </button>
        ))}
      </div>
      {config.mail && user.email && (
        <label className="terms">
          <input type="checkbox" checked={user.notify} disabled={busy} onChange={(e) => notify(e.target.checked)} />{' '}
          Avisar em {user.email} quando meus jogos forem conferidos
        </label>
      )}
      {message && <p className="message">{message}</p>}
    </Card>
  )
}
