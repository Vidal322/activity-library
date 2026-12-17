import { useState, type FormEvent } from 'react'
import { Navigate } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type CreatedInvitation, type Member } from '../api'
import { useSession } from '../session'
import { describeError } from '../lib/errors'
import './AdminPage.css'

const date = new Intl.DateTimeFormat('pt-PT', { day: 'numeric', month: 'short', year: 'numeric' })

function formatDate(value: string): string {
  return date.format(new Date(value))
}

const memberErrors = {
  409: 'A biblioteca tem de ter pelo menos um administrador.',
  404: 'Esta pessoa já não é membro.',
}

type Pending = { id: string; action: 'role' | 'remove' }

function MembersSection({ selfId }: { selfId: string }) {
  const queryClient = useQueryClient()
  const members = useQuery({ queryKey: ['members'], queryFn: api.members })
  const [pending, setPending] = useState<Pending | null>(null)
  const [error, setError] = useState<string | null>(null)

  const change = useMutation({
    mutationFn: async ({ member, action }: { member: Member; action: Pending['action'] }) => {
      if (action === 'remove') await api.removeMember(member.id)
      else await api.setRole(member.id, member.role === 'admin' ? 'member' : 'admin')
    },
    onSuccess: () => {
      setError(null)
      return queryClient.invalidateQueries({ queryKey: ['members'] })
    },
    onError: (err) => setError(describeError(err, memberErrors)),
    onSettled: () => setPending(null),
  })

  if (members.isPending) return <p>A carregar…</p>
  if (members.isError) return <p className="error-text">Não foi possível carregar os membros.</p>

  return (
    <section className="admin-section" aria-labelledby="members-title">
      <h2 id="members-title">Membros</h2>
      {error && (
        <p className="error-text" role="alert">
          {error}
        </p>
      )}
      <table className="admin-table">
        <thead>
          <tr>
            <th scope="col">Nome</th>
            <th scope="col">Função</th>
            <th scope="col">
              <span className="visually-hidden">Ações</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {members.data.members.map((member) => {
            const isAdmin = member.role === 'admin'
            const asking = pending?.id === member.id ? pending.action : null
            return (
              <tr key={member.id}>
                <td data-label="Nome">
                  <span className="admin-name">{member.name}</span>
                  <span className="admin-email">{member.email}</span>
                </td>
                <td data-label="Função">{isAdmin ? 'Administrador' : 'Membro'}</td>
                <td>
                  <div className="admin-actions">
                    {member.id === selfId ? (
                      <span className="admin-note">és tu</span>
                    ) : asking ? (
                      <>
                        <span>
                          {asking === 'remove'
                            ? `Remover ${member.name}?`
                            : isAdmin
                              ? `Tirar a função de administrador a ${member.name}?`
                              : `Tornar ${member.name} administrador?`}
                        </span>
                        <button
                          type="button"
                          className="button primary"
                          disabled={change.isPending}
                          onClick={() => change.mutate({ member, action: asking })}
                        >
                          Confirmar
                        </button>
                        <button
                          type="button"
                          className="button quiet"
                          onClick={() => setPending(null)}
                        >
                          Cancelar
                        </button>
                      </>
                    ) : (
                      <>
                        <button
                          type="button"
                          className="button"
                          onClick={() => setPending({ id: member.id, action: 'role' })}
                        >
                          {isAdmin ? 'Tornar membro' : 'Tornar administrador'}
                        </button>
                        <button
                          type="button"
                          className="button quiet"
                          onClick={() => setPending({ id: member.id, action: 'remove' })}
                        >
                          Remover
                        </button>
                      </>
                    )}
                  </div>
                </td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </section>
  )
}

function JoinRequestsSection() {
  const queryClient = useQueryClient()
  const requests = useQuery({ queryKey: ['join-requests'], queryFn: api.joinRequests })
  const [error, setError] = useState<string | null>(null)

  const decide = useMutation({
    mutationFn: ({ id, decision }: { id: string; decision: 'accept' | 'reject' }) =>
      api.decideJoinRequest(id, decision),
    onSuccess: () => {
      setError(null)
      return Promise.all([
        queryClient.invalidateQueries({ queryKey: ['join-requests'] }),
        queryClient.invalidateQueries({ queryKey: ['members'] }),
      ])
    },
    onError: (err) => {
      setError(
        describeError(err, {
          404: 'Este pedido já foi decidido.',
          409: 'Este pedido já foi decidido.',
        }),
      )
      queryClient.invalidateQueries({ queryKey: ['join-requests'] })
    },
  })

  return (
    <section className="admin-section" aria-labelledby="requests-title">
      <h2 id="requests-title">Pedidos para entrar</h2>
      {error && (
        <p className="error-text" role="alert">
          {error}
        </p>
      )}
      {requests.isPending && <p>A carregar…</p>}
      {requests.isError && <p className="error-text">Não foi possível carregar os pedidos.</p>}
      {requests.data && requests.data.join_requests.length === 0 && (
        <p className="admin-note">Não há pedidos pendentes.</p>
      )}
      {requests.data && requests.data.join_requests.length > 0 && (
        <ul className="admin-list">
          {requests.data.join_requests.map((req) => (
            <li key={req.id}>
              <div className="admin-main">
                <span className="admin-name">{req.requester_name}</span>
                <span className="admin-email">{req.requester_email}</span>
                {req.message && <p className="admin-message">{req.message}</p>}
                <span className="admin-note">Pedido a {formatDate(req.created_at)}</span>
              </div>
              <div className="admin-actions">
                <button
                  type="button"
                  className="button primary"
                  disabled={decide.isPending}
                  onClick={() => decide.mutate({ id: req.id, decision: 'accept' })}
                >
                  Aceitar
                </button>
                <button
                  type="button"
                  className="button"
                  disabled={decide.isPending}
                  onClick={() => decide.mutate({ id: req.id, decision: 'reject' })}
                >
                  Recusar
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

function InvitationsSection() {
  const queryClient = useQueryClient()
  const invitations = useQuery({ queryKey: ['invitations'], queryFn: api.invitations })
  const [email, setEmail] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [created, setCreated] = useState<CreatedInvitation | null>(null)
  const [copied, setCopied] = useState(false)

  const create = useMutation({
    mutationFn: (address: string) => api.createInvitation(address),
    onSuccess: (invitation) => {
      setError(null)
      setCreated(invitation)
      setCopied(false)
      setEmail('')
      return queryClient.invalidateQueries({ queryKey: ['invitations'] })
    },
    onError: (err) =>
      setError(
        describeError(err, {
          409: 'Esse email já tem um convite aberto ou já é membro.',
          422: 'Escreve um email válido.',
        }),
      ),
  })

  const revoke = useMutation({
    mutationFn: (id: string) => api.revokeInvitation(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['invitations'] }),
    onError: (err) => setError(describeError(err, { 404: 'Este convite já não está aberto.' })),
  })

  function submit(event: FormEvent) {
    event.preventDefault()
    create.mutate(email.trim())
  }

  async function copy(link: string) {
    await navigator.clipboard.writeText(link).catch(() => undefined)
    setCopied(true)
  }

  return (
    <section className="admin-section" aria-labelledby="invites-title">
      <h2 id="invites-title">Convites</h2>
      <form className="admin-invite" onSubmit={submit} noValidate>
        <div className="field">
          <label htmlFor="invite-email">Email de quem convidas</label>
          <input
            id="invite-email"
            className="input"
            type="email"
            autoComplete="off"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
        </div>
        <button
          type="submit"
          className="button primary"
          disabled={create.isPending || !email.trim()}
        >
          Convidar
        </button>
      </form>
      {error && (
        <p className="error-text" role="alert">
          {error}
        </p>
      )}
      {created && (
        <div className="admin-created" role="status">
          {created.email_sent ? (
            <p>Convite enviado para {created.email}.</p>
          ) : (
            <>
              <p>Não foi possível enviar o email. Passa tu este link a {created.email}:</p>
              <input
                className="input"
                readOnly
                value={created.accept_url ?? ''}
                aria-label="Link do convite"
              />
              <button
                type="button"
                className="button"
                onClick={() => copy(created.accept_url ?? '')}
              >
                {copied ? 'Copiado' : 'Copiar link'}
              </button>
            </>
          )}
        </div>
      )}
      {invitations.isPending && <p>A carregar…</p>}
      {invitations.isError && <p className="error-text">Não foi possível carregar os convites.</p>}
      {invitations.data && invitations.data.invitations.length === 0 && (
        <p className="admin-note">Não há convites abertos.</p>
      )}
      {invitations.data && invitations.data.invitations.length > 0 && (
        <ul className="admin-list">
          {invitations.data.invitations.map((inv) => (
            <li key={inv.id}>
              <div className="admin-main">
                <span className="admin-name">{inv.email}</span>
                <span className="admin-note">Válido até {formatDate(inv.expires_at)}</span>
              </div>
              <div className="admin-actions">
                <button
                  type="button"
                  className="button quiet"
                  disabled={revoke.isPending}
                  onClick={() => revoke.mutate(inv.id)}
                >
                  Revogar
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

export function AdminPage() {
  const session = useSession()
  if (session.data?.role !== 'admin') return <Navigate to="/" replace />

  return (
    <div className="admin">
      <h1>Administração</h1>
      <JoinRequestsSection />
      <MembersSection selfId={session.data.id} />
      <InvitationsSection />
    </div>
  )
}
