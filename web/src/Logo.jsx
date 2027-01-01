import full from './assets/logo.webp'
import icon from './assets/logo-icone.webp'

// Logo mostra a marca completa; com `compact`, só o símbolo.
export default function Logo({ compact }) {
  return <img className="logo" src={compact ? icon : full} alt="lotolab" />
}
