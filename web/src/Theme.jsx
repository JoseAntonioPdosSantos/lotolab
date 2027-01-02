import { useState } from 'react'

// Aparência do Gerador. É só visual e fica no navegador de quem escolheu.
const KEY = 'lotolab.gerador.tema.v1'

// Sem preferência, ou com o armazenamento indisponível, vale a paleta original.
const read = () => {
  try {
    return localStorage.getItem(KEY) === 'neon' ? 'neon' : 'original'
  } catch {
    return 'original'
  }
}

export function useTheme() {
  const [theme, setTheme] = useState(read)
  const choose = (value) => {
    setTheme(value)
    try {
      localStorage.setItem(KEY, value)
    } catch {
      // Sem armazenamento, a escolha vale até a página ser recarregada.
    }
  }
  return [theme, choose]
}

export function Appearance({ theme, onChange }) {
  return (
    <div className="appearance" role="radiogroup" aria-labelledby="aparencia">
      <span id="aparencia">Aparência</span>
      {[
        ['neon', 'Neon'],
        ['original', 'Original'],
      ].map(([value, name]) => (
        <label key={value}>
          <input type="radio" name="aparencia" value={value} checked={theme === value} onChange={() => onChange(value)} />
          {name}
        </label>
      ))}
    </div>
  )
}
