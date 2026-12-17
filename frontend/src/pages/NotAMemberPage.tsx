import { useState, type FormEvent } from 'react'
import { api, ApiError } from '../api'
import { useSession } from '../session'
import { describeError } from '../lib/errors'
import './NotAMemberPage.css'

export function NotAMemberPage() {
  const session = useSession()
  const key = `joinRequest:${session.data?.id}`
  const [sent, setSent] = useState(() => localStorage.getItem(key) === '1')
  const [message, setMessage] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [pending, setPending] = useState(false)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setPending(true)
    setError(null)
    try {
      await api.requestToJoin(message.trim())
      localStorage.setItem(key, '1')
      setSent(true)
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        localStorage.setItem(key, '1')
        setSent(true)
      } else {
        setError(describeError(err, { 422: 'A mensagem é demasiado longa.' }))
      }
    } finally {
      setPending(false)
    }
  }

  return (
    <div className="outsider">
      <h1>A tua conta ainda não entrou na biblioteca</h1>
      {sent ? (
        <>
          <p>
            O teu pedido está pendente. Um administrador vai vê-lo e, quando te aceitar, os jogos
            aparecem aqui.
          </p>
          <button type="button" className="button" onClick={() => session.refetch()}>
            Verificar outra vez
          </button>
        </>
      ) : (
        <form onSubmit={submit}>
          <p>
            Um administrador tem de te aceitar antes de veres os jogos. Podes pedir para entrar, ou
            pedir a quem coordena o campo que te envie um convite.
          </p>
          <div className="field">
            <label htmlFor="message">Mensagem para os administradores (opcional)</label>
            <textarea
              id="message"
              className="input"
              rows={3}
              maxLength={1000}
              value={message}
              onChange={(e) => setMessage(e.target.value)}
            />
          </div>
          {error && (
            <p className="error-text" role="alert">
              {error}
            </p>
          )}
          <button type="submit" className="button primary" disabled={pending}>
            {pending ? 'A pedir…' : 'Pedir para entrar'}
          </button>
        </form>
      )}
    </div>
  )
}
