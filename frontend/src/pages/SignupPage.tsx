import { useState, type FormEvent } from 'react'
import { Link, Navigate, useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { api } from '../api'
import { useSession } from '../session'
import { describeError } from '../lib/errors'
import './LoginPage.css'

export function SignupPage() {
  const session = useSession()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [pending, setPending] = useState(false)

  if (session.data) return <Navigate to="/" replace />

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (password.length < 8) {
      setError('A palavra-passe precisa de pelo menos 8 caracteres.')
      return
    }
    setPending(true)
    setError(null)
    try {
      await api.signup(name.trim(), email.trim(), password)
      const user = await api.login(email.trim(), password)
      queryClient.setQueryData(['me'], user)
      navigate('/', { replace: true })
    } catch (err) {
      setError(
        describeError(err, {
          409: 'Esse email já tem conta. Entra com ele.',
          422: 'Confirma o nome, o email e a palavra-passe.',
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
      <form className="login-form" onSubmit={submit} noValidate>
        <h1>Criar conta</h1>
        <p className="login-lede">Depois de criares a conta, um administrador tem de te aceitar.</p>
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
          {pending ? 'A criar…' : 'Criar conta'}
        </button>
        <p className="login-switch">
          Já tens conta? <Link to="/entrar">Entrar</Link>
        </p>
      </form>
    </div>
  )
}
