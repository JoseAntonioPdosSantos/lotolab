import { useRef } from 'react'
import { api, money } from './api'
import { Modal } from './ui'

// Explain conta de onde sai a porcentagem mostrada na máquina.
export function Explain({ game, games, chance }) {
  const tiers = game.tiers.join(', ')
  return (
    <>
      <p>
        Simulamos <b>200 mil sorteios</b> da {game.name} e conferimos os seus {games} jogos em cada um. Em{' '}
        <b>{chance}</b> deles pelo menos um jogo ganharia algum prêmio.
      </p>
      <ul>
        <li>
          Conta como prêmio fazer {tiers} acertos{game.sets > 1 && ' em qualquer um dos dois sorteios'}.
        </li>
        <li>
          Prêmio pode ser pequeno: esses {games} jogos custam {money(games * game.price)} e o retorno pode ser menor que
          isso.
        </li>
        <li>Mais jogos diferentes aumentam a chance. Números “quentes” ou “atrasados” não mudam o próximo sorteio.</li>
      </ul>
      <p>
        <small>É uma estimativa, com margem de poucos décimos. Não é promessa de resultado.</small>
      </p>
    </>
  )
}

// Warning aparece depois de cada giro, até a pessoa dispensar por 30 dias.
export function Warning({ onClose, onHidden }) {
  const hide = useRef(false)
  const close = async () => {
    onClose()
    if (!hide.current) return
    await api('/warning/hide', { method: 'POST' }).catch(() => {})
    onHidden()
  }
  return (
    <Modal title="🍀 Sorte é palpite, não promessa" onClose={close}>
      <p>
        Estes números são um palpite feito com estatística e uma pitada de sorte. <b>Nada garante que eles serão
        sorteados</b>: cada concurso começa do zero.
      </p>
      <p>
        O lotolab apenas gera e guarda os seus jogos.{' '}
        <b>Ele não registra apostas em nenhuma loteria.</b> Para concorrer, leve os números a uma casa lotérica (ou aos
        canais oficiais da Caixa), faça o registro antes do encerramento e guarde o comprovante. Isso é de{' '}
        <b>total responsabilidade sua</b>.
      </p>
      <p>Jogue com leveza: aposte só o que não vai fazer falta. Proibido para menores de 18 anos.</p>
      <label className="terms">
        <input type="checkbox" onChange={(e) => (hide.current = e.target.checked)} /> Não mostrar novamente por 30 dias
      </label>
    </Modal>
  )
}
