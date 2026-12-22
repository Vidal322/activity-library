import { useState } from 'react'
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useSession } from '../session'
import { canEdit } from '../lib/rules'
import { publishProblems } from '../lib/publish'
import { describeError } from '../lib/errors'
import {
  ApiError,
  api,
  type GameBlock,
  type GameDetail,
  type GameLink,
  type GameMaterial,
} from '../api'
import './GamePage.css'

function range(min: number | null, max: number | null): string {
  if (min === null && max === null) return '—'
  if (min === null || max === null || min === max) return String(min ?? max)
  return `${min}–${max}`
}

function groupWord(min: number | null, max: number | null): string {
  return (max ?? min) === 1 ? 'criança' : 'crianças'
}

function lines(content: string): string[] {
  return content
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)
}

export function Blocks({ blocks }: { blocks: GameBlock[] }) {
  const sorted = [...blocks].sort((a, b) => a.position - b.position)
  return (
    <div className="blocks">
      {sorted.map((b) => {
        switch (b.type) {
          case 'heading':
            return <h3 key={b.id}>{b.content}</h3>
          case 'paragraph':
            return (
              <div key={b.id} className="prose">
                {lines(b.content).map((l, i) => (
                  <p key={i}>{l}</p>
                ))}
              </div>
            )
          case 'steps':
            return (
              <ol key={b.id} className="steps">
                {lines(b.content).map((l, i) => (
                  <li key={i}>{l}</li>
                ))}
              </ol>
            )
          case 'bullet_points':
            return (
              <ul key={b.id} className="points">
                {lines(b.content).map((l, i) => (
                  <li key={i}>{l}</li>
                ))}
              </ul>
            )
          case 'note':
            return (
              <p key={b.id} className="note">
                {b.content}
              </p>
            )
          case 'table': {
            const rows = lines(b.content).map((l) => l.split('|').map((c) => c.trim()))
            const [head, ...body] = rows
            return (
              <div key={b.id} className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      {head?.map((c, i) => (
                        <th key={i} scope="col">
                          {c}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {body.map((r, i) => (
                      <tr key={i}>
                        {r.map((c, j) => (
                          <td key={j}>{c}</td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )
          }
          case 'image':
            return <img key={b.id} className="block-image" src={b.content} alt="" loading="lazy" />
          default:
            return null
        }
      })}
    </div>
  )
}

function quantity(m: GameMaterial, max: number | null): { count: string; rule: string } {
  const perKid = m.quantity_per_participant
  if (perKid > 0 && max !== null) {
    const total = m.quantity_base + perKid * max
    return {
      count: `${total}×`,
      rule: perKid === 1 ? 'um por criança' : `${perKid} por criança`,
    }
  }
  if (perKid > 0) {
    return { count: `${perKid}×`, rule: 'por criança' }
  }
  return { count: `${m.quantity_base}×`, rule: '' }
}

function Kit({
  own,
  inherited,
  max,
  noMaterials,
}: {
  own: GameMaterial[]
  inherited: GameMaterial[]
  max: number | null
  noMaterials: boolean
}) {
  if (noMaterials) {
    return (
      <section className="section kit" aria-labelledby="kit-title">
        <h2 id="kit-title">O que é preciso</h2>
        <p className="kit-none">Não é preciso nada</p>
      </section>
    )
  }
  if (own.length === 0 && inherited.length === 0) return null

  const row = (m: GameMaterial, from: 'own' | 'original') => {
    const q = quantity(m, max)
    return (
      <li key={`${from}-${m.id}`}>
        <span className="kit-count">{q.count}</span>
        <span className="kit-name">
          {m.name}
          {q.rule && <span className="kit-rule">{q.rule}</span>}
          {m.optional && <span className="kit-rule">opcional</span>}
          {from === 'original' && <span className="kit-rule">do original</span>}
        </span>
      </li>
    )
  }

  return (
    <section className="section kit" aria-labelledby="kit-title">
      <h2 id="kit-title">O que é preciso</h2>
      <ul className="kit-list">
        {inherited.map((m) => row(m, 'original'))}
        {own.map((m) => row(m, 'own'))}
      </ul>
    </section>
  )
}

function Spine({ game, original }: { game: GameDetail; original: GameDetail | null }) {
  const durationInherited =
    original !== null && game.own.duration_min === null && game.own.duration_max === null
  const groupInherited =
    original !== null && game.own.min_participants === null && game.own.max_participants === null
  const places = game.locations.length ? game.locations : (original?.locations ?? [])
  const placesInherited = original !== null && game.locations.length === 0 && places.length > 0
  const tags = game.categories.length ? game.categories : (original?.categories ?? [])
  const tagsInherited = original !== null && game.categories.length === 0 && tags.length > 0

  const durationValue = range(game.duration_min, game.duration_max)
  const groupValue = range(game.min_participants, game.max_participants)

  return (
    <>
      <p className="spine-compact">
        {durationValue} min · {groupValue} {groupWord(game.min_participants, game.max_participants)}
      </p>
      <dl className="spine">
        <div className="spine-cell numeric">
          <dt>Duração</dt>
          <dd>
            <span className="spine-number">{durationValue}</span>
            {durationValue !== '—' && <span className="spine-unit">min</span>}
            {durationInherited && <span className="spine-inherited">herdado</span>}
          </dd>
        </div>
        <div className="spine-cell numeric">
          <dt>Grupo</dt>
          <dd>
            <span className="spine-number">{groupValue}</span>
            {groupValue !== '—' && (
              <span className="spine-unit">
                {groupWord(game.min_participants, game.max_participants)}
              </span>
            )}
            {groupInherited && <span className="spine-inherited">herdado</span>}
          </dd>
        </div>
        {places.length > 0 && (
          <div className="spine-cell">
            <dt>Onde</dt>
            <dd>
              <span className="spine-text">{places.map((l) => l.name).join(', ')}</span>
              {placesInherited && <span className="spine-inherited">herdado</span>}
            </dd>
          </div>
        )}
        {tags.length > 0 && (
          <div className="spine-cell">
            <dt>Etiquetas</dt>
            <dd>
              <span className="spine-tags">
                {tags.map((c) => (
                  <span key={c.id} className="pill">
                    {c.name}
                  </span>
                ))}
              </span>
              {tagsInherited && <span className="spine-inherited">herdado</span>}
            </dd>
          </div>
        )}
      </dl>
    </>
  )
}

function differenceWords(game: GameDetail, v: GameDetail['own'] & { title: string }): string {
  const parts: string[] = []
  const sameDuration = v.duration_min === game.duration_min && v.duration_max === game.duration_max
  parts.push(sameDuration ? 'mesma duração' : `${range(v.duration_min, v.duration_max)} min`)
  const sameGroup =
    v.min_participants === game.min_participants && v.max_participants === game.max_participants
  parts.push(
    sameGroup
      ? 'mesmo grupo'
      : `${range(v.min_participants, v.max_participants)} ${groupWord(v.min_participants, v.max_participants)}`,
  )
  return parts.join(', ')
}

function Variations({ game }: { game: GameDetail }) {
  const list = game.variations
  if (list.length === 0) return null
  return (
    <section className="section" aria-labelledby="var-title">
      <h2 id="var-title">Variações</h2>
      <ul className="variations">
        {list.map((v) => (
          <li key={v.id}>
            <Link to={`/jogos/${v.id}`} state={{ back: '' }}>
              {v.title}
            </Link>
            <span className="variation-diff">
              {differenceWords(game, {
                title: v.title,
                min_participants: v.min_participants,
                max_participants: v.max_participants,
                duration_min: v.duration_min,
                duration_max: v.duration_max,
              })}
            </span>
          </li>
        ))}
      </ul>
    </section>
  )
}

function RelatedGames({
  id,
  title,
  games,
  back,
}: {
  id: string
  title: string
  games: GameLink[]
  back: string
}) {
  if (games.length === 0) return null
  return (
    <section className="section" aria-labelledby={id}>
      <h2 id={id}>{title}</h2>
      <ul className="related">
        {games.map((g) => (
          <li key={g.id}>
            {g.image && <img src={g.image} alt="" loading="lazy" />}
            <div>
              <Link to={`/jogos/${g.id}`} state={{ back }}>
                {g.title}
              </Link>
              {g.description && <p>{g.description}</p>}
            </div>
          </li>
        ))}
      </ul>
    </section>
  )
}

function OriginalFull({ original }: { original: GameDetail }) {
  const [open, setOpen] = useState(true)
  if (original.blocks.length === 0) return null
  return (
    <section className="section original-full" aria-labelledby="orig-title">
      <div className="original-head">
        <h2 id="orig-title">O original, completo</h2>
        <button
          type="button"
          className="button quiet"
          aria-expanded={open}
          aria-controls="orig-body"
          onClick={() => setOpen(!open)}
        >
          {open ? 'Esconder' : 'Mostrar'}
        </button>
      </div>
      {open && (
        <div id="orig-body" className="dimmed">
          <Blocks blocks={original.blocks} />
        </div>
      )}
    </section>
  )
}

function DraftBanner({ game }: { game: GameDetail }) {
  const queryClient = useQueryClient()
  const [problems, setProblems] = useState<string[]>([])

  const publish = useMutation({
    mutationFn: () => api.publish(game.id),
    onSuccess: async () => {
      setProblems([])
      await queryClient.invalidateQueries({ queryKey: ['game', game.id] })
      await queryClient.invalidateQueries({ queryKey: ['games'] })
    },
    onError: (error) => setProblems(publishProblems(error)),
  })

  return (
    <div className="game-draft-bar">
      <p className="game-draft">Rascunho, só tu e a coordenação veem.</p>
      <div className="game-edit">
        <button
          type="button"
          className="button"
          disabled={publish.isPending}
          onClick={() => publish.mutate()}
        >
          {publish.isPending ? 'A publicar…' : 'Publicar'}
        </button>
        <Link className="button quiet" to={`/jogos/${game.id}/editar`}>
          Continuar a editar
        </Link>
      </div>
      {problems.length > 0 && (
        <ul className="game-draft-problems error-text" role="alert">
          {problems.map((p) => (
            <li key={p}>{p}</li>
          ))}
        </ul>
      )}
    </div>
  )
}

function DeleteGame({ game }: { game: GameDetail }) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [open, setOpen] = useState(false)
  const [typed, setTyped] = useState('')
  const count = game.variations.length

  const remove = useMutation({
    mutationFn: () => api.deleteGame(game.id, count > 0),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['games'] })
      queryClient.removeQueries({ queryKey: ['game', game.id] })
      await queryClient.invalidateQueries({ queryKey: ['game'] })
      navigate('/')
    },
  })

  if (!open) {
    return (
      <div className="game-delete">
        <button type="button" className="button quiet danger-quiet" onClick={() => setOpen(true)}>
          Apagar jogo
        </button>
      </div>
    )
  }

  return (
    <form
      className="game-delete game-delete-open"
      onSubmit={(e) => {
        e.preventDefault()
        remove.mutate()
      }}
    >
      <h2 id="delete-game-title">Apagar jogo</h2>
      <p>
        O jogo e as suas regras desaparecem e não há como os recuperar.
        {count > 0 &&
          ` ${count === 1 ? 'A variação' : `As ${count} variações`} também ${count === 1 ? 'é apagada' : 'são apagadas'}.`}{' '}
        Para confirmar, escreve o nome do jogo: <strong>{game.title}</strong>
      </p>
      <div className="field">
        <label htmlFor="delete-game-confirm">Nome do jogo</label>
        <input
          id="delete-game-confirm"
          className="input"
          autoComplete="off"
          value={typed}
          onChange={(e) => setTyped(e.target.value)}
        />
      </div>
      {remove.isError && (
        <p className="error-text" role="alert">
          {describeError(remove.error)}
        </p>
      )}
      <div className="game-delete-actions">
        <button
          type="submit"
          className="button danger"
          disabled={remove.isPending || typed.trim() !== game.title.trim()}
        >
          {remove.isPending ? 'A apagar…' : 'Apagar jogo'}
        </button>
        <button
          type="button"
          className="button quiet"
          onClick={() => {
            setOpen(false)
            setTyped('')
          }}
        >
          Cancelar
        </button>
      </div>
    </form>
  )
}

function GameView({
  game,
  original,
  back,
}: {
  game: GameDetail
  original: GameDetail | null
  back: string
}) {
  const isVariation = original !== null
  const session = useSession()
  const mine = canEdit(game, session.data?.id)
  const group = game.max_participants ?? original?.max_participants ?? null

  return (
    <article className="game">
      {isVariation ? (
        <Link className="back" to={`/jogos/${original.id}`} state={{ back }}>
          ‹ Voltar ao original
        </Link>
      ) : (
        <Link className="back" to={`/?${back}`}>
          ‹ Voltar à biblioteca
        </Link>
      )}

      <header className="game-head">
        {game.publish_state === 'draft' &&
          (mine ? (
            <DraftBanner game={game} />
          ) : (
            <p className="game-draft">Rascunho, só tu e a coordenação veem.</p>
          ))}
        <h1>{game.title}</h1>
        {isVariation && (
          <p className="game-of">
            Uma variação de{' '}
            <Link to={`/jogos/${original.id}`} state={{ back }}>
              {original.title}
            </Link>
          </p>
        )}
        {game.description && <p className="game-description">{game.description}</p>}
      </header>

      {game.image && <img className="game-cover" src={game.image} alt="" />}

      {mine && (
        <div className="game-edit">
          <Link className="button" to={`/jogos/${game.id}/regras`}>
            Editar regras
          </Link>
          <Link className="button quiet" to={`/jogos/${game.id}/editar`}>
            Editar dados
          </Link>
        </div>
      )}

      <Spine game={game} original={original} />

      <Kit
        own={game.materials}
        inherited={original && !game.no_materials ? original.materials : []}
        max={group}
        noMaterials={game.no_materials}
      />

      {isVariation ? (
        <>
          {game.blocks.length > 0 && (
            <section className="section" aria-labelledby="diff-title">
              <h2 id="diff-title">O que muda</h2>
              <Blocks blocks={game.blocks} />
            </section>
          )}
          <OriginalFull original={original} />
        </>
      ) : (
        game.blocks.length > 0 && (
          <section className="section" aria-labelledby="body-title">
            <h2 id="body-title">Como se joga</h2>
            <Blocks blocks={game.blocks} />
          </section>
        )
      )}

      {!isVariation && <Variations game={game} />}

      {!isVariation && (
        <div className="game-new">
          <p>
            Se o texto fizer sentido sozinho, é um jogo novo. Se só se perceber ao lado deste, é uma
            variação.
          </p>
          <div className="game-edit">
            <Link className="button" to={`/jogos/${game.id}/variacao/nova`}>
              Criar variação
            </Link>
            <Link
              className="button"
              to="/jogos/novo/dados"
              state={{ inspiredBy: { id: game.id, title: game.title } }}
            >
              Novo jogo inspirado neste
            </Link>
          </div>
        </div>
      )}

      <RelatedGames
        id="inspirations-title"
        title="Este jogo veio de"
        games={game.inspirations}
        back={back}
      />
      <RelatedGames
        id="derivatives-title"
        title="Jogos inspirados neste"
        games={game.derivatives}
        back={back}
      />

      {game.authors.length > 0 && (
        <p className="game-authors">Autoria: {game.authors.map((a) => a.name).join(', ')}</p>
      )}

      {session.data?.role === 'admin' && <DeleteGame game={game} />}
    </article>
  )
}

function Message({ children }: { children: React.ReactNode }) {
  return (
    <div className="game-message">
      <p>{children}</p>
      <Link to="/">Voltar à biblioteca</Link>
    </div>
  )
}

export function GamePage() {
  const { id = '' } = useParams()
  const location = useLocation()
  const back = (location.state as { back?: string } | null)?.back ?? ''

  const game = useQuery({ queryKey: ['game', id], queryFn: () => api.game(id) })
  const originalId = game.data?.original_id ?? null
  const original = useQuery({
    queryKey: ['game', originalId],
    queryFn: () => api.game(originalId!),
    enabled: originalId !== null,
  })

  if (game.isPending || (originalId !== null && original.isPending))
    return <p className="game-loading">A carregar…</p>
  if (game.isError) {
    if (game.error instanceof ApiError && game.error.status === 404)
      return <Message>Este jogo não existe ou já não está disponível.</Message>
    return <Message>Não foi possível carregar o jogo.</Message>
  }
  if (originalId !== null && original.isError)
    return <Message>Não foi possível carregar o jogo original.</Message>

  return <GameView game={game.data} original={original.data ?? null} back={back} />
}
