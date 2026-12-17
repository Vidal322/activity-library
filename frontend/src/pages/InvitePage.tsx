import { useEffect, useState, type FormEvent } from 'react'
import { Link, Navigate, useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from '../api'
import { useSession } from '../session'
import { describeError } from '../lib/errors'
import './LoginPage.css'

type Lookup =
  | { state: 'loading' }
  | { state: 'ready'; email: string }
  | { state: 'invalid' }
  | { state: 'error'; message: string }

function readToken(): string {
  return new URLSearchParams(window.location.hash.replace(/^#/, '')).get('token') ?? ''
}

export function InvitePage() {
  const session = useSession()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [token] = useState(readToken)
  const [lookup, setLookup] = useState<Lookup>({ state: token ? 'loading' : 'invalid' })
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [pending, setPending] = useState(false)

  useEffect(() => {
    if (!token) return
    api
      .lookupInvitation(token)
      .then((found) => setLookup({ state: 'ready', email: found.email }))
      .catch((err) =>
        setLookup(
          err instanceof ApiError && err.status !== 429
            ? { state: 'invalid' }
            : { state: 'error', message: describeError(err) },
        ),
      )
  }, [token])

  if (session.data && lookup.state !== 'ready') return <Navigate to="/" replace />

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (lookup.state !== 'ready') return
    if (password.length < 8) {
      setError('A palavra-passe precisa de pelo menos 8 caracteres.')
      return
    }
    setPending(true)
    setError(null)
    try {
      await api.acceptInvitation(token, name.trim(), password)
      const user = await api.login(lookup.email, password)
      queryClient.setQueryData(['me'], user)
      navigate('/', { replace: true })
    } catch (err) {
      setError(
        describeError(err, {
          404: 'Este convite já não é válido.',
          409: 'Este convite já foi usado.',
          422: 'Confirma o nome e a palavra-passe.',
        }),
      )
    } finally {
      setPending(false)
    }
  }

  return (
    <div className="login">
      <div className="login-mark" aria-hidden="true">
        <svg viewBox="0 0 32 32">
          <path d="M4 26 16 5l12 21z" />
          <path className="door" d="M16 13l-4 13h8z" />
        </svg>
      </div>
      {lookup.state === 'ready' ? (
        <form className="login-form" onSubmit={submit} noValidate>
          <h1>Convite para o CampLib</h1>
          <p className="login-lede">
            Este convite é para <strong>{lookup.email}</strong>. Escolhe o teu nome e uma
            palavra-passe.
          </p>
          <div className="field">
            <label htmlFor="name">Nome</label>
            <input
              id="name"
              className="input"
              autoComplete="name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              required
            />
          </div>
          <div className="field">
            <label htmlFor="password">Palavra-passe</label>
            <input
              id="password"
              className="input"
              type="password"
              autoComplete="new-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
            />
            <span className="field-hint">Pelo menos 8 caracteres.</span>
          </div>
          {error && (
            <p className="error-text" role="alert">
              {error}
            </p>
          )}
          <button className="button primary" type="submit" disabled={pending}>
            {pending ? 'A aceitar…' : 'Aceitar convite'}
          </button>
        </form>
      ) : (
        <div className="login-form">
          <h1>Convite</h1>
          {lookup.state === 'loading' && <p className="login-lede">A verificar o convite…</p>}
          {lookup.state === 'invalid' && (
            <p className="login-lede">
              Este convite não existe, já foi usado ou expirou. Pede a um administrador que envie
              outro.
            </p>
          )}
          {lookup.state === 'error' && <p className="error-text">{lookup.message}</p>}
          <p className="login-switch">
            <Link to="/entrar">Ir para a entrada</Link>
          </p>
        </div>
      )}
    </div>
  )
}
