import { useId } from 'react'

const hex = (r) => [[0, -1], [0.866, -0.5], [0.866, 0.5], [0, 1], [-0.866, 0.5], [-0.866, -0.5]]
  .map(([x, y]) => `${360 + x * r},${140 + y * r}`)
  .join(' ')

const letters = {
  L: 'M0 0H24V76H70V100H0Z',
  O: 'M18 0H66L84 18V82L66 100H18L0 82V18ZM28 24L24 28V72L28 76H56L60 72V28L56 24Z',
  T: 'M0 0H80V24H52V100H28V24H0Z',
  A: 'M22 0H62L84 100H58L54 80H30L26 100H0ZM37 26L33 58H51L47 26Z',
  B: 'M0 0H62L80 16V38L68 50L84 62V84L66 100H0ZM24 22V40H54V22ZM24 60V78H56V60Z',
}
const word = [['L', 0], ['O', 78], ['T', 170], ['O', 258], ['L', 350], ['A', 424], ['B', 516]]

// Logo mostra a marca completa; com `compact`, só o símbolo.
export default function Logo({ compact }) {
  const id = useId()
  const gold = `url(#${id}gold)`
  const name = (props) => (
    <g transform="translate(42 310) skewX(-12)" {...props}>
      {word.map(([l, x], i) => (
        <path key={i} d={letters[l]} transform={`translate(${x} 0)`} />
      ))}
    </g>
  )
  return (
    <svg className="logo" viewBox={compact ? '225 0 270 300' : '0 0 660 430'} role="img" aria-label="lotolab">
      <defs>
        <linearGradient id={`${id}gold`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#fff2a8" />
          <stop offset=".5" stopColor="#ffc21a" />
          <stop offset="1" stopColor="#d98200" />
        </linearGradient>
        <linearGradient id={`${id}shine`}>
          <stop offset="0" stopColor="#fff" stopOpacity="0" />
          <stop offset=".5" stopColor="#fff" stopOpacity=".95" />
          <stop offset="1" stopColor="#fff" stopOpacity="0" />
        </linearGradient>
        <clipPath id={`${id}word`}>
          {word.map(([l, x], i) => (
            <path key={i} d={letters[l]} transform={`translate(42 310) skewX(-12) translate(${x} 0)`} clipRule="evenodd" />
          ))}
        </clipPath>
      </defs>

      <g transform={compact ? undefined : 'translate(-30 0)'}>
        <polygon points={hex(134)} fill="#3b0a5c" stroke="#a62ad1" strokeWidth="6" />
        <polygon points={hex(104)} fill="#22062f" stroke={gold} strokeWidth="20" />
        <polygon className="logo-orbit" points={hex(134)} pathLength="100" />
        <path d="M301 80H336L318 188H402L385 220H279Z" fill={gold} />
        {[0, 1, 2, 3].map((row) =>
          [0, 1, 2, 3].map((col) => (
            <path
              key={`${row}${col}`}
              className="logo-gem"
              style={{ animationDelay: `${(row + col) * 0.14}s` }}
              d={`M${357 + col * 21} ${92 + row * 21}l9 9-9 9-9-9z`}
              fill={gold}
            />
          )),
        )}
        <path className="logo-ruby" d="M360 238L392 268L360 302L328 268Z" fill="#ff2458" stroke="#ff9bb3" strokeWidth="4" />
      </g>

      {!compact && (
        <>
          {name({ fill: '#4a0d6b', stroke: '#4a0d6b', strokeWidth: 14, strokeLinejoin: 'round' })}
          {name({ fill: gold, fillRule: 'evenodd' })}
          <g clipPath={`url(#${id}word)`}>
            <rect className="logo-sweep" x="-160" y="300" width="120" height="120" fill={`url(#${id}shine)`} />
          </g>
        </>
      )}
    </svg>
  )
}
