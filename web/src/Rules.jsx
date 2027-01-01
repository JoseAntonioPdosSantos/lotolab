import { pad } from './api'
import { Balls, columns, numbersOf } from './ui'

const list = (a) => a.map(pad).join(' ')

function Number_({ value, onChange }) {
  return <input type="number" min="0" max="5000" value={value} onChange={(e) => onChange(Number(e.target.value))} />
}

export default function Rules({ game, rules, stats, onChange }) {
  const set = (patch) => onChange({ ...rules, ...patch })

  const range = (key, title, note) => {
    const r = rules[key]
    const edit = (patch) => set({ [key]: { ...r, ...patch } })
    return (
      <div className="rule">
        <label>
          <input type="checkbox" checked={r.on} onChange={(e) => edit({ on: e.target.checked })} /> <b>{title}</b>
        </label>
        {note && <small>{note}</small>}
        <div>
          de <Number_ value={r.min} onChange={(min) => edit({ min })} /> até{' '}
          <Number_ value={r.max} onChange={(max) => edit({ max })} />
        </div>
      </div>
    )
  }

  const top = (key, title, numbers) => (
    <div className="rule">
      <b>{title}</b>
      <small>{numbers.length ? list(numbers) : 'sem topo agora'}</small>
      <select value={rules[key]} onChange={(e) => set({ [key]: e.target.value })}>
        <option value="off">desligado</option>
        <option value="mix">variar na proporção do histórico</option>
        {[0, 1, 2, 3].slice(0, numbers.length + 1).map((n) => (
          <option key={n} value={String(n)}>
            exatamente {n} em cada jogo
          </option>
        ))}
      </select>
    </div>
  )

  const state = (n) => (rules.fixed.includes(n) ? 'fixed' : rules.excluded.includes(n) ? 'excluded' : '')
  const toggle = (n) => {
    if (rules.fixed.includes(n)) set({ fixed: rules.fixed.filter((x) => x !== n), excluded: [...rules.excluded, n] })
    else if (rules.excluded.includes(n)) set({ excluded: rules.excluded.filter((x) => x !== n) })
    else set({ fixed: [...rules.fixed, n] })
  }

  return (
    <div className="rules">
      <div className="rule">
        <b>Quantos jogos</b>
        <Number_ value={rules.games} onChange={(games) => set({ games })} />
      </div>
      {top('cycleTop', 'Topo do ciclo', stats.cycleTop.length <= 3 ? stats.cycleTop : [])}
      {top('repeatTop', 'Topo dos repetidos', stats.repeatTop)}
      {range('returning', 'Voltam', 'Falharam no último: ' + list(stats.returning))}
      {range('previous', 'Repetidos do anterior', game.id === 'lotofacil' ? 'O mais comum é 9.' : 'Dezenas do jogo que saíram no último sorteio.')}
      {range('odd', 'Ímpares')}
      {range('sum', 'Soma das dezenas')}
      <div className="rule">
        <b>Máximo de iguais entre dois jogos</b>
        <small>0 desliga.</small>
        <Number_ value={rules.maxCommon} onChange={(maxCommon) => set({ maxCommon })} />
      </div>
      {game.id === 'lotofacil' && (
      <div className="rule wide">
        <label>
          <input type="checkbox" checked={rules.groupsOn} onChange={(e) => set({ groupsOn: e.target.checked })} />{' '}
          <b>Receita dos grupos</b>
        </label>
        {['3 ou mais seguidos', '2 seguidos', 'só no último', 'fora há 1', 'fora há 2 ou mais'].map((name, i) => (
          <div key={name}>
            <Number_
              value={rules.groups[i]}
              onChange={(v) => set({ groups: rules.groups.map((g, j) => (j === i ? v : g)) })}
            />{' '}
            de {name}: {list(stats.groups[i])}
          </div>
        ))}
      </div>
      )}
      <div className="rule wide">
        <b>Seus números</b>
        <small>Toque: verde entra sempre, riscado nunca entra, toque de novo para liberar.</small>
        <Balls numbers={numbersOf(game)} kind={state} onPick={toggle} className="volante" cols={columns(game.n)} />
      </div>
    </div>
  )
}
