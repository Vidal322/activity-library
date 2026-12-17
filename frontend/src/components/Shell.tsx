import { Link, Outlet, useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { api } from '../api'
import { useSession } from '../session'
import './Shell.css'

export function Shell({ children }: { children?: React.ReactNode }) {
  const session = useSession()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const role = session.data?.role

  async function logout() {
    await api.logout().catch(() => undefined)
    queryClient.clear()
    queryClient.setQueryData(['me'], null)
    navigate('/entrar')
  }

  return (
    <div className="shell">
      <header className="topbar">
        <Link to="/" className="wordmark" aria-label="CampLib, início">
          <svg viewBox="0 0 32 32" aria-hidden="true">
            <path d="M4 26 16 5l12 21z" />
            <path className="door" d="M16 13l-4 13h8z" />
          </svg>
          CampLib
        </Link>
        <div className="topbar-user">
          {role !== 'outsider' && (
            <Link to="/jogos/novo" className="button">
              Novo jogo
            </Link>
          )}
          {role === 'admin' && (
            <Link to="/admin" className="topbar-link">
              Administração
            </Link>
          )}
          <Link to="/conta" className="topbar-link">
            Conta
          </Link>
          <button type="button" className="button quiet" onClick={logout}>
            Sair
          </button>
        </div>
      </header>
      <main className="shell-main">{children ?? <Outlet />}</main>
    </div>
  )
}
