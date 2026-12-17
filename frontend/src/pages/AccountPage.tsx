import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { api } from '../api'
import { useSession } from '../session'
import { describeError } from '../lib/errors'
import './AccountPage.css'

const CONFIRM_WORD = 'apagar'

export function AccountPage() {
  const session = useSession()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [passwordError, setPasswordError] = useState<string | null>(null)
  const [changing, setChanging] = useState(false)
  const [typed, setTyped] = useState('')
  const [deleteError, setDeleteError] = useState<string | null>(null)
  const [deleting, setDeleting] = useState(false)

  function leave(notice: string) {
    queryClient.clear()
    queryClient.setQueryData(['me'], null)
    navigate('/entrar', { replace: true, state: { notice } })
  }

  async function changePassword(event: FormEvent) {
    event.preventDefault()
    if (next.length < 8) {
      setPasswordError('A palavra-passe nova precisa de pelo menos 8 caracteres.')
      return
    }
    setChanging(true)
    setPasswordError(null)
    try {
      await api.changePassword(current, next)
      leave('Palavra-passe alterada. Entra outra vez com a nova.')
    } catch (err) {
      setPasswordError(
        describeError(err, {
          403: 'A palavra-passe atual não está certa.',
          422: 'Confirma as duas palavras-passe.',
        }),
      )
      setChanging(false)
    }
  }

  async function deleteAccount(event: FormEvent) {
    event.preventDefault()
    setDeleting(true)
    setDeleteError(null)
    try {
      await api.deleteAccount()
      leave('A tua conta foi apagada.')
    } catch (err) {
      setDeleteError(describeError(err))
      setDeleting(false)
    }
  }

  return (
    <div className="account">
      <h1>Conta</h1>
      <p className="account-who">{session.data?.name}</p>

      <section className="account-section" aria-labelledby="password-title">
        <h2 id="password-title">Mudar a palavra-passe</h2>
        <p>Ao mudar, a sessão fecha em todos os dispositivos e tens de entrar outra vez.</p>
        <form onSubmit={changePassword} noValidate>
          <div className="field">
            <label htmlFor="current">Palavra-passe atual</label>
            <input
              id="current"
              className="input"
              type="password"
              autoComplete="current-password"
              value={current}
              onChange={(e) => setCurrent(e.target.value)}
            />
          </div>
          <div className="field">
            <label htmlFor="next">Palavra-passe nova</label>
            <input
              id="next"
              className="input"
              type="password"
              autoComplete="new-password"
              value={next}
              onChange={(e) => setNext(e.target.value)}
            />
          </div>
          {passwordError && (
            <p className="error-text" role="alert">
              {passwordError}
            </p>
          )}
          <button type="submit" className="button primary" disabled={changing || !current || !next}>
            {changing ? 'A mudar…' : 'Mudar palavra-passe'}
          </button>
        </form>
      </section>

      <section className="account-section" aria-labelledby="delete-title">
        <h2 id="delete-title">Apagar a conta</h2>
        <p>
          A conta e o acesso à biblioteca desaparecem e não há como os recuperar. Para confirmar,
          escreve <strong>{CONFIRM_WORD}</strong>.
        </p>
        <form onSubmit={deleteAccount}>
          <div className="field">
            <label htmlFor="confirm">Confirmação</label>
            <input
              id="confirm"
              className="input"
              autoComplete="off"
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
            />
          </div>
          {deleteError && (
            <p className="error-text" role="alert">
              {deleteError}
            </p>
          )}
          <button
            type="submit"
            className="button danger"
            disabled={deleting || typed.trim().toLowerCase() !== CONFIRM_WORD}
          >
            {deleting ? 'A apagar…' : 'Apagar a minha conta'}
          </button>
        </form>
      </section>
    </div>
  )
}
