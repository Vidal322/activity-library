import { useState, type FormEvent } from 'react'
import { Link, Navigate, useLocation, useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from '../api'
import { useSession } from '../session'
import { rateLimitMessage } from '../lib/errors'
import './LoginPage.css'

function loginError(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.status === 401) return 'O email ou a palavra-passe não estão certos.'
    if (error.status === 429) return rateLimitMessage(error)
    if (error.status === 422) return 'Escreve o email e a palavra-passe.'
  }
  return 'Não foi possível ligar ao servidor. Tenta outra vez.'
}

export function LoginPage() {
  const session = useSession()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const location = useLocation()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [pending, setPending] = useState(false)

  const state = location.state as {
    from?: { pathname: string; search: string }
    notice?: string
  } | null
  const from = state?.from
  const notice = state?.notice
  const target = from ? from.pathname + from.search : '/'

  if (session.data) return <Navigate to={target} replace />

  async function submit(event: FormEvent) {
    event.preventDefault()
    setPending(true)
    setError(null)
    try {
      const user = await api.login(email.trim(), password)
      queryClient.setQueryData(['me'], user)
      navigate(target, { replace: true })
    } catch (err) {
      setError(loginError(err))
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
      <form className="login-form" onSubmit={submit} noValidate>
        <h1>CampLib</h1>
        <p className="login-lede">Os jogos do campo, para levar no bolso.</p>
        <div className="field">
          <label htmlFor="email">Email</label>
          <input
            id="email"
            className="input"
            type="email"
            autoComplete="username"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            required
          />
        </div>
        <div className="field">
          <label htmlFor="password">Palavra-passe</label>
          <input
            id="password"
            className="input"
            type="password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
          />
        </div>
        {notice && <p role="status">{notice}</p>}
        {error && (
          <p className="error-text" role="alert">
            {error}
          </p>
        )}
        <button className="button primary" type="submit" disabled={pending}>
          {pending ? 'A entrar…' : 'Entrar'}
        </button>
        <p className="login-switch">
          Ainda não tens conta? <Link to="/registar">Criar conta</Link>
        </p>
      </form>
    </div>
  )
}
