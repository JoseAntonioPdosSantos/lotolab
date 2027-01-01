import { pad } from './api'

// reelsFor é a quantidade de rolos para um jogo com `count` dezenas.
export const reelsFor = (count) => (count === 6 ? 3 : count <= 7 ? count : count <= 15 ? 5 : 10)

// Machine mostra um jogo em rolos. Eles giram até `stopped` alcançá-los.
export default function Machine({ game, numbers, spinning, stopped, caption }) {
  const count = spinning ? game.pick : numbers.length
  const reels = reelsFor(count)
  const rows = Math.ceil(count / reels)
  const size = count > 15 ? 'reels dense' : reels >= 7 ? 'reels many' : 'reels'
  const filler = (i, col) => game.min + (((i % 12) * 7 + col * 3) % game.n)
  return (
    <div className="machine">
      <div className="lights" aria-hidden="true" />
      <div
        className={size}
        style={{ '--reels': reels, '--rows': rows }}
        role="img"
        aria-label={spinning ? 'Girando' : `${caption}: ${numbers.map(pad).join(', ')}`}
      >
        {Array.from({ length: reels }, (_, col) => (
          <div key={col} className={spinning && col >= stopped ? 'reel rolling' : 'reel'} aria-hidden="true">
            {spinning && col >= stopped ? (
              <div className="strip" style={{ animationDuration: `${0.3 + col * 0.02}s` }}>
                {Array.from({ length: 24 }, (_, i) => (
                  <span key={i}>{pad(filler(i, col))}</span>
                ))}
              </div>
            ) : (
              Array.from({ length: rows }, (_, row) => numbers[row * reels + col]).map(
                (n, row) => n !== undefined && <span key={`${row}-${n}`}>{pad(n)}</span>,
              )
            )}
          </div>
        ))}
      </div>
      <div className="lights" aria-hidden="true" />
    </div>
  )
}
