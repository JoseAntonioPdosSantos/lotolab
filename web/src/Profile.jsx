import { useEffect, useState } from 'react'
import { api } from './api'
import { Card, useAction } from './ui'

// Avatar mostra a foto ou a inicial do usuário.
export function Avatar({ user, large }) {
  const size = large ? 'avatar large' : 'avatar'
  if (!user.photo) return <span className={size} aria-hidden="true">{user.username[0].toUpperCase()}</span>
  return <img className={size} src={'/api/photo?v=' + user.photo} alt="Sua foto" />
}

// shrink reduz a foto no próprio aparelho, já na posição certa.
async function shrink(file) {
  const image = await createImageBitmap(file, { imageOrientation: 'from-image' })
  const side = Math.min(image.width, image.height)
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = 256
  const draw = canvas.getContext('2d')
  draw.fillStyle = '#fff'
  draw.fillRect(0, 0, 256, 256)
  draw.drawImage(image, (image.width - side) / 2, (image.height - side) / 2, side, side, 0, 0, 256, 256)
  return new Promise((resolve) => canvas.toBlob(resolve, 'image/jpeg', 0.85))
}

// Sharing escolhe se e como os jogos aparecem no mural.
function Sharing({ user, onUser }) {
  const [mode, setMode] = useState(user.wall)
  const [nickname, setNickname] = useState(user.nickname)
  const { busy, message, run } = useAction()
  const save = (e) => {
    e.preventDefault()
    run(async () => {
      await api('/wall/settings', { method: 'POST', body: { mode, nickname } })
      await onUser()
    }, 'Preferência salva.')
  }
  const options = [
    ['off', 'Não publicar meus jogos'],
    ['anon', 'Publicar como anônimo'],
    ['nick', 'Publicar com meu apelido e minha foto'],
  ]
  return (
    <Card title="Mural da sorte">
      <p>
        Depois do sorteio, seus jogos salvos podem aparecer no mural, que <b>qualquer pessoa na internet</b> pode ver,
        inclusive os já sorteados. Dá para marcar um jogo como privado em “Meus jogos”.
      </p>
      <form className="choices" onSubmit={save}>
        {options.map(([value, label]) => (
          <label key={value}>
            <input type="radio" name="mode" checked={mode === value} onChange={() => setMode(value)} /> {label}
          </label>
        ))}
        <label className="nickname">
          Apelido
          <input value={nickname} maxLength={20} onChange={(e) => setNickname(e.target.value)} required={mode === 'nick'} />
        </label>
        <button disabled={busy}>Salvar preferência</button>
      </form>
      {message && <p className="message">{message}</p>}
    </Card>
  )
}

export default function Profile({ user, welcome, onUser, onSkip }) {
  const [profile, setProfile] = useState(null)
  const photo = useAction()
  const data = useAction()
  useEffect(() => {
    data.run(async () => setProfile(await api('/profile')))
  }, [])

  const upload = (e) => {
    const file = e.target.files[0]
    e.target.value = ''
    if (!file) return
    photo.run(async () => {
      const small = await shrink(file).catch(() => {
        throw new Error('não consegui abrir essa imagem; envie um JPG ou PNG')
      })
      await api('/photo', { method: 'PUT', raw: small })
      await onUser()
    }, 'Foto atualizada.')
  }
  const remove = () =>
    photo.run(async () => {
      await api('/photo', { method: 'DELETE' })
      await onUser()
    }, 'Foto removida.')
  const save = (e) => {
    e.preventDefault()
    data.run(async () => {
      try {
        await api('/profile', { method: 'POST', body: profile })
      } finally {
        await onUser() // uma data de menor bloqueia a conta e volta para o login
      }
    }, 'Dados salvos.')
  }
  const field = (name) => ({ value: profile[name], onChange: (e) => setProfile({ ...profile, [name]: e.target.value }) })

  return (
    <>
      {welcome && (
        <Card title="Sua conta está pronta! 🎉">
          <p>Quer completar o seu perfil? Nada aqui é obrigatório, e dá para preencher depois.</p>
          <button className="secondary" onClick={onSkip}>
            Agora não, quero jogar
          </button>
        </Card>
      )}
      <Card title="Meu perfil">
        <div className="row">
          <Avatar user={user} large />
          <label className="upload">
            {user.photo ? 'Trocar foto' : 'Escolher foto'}
            <input type="file" accept="image/jpeg,image/png" onChange={upload} disabled={photo.busy} />
          </label>
          {user.photo > 0 && (
            <button className="secondary" onClick={remove} disabled={photo.busy}>
              Remover
            </button>
          )}
        </div>
        {photo.message && <p className="message">{photo.message}</p>}
        {profile && (
          <form className="fields" onSubmit={save}>
            <label>
              Nome completo
              <input autoComplete="name" maxLength={100} {...field('fullName')} />
            </label>
            <label>
              Data de nascimento
              <input type="date" autoComplete="bday" {...field('birth')} />
            </label>
            <label>
              Telefone com DDD
              <input type="tel" autoComplete="tel" maxLength={20} {...field('phone')} />
            </label>
            <label>
              Cidade
              <input maxLength={80} {...field('city')} />
            </label>
            <button disabled={data.busy}>Salvar</button>
          </form>
        )}
        {data.message && <p className="message">{data.message}</p>}
        <p>
          <small>
            Usuário: {user.username}
            {user.email && ` · ${user.email}`}. Seus dados e sua foto só aparecem para você e para quem administra o
            lotolab. No mural, o apelido e a foto só aparecem se você escolher isso abaixo.
          </small>
        </p>
      </Card>
      <Sharing user={user} onUser={onUser} />
    </>
  )
}
