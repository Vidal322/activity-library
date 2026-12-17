import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type GameDetail } from '../api'
import { RulesEditor } from '../components/RulesEditor'
import { canEdit, initialSections, toBlocks } from '../lib/rules'
import { SaveBar } from '../components/SaveBar'
import { publishProblems } from '../lib/publish'
import { useSession } from '../session'
import { VariationEditor } from './VariationPage'
import './RulesPage.css'

function RulesForm({ game }: { game: GameDetail }) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [sections, setSections] = useState(() => initialSections(game))
  const [problems, setProblems] = useState<string[]>([])
  const published = game.publish_state === 'published'

  const save = useMutation({
    mutationFn: async (publish: boolean) => {
      await api.setBlocks(game.id, toBlocks(sections))
      if (publish) await api.publish(game.id)
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['games'] })
      await queryClient.invalidateQueries({ queryKey: ['game', game.id] })
      navigate(`/jogos/${game.id}`)
    },
    onError: (error) => setProblems(publishProblems(error)),
  })

  return (
    <div className="rules-page">
      <div className="rules-head">
        <h1>{game.title}</h1>
        <p>
          Passo 2 de 2: como se joga. Escreve à vontade.{' '}
          <Link to={`/jogos/${game.id}/editar`}>Voltar aos dados do jogo</Link>
        </p>
      </div>
      <RulesEditor label="Como se joga" value={sections} onChange={setSections} />
      <SaveBar
        published={published}
        pending={save.isPending}
        problems={problems}
        cancelTo={`/jogos/${game.id}`}
        onSave={(publish) => {
          setProblems([])
          save.mutate(publish)
        }}
      />
    </div>
  )
}

export function RulesPage() {
  const { id = '' } = useParams()
  const session = useSession()
  const game = useQuery({ queryKey: ['game', id], queryFn: () => api.game(id), staleTime: 0 })
  const originalId = game.data?.original_id ?? null
  const original = useQuery({
    queryKey: ['game', originalId],
    queryFn: () => api.game(originalId!),
    enabled: originalId !== null,
  })

  if (game.isError || original.isError)
    return (
      <p className="error-text" role="alert">
        Não foi possível abrir este jogo.
      </p>
    )
  if (!game.data || (originalId !== null && !original.data)) return null
  if (!canEdit(game.data, session.data?.id))
    return (
      <p className="error-text" role="alert">
        Só quem escreveu o jogo o pode editar. <Link to={`/jogos/${id}`}>Voltar ao jogo</Link>
      </p>
    )

  if (original.data)
    return <VariationEditor key={game.data.id} original={original.data} game={game.data} />
  return <RulesForm key={game.data.id} game={game.data} />
}
