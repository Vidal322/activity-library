import { Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { useSession } from './session'
import { Shell } from './components/Shell'
import { LoginPage } from './pages/LoginPage'
import { LibraryPage } from './pages/LibraryPage'
import { GamePage } from './pages/GamePage'
import { NewGamePage } from './pages/NewGamePage'
import { GameFormPage } from './pages/GameFormPage'
import { RulesPage } from './pages/RulesPage'
import { NewVariationPage } from './pages/VariationPage'
import { SignupPage } from './pages/SignupPage'
import { InvitePage } from './pages/InvitePage'
import { AdminPage } from './pages/AdminPage'
import { AccountPage } from './pages/AccountPage'
import { NotAMemberPage } from './pages/NotAMemberPage'

function RequireMember({ children }: { children: React.ReactNode }) {
  const session = useSession()
  const location = useLocation()

  if (session.isPending) return null
  if (session.isError) return <p className="error-text">Não foi possível ligar ao servidor.</p>
  if (!session.data) return <Navigate to="/entrar" replace state={{ from: location }} />
  if (session.data.role === 'outsider')
    return <Shell>{location.pathname === '/conta' ? <AccountPage /> : <NotAMemberPage />}</Shell>
  return <>{children}</>
}

export function App() {
  return (
    <Routes>
      <Route path="/entrar" element={<LoginPage />} />
      <Route path="/registar" element={<SignupPage />} />
      <Route path="/invite" element={<InvitePage />} />
      <Route path="/convite" element={<InvitePage />} />
      <Route
        element={
          <RequireMember>
            <Shell />
          </RequireMember>
        }
      >
        <Route index element={<LibraryPage />} />
        <Route path="jogos/novo" element={<NewGamePage />} />
        <Route path="jogos/novo/dados" element={<GameFormPage />} />
        <Route path="jogos/:id/editar" element={<GameFormPage />} />
        <Route path="jogos/:id/regras" element={<RulesPage />} />
        <Route path="jogos/:id/variacao/nova" element={<NewVariationPage />} />
        <Route path="jogos/:id" element={<GamePage />} />
        <Route path="admin" element={<AdminPage />} />
        <Route path="conta" element={<AccountPage />} />
      </Route>
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}
