import { pad, pct } from './api'
import { Balls, Bar, Card } from './ui'

const share = (list) => {
  const total = list.reduce((a, b) => a + b, 0)
  return list.map((v) => (total ? (100 * v) / total : 0))
}

export default function Analysis({ game, stats }) {
  const cycle = stats.cycleTop.length
  return (
    <>
      <Card title={`${game.name}, último concurso: ${game.lastNumber} (${game.lastDate})`}>
        <Balls numbers={stats.last} />
      </Card>
      <Card title="Quantos repetem do sorteio anterior">
        {share(stats.repeats).map(
          (v, i) => stats.repeats[i] > 0 && <Bar key={i} label={`${i} repetidos`} value={v} />,
        )}
      </Card>
      <Card title="Topo do ciclo">
        <p>
          Faltam sair para fechar o ciclo ({stats.cycles} ciclos completos até hoje):
        </p>
        <Balls numbers={stats.cycleTop} kind={() => 'top'} />
        {cycle >= 1 && cycle <= 3 && (
          <>
            <p>Com {cycle} no topo, quantos saíram no concurso seguinte:</p>
            {share(stats.cycleHist[cycle].slice(0, cycle + 1)).map((v, i) => (
              <Bar key={i} label={`${i} saíram`} value={v} />
            ))}
          </>
        )}
      </Card>
      <Card title="Topo dos repetidos">
        <Balls numbers={stats.repeatTop} kind={() => 'top'} />
        <p>Com 3 no topo, quantos continuaram:</p>
        {share(stats.repeatHist).map((v, i) => (
          <Bar key={i} label={`${i} continuam`} value={v} />
        ))}
      </Card>
      <Card title="Voltam?">
        <p>Vinham repetindo e falharam no último concurso:</p>
        <Balls numbers={stats.returning} />
      </Card>
      <Card title={`As ${game.n} dezenas`}>
        <div className="scroll">
          <table>
            <thead>
              <tr>
                <th>Nº</th>
                <th>Saídas</th>
                <th>Frequência</th>
                <th>Agora</th>
                <th>Maior sequência</th>
                <th>Maior atraso</th>
              </tr>
            </thead>
            <tbody>
              {stats.numbers.map((n) => (
                <tr key={n.number}>
                  <td>
                    <b>{pad(n.number)}</b>
                  </td>
                  <td>{n.total}</td>
                  <td>{pct((100 * n.total) / stats.sorteios)}</td>
                  <td>{n.streak ? `${n.streak} seguidos` : `${n.absence} fora`}</td>
                  <td>{n.maxStreak}</td>
                  <td>{n.maxAbsence}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
    </>
  )
}
