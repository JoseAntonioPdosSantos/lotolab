// Marca do lotolab: bola dourada com coroa e as 15 dezenas. Desenho original.
export default function Logo() {
  return (
    <svg className="logo" viewBox="0 0 120 120" aria-hidden="true">
      <defs>
        <radialGradient id="ball" cx="0.35" cy="0.3" r="0.8">
          <stop offset="0" stopColor="#fffbe0" />
          <stop offset="0.45" stopColor="#ffc928" />
          <stop offset="1" stopColor="#b85c00" />
        </radialGradient>
      </defs>
      <path d="M26 40 20 10l23 16L60 4l17 22 23-16-6 30z" fill="url(#ball)" stroke="#fff1b0" strokeWidth="3" strokeLinejoin="round" />
      <circle cx="60" cy="72" r="44" fill="url(#ball)" stroke="#fff1b0" strokeWidth="3" />
      <circle cx="60" cy="72" r="29" fill="#a80d2a" stroke="#8a4200" strokeWidth="3" />
      <text x="60" y="85" textAnchor="middle" fontFamily="'Lilita One', Impact, sans-serif" fontSize="36" fill="#fff6c4">15</text>
      <path d="M101 45l3 9 9 3-9 3-3 9-3-9-9-3 9-3z" fill="#fff" />
    </svg>
  )
}
