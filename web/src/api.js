export async function api(path, { method = 'GET', body, raw } = {}) {
  const res = await fetch('/api' + path, {
    method,
    body: raw ?? (body ? JSON.stringify(body) : undefined),
    headers: body ? { 'Content-Type': 'application/json' } : undefined,
  })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    const error = new Error(data.error || 'falha na comunicação')
    error.status = res.status
    throw error
  }
  return data
}

export const pad = (n) => String(n).padStart(2, '0')
export const pct = (n) => n.toFixed(1).replace('.', ',') + '%'
export const money = (n) => n.toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })
